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
	"go.mau.fi/whatsmeow/proto/waCommon"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/socket"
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

func TestReactionMessageKey(t *testing.T) {
	own := types.NewJID("67890", types.HiddenUserServer)
	client := whatsmeow.NewClient(&waStore.Device{ID: &own, LID: own}, nil)
	for _, tt := range []struct {
		name, chat, sender, participant string
	}{
		{"privado", "54321@lid", "", ""},
		{"grupo LID", "12345@g.us", "54321:4@lid", "54321@lid"},
		{"grupo telefone", "12345@g.us", "12025550123@s.whatsapp.net", "12025550123@s.whatsapp.net"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			chat, sender, err := ParseReactionTarget(tt.chat, tt.sender)
			if err != nil {
				t.Fatal(err)
			}
			for _, emoji := range []string{"👍", "❤️", ""} {
				request := domain.ReactionRequest{ID: "MESSAGE1", Chat: tt.chat, Emoji: emoji, Sender: tt.sender}
				reaction := buildReaction(client, chat, sender, request).GetReactionMessage()
				key := reaction.GetKey()
				if key.GetRemoteJID() != tt.chat || key.GetParticipant() != tt.participant ||
					key.GetID() != request.ID || key.GetFromMe() || reaction.Text == nil || reaction.GetText() != emoji {
					t.Fatalf("unexpected reaction for %q: %v", emoji, reaction)
				}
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

func TestTextContextRoundTrip(t *testing.T) {
	peer := types.NewJID("54321", types.HiddenUserServer)
	group := types.NewJID("12345", types.GroupServer)
	request := domain.TextMessageRequest{To: group.String(), Text: "@all @54321 https://example.org/", Context: &domain.TextContext{
		ReplyTo:    &domain.QuotedText{ID: "ORIGINAL", Text: "oi", Sender: peer.String()},
		Forward:    &domain.TextForward{Count: 2},
		Link:       &domain.TextLink{URL: "https://example.org/", Title: "Exemplo", Description: "Prévia"},
		Mentions:   []string{peer.String()},
		MentionAll: true,
	}}
	message := buildTextMessage(request, group)
	extended := message.GetExtendedTextMessage()
	info := extended.GetContextInfo()
	if !info.GetIsForwarded() || info.GetForwardingScore() != 3 || info.GetNonJIDMentions() != 1 ||
		info.GetParticipant() != peer.String() || info.GetStanzaID() != "ORIGINAL" || info.GetQuotedMessage().GetConversation() != "oi" ||
		!slices.Equal(info.GetMentionedJID(), []string{peer.String()}) || extended.GetMatchedText() != "https://example.org/" {
		t.Fatalf("unexpected extended text: %v", extended)
	}
	got, ok := receivedMessage("default", peer, &events.Message{Message: message})
	want := *request.Context
	want.Forward = &domain.TextForward{Count: 3}
	if !ok || got.Text != request.Text || !reflect.DeepEqual(got.Context, &want) {
		t.Fatalf("received text = %+v, context = %+v, want %+v", got, got.Context, &want)
	}
	privateReply := domain.TextMessageRequest{Text: "resposta", Context: &domain.TextContext{ReplyTo: &domain.QuotedText{ID: "ORIGINAL", Text: "oi"}}}
	if sender := buildTextMessage(privateReply, peer).GetExtendedTextMessage().GetContextInfo().GetParticipant(); sender != peer.String() {
		t.Fatalf("private quote participant = %q, want %q", sender, peer)
	}
	for _, metadata := range []*domain.TextContext{nil, {}} {
		plain := buildTextMessage(domain.TextMessageRequest{Text: "simples", Context: metadata}, peer)
		got, ok := receivedMessage("default", peer, &events.Message{Message: plain})
		if !ok || plain.GetConversation() != "simples" || got.Context != nil {
			t.Fatalf("plain text gained metadata: %v / %+v", plain, got)
		}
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

func TestWhatsAppEmitsReceivedReactions(t *testing.T) {
	client, err := NewWhatsApp(t.Context(), filepath.Join(t.TempDir(), "whatsapp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	device := types.NewJID("5511999999999", types.DefaultUserServer)
	sender := types.NewJID("12345", types.HiddenUserServer)
	group := types.NewJID("123456", types.GroupServer)
	saveTestDevice(t, client, device)
	client.session = "default"
	delivered := make(chan domain.WebhookEvent, 1)
	client.SetEventHandler(func(event domain.WebhookEvent) { delivered <- event })
	for _, tt := range []struct {
		name, emoji, target string
		chat                types.JID
		fromMe, historical  bool
	}{
		{name: "privado", emoji: "👍", target: "ORIGINAL", chat: sender},
		{name: "grupo", emoji: "❤️", target: "ORIGINAL", chat: group},
		{name: "remoção", target: "ORIGINAL", chat: group},
		{name: "sem alvo", chat: sender},
		{name: "reação própria", target: "ORIGINAL", chat: sender, fromMe: true},
		{name: "reação histórica", target: "ORIGINAL", chat: group, historical: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			message := &events.Message{Info: types.MessageInfo{
				ID: "EVENT", Timestamp: time.Unix(1730000000, 0),
				MessageSource: types.MessageSource{Chat: tt.chat, Sender: sender, IsFromMe: tt.fromMe},
			}, Message: &waE2E.Message{ReactionMessage: &waE2E.ReactionMessage{
				Key: &waCommon.MessageKey{ID: proto.String(tt.target)}, Text: proto.String(tt.emoji),
			}}}
			if tt.historical {
				message.SourceWebMsg = &waWeb.WebMessageInfo{}
			}
			client.handleEvent(message)
			client.incoming.Wait()
			if tt.target == "" || tt.fromMe || tt.historical {
				if len(delivered) != 0 {
					t.Fatal("unexpected webhook for ineligible reaction")
				}
				return
			}
			select {
			case event := <-delivered:
				received, ok := event.Payload.(domain.ReceivedMessage)
				if !ok || event.Event != "message.received" || event.ID != "EVENT" || event.Session != "default" ||
					received.From != sender.String() || received.Text != "" || received.Reaction == nil {
					t.Fatalf("unexpected webhook: %#v", event)
				}
				if (tt.chat == group && received.GroupJID != group.String()) || (tt.chat == sender && received.GroupJID != "") {
					t.Fatalf("unexpected group: %q", received.GroupJID)
				}
				body, err := json.Marshal(received.Reaction)
				want := fmt.Sprintf(`{"message_id":"ORIGINAL","emoji":%q}`, tt.emoji)
				if err != nil || string(body) != want {
					t.Fatalf("reaction JSON = %s, err = %v, want %s", body, err, want)
				}
			default:
				t.Fatal("reaction webhook was not delivered")
			}
		})
	}
	if chats, err := client.listChats(t.Context(), device); err != nil || len(chats) != 0 {
		t.Fatalf("reaction changed the chat catalog: %+v, %v", chats, err)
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

	for _, step := range []struct {
		event any
		want  domain.SessionStatus
	}{
		{&events.Disconnected{}, domain.SessionStarting},
		{&events.LoggedOut{}, domain.SessionFailed},
	} {
		client.handleEvent(step.event)
		if got := <-statuses; got != step.want {
			t.Fatalf("status = %s, want %s", got, step.want)
		}
	}
}

func TestSendError(t *testing.T) {
	for _, tt := range []struct {
		err  error
		want error
	}{
		{whatsmeow.ErrNotConnected, domain.ErrSessionNotWorking},
		// The first write found the socket closed; the repeat after a drop may follow a delivery.
		{fmt.Errorf("failed to send message node: %w", socket.ErrSocketClosed), domain.ErrSessionNotWorking},
		{socket.ErrSocketClosed, socket.ErrSocketClosed},
		{whatsmeow.ErrRecipientADJID, domain.ErrInvalidInput},
		{whatsmeow.ErrMessageTimedOut, domain.ErrSendTimedOut},
		{whatsmeow.ErrServerReturnedError, domain.ErrRemoteFailure},
		// Same wrapping whatsmeow uses when the server has no LID for the phone number.
		{fmt.Errorf("%w: no LID found for 5511987654321@s.whatsapp.net from server", whatsmeow.ErrRecipientNotOnWhatsApp), domain.ErrRecipientNotOnWhatsApp},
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
