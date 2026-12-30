package engine

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestLocalChatWithoutHistory(t *testing.T) {
	ctx := t.Context()
	server := newFakeServer(t)
	pool := NewWhatsAppPool(t.TempDir())
	defer pool.Close()
	s := domain.Session{Name: "local"}
	w, err := pool.client(ctx, s.Name)
	if err != nil {
		t.Fatal(err)
	}
	server.pair(t, w)
	if err := w.Connect(ctx, s); err != nil {
		t.Fatal(err)
	}
	peer := types.NewJID("2001", types.HiddenUserServer)
	w.recordChat(ctx, w.client.Store.GetJID(), peer, time.Now(), false)
	change := domain.ChatChange{Chat: peer.String(), Action: "local_favorite", Enabled: proto.Bool(true)}
	if err := w.ChangeChat(ctx, s, change); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"local_unread", "local_pin_message"} {
		change.Action = action
		if err := w.ChangeChat(ctx, s, change); err != domain.ErrHistoryDisabled {
			t.Fatalf("%s: %v", action, err)
		}
	}
	chats, err := w.ListChats(ctx, s)
	if err != nil || len(chats) != 1 || !chats[0].LocalFavorite || chats[0].LocalUnreadCount != nil || len(server.messages()) != 0 {
		t.Fatalf("chats=%+v err=%v", chats, err)
	}
}

func TestLocalChatReadWhileWebhookBlocked(t *testing.T) {
	ctx := t.Context()
	server := newFakeServer(t)
	pool := NewWhatsAppPoolWithTextHistory(t.TempDir(), true, 0, false)
	defer pool.Close()
	s := domain.Session{Name: "basic"}
	w, err := pool.client(ctx, s.Name)
	if err != nil {
		t.Fatal(err)
	}
	server.pair(t, w)
	if err := w.Connect(ctx, s); err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}, 1), make(chan struct{}, 1)
	defer close(release)
	w.SetEventHandler(func(domain.WebhookEvent) { entered <- struct{}{}; <-release })
	peer := types.NewJID("2001", types.HiddenUserServer)
	info := types.MessageInfo{MessageSource: types.MessageSource{Chat: peer, Sender: peer}, ID: "msg", Timestamp: time.Now()}
	w.handleEvent(&events.Message{Info: info, Message: textMessage("first")})
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("webhook not called")
	}
	for _, c := range []domain.ChatChange{
		{Action: "local_unread", Enabled: proto.Bool(false)},
		{Action: "local_pin_message", Enabled: proto.Bool(true), Sender: peer.String(), ID: info.ID},
	} {
		c.Chat = peer.String()
		if err := w.ChangeChat(ctx, s, c); err != nil {
			t.Fatalf("%s during webhook: %v", c.Action, err)
		}
	}
	release <- struct{}{}
	w.incoming.Wait()
	chats, err := w.ListChats(ctx, s)
	if err != nil || len(chats) != 1 || chats[0].LocalUnreadCount == nil || *chats[0].LocalUnreadCount != 0 {
		t.Fatalf("chats=%+v err=%v", chats, err)
	}
}

func TestLocalChatHistory(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	open := func() *WhatsApp {
		pool := NewWhatsAppPoolWithTextHistory(dir, true, time.Hour, true)
		pool.SetExtendedHistory(true)
		t.Cleanup(func() { _ = pool.Close() })
		w, err := pool.client(ctx, "local")
		if err != nil {
			t.Fatal(err)
		}
		w.session = "local"
		return w
	}
	w := open()
	owner := types.NewJID("1001", types.DefaultUserServer)
	peer := types.NewJID("1002", types.HiddenUserServer)
	group := types.NewJID("1003", types.GroupServer)
	saveTestDevice(t, w, owner)
	at := time.Now().UTC().Truncate(time.Millisecond)
	info := types.MessageInfo{MessageSource: types.MessageSource{Chat: group, Sender: peer}, ID: "one", Timestamp: at}
	msg := &events.Message{Info: info, Message: textMessage("first")}
	receive := func(m *events.Message) {
		w.handleEvent(m)
		w.incoming.Wait()
	}
	change := func(c domain.ChatChange, enabled bool) {
		t.Helper()
		c.Chat, c.Enabled = group.String(), &enabled
		if err := w.changeLocalChat(ctx, owner, c); err != nil {
			t.Fatalf("%+v: %v", c, err)
		}
	}
	check := func(count int64) domain.Chat {
		t.Helper()
		chats, err := w.listChats(ctx, owner)
		if err != nil || len(chats) != 1 || chats[0].LocalUnreadCount == nil {
			t.Fatalf("chats=%+v err=%v", chats, err)
		}
		if got := *chats[0].LocalUnreadCount; got != count {
			t.Fatalf("local unread = %d, want %d", got, count)
		}
		return chats[0]
	}
	receive(msg)
	receive(msg)
	own := *msg
	own.Info.ID, own.Info.IsFromMe = "own", true
	receive(&own)
	old := info
	old.ID, old.Timestamp = "old", at.Add(-time.Minute)
	batch := []historySyncText{{info: info, text: "first"}, {info: old, text: "old"}}
	for range 2 {
		if err := w.insertHistorySyncBatch(ctx, owner, batch); err != nil {
			t.Fatal(err)
		}
	}
	check(1)
	change(domain.ChatChange{Action: "local_favorite"}, true)
	change(domain.ChatChange{Action: "local_alert"}, true)
	for _, name := range []string{"B", "A", "A", "C"} {
		change(domain.ChatChange{Action: "local_list", List: name}, true)
	}
	change(domain.ChatChange{Action: "local_list", List: "C"}, false)
	pin := domain.ChatChange{Action: "local_pin_message", Sender: peer.String(), ID: info.ID}
	change(pin, true)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	w = open()
	if c := check(1); !c.LocalFavorite || !c.LocalAlert || c.LocalLists == nil || !slices.Equal(*c.LocalLists, []string{"A", "B"}) {
		t.Fatalf("preferences after restart=%+v", c)
	}
	filter := domain.TextHistoryPeriod{LocalPinned: true, Search: "first"}
	if rows, _, err := w.listTextHistory(ctx, owner, group.String(), filter, nil); err != nil || len(rows) != 1 || !rows[0].LocalPinned || rows[0].ID != info.ID {
		t.Fatalf("pinned=%v err=%v", rows, err)
	}
	other := domain.ChatChange{Action: pin.Action, Chat: group.String(), ID: pin.ID, Sender: owner.String(), Enabled: proto.Bool(true)}
	if err := w.changeLocalChat(ctx, owner, other); err != domain.ErrNotFound {
		t.Fatalf("wrong author: %v", err)
	}
	unread := domain.ChatChange{Action: "local_unread"}
	change(unread, false)
	receive(msg)
	check(0)
	change(unread, true)
	change(unread, true)
	check(1)
	photo := info
	photo.ID, photo.Timestamp = "photo/id", at.Add(time.Second)
	receive(&events.Message{Info: photo, Message: &waE2E.Message{ImageMessage: &waE2E.ImageMessage{}}})
	check(2)
	media := domain.ReceivedMedia{Kind: domain.MediaImage, SHA256: strings.Repeat("a", 64)}
	w.recordHistoryMedia(owner, photo, media)
	pin.ID = photo.ID
	change(pin, true)
	filter.Search = ""
	if rows, _, err := w.listTextHistory(ctx, owner, group.String(), filter, nil); err != nil || len(rows) != 2 || rows[0].MediaID != mediaID(photo.ID) || rows[0].MediaSHA256 != media.SHA256 {
		t.Fatalf("media link=%v err=%v", rows, err)
	}
	control := &waE2E.ProtocolMessage{Key: &waCommon.MessageKey{ID: &photo.ID}, Type: waE2E.ProtocolMessage_REVOKE.Enum()}
	receive(&events.Message{Info: info, Message: &waE2E.Message{ProtocolMessage: control}})
	w.recordHistoryMedia(owner, photo, media)
	check(1)
	var leftover int
	if err := w.chatDB.QueryRow("SELECT COUNT(*) FROM zylpher_received_texts WHERE kind='revoked' AND (local_pinned OR local_unread OR media_sha256<>'')").Scan(&leftover); err != nil || leftover != 0 {
		t.Fatalf("revoked metadata=%d err=%v", leftover, err)
	}
	if _, err := w.sweepTextHistory(ctx, at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	check(0)
	if rows, _, err := w.listTextHistory(ctx, owner, group.String(), filter, nil); err != nil || len(rows) != 0 {
		t.Fatalf("expired pins=%v err=%v", rows, err)
	}
	if err := w.client.Store.Delete(ctx); err != nil {
		t.Fatal(err)
	}
	if err := w.chatDB.QueryRow("SELECT COUNT(*) FROM zylpher_chat_local").Scan(&leftover); err != nil || leftover != 0 {
		t.Fatalf("unlinked preferences=%d err=%v", leftover, err)
	}
}
