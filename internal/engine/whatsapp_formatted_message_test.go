package engine

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"slices"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestReceivedWhatsAppFormats(t *testing.T) {
	var adapter WhatsApp
	device := types.NewJID("12345", types.HiddenUserServer)
	info := types.MessageInfo{ID: "test", Timestamp: time.Unix(1730000000, 0), MessageSource: types.MessageSource{
		Chat: types.NewJID("120363012345678901", types.GroupServer), Sender: types.NewJID("12346", types.HiddenUserServer),
	}}
	event := &events.Message{Info: info, Message: &waE2E.Message{LocationMessage: &waE2E.LocationMessage{
		DegreesLatitude: proto.Float64(0), DegreesLongitude: proto.Float64(-38.5), Name: proto.String("Teste"),
	}}}
	got, ok := adapter.receivedFormatted(t.Context(), "default", device, event)
	if !ok || got.Location == nil || got.Location.Longitude != -38.5 || got.GroupJID != info.Chat.String() || got.Text != "" {
		t.Fatalf("received location = %+v, ok = %t", got, ok)
	}
	event.Message = &waE2E.Message{ContactMessage: &waE2E.ContactMessage{DisplayName: proto.String("Teste"), Vcard: proto.String("BEGIN:VCARD\r\nEND:VCARD")}}
	got, ok = adapter.receivedFormatted(t.Context(), "default", device, event)
	if !ok || len(got.Contacts) != 1 || got.Contacts[0].Name != "Teste" {
		t.Fatalf("received contact = %+v, ok = %t", got, ok)
	}
	cards := []domain.ContactCard{{Name: "Primeiro", VCard: "vcard1"}, {Name: "Segundo", VCard: "vcard2"}}
	event.Message = contactMessage(cards)
	got, ok = adapter.receivedFormatted(t.Context(), "default", device, event)
	if !ok || event.Message.GetContactsArrayMessage() == nil || !slices.Equal(got.Contacts, cards) {
		t.Fatalf("received contact batch = %+v, ok = %t", got, ok)
	}
	event.Message = mediaMessage(domain.MediaMessageRequest{Kind: domain.MediaVideo, VideoNoteSeconds: 2}, whatsmeow.UploadResponse{})
	got, ok = adapter.receivedFormatted(t.Context(), "default", device, event)
	if !ok || got.VideoNote == nil || got.VideoNote.DurationSeconds != 2 || got.Media != nil {
		t.Fatalf("received video note = %+v, ok = %t", got, ok)
	}
	event.Message = &waE2E.Message{PollCreationMessageV3: (&whatsmeow.Client{}).BuildPollCreation("Qual?", []string{"A", "B"}, 1).GetPollCreationMessage()}
	got, ok = adapter.receivedFormatted(t.Context(), "default", device, event)
	if !ok || got.Poll == nil || got.Poll.Question != "Qual?" || !slices.Equal(got.Poll.Options, []string{"A", "B"}) || got.Poll.MaxSelections != 1 {
		t.Fatalf("received poll = %+v, ok = %t", got, ok)
	}
}

type pollSecretStore struct {
	store.NoopStore
	creator types.JID
	secret  []byte
}

func (s pollSecretStore) GetMessageSecret(_ context.Context, _, _ types.JID, _ types.MessageID) ([]byte, types.JID, error) {
	return s.secret, s.creator, nil
}

func TestGroupPollVoteRoundTrip(t *testing.T) {
	creator := types.NewJID("12345", types.HiddenUserServer)
	voter := types.NewJID("12346", types.HiddenUserServer)
	group := types.NewJID("120363012345678901", types.GroupServer)
	secrets := &pollSecretStore{creator: creator, secret: bytes.Repeat([]byte{42}, 32)}
	receiver := WhatsApp{client: whatsmeow.NewClient(&store.Device{LID: creator, ID: &creator, MsgSecrets: secrets}, nil)}
	sender := WhatsApp{client: whatsmeow.NewClient(&store.Device{LID: voter, ID: &voter, MsgSecrets: secrets}, nil)}
	for _, options := range [][]string{{"A"}, {}} {
		vote, err := sender.buildPollVote(t.Context(), group, domain.PollVoteRequest{PollID: "POLL1", Creator: creator.String(), Options: options})
		if err != nil {
			t.Fatal(err)
		}
		event := &events.Message{Message: vote, Info: types.MessageInfo{ID: "VOTE1", Timestamp: time.Now(), MessageSource: types.MessageSource{
			Chat: group, Sender: voter, IsGroup: true,
		}}}
		got, ok := receiver.receivedFormatted(t.Context(), "default", creator, event)
		if !ok || got.PollVote == nil || got.PollVote.PollID != "POLL1" || got.From != voter.String() || got.PollVote.OptionHashes == nil ||
			len(got.PollVote.OptionHashes) != len(options) {
			t.Fatalf("received poll vote = %+v, ok = %t", got, ok)
		}
		if len(options) > 0 && got.PollVote.OptionHashes[0] != hex.EncodeToString(whatsmeow.HashPollOptions(options)[0]) {
			t.Fatalf("unexpected selection hash: %v", got.PollVote.OptionHashes)
		}
	}
}

func TestStaticSticker(t *testing.T) {
	// Solid-color 512×512 lossless WebP.
	data, err := base64.StdEncoding.DecodeString("UklGRi4AAABXRUJQVlA4TCIAAAAv/8F/AAdQumr0q/8BgUCyv/cMRfQ/4z//+c9//vOf//wf")
	animated, valid := StickerFormat(data)
	_, truncated := StickerFormat(data[:len(data)-1])
	if err != nil || animated || !valid || truncated {
		t.Fatalf("WebP validation, decode error = %v", err)
	}
	message := mediaMessage(domain.MediaMessageRequest{Kind: domain.MediaSticker}, whatsmeow.UploadResponse{FileLength: uint64(len(data))})
	part, ok := mediaPart(message)
	if !ok || part.info.Kind != domain.MediaSticker || part.declared != uint64(len(data)) || uploadType(part.info.Kind) != whatsmeow.MediaImage {
		t.Fatalf("sticker attachment = %+v, ok = %t", part, ok)
	}
}

func TestAnimatedSticker(t *testing.T) {
	// Two solid-color frames in a 512×512 lossless WebP.
	data, err := base64.StdEncoding.DecodeString("UklGRqQAAABXRUJQVlA4WAoAAAACAAAA/wEA/wEAQU5JTQYAAAD/////AABBTk1GOAAAAAAAAAAAAP8BAP8BAPQBAAJWUDhMIAAAAC//wX8ABxD1j/4HBALJ/t4zFNH/jP/85z//+c9//vN/QU5NRjgAAAAAAAAAAAD/AQD/AQD0AQAAVlA4TCAAAAAv/8F/AAcQ0f/+BwQCyf7eMxTR/4z//Oc///nPf/7zfw==")
	if err != nil {
		t.Fatal(err)
	}
	if animated, valid := StickerFormat(data); !animated || !valid {
		t.Fatalf("sticker = animated %t, valid %t", animated, valid)
	}
	if _, valid := StickerFormat(data[:len(data)-1]); valid {
		t.Fatal("accepted a truncated animation")
	}
	frame := bytes.Index(data, []byte("ANMF")) + 8
	data[frame] = 1 // Full-width frame shifted two pixels beyond the canvas.
	if _, valid := StickerFormat(data); valid {
		t.Fatal("accepted an animation frame outside the canvas")
	}
}
