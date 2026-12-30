package engine

import (
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

func TestSyncedChatSnapshot(t *testing.T) {
	ctx := t.Context()
	pool := NewWhatsAppPoolWithTextHistory(t.TempDir(), true, 0, true)
	defer pool.Close()
	w, err := pool.client(ctx, "sync")
	if err != nil {
		t.Fatal(err)
	}
	device := types.NewJID("1001", types.DefaultUserServer)
	saveTestDevice(t, w, device)
	c := &waHistorySync.Conversation{ID: proto.String("999@g.us"), LastMsgTimestamp: proto.Uint64(100), UnreadCount: proto.Uint32(2), MarkedAsUnread: proto.Bool(true), Archived: proto.Bool(true), Pinned: proto.Uint32(1), MuteEndTime: proto.Uint64(uint64(time.Now().Unix() + 3600))}
	sync := &waHistorySync.HistorySync{Conversations: []*waHistorySync.Conversation{nil, c, {ID: proto.String("status@broadcast"), LastMsgTimestamp: proto.Uint64(200)}}}
	if err := w.syncChatList(ctx, device, sync); err != nil {
		t.Fatal(err)
	}
	c.LastMsgTimestamp = proto.Uint64(99)
	c.UnreadCount = nil
	if err := w.syncChatList(ctx, device, sync); err != nil {
		t.Fatal(err)
	}
	chats, err := w.listChats(ctx, device)
	if err != nil || len(chats) != 1 || !chats[0].Muted || !chats[0].Archived || !chats[0].Pinned || !chats[0].MarkedUnreadAtSync || chats[0].UnreadAtSync == nil || *chats[0].UnreadAtSync != 2 {
		t.Fatalf("%+v %v", chats, err)
	}
	if _, err := w.chatDB.Exec("INSERT INTO whatsmeow_chat_settings(our_jid,chat_jid,archived) VALUES(?,?,false)", device.String(), "999@g.us"); err != nil {
		t.Fatal(err)
	}
	chats, err = w.listChats(ctx, device)
	if err != nil || len(chats) != 1 || chats[0].Archived {
		t.Fatalf("%+v %v", chats, err)
	}
	w.syncTextHistory = false
	if chats, err := w.listChats(ctx, device); err != nil || len(chats) != 0 {
		t.Fatalf("disabled sync: %+v %v", chats, err)
	}
}
