package engine

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestRequestedHistoryWindow(t *testing.T) {
	ctx := t.Context()
	pool := NewWhatsAppPoolWithTextHistory(t.TempDir(), true, time.Hour, true)
	defer pool.Close()
	session := domain.Session{Name: "history"}
	w, err := pool.client(ctx, session.Name)
	if err != nil {
		t.Fatal(err)
	}
	device := types.NewJID("1001", types.DefaultUserServer)
	peer := types.NewJID("111", types.HiddenUserServer)
	saveTestDevice(t, w, device)
	w.session = session.Name
	if _, err := w.historyAnchor(ctx, device, peer); !errors.Is(err, domain.ErrConflict) {
		t.Fatal(err)
	}
	at := time.Now().UTC().Add(-time.Minute).Truncate(time.Second)
	record := func(id string, when time.Time) *waHistorySync.HistorySyncMsg {
		return &waHistorySync.HistorySyncMsg{Message: &waWeb.WebMessageInfo{
			Key:              &waCommon.MessageKey{ID: proto.String(id), FromMe: proto.Bool(false), RemoteJID: proto.String(peer.String())},
			MessageTimestamp: proto.Uint64(uint64(when.Unix())), Message: textMessage("older"),
		}}
	}
	message := record("older", at.Add(-time.Second))
	once := record("single", at.Add(-time.Second))
	once.Message.Message = &waE2E.Message{ViewOnceMessageV2: &waE2E.FutureProofMessage{Message: textMessage("protected")}}
	temporary := record("temporary", at.Add(-time.Second))
	temporary.Message.EphemeralDuration = proto.Uint32(100)
	chat := &waHistorySync.Conversation{ID: proto.String(peer.String()), Messages: []*waHistorySync.HistorySyncMsg{message, once, temporary, record("expired", at.Add(-time.Hour))}}
	event := &events.HistorySync{Data: &waHistorySync.HistorySync{SyncType: waHistorySync.HistorySync_ON_DEMAND.Enum(), Conversations: []*waHistorySync.Conversation{chat}},
		Notification: &waE2E.HistorySyncNotification{SyncType: waE2E.HistorySyncType_ON_DEMAND.Enum(), OriginalMessageID: proto.String("request")},
	}
	check := func(n int) {
		t.Helper()
		w.handleEvent(event)
		rows, _, err := w.listTextHistory(ctx, device, peer.String(), domain.TextHistoryPeriod{}, nil)
		if err != nil || len(rows) != n {
			t.Fatalf("rows=%v err=%v", rows, err)
		}
	}
	check(0)
	w.recordReceivedText(t, device, types.MessageInfo{MessageSource: types.MessageSource{Chat: peer, Sender: peer}, ID: "newer", Timestamp: at.Add(time.Second)}, "newer")
	w.recordReceivedText(t, device, types.MessageInfo{MessageSource: types.MessageSource{Chat: peer, Sender: peer}, ID: "first", Timestamp: at}, "first")
	anchor, err := w.historyAnchor(ctx, device, peer)
	if err != nil || anchor.ID != "first" || anchor.IsFromMe || !anchor.Timestamp.Equal(at) {
		t.Fatal(anchor, err)
	}
	request := &historyRequest{id: "request", chat: peer, device: device, oldest: at, expires: time.Now().Add(time.Minute), pairing: w.pending.active}
	w.historyRequest = request
	event.Notification.OriginalMessageID = proto.String("other")
	check(2)
	event.Notification.OriginalMessageID = proto.String("request")
	event.Notification.MessageAccessStatus = &waE2E.HistorySyncMessageAccessStatus{CompleteAccessGranted: proto.Bool(false)}
	check(2)
	event.Notification.MessageAccessStatus = nil
	request.device = peer
	check(2)
	request.device = device
	request.expires = time.Now().Add(-time.Minute)
	check(2)
	request.expires = time.Now().Add(time.Minute)
	chat.ID = proto.String("222@lid")
	check(2)
	chat.ID = proto.String(peer.String())
	chat.EphemeralExpiration = proto.Uint32(60)
	check(2)
	chat.EphemeralExpiration = nil
	original := chat.Messages
	chat.Messages = make([]*waHistorySync.HistorySyncMsg, HistoryRequestLimit+1)
	check(2)
	chat.Messages = append(original, record("boundary", at))
	check(2)
	chat.Messages = original
	stale, cancel := context.WithCancel(ctx)
	cancel()
	request.pairing = stale
	check(2)
	request.pairing = w.pending.active
	check(3)
	if w.historyRequest != nil {
		t.Fatal("request not consumed")
	}
	chat.Messages = []*waHistorySync.HistorySyncMsg{record("replay", at.Add(-time.Second))}
	check(3)
}

func TestRequestHistoryProtocol(t *testing.T) {
	ctx := t.Context()
	pool := NewWhatsAppPoolWithTextHistory(t.TempDir(), true, 0, true)
	defer pool.Close()
	session := domain.Session{Name: "history"}
	w, err := pool.client(ctx, session.Name)
	if err != nil {
		t.Fatal(err)
	}
	server := newFakeServer(t)
	server.pair(t, w)
	if err := w.Connect(ctx, session); err != nil {
		t.Fatal(err)
	}
	peer := types.NewJID("111", types.HiddenUserServer)
	if _, err := pool.RequestHistory(ctx, session, peer.String()); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("no anchor: %v", err)
	}
	at := time.Now().Add(-time.Minute)
	w.recordReceivedText(t, w.client.Store.GetJID(), types.MessageInfo{MessageSource: types.MessageSource{Chat: peer, Sender: peer}, ID: "anchor", Timestamp: at}, "original")
	var attempts int
	transport := func(_ context.Context, msg *waE2E.Message) (whatsmeow.SendResponse, error) {
		attempts++
		req := msg.GetProtocolMessage().GetPeerDataOperationRequestMessage().GetHistorySyncOnDemandRequest()
		if req.GetOldestMsgID() != "anchor" || req.GetOnDemandMsgCount() != 50 || req.GetChatJID() != peer.String() || req.GetOldestMsgFromMe() || req.GetOldestMsgTimestampMS() != at.Unix() {
			t.Fatalf("bad history request: %v", req)
		}
		if attempts == 1 {
			return whatsmeow.SendResponse{}, context.DeadlineExceeded
		}
		return whatsmeow.SendResponse{ID: "receipted"}, nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, err := w.requestHistoryLocked(ctx, peer, transport); !errors.Is(err, domain.ErrSendTimedOut) || w.historyRequest != nil {
		t.Fatalf("failed request: %v", err)
	}
	id, err := w.requestHistoryLocked(ctx, peer, transport)
	if err != nil || id != "receipted" || w.historyRequest.id != id {
		t.Fatalf("request ID=%q err=%v", id, err)
	}
	if _, err := w.requestHistoryLocked(ctx, peer, transport); !errors.Is(err, domain.ErrConflict) || attempts != 2 {
		t.Fatalf("duplicate sent: %v", err)
	}
}
