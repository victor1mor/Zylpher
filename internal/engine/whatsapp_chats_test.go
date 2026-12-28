package engine

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow/proto/waAdv"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestSendReturnsBeforeChatWrite(t *testing.T) {
	server := newFakeServer(t)
	w := server.connect(t)
	server.set(func(s *fakeServer) { s.unanswered = 1 })
	session := domain.Session{Name: "default"}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sent := make(chan error, 1)
	go func() {
		_, err := w.SendText(ctx, session, domain.TextMessageRequest{To: "300000000000@lid", Text: "oi"})
		sent <- err
	}()
	waitUntil(t, "message at the server", func() bool { return len(server.messages()) == 1 })

	// Hold the writer only after the message has left, not during its preparation.
	conn, err := w.chatDB.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(t.Context(), "BEGIN IMMEDIATE"); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	server.send(messageAck(server.messages()[0]))
	select {
	case err := <-sent:
		if err != nil {
			t.Fatal(err)
		}
		elapsed := time.Since(start)
		t.Logf("send returned %v after acknowledgement", elapsed)
		if elapsed >= 100*time.Millisecond {
			t.Error("send waited for the catalog")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("send did not return")
	}
	cancel() // Returning from the HTTP handler cancels the request.
	start = time.Now()
	chats, err := w.ListChats(t.Context(), session)
	if elapsed := time.Since(start); elapsed >= 100*time.Millisecond || err != nil || len(chats) != 1 || chats[0].JID != "300000000000@lid" {
		t.Errorf("list during blocked write: %v, chats = %v, err = %v", elapsed, chats, err)
	}
	if _, err := conn.ExecContext(t.Context(), "ROLLBACK"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "catalog persisted", func() bool { return pendingCount(t, w) == 0 })
	if len(server.messages()) != 1 {
		t.Error("message was sent again")
	}
}

func TestSentChatRetriesAfterDeadline(t *testing.T) {
	ctx := t.Context()
	w, err := NewWhatsApp(ctx, filepath.Join(t.TempDir(), "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	owner := types.NewJID("1001", types.DefaultUserServer)
	chat := types.NewJID("2001", types.HiddenUserServer)
	saveTestDevice(t, w, owner)
	w.chatDB.SetMaxOpenConns(1)
	held, err := w.chatDB.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	before := w.chatDB.Stats().WaitCount
	when := time.Now().UTC().Truncate(time.Millisecond)
	w.recordSentChat(chat, when)
	waitUntil(t, "blocked catalog write", func() bool { return w.chatDB.Stats().WaitCount > before })
	// Stop before the next send needs its own database access.
	stop := errors.New("reached message builder")
	start := time.Now()
	_, err = w.sendPayload(ctx, domain.Session{}, chat.String(), func(types.JID) (*waE2E.Message, error) {
		return nil, stop
	})
	if elapsed := time.Since(start); elapsed >= 100*time.Millisecond || err != stop {
		t.Errorf("next send waited for the catalog: %v, err = %v", elapsed, err)
	}
	// Keep the only connection until the second attempt needs it.
	waitUntil(t, "second catalog write attempt", func() bool {
		return w.chatDB.Stats().WaitCount >= before+2
	})
	held.Close()
	waitUntil(t, "recovered after deadline", func() bool { return pendingCount(t, w) == 0 })
	got, err := w.listChats(ctx, owner)
	if err != nil || len(got) != 1 || got[0].JID != chat.String() || !got[0].LastMessageAt.Equal(when) {
		t.Fatalf("recovered chats = %v, err = %v", got, err)
	}
}

func TestSentChatWhenQueueIsUnavailable(t *testing.T) {
	ctx := t.Context()
	w, err := NewWhatsApp(ctx, filepath.Join(t.TempDir(), "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	owner := types.NewJID("1001", types.DefaultUserServer)
	saveTestDevice(t, w, owner)
	held, err := w.pending.db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	w.recordSentChat(types.NewJID("2001", types.HiddenUserServer), time.Now())
	w.sentChat.Wait()
	held.Close()
	got, err := w.listChats(ctx, owner)
	if err != nil || len(got) != 1 || got[0].JID != "2001@lid" || pendingCount(t, w) != 0 {
		t.Fatalf("direct write: %v, %v", got, err)
	}
}

func TestPendingSentChatFallback(t *testing.T) {
	for _, action := range []string{"next send", "logout", "close"} {
		t.Run(action, func(t *testing.T) {
			server := newFakeServer(t)
			w := server.connect(t)
			session := domain.Session{Name: "default", Status: domain.SessionWorking}

			// Only a failed enqueue needs this guard for the unpersisted write.
			w.sentChat.Add(1)
			done := make(chan error, 1)
			go func() {
				switch action {
				case "next send":
					_, err := w.SendText(t.Context(), session, domain.TextMessageRequest{To: "300000000000@lid", Text: "oi"})
					done <- err
				case "logout":
					done <- w.Logout(t.Context(), session)
				case "close":
					done <- w.Close()
				}
			}()
			select {
			case err := <-done:
				w.sentChat.Done()
				t.Fatalf("returned before the pending write: %v", err)
			case <-time.After(100 * time.Millisecond):
			}
			received := len(server.messages())
			w.sentChat.Done()
			if err := <-done; err != nil || received != 0 {
				t.Fatalf("err = %v, messages before release = %d", err, received)
			}
		})
	}
}

func TestObservedChats(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	open := func(name string) *WhatsApp {
		t.Helper()
		client, err := NewWhatsApp(ctx, filepath.Join(dir, name+".db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = client.Close() })
		client.session = name
		return client
	}
	assertChats := func(client *WhatsApp, owner types.JID, want []domain.Chat) {
		t.Helper()
		got, err := client.listChats(ctx, owner)
		if err != nil || got == nil || !slices.Equal(got, want) {
			t.Fatalf("chats = %+v, err = %v, want %+v", got, err, want)
		}
	}

	owner := types.NewJID("1001", types.DefaultUserServer)
	otherOwner := types.NewJID("1002", types.DefaultUserServer)
	person := types.NewJID("2001", types.HiddenUserServer)
	group := types.NewJID("2002", types.GroupServer)
	otherPerson := types.NewJID("2003", types.DefaultUserServer)
	when := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	first, second := open("first"), open("second")
	saveTestDevice(t, first, owner)
	saveTestDevice(t, second, otherOwner)

	// There is no webhook; received messages must still populate the catalog.
	msg := func(chat types.JID, at time.Time) *events.Message {
		return &events.Message{
			Info:    types.MessageInfo{MessageSource: types.MessageSource{Chat: chat, Sender: otherPerson}, Timestamp: at},
			Message: &waE2E.Message{Conversation: proto.String("test")},
		}
	}
	first.handleEvent(msg(person, when.Add(-time.Minute)))
	first.handleEvent(msg(group, when))
	first.handleEvent(msg(group, when.Add(-2*time.Minute)))
	historical := msg(otherPerson, when.Add(time.Minute))
	historical.SourceWebMsg = &waWeb.WebMessageInfo{}
	first.handleEvent(historical)
	second.recordSentChat(otherPerson, when)
	first.incoming.Wait()

	want := []domain.Chat{
		{JID: group.String(), LastMessageAt: when},
		{JID: person.String(), LastMessageAt: when.Add(-time.Minute)},
	}
	assertChats(first, owner, want)
	assertChats(second, otherOwner, []domain.Chat{{JID: otherPerson.String(), LastMessageAt: when}})
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := open("first")
	assertChats(reopened, owner, want)
	if err := reopened.client.Store.Delete(ctx); err != nil {
		t.Fatal(err)
	}
	assertChats(reopened, owner, nil)
	assertChats(second, otherOwner, []domain.Chat{{JID: otherPerson.String(), LastMessageAt: when}})
}

func saveTestDevice(t *testing.T, client *WhatsApp, jid types.JID) {
	t.Helper()
	device := client.client.Store
	device.ID = &jid
	device.Account = &waAdv.ADVSignedDeviceIdentity{
		Details: []byte{1}, AccountSignature: make([]byte, 64),
		AccountSignatureKey: make([]byte, 32), DeviceSignature: make([]byte, 64),
	}
	if err := device.Save(t.Context()); err != nil {
		t.Fatal(err)
	}
}
