package engine

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestExtendedHistoryFromSend(t *testing.T) {
	ctx := t.Context()
	server := newFakeServer(t)
	pool := NewWhatsAppPoolWithTextHistory(t.TempDir(), true, 0, false)
	pool.SetExtendedHistory(true)
	defer pool.Close()
	session := domain.Session{Name: "chat"}
	w, err := pool.client(ctx, session.Name)
	if err != nil {
		t.Fatal(err)
	}
	server.pair(t, w)
	if err := w.Connect(ctx, session); err != nil {
		t.Fatal(err)
	}
	const peer = "300000000000@lid"
	result, err := w.SendText(ctx, session, domain.TextMessageRequest{To: peer, Text: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	check := func(text string, edited bool) {
		t.Helper()
		w.incoming.Wait()
		rows, _, err := w.ListTextHistory(ctx, peer, domain.TextHistoryPeriod{}, nil)
		if err != nil || text == "" && len(rows) != 0 || text != "" && (len(rows) != 1 || rows[0].ID != result.ID || !rows[0].FromMe || rows[0].Text != text || rows[0].Edited != edited) {
			t.Fatalf("got %+v err=%v", rows, err)
		}
	}
	check("hello", false)
	if err := w.EditText(ctx, session, peer, result.ID, "edited"); err != nil {
		t.Fatal(err)
	}
	check("edited", true)
	if err := w.RevokeMessage(ctx, session, peer, result.ID); err != nil {
		t.Fatal(err)
	}
	check("", false)
}

func TestExtendedHistoryPrivacyAndMutations(t *testing.T) {
	dir := t.TempDir()
	owner := types.NewJID("1001", types.DefaultUserServer)
	peer := types.NewJID("1002", types.HiddenUserServer)
	group := types.NewJID("1003", types.GroupServer)
	ctx := t.Context()
	open := func(extended bool) *WhatsApp {
		pool := NewWhatsAppPoolWithTextHistory(dir, true, time.Hour, true)
		pool.SetExtendedHistory(extended)
		w, err := pool.client(ctx, "test")
		if err != nil {
			t.Fatal(err)
		}
		w.session = "test"
		t.Cleanup(func() { _ = pool.Close() })
		return w
	}
	w := open(true)
	saveTestDevice(t, w, owner)
	at := time.Now().UTC().Truncate(time.Second)
	event := func(id string, msg *waE2E.Message) *events.Message {
		return &events.Message{Info: types.MessageInfo{MessageSource: types.MessageSource{Chat: group, Sender: peer}, ID: id, Timestamp: at}, Message: msg}
	}
	receive := func(id string, msg *waE2E.Message) { w.handleEvent(event(id, msg)) }
	update := func(id, body string, ms int64) *events.Message {
		control := &waE2E.ProtocolMessage{Key: &waCommon.MessageKey{ID: &id}, Type: waE2E.ProtocolMessage_MESSAGE_EDIT.Enum(), EditedMessage: textMessage(body), TimestampMS: &ms}
		if body == "" {
			control.Type = waE2E.ProtocolMessage_REVOKE.Enum()
		}
		return event("control", &waE2E.Message{ProtocolMessage: control})
	}
	receive("original", textMessage("before"))
	w.handleEvent(update("original", "after", at.UnixMilli()+2))
	w.handleEvent(update("original", "outdated", at.UnixMilli()+1))
	other := update("original", "", 0)
	other.Info.Sender = types.NewJID("1004", types.HiddenUserServer)
	w.handleEvent(other)
	receive("revoked", textMessage("erased"))
	w.handleEvent(update("revoked", "", 0))
	receive("revoked", textMessage("must not come back"))
	receive("media", &waE2E.Message{ImageMessage: &waE2E.ImageMessage{Caption: proto.String("not retained"), JPEGThumbnail: []byte("bytes")}})
	receive("location", &waE2E.Message{LocationMessage: &waE2E.LocationMessage{Name: proto.String("private")}})
	once := &waE2E.Message{ImageMessage: &waE2E.ImageMessage{ViewOnce: proto.Bool(true)}}
	receive("once", once)
	receive("once-text", &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("secret"), ViewOnce: proto.Bool(true)}})
	wrapped := event("wrapper", textMessage("sensitive"))
	wrapped.IsViewOnce = true
	w.handleEvent(wrapped)
	timed := &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("secret"), ContextInfo: &waE2E.ContextInfo{Expiration: proto.Uint32(86400)}}}
	receive("timed", timed)
	w.mu.Lock()
	w.recordOwnHistory(group, "mine", at, textMessage("sent"))
	w.recordOwnHistory(group, "never", at, once)
	w.recordOwnHistory(group, "never2", at, timed)
	w.mu.Unlock()
	own := event("mine", textMessage("duplicate"))
	own.Info.IsFromMe = true
	w.handleEvent(own)
	w.incoming.Wait()
	check := func(count int) map[string]domain.ReceivedText {
		t.Helper()
		rows, next, err := w.listTextHistory(ctx, owner, group.String(), domain.TextHistoryPeriod{}, nil)
		if err != nil || len(rows) != count || next != nil {
			t.Fatalf("rows=%+v error=%v", rows, err)
		}
		out := make(map[string]domain.ReceivedText)
		for _, row := range rows {
			out[row.ID] = row
		}
		return out
	}
	rows := check(4)
	if !rows["mine"].FromMe || rows["mine"].From != owner.String() || rows["mine"].Text != "sent" || rows["original"].Text != "after" || !rows["original"].Edited || rows["media"].Kind != "image" || rows["media"].Text != "" || rows["location"].Kind != "location" || rows["location"].Text != "" {
		t.Fatal(rows)
	}
	var leaked int
	if err := w.chatDB.QueryRow("SELECT COUNT(*) FROM zylpher_received_texts WHERE body NOT IN ('sent','after','') OR message_id IN ('timed','once','wrapper','never','never2')").Scan(&leaked); err != nil || leaked != 0 {
		t.Fatalf("protected content count=%d, err=%v", leaked, err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	w = open(false)
	if got := check(1)["original"]; got.Text != "after" {
		t.Fatal(got)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	w = open(true)
	check(4)
	if _, err := w.sweepTextHistory(ctx, at.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	check(0)
}

func TestExtendedHistorySync(t *testing.T) {
	w, err := newWhatsApp(t.Context(), filepath.Join(t.TempDir(), "wa.db"), true, 0, true)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	owner := types.NewJID("1001", types.DefaultUserServer)
	peer := types.NewJID("1002", types.HiddenUserServer)
	w.client.Store.LID = types.NewJID("2001", types.HiddenUserServer)
	saveTestDevice(t, w, owner)
	w.extendedHistory = true
	record := &waWeb.WebMessageInfo{
		Key:              &waCommon.MessageKey{ID: proto.String("own"), FromMe: proto.Bool(true)},
		MessageTimestamp: proto.Uint64(uint64(time.Now().Unix())), Message: textMessage("own body"),
	}
	item, ok := w.parseHistorySyncText(peer, record, time.Time{})
	if !ok || item.text != "own body" || !item.info.IsFromMe {
		t.Fatal(item)
	}
	record.EphemeralExpirationTimestamp = proto.Uint64(10)
	if _, ok := w.parseHistorySyncText(peer, record, time.Time{}); ok {
		t.Fatal("expiration marker was imported")
	}
	record.EphemeralExpirationTimestamp = nil
	record.Message = &waE2E.Message{VideoMessage: &waE2E.VideoMessage{ViewOnce: proto.Bool(true)}}
	if _, ok := w.parseHistorySyncText(peer, record, time.Time{}); ok {
		t.Fatal("view once was imported")
	}
	record.Message = &waE2E.Message{VideoMessage: &waE2E.VideoMessage{Caption: proto.String("not stored")}}
	media, ok := w.parseHistorySyncText(peer, record, time.Time{})
	if !ok || media.kind != "video" || media.text != "" {
		t.Fatal(media)
	}
}

func TestExtendedHistoryEarlyRevoke(t *testing.T) {
	ctx := t.Context()
	pool := NewWhatsAppPoolWithTextHistory(t.TempDir(), true, time.Hour, true)
	pool.SetExtendedHistory(true)
	defer pool.Close()
	w, err := pool.client(ctx, "test")
	if err != nil {
		t.Fatal(err)
	}
	w.session = "test"
	owner := types.NewJID("1001", types.DefaultUserServer)
	group := types.NewJID("123", types.GroupServer)
	peer := types.NewJID("111", types.HiddenUserServer)
	saveTestDevice(t, w, owner)
	at := time.Now().UTC().Truncate(time.Second)
	revoke := func(id string) *waE2E.Message {
		return &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{Type: waE2E.ProtocolMessage_REVOKE.Enum(), Key: &waCommon.MessageKey{ID: proto.String(id), RemoteJID: proto.String(group.String())}}}
	}
	live := func(id string, msg *waE2E.Message) {
		w.handleEvent(&events.Message{Info: types.MessageInfo{MessageSource: types.MessageSource{Chat: group, Sender: peer}, ID: id, Timestamp: at}, Message: msg})
	}
	syncRecord := func(id string, msg *waE2E.Message) *waHistorySync.HistorySyncMsg {
		return &waHistorySync.HistorySyncMsg{Message: &waWeb.WebMessageInfo{
			Key:              &waCommon.MessageKey{FromMe: proto.Bool(false), ID: &id, Participant: proto.String(peer.String())},
			MessageTimestamp: proto.Uint64(uint64(at.Unix())), Message: msg,
		}}
	}
	live("ctl-1", revoke("before-live"))
	live("ctl-2", revoke("before-sync"))
	live("before-live", textMessage("stale live"))
	w.incoming.Wait()
	first := syncRecord("ctrl-3", revoke("sync-first"))
	ambiguous := syncRecord("ctrl-4", revoke("keep"))
	ambiguous.Message.Message.ProtocolMessage.Key.Participant = proto.String("222@lid")
	expired := syncRecord("ctrl-5", revoke("old"))
	expired.Message.MessageTimestamp = proto.Uint64(uint64(at.Add(-time.Hour * 2).Unix()))
	timed := syncRecord("ctrl-6", revoke("temporary"))
	timed.Message.EphemeralDuration = proto.Uint32(86400)
	batch := &waHistorySync.HistorySync{Conversations: []*waHistorySync.Conversation{{ID: proto.String(group.String()), Messages: []*waHistorySync.HistorySyncMsg{
		syncRecord("before-sync", textMessage("stale sync")), first, syncRecord("sync-first", textMessage("stale same batch")),
		syncRecord("sync-last", textMessage("also stale")), syncRecord("ctl-7", revoke("sync-last")),
		ambiguous, syncRecord("keep", textMessage("safe")), expired, timed,
	}}}}
	for range 2 {
		if err := w.importTextHistory(ctx, owner, batch); err != nil {
			t.Fatal(err)
		}
	}
	rows, _, err := w.listTextHistory(ctx, owner, group.String(), domain.TextHistoryPeriod{}, nil)
	if err != nil || len(rows) != 1 || rows[0].ID != "keep" {
		t.Fatalf("rows = %+v err=%v", rows, err)
	}
	var count int
	if err := w.chatDB.QueryRow("SELECT COUNT(*) FROM zylpher_received_texts WHERE kind='revoked' AND body=''").Scan(&count); err != nil || count != 4 {
		t.Fatalf("markers=%d err=%v", count, err)
	}
	if count, err := w.sweepTextHistory(ctx, at.Add(time.Second)); err != nil || count != 5 {
		t.Fatalf("sweep=%d err=%v", count, err)
	}
}

func TestHistoryMigration(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec("CREATE TABLE zylpher_received_texts(device_jid TEXT,chat_jid TEXT,sender_jid TEXT,message_id TEXT,timestamp_ms INTEGER,body TEXT,PRIMARY KEY(device_jid,chat_jid,sender_jid,message_id));INSERT INTO zylpher_received_texts VALUES('device','peer','peer','original',1,'hello')")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := createTextHistoryTable(context.Background(), db, true); err != nil {
			t.Fatal(err)
		}
	}
	var body string
	if err := db.QueryRow("SELECT body FROM zylpher_received_texts WHERE from_me=0 AND kind='' AND edited_ms=0").Scan(&body); err != nil || body != "hello" {
		t.Fatalf("migration body=%q err=%v", body, err)
	}
}
