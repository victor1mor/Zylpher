package engine

import (
	"context"
	"encoding/hex"
	"errors"
	"log/slog"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func (w *WhatsApp) SendFormatted(ctx context.Context, session domain.Session, request domain.FormattedMessageRequest) (domain.MessageResult, error) {
	return w.sendPayload(ctx, session, request.To, func(chat types.JID) (*waE2E.Message, error) {
		switch {
		case request.Location != nil:
			location := request.Location
			return &waE2E.Message{LocationMessage: &waE2E.LocationMessage{
				DegreesLatitude: proto.Float64(location.Latitude), DegreesLongitude: proto.Float64(location.Longitude),
				Name: optional(location.Name), Address: optional(location.Address),
			}}, nil
		case request.Contact != nil:
			return &waE2E.Message{ContactMessage: &waE2E.ContactMessage{
				DisplayName: proto.String(request.Contact.Name), Vcard: proto.String(request.Contact.VCard),
			}}, nil
		case request.Poll != nil:
			poll := request.Poll
			return w.client.BuildPollCreation(poll.Question, poll.Options, int(poll.MaxSelections)), nil
		case request.Vote != nil:
			return w.buildPollVote(ctx, chat, *request.Vote)
		default:
			return nil, domain.ErrInvalidInput
		}
	})
}

func (w *WhatsApp) buildPollVote(ctx context.Context, chat types.JID, request domain.PollVoteRequest) (*waE2E.Message, error) {
	store := w.client.Store
	ownPhone, ownLID := store.GetJID().ToNonAD(), store.GetLID().ToNonAD()
	creator := ownLID
	if chat.Server == types.DefaultUserServer || creator.IsEmpty() {
		creator = ownPhone
	}
	if creator.IsEmpty() {
		return nil, domain.ErrSessionNotWorking
	}
	if request.Creator != "" {
		var err error
		creator, err = ParseIndividualChat(request.Creator)
		if err != nil {
			return nil, err
		}
	}
	fromMe := creator == ownPhone || creator == ownLID
	group := chat.Server == types.GroupServer
	if !group && !fromMe && creator != chat {
		alternate, err := store.GetAltJID(ctx, chat)
		if err != nil {
			return nil, sendError(err)
		}
		if creator != alternate {
			return nil, domain.ErrInvalidInput
		}
	}
	info := types.MessageInfo{ID: request.PollID, MessageSource: types.MessageSource{
		Chat: chat, Sender: creator, IsFromMe: fromMe, IsGroup: group,
	}}
	message, err := w.client.BuildPollVote(ctx, &info, request.Options)
	if errors.Is(err, whatsmeow.ErrOriginalMessageSecretNotFound) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, sendError(err)
	}
	return message, nil
}

func (w *WhatsApp) receivedFormatted(ctx context.Context, session string, device types.JID, event *events.Message) (domain.ReceivedMessage, bool) {
	received := newReceivedMessage(session, device, event.Info, "")
	message := event.Message
	switch {
	case message.GetLocationMessage() != nil && !message.GetLocationMessage().GetIsLive():
		location := message.GetLocationMessage()
		received.Location = &domain.Location{
			Latitude: location.GetDegreesLatitude(), Longitude: location.GetDegreesLongitude(),
			Name: location.GetName(), Address: location.GetAddress(),
		}
	case message.GetContactMessage() != nil:
		received.Contacts = appendContactCard(nil, message.GetContactMessage())
	case message.GetContactsArrayMessage() != nil:
		for _, contact := range message.GetContactsArrayMessage().GetContacts() {
			received.Contacts = appendContactCard(received.Contacts, contact)
		}
	case message.GetPollUpdateMessage() != nil:
		vote, err := w.client.DecryptPollVote(ctx, event)
		if err != nil {
			slog.Warn("could not decrypt WhatsApp poll vote")
			return domain.ReceivedMessage{}, false
		}
		received.PollVote = receivedPollVote(message.GetPollUpdateMessage(), vote, event.Info.Timestamp.UnixMilli())
	default:
		received.Poll = receivedPoll(message)
	}
	return received, received.Location != nil || len(received.Contacts) != 0 || received.Poll != nil || received.PollVote != nil
}

func appendContactCard(cards []domain.ContactCard, contact *waE2E.ContactMessage) []domain.ContactCard {
	if contact.GetVcard() == "" {
		return cards
	}
	return append(cards, domain.ContactCard{Name: contact.GetDisplayName(), VCard: contact.GetVcard()})
}

func receivedPoll(message *waE2E.Message) *domain.Poll {
	for _, poll := range []*waE2E.PollCreationMessage{
		message.GetPollCreationMessage(), message.GetPollCreationMessageV2(), message.GetPollCreationMessageV3(),
		message.GetPollCreationMessageV4().GetMessage().GetPollCreationMessage(),
		message.GetPollCreationMessageV5(), message.GetPollCreationMessageV6(),
	} {
		if poll != nil {
			options := make([]string, 0, len(poll.GetOptions()))
			for _, option := range poll.GetOptions() {
				options = append(options, option.GetOptionName())
			}
			return &domain.Poll{Question: poll.GetName(), Options: options, MaxSelections: poll.GetSelectableOptionsCount()}
		}
	}
	return nil
}

func receivedPollVote(update *waE2E.PollUpdateMessage, vote *waE2E.PollVoteMessage, timestampMS int64) *domain.PollVote {
	hashes := make([]string, 0, len(vote.GetSelectedOptions()))
	for _, option := range vote.GetSelectedOptions() {
		hashes = append(hashes, hex.EncodeToString(option))
	}
	if update.GetSenderTimestampMS() != 0 {
		timestampMS = update.GetSenderTimestampMS()
	}
	return &domain.PollVote{PollID: update.GetPollCreationMessageKey().GetID(), OptionHashes: hashes, TimestampMS: timestampMS}
}
