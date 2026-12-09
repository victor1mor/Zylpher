package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	waStore "go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/victor1mor/Zylpher/internal/domain"
)

func TestWhatsAppCreatesUnpairedStore(t *testing.T) {
	directory := t.TempDir()
	database := filepath.Join(directory, "whatsapp.db")
	client, err := NewWhatsApp(context.Background(), database)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	if !client.NeedsPairing() {
		t.Fatal("expected an unpaired client")
	}
	if runtime.GOOS != "windows" {
		for path, want := range map[string]os.FileMode{directory: 0o700, database: 0o600} {
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got != want {
				t.Fatalf("mode %s = %v, want %v", path, got, want)
			}
		}
	}
	if code, available, err := client.QRCode(context.Background(), domain.Session{Name: "default"}); err != nil || available || code != "" {
		t.Fatalf("QR = %q, %t, %v", code, available, err)
	}
	status, err := client.Status(context.Background(), domain.Session{Name: "default"})
	if err != nil || status != domain.SessionStopped {
		t.Fatalf("status = %s, %v", status, err)
	}
}

func TestWhatsAppUsesZylpherDeviceName(t *testing.T) {
	client, err := NewWhatsApp(context.Background(), filepath.Join(t.TempDir(), "whatsapp.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if got := waStore.DeviceProps.GetOs(); got != "Zylpher" {
		t.Fatalf("device name = %q, want Zylpher", got)
	}
}

func TestParseDestination(t *testing.T) {
	for _, tc := range []struct {
		input, to, jid string
	}{
		{" +5511999999999 ", "5511999999999", "5511999999999@s.whatsapp.net"},
		{"5511999999999:2@s.whatsapp.net", "5511999999999@s.whatsapp.net", "5511999999999@s.whatsapp.net"},
		{"12345678901234567@lid", "12345678901234567@lid", "12345678901234567@lid"},
		{"12345678901234567.1:3@lid", "12345678901234567@lid", "12345678901234567@lid"},
		{"5511999999999:2", "", ""},
		{"12345678901234567", "", ""},
		{"0123456789@s.whatsapp.net", "", ""},
		{"12345678901234567:65536@lid", "", ""},
		{"12345678901234567@lid@lid", "", ""},
		{"18446744073709551616@lid", "", ""},
		{"0@lid", "", ""},
		{"status@broadcast", "", ""},
		{" 120363012345678901@g.us ", "120363012345678901@g.us", "120363012345678901@g.us"},
		{"5511999999999-1600000000@g.us", "5511999999999-1600000000@g.us", "5511999999999-1600000000@g.us"},
		{"120363012345678901", "", ""},
		{"120363012345678901:2@g.us", "", ""},
		{"120363012345678901.1@g.us", "", ""},
		{"1-2-3@g.us", "", ""},
		{"-1@g.us", "", ""},
		{"0@g.us", "", ""},
		{"@g.us", "", ""},
		{"abc@g.us", "", ""},
		{"120363012345678901@g.us@g.us", "", ""},
	} {
		t.Run(tc.input, func(t *testing.T) {
			jid, to, err := ParseDestination(tc.input)
			if tc.to == "" {
				if !errors.Is(err, domain.ErrInvalidInput) {
					t.Fatalf("invalid destination: %v", err)
				}
				return
			}
			if err != nil || jid.String() != tc.jid || to != tc.to {
				t.Fatalf("destination = (%q, %q, %v), want (%q, %q, nil)", jid.String(), to, err, tc.jid, tc.to)
			}
		})
	}
}

func TestTextMessage(t *testing.T) {
	if got := textMessage("oi").GetConversation(); got != "oi" {
		t.Fatalf("conversation = %q, want oi", got)
	}
}

func TestReceivedMessage(t *testing.T) {
	timestamp := time.Date(2026, time.July, 10, 18, 0, 0, 0, time.UTC)
	sender := types.NewJID("5511999999999", types.DefaultUserServer)
	recipient := types.NewJID("5511888888888", types.DefaultUserServer)
	message := &events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{Sender: sender, Chat: sender},
			ID:            "message-1",
			Timestamp:     timestamp,
		},
		Message: &waE2E.Message{Conversation: proto.String("oi")},
	}

	got, ok := receivedMessage("default", recipient, message)
	if !ok {
		t.Fatal("received message was ignored")
	}
	if got.ID != "message-1" || got.Session != "default" || got.From != "5511999999999@s.whatsapp.net" || got.To != "5511888888888@s.whatsapp.net" || got.Text != "oi" || !got.Timestamp.Equal(timestamp) {
		t.Fatalf("received message = %#v", got)
	}
	body, err := json.Marshal(got)
	if err != nil || bytes.Contains(body, []byte(`"group_jid"`)) {
		t.Fatalf("individual message = %s, %v", body, err)
	}

	group := types.NewJID("120363012345678900", types.GroupServer)
	message.Info.Chat = group
	got, ok = receivedMessage("default", recipient, message)
	if !ok || got.GroupJID != group.String() || got.From != sender.String() || got.To != recipient.String() {
		t.Fatalf("received group message = %#v, ok = %t", got, ok)
	}
}

func TestReceivedMessageIgnoresEventsWithoutText(t *testing.T) {
	got, ok := receivedMessage("default", types.JID{}, &events.Message{})
	if ok || !reflect.DeepEqual(got, domain.ReceivedMessage{}) {
		t.Fatalf("received message = %#v, ok = %t", got, ok)
	}
}

func TestReceivedMessageReadsExtendedText(t *testing.T) {
	message := &events.Message{Message: &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("oi")},
	}}

	got, ok := receivedMessage("default", types.JID{}, message)
	if !ok || got.Text != "oi" {
		t.Fatalf("received message = %#v, ok = %t", got, ok)
	}
}

func TestWhatsAppEmitsReceivedMessageWithoutBlocking(t *testing.T) {
	client, err := NewWhatsApp(context.Background(), filepath.Join(t.TempDir(), "whatsapp.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	recipient := types.NewJID("5511999999999", types.DefaultUserServer)
	client.client.Store.ID = &recipient
	client.session = "default"
	received := make(chan domain.WebhookEvent, 1)
	release := make(chan struct{})
	client.SetEventHandler(func(event domain.WebhookEvent) {
		received <- event
		<-release
	})

	done := make(chan struct{})
	go func() {
		client.handleEvent(&events.Message{
			Info: types.MessageInfo{
				MessageSource: types.MessageSource{Sender: types.NewJID("5511999999999", types.DefaultUserServer)},
				ID:            "message-1",
				Timestamp:     time.Now(),
			},
			Message: &waE2E.Message{Conversation: proto.String("oi")},
		})
		close(done)
	}()

	select {
	case event := <-received:
		if event.Event != "message.received" || event.ID != "message-1" {
			t.Fatalf("event = %#v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("event handler was not called")
	}
	select {
	case <-done:
		close(release)
	case <-time.After(time.Second):
		close(release)
		t.Fatal("WhatsApp event loop was blocked by the webhook handler")
	}
}

func TestWhatsAppMapsConnectionEvents(t *testing.T) {
	client, err := NewWhatsApp(context.Background(), filepath.Join(t.TempDir(), "whatsapp.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	client.session = "default"
	statuses := make(chan domain.SessionStatus, 1)
	client.SetStatusHandler(func(_ context.Context, _ string, status domain.SessionStatus) { statuses <- status })

	for event, want := range map[any]domain.SessionStatus{
		&events.Connected{}:    domain.SessionWorking,
		&events.Disconnected{}: domain.SessionStarting,
		&events.LoggedOut{}:    domain.SessionFailed,
	} {
		client.handleEvent(event)
		if got := <-statuses; got != want {
			t.Fatalf("status = %s, want %s", got, want)
		}
	}
}

func TestSendError(t *testing.T) {
	for _, tt := range []struct {
		err  error
		want error
	}{
		{whatsmeow.ErrNotConnected, domain.ErrSessionNotWorking},
		{whatsmeow.ErrRecipientADJID, domain.ErrInvalidInput},
		{whatsmeow.ErrMessageTimedOut, domain.ErrSendTimedOut},
		{whatsmeow.ErrServerReturnedError, domain.ErrRemoteFailure},
		{context.DeadlineExceeded, domain.ErrSendTimedOut},
		{fmt.Errorf("failed to get group members: %w", whatsmeow.ErrNotInGroup), domain.ErrGroupNotFound},
		{fmt.Errorf("failed to get group members: %w", whatsmeow.ErrGroupNotFound), domain.ErrGroupNotFound},
	} {
		if got := sendError(tt.err); !errors.Is(got, tt.want) {
			t.Errorf("sendError(%v) = %v, want %v", tt.err, got, tt.want)
		}
	}
}

func TestCreatedGroupReportsParticipantSeparately(t *testing.T) {
	phone := types.NewJID("5511999999999", types.DefaultUserServer)
	lid := types.NewJID("12345", types.HiddenUserServer)
	group := types.GroupInfo{JID: types.NewJID("123", types.GroupServer)}
	if got := createdGroup(&group, "monitoramento", lid); got.ParticipantAdded != nil || got.Name != "monitoramento" || got.JID != group.JID.String() {
		t.Fatalf("creation without participant result = %+v", got)
	}

	group.Participants = []types.GroupParticipant{{JID: lid, PhoneNumber: phone, LID: lid, Error: 403}}
	if got := createdGroup(&group, "monitoramento", phone); got.ParticipantAdded == nil || *got.ParticipantAdded || got.JID != group.JID.String() {
		t.Fatalf("creation with refused participant = %+v", got)
	}
	group.Participants[0].Error = 0
	if got := createdGroup(&group, "monitoramento", phone); got.ParticipantAdded == nil || !*got.ParticipantAdded {
		t.Fatalf("creation with added participant = %+v", got)
	}
}

func TestJoinedGroupsKeepsOnlyJIDAndNameSortedByName(t *testing.T) {
	member := types.GroupParticipant{JID: types.NewJID("5511999999999", types.DefaultUserServer)}
	infos := []*types.GroupInfo{
		{JID: types.NewJID("120363000000000002", types.GroupServer), GroupName: types.GroupName{Name: "monitoramento"}, Participants: []types.GroupParticipant{member}},
		nil,
		{JID: types.NewJID("5511999999999", types.DefaultUserServer), GroupName: types.GroupName{Name: "contato"}},
		{JID: types.NewJID("120363000000000001", types.GroupServer), GroupName: types.GroupName{Name: "alertas"}},
		{JID: types.NewJID("120363000000000000", types.GroupServer), GroupName: types.GroupName{Name: "alertas"}},
	}
	got := joinedGroups(infos)
	want := []domain.Group{
		{JID: "120363000000000000@g.us", Name: "alertas"},
		{JID: "120363000000000001@g.us", Name: "alertas"},
		{JID: "120363000000000002@g.us", Name: "monitoramento"},
	}
	if len(got) != len(want) {
		t.Fatalf("groups = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("groups = %#v, want %#v", got, want)
		}
	}
	if groups := joinedGroups(nil); groups == nil || len(groups) != 0 {
		t.Fatalf("empty groups = %#v, want empty slice", groups)
	}
}

func TestGroupParticipantChangeResult(t *testing.T) {
	lid := types.NewJID("123", types.HiddenUserServer)
	phone := types.NewJID("456", types.DefaultUserServer)
	for _, tt := range []struct {
		name   string
		result []types.GroupParticipant
		remote error
		want   error
	}{
		{"alternate JID confirmed", []types.GroupParticipant{{JID: phone, LID: lid}}, nil, nil},
		{"missing acknowledgement", nil, nil, domain.ErrRemoteFailure},
		{"wrong participant", []types.GroupParticipant{{JID: phone}}, nil, domain.ErrRemoteFailure},
		{"participant rejected", []types.GroupParticipant{{JID: lid, Error: 403}}, nil, domain.ErrGroupAdminForbidden},
		{"participant missing", []types.GroupParticipant{{JID: lid, Error: 404}}, nil, domain.ErrGroupParticipantNotFound},
		{"unexpected result", []types.GroupParticipant{{JID: lid, Error: 500}}, nil, domain.ErrRemoteFailure},
		{"permission denied", nil, &whatsmeow.IQError{Code: 403}, domain.ErrGroupAdminForbidden},
		{"group missing", nil, whatsmeow.ErrIQNotFound, domain.ErrGroupNotFound},
		{"session offline", nil, whatsmeow.ErrNotConnected, domain.ErrSessionNotWorking},
		{"unknown failure", nil, errors.New("private detail"), domain.ErrRemoteFailure},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if invite, err := groupParticipantChangeResult(lid, whatsmeow.ParticipantChangePromote, tt.result, tt.remote); invite || !errors.Is(err, tt.want) {
				t.Fatalf("invite required = %t, error = %v, want %v", invite, err, tt.want)
			}
		})
	}
	pending := []types.GroupParticipant{{JID: lid, Error: 403, AddRequest: &types.GroupParticipantAddRequest{Code: "fixture-invite"}}}
	if invite, err := groupParticipantChangeResult(lid, whatsmeow.ParticipantChangeAdd, pending, nil); !invite || err != nil {
		t.Fatalf("add pending: invite required = %t, error = %v", invite, err)
	}
	if invite, err := groupParticipantChangeResult(lid, whatsmeow.ParticipantChangeRemove, pending, nil); invite || !errors.Is(err, domain.ErrGroupAdminForbidden) {
		t.Fatalf("remove rejected: invite required = %t, error = %v", invite, err)
	}
	duplicate := []types.GroupParticipant{{JID: lid, Error: 409}}
	if invite, err := groupParticipantChangeResult(lid, whatsmeow.ParticipantChangeAdd, duplicate, nil); invite || !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("add duplicate: invite required = %t, error = %v", invite, err)
	}
}

func TestGroupQueryError(t *testing.T) {
	for _, tt := range []struct {
		err  error
		want error
	}{
		{whatsmeow.ErrNotConnected, domain.ErrSessionNotWorking},
		{whatsmeow.ErrNotLoggedIn, domain.ErrSessionNotWorking},
		{whatsmeow.ErrIQTimedOut, domain.ErrRemoteFailure},
		{context.DeadlineExceeded, domain.ErrRemoteFailure},
		{context.Canceled, context.Canceled},
		{fmt.Errorf("group query: %w", whatsmeow.ErrNotInGroup), domain.ErrGroupNotFound},
		{fmt.Errorf("group query: %w", whatsmeow.ErrGroupNotFound), domain.ErrGroupNotFound},
	} {
		if got := groupQueryError(tt.err); !errors.Is(got, tt.want) {
			t.Errorf("groupQueryError(%v) = %v, want %v", tt.err, got, tt.want)
		}
	}
}

func TestKnownContacts(t *testing.T) {
	contacts := knownContacts(map[types.JID]types.ContactInfo{
		types.NewJID("88", types.HiddenUserServer):  {FullName: "  Nome salvo ", PushName: "Alternativo"},
		types.NewJID("22", types.DefaultUserServer): {},
		types.NewJID("11", types.DefaultUserServer): {PushName: "Nome do perfil"},
		types.NewJID("123", types.GroupServer):      {FullName: "Grupo"},
		types.NewJID("", types.DefaultUserServer):   {FullName: "Inválido"},
	})
	want := []domain.Contact{
		{JID: "11@s.whatsapp.net", Name: "Nome do perfil"},
		{JID: "22@s.whatsapp.net"},
		{JID: "88@lid", Name: "Nome salvo"},
	}
	if !slices.Equal(contacts, want) {
		t.Fatalf("contacts = %+v, want %+v", contacts, want)
	}
}

func TestListGroupsRequiresConnection(t *testing.T) {
	client, err := NewWhatsApp(context.Background(), filepath.Join(t.TempDir(), "whatsapp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	if _, err := client.ListGroups(context.Background(), domain.Session{Name: "default"}); !errors.Is(err, domain.ErrSessionNotWorking) {
		t.Fatalf("ListGroups error = %v, want %v", err, domain.ErrSessionNotWorking)
	}
}
