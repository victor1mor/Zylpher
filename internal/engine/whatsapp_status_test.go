package engine

import (
	"encoding/json"
	"errors"
	"path/filepath"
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

func TestStatusUpdates(t *testing.T) {
	w, err := NewWhatsApp(t.Context(), filepath.Join(t.TempDir(), "whatsapp.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	device := types.NewJID("101", types.HiddenUserServer)
	author := types.NewJID("202", types.HiddenUserServer)
	w.client.Store.ID = &device
	session := domain.Session{Name: "test"}
	w.session = session.Name
	now := time.Now().Truncate(time.Second)
	info := types.MessageInfo{ID: "TEXT", Timestamp: now, MessageSource: types.MessageSource{Chat: types.StatusBroadcastJID, Sender: author}}
	w.handleEvent(&events.Message{Info: info, Message: textMessage("sensitive")})
	updates, err := w.ListStatuses(t.Context(), session)
	if err != nil || len(updates) != 1 || updates[0].Text != "sensitive" || !updates[0].ExpiresAt.Equal(now.Add(24*time.Hour)) {
		t.Fatalf("without webhook: %+v, %v", updates, err)
	}
	if _, err = w.ListStatuses(t.Context(), domain.Session{Name: "other"}); !errors.Is(err, domain.ErrSessionNotWorking) {
		t.Fatalf("wrong session: %v", err)
	}
	var eventsSeen []domain.WebhookEvent
	w.SetEventHandler(func(e domain.WebhookEvent) { eventsSeen = append(eventsSeen, e) })
	info.ID = "PHOTO"
	photo := &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
		Caption: proto.String("sensitive"), ContextInfo: &waE2E.ContextInfo{Expiration: proto.Uint32(120)},
	}}
	receive := func(message *waE2E.Message) {
		w.handleEvent(&events.Message{Info: info, Message: message})
		w.incoming.Wait()
	}
	receive(photo)
	receive(photo)
	info.ID = "OLD"
	info.Timestamp = now.Add(-24 * time.Hour)
	receive(textMessage("expired"))
	info.ID, info.Timestamp = "ONCE", now
	receive(&waE2E.Message{ImageMessage: &waE2E.ImageMessage{ViewOnce: proto.Bool(true), Caption: proto.String("secret")}})
	if len(eventsSeen) != 1 || eventsSeen[0].Event != "status.received" {
		t.Fatalf("unexpected webhook(s): %+v", eventsSeen)
	}
	body, err := json.Marshal(eventsSeen[0])
	if err != nil || strings.Contains(string(body), "sensitive") || strings.Contains(string(body), "media") {
		t.Fatalf("outbox payload: %s (%v)", body, err)
	}
	updates, err = w.ListStatuses(t.Context(), session)
	if err != nil || len(updates) != 2 || updates[0].Kind != "image" || !updates[0].ExpiresAt.Equal(now.Add(120*time.Second)) {
		t.Fatalf("updates: %+v, %v", updates, err)
	}
	request := domain.StatusAction{Action: "view", ID: "PHOTO", From: device.String()}
	if err = w.InteractWithStatus(t.Context(), session, request); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("wrong author: %v", err)
	}
	info.ID = "REVOKE"
	receive(&waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{
		Type: waE2E.ProtocolMessage_REVOKE.Enum(), Key: &waCommon.MessageKey{ID: proto.String("PHOTO")},
	}})
	info.ID = "PHOTO"
	receive(photo)
	updates, err = w.ListStatuses(t.Context(), session)
	if err != nil || len(updates) != 1 || updates[0].ID != "TEXT" || updates[0].Text != "sensitive" || len(eventsSeen) != 1 {
		t.Fatalf("expected only the original text after photo revocation and replay: %+v, %v", updates, err)
	}
	request.From = author.String()
	for _, action := range []string{"view", "reply", "reaction"} {
		request.Action = action
		if err = w.InteractWithStatus(t.Context(), session, request); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("%s on revoked photo: %v", action, err)
		}
	}
	w.mu.Lock()
	w.expireStatusesLocked(now.Add(24 * time.Hour))
	w.mu.Unlock()
	request.ID, request.Action = "TEXT", "view"
	if err = w.InteractWithStatus(t.Context(), session, request); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expired: %v", err)
	}
	if updates, err = w.ListStatuses(t.Context(), session); err != nil || len(updates) != 0 {
		t.Fatalf("updates after expiration: %+v, %v", updates, err)
	}
	if chats, err := w.listChats(t.Context(), device); err != nil || len(chats) != 0 {
		t.Fatalf("status in chats: %+v, %v", chats, err)
	}
	info.ID = "NEW"
	receive(textMessage("sensitive"))
	w.handleEvent(&events.LoggedOut{})
	// The cleanup runs apart from the event, which must not wait for the client's lock.
	waitUntil(t, "the previous account's statuses are dropped on a remote logout", func() bool {
		w.mu.Lock()
		defer w.mu.Unlock()
		return len(w.statusUpdates) == 0 && w.statusExpiry == nil
	})
	request = domain.StatusAction{ID: "STATUS", From: author.String(), Action: "reply", Text: "response"}
	reply := statusResponse(w.client, author, request).GetExtendedTextMessage()
	ref := reply.GetContextInfo()
	if reply.GetText() != request.Text || ref.GetStanzaID() != request.ID || ref.GetRemoteJID() != types.StatusBroadcastJID.String() || ref.GetParticipant() != request.From {
		t.Fatalf("reply reference: %v", reply)
	}
	request.Action, request.Emoji = "reaction", "👍"
	reaction := statusResponse(w.client, author, request).GetReactionMessage()
	key := reaction.GetKey()
	if reaction.GetText() != request.Emoji || key.GetID() != request.ID || key.GetRemoteJID() != types.StatusBroadcastJID.String() || key.GetParticipant() != request.From || key.GetFromMe() {
		t.Fatalf("reaction reference: %v", reaction)
	}
}
