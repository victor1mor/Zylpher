package engine

import (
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
	second.recordSentChat(ctx, otherPerson, when)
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
