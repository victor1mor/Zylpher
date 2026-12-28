package engine

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/media"
	"github.com/victor1mor/Zylpher/internal/webhook"
)

func mediaEvent(id string, message *waE2E.Message) *events.Message {
	return &events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{Sender: types.NewJID("5511999999999", types.DefaultUserServer)},
			ID:            types.MessageID(id),
			Timestamp:     time.Date(2026, time.October, 27, 12, 0, 0, 0, time.UTC),
		},
		Message: message,
	}
}

func TestMediaPartFindsEachKind(t *testing.T) {
	cases := []struct {
		message *waE2E.Message
		want    domain.ReceivedMedia
		caption string
	}{
		{&waE2E.Message{ImageMessage: &waE2E.ImageMessage{Mimetype: proto.String("image/jpeg"), Caption: proto.String("olha")}},
			domain.ReceivedMedia{Kind: domain.MediaImage, MimeType: "image/jpeg"}, "olha"},
		{&waE2E.Message{AudioMessage: &waE2E.AudioMessage{Mimetype: proto.String("audio/ogg; codecs=opus"), PTT: proto.Bool(true)}},
			domain.ReceivedMedia{Kind: domain.MediaAudio, MimeType: "audio/ogg; codecs=opus", Voice: true}, ""},
		{&waE2E.Message{VideoMessage: &waE2E.VideoMessage{Mimetype: proto.String("video/mp4")}},
			domain.ReceivedMedia{Kind: domain.MediaVideo, MimeType: "video/mp4"}, ""},
		{&waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{Mimetype: proto.String("application/pdf"), FileName: proto.String("nota.pdf")}},
			domain.ReceivedMedia{Kind: domain.MediaDocument, MimeType: "application/pdf", FileName: "nota.pdf"}, ""},
	}
	for _, c := range cases {
		incoming, ok := mediaPart(c.message)
		if !ok || incoming.info != c.want || incoming.caption != c.caption {
			t.Fatalf("mediaPart = %#v, %t; want %#v", incoming.info, ok, c.want)
		}
	}
	if _, ok := mediaPart(&waE2E.Message{Conversation: proto.String("oi")}); ok {
		t.Fatal("text is not media")
	}
}

func TestViewOnceNeverReachesDownload(t *testing.T) {
	device := types.NewJID("12025550123", types.HiddenUserServer)
	sender := types.NewJID("12025550124", types.HiddenUserServer)
	const session = "default"
	client, err := NewWhatsApp(t.Context(), filepath.Join(t.TempDir(), "whatsapp.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	client.session = session
	client.client.Store.ID = &device
	client.media = media.NewStore(t.TempDir(), 1024)
	received := make(chan domain.WebhookEvent, 1)
	client.events = func(event domain.WebhookEvent) { received <- event }
	info := types.MessageInfo{ID: "VIEW_ONCE", Timestamp: time.Now(), MessageSource: types.MessageSource{Chat: sender, Sender: sender}}
	for _, event := range []any{
		&events.Message{Info: info, IsViewOnce: true, Message: &waE2E.Message{VideoMessage: &waE2E.VideoMessage{Caption: proto.String("private")}}},
		&events.Message{Info: info, Message: &waE2E.Message{ImageMessage: &waE2E.ImageMessage{ViewOnce: proto.Bool(true), Caption: proto.String("private")}}},
		&events.UndecryptableMessage{Info: info, IsUnavailable: true, UnavailableType: events.UnavailableTypeViewOnce},
	} {
		client.handleEvent(event)
		client.incoming.Wait()
		select {
		case event := <-received:
			payload, ok := event.Payload.(domain.ReceivedMessage)
			if !ok || !payload.ViewOnce || payload.Media != nil || payload.MediaError != "" || payload.Text != "" {
				t.Fatalf("view-once payload = %#v", event.Payload)
			}
		default:
			t.Fatal("view-once metadata missing")
		}
	}
}

func TestDisappearingNeverPersistsContent(t *testing.T) {
	w, err := newWhatsApp(t.Context(), filepath.Join(t.TempDir(), "whatsapp.db"), true, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	device := types.NewJID("1001", types.DefaultUserServer)
	sender := types.NewJID("2001", types.HiddenUserServer)
	w.session = "default"
	saveTestDevice(t, w, device)
	w.media = media.NewStore(t.TempDir(), 1024)
	var got []domain.ReceivedMessage
	w.events = func(evt domain.WebhookEvent) { got = append(got, evt.Payload.(domain.ReceivedMessage)) }
	info := types.MessageInfo{ID: "TIMED", Timestamp: time.Now(), MessageSource: types.MessageSource{Chat: sender, Sender: sender}}
	exp := &waE2E.ContextInfo{Expiration: proto.Uint32(86400)}
	for _, evt := range []*events.Message{
		{Info: info, IsEphemeral: true, Message: textMessage("private")},
		{Info: info, Message: &waE2E.Message{ImageMessage: &waE2E.ImageMessage{Caption: proto.String("private"), ContextInfo: exp}}},
		{Info: info, Message: &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("private"), ContextInfo: exp}}},
	} {
		w.handleEvent(evt)
		w.incoming.Wait()
		if len(got) != 1 || !got[0].Disappearing || got[0].Text != "" || got[0].Media != nil || got[0].MediaError != "" || got[0].Context != nil {
			t.Fatalf("sensitive message escaped: %#v", got)
		}
		if !evt.IsEphemeral && (got[0].ExpiresAt == nil || !got[0].ExpiresAt.Equal(info.Timestamp.Add(24*time.Hour))) {
			t.Fatal("wrong expiration")
		}
		if evt.Message.GetImageMessage() != nil {
			checkProtectedRetry(t, domain.MessageReceivedEvent(got[0]))
		}
		got = nil
		reply := textMessage("reply")
		err := w.applyDisappearing(t.Context(), sender, reply)
		if evt.IsEphemeral && !errors.Is(err, domain.ErrConflict) {
			t.Fatal("sent despite evidence of a missing private timer")
		}
		if !evt.IsEphemeral && (err != nil || contentContext(reply, false).GetExpiration() != 86400) {
			t.Fatalf("live private timer not applied: %v", err)
		}
	}
	w.handleEvent(&events.Message{Info: info, Message: textMessage("unmarked secret")})
	w.incoming.Wait()
	if len(got) != 1 || !got[0].Disappearing || got[0].ExpiresAt == nil || got[0].Text != "" {
		t.Fatal("unmarked text escaped an active chat timer")
	}
	got = nil
	secret := &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("secret"), ContextInfo: exp}}
	info.Timestamp = info.Timestamp.Add(-24 * time.Hour)
	w.handleEvent(&events.Message{Info: info, Message: secret})
	w.incoming.Wait()
	if len(got) != 0 {
		t.Fatal("expired message was delivered")
	}
	quote := &waE2E.ExtendedTextMessage{ContextInfo: &waE2E.ContextInfo{StanzaID: proto.String("TIMED"), QuotedMessage: secret}}
	if receivedTextContext(quote, "reply") != nil {
		t.Fatal("protected quote was copied")
	}
	quote.ContextInfo.QuotedMessage = textMessage("status")
	quote.ContextInfo.RemoteJID = proto.String(types.StatusBroadcastJID.String())
	if receivedTextContext(quote, "reply") != nil {
		t.Fatal("status quote was copied")
	}
	var count int
	if err := w.chatDB.QueryRow("SELECT COUNT(*) FROM zylpher_received_texts").Scan(&count); err != nil || count != 0 {
		t.Fatalf("persisted texts = %d, err=%v", count, err)
	}
}

func checkProtectedRetry(t *testing.T, event domain.WebhookEvent) {
	t.Helper()
	deliveries := make(chan string, 2)
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || r.Header.Get("X-Zylpher-Signature") == "" {
			t.Error("unsigned or unreadable delivery")
		}
		deliveries <- string(body)
		if attempts.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "webhooks.db")
	open := func() *webhook.Dispatcher {
		d, err := webhook.OpenPersistentDispatcher(ctx, path, server.URL, "test", server.Client())
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := open()
	if err := d.Dispatch(ctx, event); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := open()
	defer reopened.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		reopened.Run(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)))
	}()
	defer func() { cancel(); <-done }()
	for range 2 {
		select {
		case body := <-deliveries:
			if strings.Contains(body, "private") || strings.Contains(body, `"media"`) || !strings.Contains(body, `"disappearing":true`) {
				t.Fatal("protected payload changed across outbox retry")
			}
		case <-ctx.Done():
			t.Fatal("protected event was not retried")
		}
	}
}

type timerLookup struct {
	store.NoopStore
	beforeRead func(context.Context)
}

func (l timerLookup) GetPNForLID(ctx context.Context, _ types.JID) (types.JID, error) {
	l.beforeRead(ctx)
	return types.EmptyJID, nil
}

func TestDisappearingTimerBusy(t *testing.T) {
	ctx := t.Context()
	w, err := NewWhatsApp(ctx, filepath.Join(t.TempDir(), "timers.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	saveTestDevice(t, w, types.NewJID("111", types.DefaultUserServer))
	peer := types.NewJID("222", types.HiddenUserServer)
	seconds := uint32(86400)
	if err := w.storeTimer(peer, &seconds, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}

	// Lock the database until the desired read, without relying on sleeps.
	w.chatDB.SetMaxOpenConns(2)
	lock, err := w.chatDB.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if _, err := w.chatDB.Exec("PRAGMA busy_timeout=0"); err != nil {
		t.Fatal(err)
	}
	if _, err := lock.ExecContext(ctx, "BEGIN EXCLUSIVE"); err != nil {
		t.Fatal(err)
	}
	for _, release := range []bool{false, true} {
		reads := 0
		w.client.Store.LIDs = &timerLookup{beforeRead: func(ctx context.Context) {
			reads++
			if reads != 2 {
				return
			}
			if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 500*time.Millisecond {
				t.Fatal("unbounded timer retry")
			}
			if release {
				if _, err := lock.ExecContext(ctx, "ROLLBACK"); err != nil {
					t.Fatal(err)
				}
			}
		}}
		msg := textMessage("timed")
		err := w.applyDisappearing(ctx, peer, msg)
		if reads != 2 || (err == nil) != release {
			t.Fatalf("release=%t, reads=%d, err=%v", release, reads, err)
		}
		if release && contentContext(msg, false).GetExpiration() != seconds {
			t.Fatal("lost expiration after timer retry")
		}
	}
}

func TestDisappearingTimerAfterRestart(t *testing.T) {
	ctx := t.Context()
	db := filepath.Join(t.TempDir(), "timers.db")
	w, err := NewWhatsApp(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	saveTestDevice(t, w, types.NewJID("111", types.DefaultUserServer))
	peer := types.NewJID("222", types.HiddenUserServer)
	at := time.Now().Truncate(time.Second)
	update := func(seconds uint32, when time.Time) {
		w.handleEvent(&events.Message{Info: types.MessageInfo{MessageSource: types.MessageSource{Chat: peer}},
			Message: &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{
				Type: waE2E.ProtocolMessage_EPHEMERAL_SETTING.Enum(), EphemeralExpiration: proto.Uint32(seconds), EphemeralSettingTimestamp: proto.Int64(when.Unix()),
			}}})
	}
	update(86400, at)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	w, err = NewWhatsApp(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	update(0, at.Add(-time.Minute))
	for _, msg := range []*waE2E.Message{textMessage("timed"), {ImageMessage: &waE2E.ImageMessage{}}, {AlbumMessage: &waE2E.AlbumMessage{}}} {
		if err := w.applyDisappearing(ctx, peer, msg); err != nil || !isDisappearing(msg) || contentContext(msg, false).GetExpiration() != 86400 {
			t.Fatalf("timer not applied: %v", err)
		}
	}
	update(0, at.Add(time.Minute))
	control := textMessage("regular")
	if err := w.applyDisappearing(ctx, peer, control); err != nil || isDisappearing(control) || control.GetConversation() != "regular" {
		t.Fatalf("timer still active: %v", err)
	}
	group := types.NewJID("120363000000001", types.GroupServer)
	if err := w.applyDisappearing(ctx, group, textMessage("unknown")); err == nil {
		t.Fatal("a group without a cached timer must be checked before sending, even on an existing device")
	}
	w.observeTimer(group, 604800, at.Unix())
	w.observeTimer(group, 0, at.Unix()-1)
	groupMsg := textMessage("timed")
	if err := w.applyDisappearing(ctx, group, groupMsg); err != nil {
		t.Fatal(err)
	}
	if info := contentContext(groupMsg, false); info.GetExpiration() != 604800 || info.GetEphemeralSettingTimestamp() != at.Unix() {
		t.Fatal("stale group metadata replaced the active timer")
	}
}

func TestReceivedMediaStoresAndReports(t *testing.T) {
	store := media.NewStore(t.TempDir(), 16)
	recipient := types.NewJID("5511888888888", types.DefaultUserServer)
	message := mediaEvent("3EB0FOTO", &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
		Mimetype: proto.String("image/jpeg"), Caption: proto.String("olha"), FileLength: proto.Uint64(4),
	}})
	group := types.NewJID("120363012345678900", types.GroupServer)
	message.Info.Chat = group
	incoming, _ := mediaPart(message.Message)
	download := func(context.Context, whatsmeow.DownloadableMessage) ([]byte, error) { return []byte("jpeg"), nil }

	received := receivedMedia(context.Background(), store, download, "default", recipient, message, incoming)
	if received.Text != "olha" || received.MediaError != "" || received.Media == nil ||
		received.Media.ID != "3EB0FOTO" || received.Media.Size != 4 || received.From == "" || received.GroupJID != group.String() {
		t.Fatalf("received = %#v / %#v", received, received.Media)
	}
	if _, data, err := store.Open("default", "3EB0FOTO"); err != nil || string(data) != "jpeg" {
		t.Fatalf("stored = %q, %v", data, err)
	}
}

func TestReceivedMediaLimitsHTTPBody(t *testing.T) {
	const limit = 64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Flush headers before writing so the response has no Content-Length.
		w.(http.Flusher).Flush()
		_, _ = io.WriteString(w, strings.Repeat("x", limit+1))
	}))
	defer server.Close()
	client := server.Client()
	client.Transport = mediaDownloadTransport{client.Transport}
	message := mediaEvent("foto", &waE2E.Message{ImageMessage: &waE2E.ImageMessage{}})
	incoming, _ := mediaPart(message.Message)
	store := media.NewStore(t.TempDir(), limit)
	download := func(ctx context.Context, _ whatsmeow.DownloadableMessage) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
		if err != nil {
			return nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if len(data) != limit {
			t.Fatalf("read %d bytes, want %d", len(data), limit)
		}
		return data, err
	}
	received := receivedMedia(context.Background(), store, download, "default", types.EmptyJID, message, incoming)
	if received.MediaError != MediaErrorTooLarge || received.Media != nil {
		t.Fatalf("received = %#v, want too_large", received)
	}
	if _, _, err := store.Open("default", "foto"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("oversized attachment was retained: %v", err)
	}
}

func TestReceivedMediaFailuresStillDeliver(t *testing.T) {
	recipient := types.NewJID("5511888888888", types.DefaultUserServer)
	big := mediaEvent("grande", &waE2E.Message{VideoMessage: &waE2E.VideoMessage{FileLength: proto.Uint64(1 << 30)}})
	never := func(context.Context, whatsmeow.DownloadableMessage) ([]byte, error) {
		t.Fatal("must not download")
		return nil, nil
	}
	failing := func(context.Context, whatsmeow.DownloadableMessage) ([]byte, error) { return nil, errors.New("rede") }
	small := mediaEvent("pequena", &waE2E.Message{ImageMessage: &waE2E.ImageMessage{FileLength: proto.Uint64(4), Caption: proto.String("olha")}})

	store := media.NewStore(t.TempDir(), 16)
	for _, c := range []struct {
		store    *media.Store
		message  *events.Message
		download downloader
		want     string
	}{
		{store, big, never, MediaErrorTooLarge},
		{nil, small, never, MediaErrorNoStore},
		{store, small, failing, MediaErrorDownloadFailed},
	} {
		incoming, _ := mediaPart(c.message.Message)
		received := receivedMedia(context.Background(), c.store, c.download, "default", recipient, c.message, incoming)
		if received.MediaError != c.want || received.Media != nil {
			t.Fatalf("received = %#v, want error %q", received, c.want)
		}
	}
	for range cap(mediaDownloadSlots) {
		select {
		case mediaDownloadSlots <- struct{}{}:
			defer func() { <-mediaDownloadSlots }()
		default:
			t.Fatal("previous download did not release its slot")
		}
	}
	incoming, _ := mediaPart(small.Message)
	received := receivedMedia(context.Background(), store, never, "second", recipient, small, incoming)
	if received.Text != "olha" || received.MediaError != MediaErrorDownloadFailed || received.Media != nil {
		t.Fatalf("received with no download slot = %#v", received)
	}
}

func TestMediaMessageBuildsVoiceAndDocument(t *testing.T) {
	upload := whatsmeow.UploadResponse{URL: "u", DirectPath: "/d", MediaKey: []byte{1}, FileEncSHA256: []byte{2}, FileSHA256: []byte{3}, FileLength: 9}

	voice := mediaMessage(domain.MediaMessageRequest{Kind: domain.MediaAudio, MimeType: "audio/ogg; codecs=opus", Voice: true}, upload)
	if audio := voice.GetAudioMessage(); audio == nil || !audio.GetPTT() || audio.GetFileLength() != 9 || audio.GetMimetype() != "audio/ogg; codecs=opus" {
		t.Fatalf("voice = %#v", voice)
	}

	document := mediaMessage(domain.MediaMessageRequest{Kind: domain.MediaDocument, MimeType: "application/pdf", FileName: "nota.pdf", Caption: "segue"}, upload)
	if doc := document.GetDocumentMessage(); doc == nil || doc.GetFileName() != "nota.pdf" || doc.GetCaption() != "segue" || doc.GetDirectPath() != "/d" {
		t.Fatalf("document = %#v", document)
	}

	image := mediaMessage(domain.MediaMessageRequest{Kind: domain.MediaImage, MimeType: "image/png"}, upload)
	if img := image.GetImageMessage(); img == nil || img.Caption != nil {
		t.Fatalf("image without caption = %#v", image)
	}
}

func TestMediaIDHashesUnsafeIDs(t *testing.T) {
	if got := mediaID("3EB0ABC"); got != "3EB0ABC" {
		t.Fatalf("safe id changed: %q", got)
	}
	got := mediaID("../../fora")
	if !media.ValidID(got) || got == "../../fora" {
		t.Fatalf("unsafe id kept: %q", got)
	}
}
