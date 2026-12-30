package engine

import (
	"context"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
)

// Social belongs to a connected session. Hold the manager's BeginSend
// reservation for the full operation, including any role checks.
type Social interface {
	Channels(context.Context) ([]domain.Channel, error)
	Channel(context.Context, types.JID) (domain.Channel, error)
	PreviewChannel(context.Context, string) (domain.Channel, error)
	CreateChannel(context.Context, string, string) (domain.Channel, error)
	SetChannelFollowing(context.Context, types.JID, bool) error
	SetChannelMute(context.Context, types.JID, bool) error
	ChannelMessages(context.Context, types.JID, int, int, bool) ([]domain.ChannelMessage, error)
	ReactChannel(context.Context, types.JID, int, string) error
	ViewChannel(context.Context, types.JID, int) error
	PostChannel(context.Context, types.JID, string, string, bool) (domain.ChannelPost, error)
	Communities(context.Context) ([]domain.Group, error)
	Community(context.Context, types.JID) (domain.Community, error)
	CreateCommunityGroup(context.Context, types.JID, string) (domain.Group, error)
	SetCommunityLink(context.Context, types.JID, types.JID, bool) error
}

type social struct{ client *whatsmeow.Client }

func (p *WhatsAppPool) Social(session domain.Session) (Social, error) {
	w := p.existing(session.Name)
	if w == nil {
		return nil, domain.ErrSessionNotWorking
	}
	return w.Social(session)
}

func (w *WhatsApp) Social(domain.Session) (Social, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.loggingOut || w.client == nil {
		return nil, domain.ErrSessionNotWorking
	}
	return social{w.client}, nil
}

var ErrChannelForbidden = errors.New("channel operation forbidden")

func ParseChannelJID(raw string) (types.JID, error) {
	user, server, _ := strings.Cut(raw, "@")
	n, err := strconv.ParseUint(user, 10, 64)
	if server != types.NewsletterServer || err != nil || n == 0 || user[0] == '0' {
		return types.EmptyJID, domain.ErrInvalidInput
	}
	return types.NewJID(user, server), nil
}

func channelError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, whatsmeow.ErrIQForbidden):
		return ErrChannelForbidden
	case errors.Is(err, whatsmeow.ErrIQNotFound):
		return domain.ErrNotFound
	case errors.Is(err, whatsmeow.ErrNotConnected), errors.Is(err, whatsmeow.ErrNotLoggedIn):
		return domain.ErrSessionNotWorking
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, whatsmeow.ErrIQTimedOut):
		return domain.ErrSendTimedOut
	default:
		return domain.ErrRemoteFailure
	}
}

func channelInfo(info *types.NewsletterMetadata, expected types.JID) (domain.Channel, error) {
	if info == nil || !expected.IsEmpty() && info.ID != expected {
		return domain.Channel{}, domain.ErrRemoteFailure
	}
	if jid, err := ParseChannelJID(info.ID.String()); err != nil || jid != info.ID {
		return domain.Channel{}, domain.ErrRemoteFailure
	}
	m := info.ThreadMeta
	result := domain.Channel{JID: info.ID.String(), Name: m.Name.Text, Description: m.Description.Text, Subscribers: m.SubscriberCount, Verified: m.VerificationState == types.NewsletterVerificationStateVerified, State: string(info.State.Type)}
	if info.ViewerMeta != nil {
		result.Role = string(info.ViewerMeta.Role)
		result.Mute = string(info.ViewerMeta.Mute)
	}
	return result, nil
}

func (s social) Channels(ctx context.Context) ([]domain.Channel, error) {
	joined, err := s.client.GetSubscribedNewsletters(ctx)
	if err != nil {
		return nil, channelError(err)
	}
	result := make([]domain.Channel, 0, len(joined))
	for _, info := range joined {
		channel, err := channelInfo(info, types.EmptyJID)
		if err != nil {
			return nil, err
		}
		result = append(result, channel)
	}
	return result, nil
}

func (s social) Channel(ctx context.Context, jid types.JID) (domain.Channel, error) {
	info, err := s.client.GetNewsletterInfo(ctx, jid)
	if err != nil {
		return domain.Channel{}, channelError(err)
	}
	return channelInfo(info, jid)
}

var channelInvite = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func (s social) PreviewChannel(ctx context.Context, key string) (domain.Channel, error) {
	key = strings.TrimPrefix(key, "https://whatsapp.com/channel/")
	if !channelInvite.MatchString(key) {
		return domain.Channel{}, domain.ErrInvalidInput
	}
	info, err := s.client.GetNewsletterInfoWithInvite(ctx, key)
	if err != nil {
		return domain.Channel{}, channelError(err)
	}
	return channelInfo(info, types.EmptyJID)
}

func (s social) CreateChannel(ctx context.Context, name, description string) (domain.Channel, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 100 || utf8.RuneCountInString(description) > 2048 {
		return domain.Channel{}, domain.ErrInvalidInput
	}
	info, err := s.client.CreateNewsletter(ctx, whatsmeow.CreateNewsletterParams{Name: name, Description: description})
	if err != nil {
		return domain.Channel{}, channelError(err)
	}
	return channelInfo(info, types.EmptyJID)
}

func (s social) SetChannelFollowing(ctx context.Context, jid types.JID, follow bool) error {
	if follow {
		return channelError(s.client.FollowNewsletter(ctx, jid))
	}
	info, err := s.Channel(ctx, jid)
	if err != nil {
		return err
	}
	if info.Role != string(types.NewsletterRoleSubscriber) {
		return ErrChannelForbidden
	}
	return channelError(s.client.UnfollowNewsletter(ctx, jid))
}

func (s social) SetChannelMute(ctx context.Context, jid types.JID, mute bool) error {
	return channelError(s.client.NewsletterToggleMute(ctx, jid, mute))
}

func (s social) ChannelMessages(ctx context.Context, jid types.JID, count, cursor int, updates bool) ([]domain.ChannelMessage, error) {
	if count < 1 || count > 100 || cursor < 0 {
		return nil, domain.ErrInvalidInput
	}
	var rows []*types.NewsletterMessage
	var err error
	if updates {
		rows, err = s.client.GetNewsletterMessageUpdates(ctx, jid, &whatsmeow.GetNewsletterUpdatesParams{Count: count, After: cursor})
	} else {
		rows, err = s.client.GetNewsletterMessages(ctx, jid, &whatsmeow.GetNewsletterMessagesParams{Count: count, Before: cursor})
	}
	if err != nil {
		return nil, channelError(err)
	}
	result := make([]domain.ChannelMessage, 0, len(rows))
	for _, row := range rows {
		if row == nil || row.MessageServerID <= 0 {
			return nil, domain.ErrRemoteFailure
		}
		item := domain.ChannelMessage{ID: row.MessageID, ServerID: row.MessageServerID, Timestamp: row.Timestamp.UTC(), Type: row.Type, Views: row.ViewsCount, Forwards: row.ForwardsCount, Reactions: []domain.ChannelReactionCount{}}
		item.Text, item.MediaKind, item.Caption = channelContent(row.Message)
		for _, emoji := range slices.Sorted(maps.Keys(row.ReactionCounts)) {
			item.Reactions = append(item.Reactions, domain.ChannelReactionCount{Emoji: emoji, Count: row.ReactionCounts[emoji]})
		}
		result = append(result, item)
	}
	return result, nil
}

// Only expose visible text and captions. Never follow download references or quoted messages.
func channelContent(msg *waE2E.Message) (string, domain.MediaKind, string) {
	if protectedMessage(msg) || msg.GetSpoilerMessage() != nil {
		return "", "", ""
	}
	if wrapper := msg.GetDocumentWithCaptionMessage(); wrapper != nil {
		doc := wrapper.GetMessage()
		if protectedMessage(doc) || doc.GetSpoilerMessage() != nil || doc.GetDocumentMessage() == nil {
			return "", "", ""
		}
		return "", domain.MediaDocument, doc.GetDocumentMessage().GetCaption()
	}
	if part, ok := mediaPart(msg); ok {
		return "", part.info.Kind, part.caption
	}
	return receivedTextBody(msg), "", ""
}

func (s social) ReactChannel(ctx context.Context, jid types.JID, id int, emoji string) error {
	if id <= 0 || len(emoji) > 64 {
		return domain.ErrInvalidInput
	}
	return channelError(s.client.NewsletterSendReaction(ctx, jid, id, emoji, ""))
}

func (s social) ViewChannel(ctx context.Context, jid types.JID, id int) error {
	if id <= 0 {
		return domain.ErrInvalidInput
	}
	return channelError(s.client.NewsletterMarkViewed(ctx, jid, []types.MessageServerID{id}))
}

func canPublish(channel domain.Channel) bool {
	return channel.State == string(types.NewsletterStateActive) && (channel.Role == string(types.NewsletterRoleOwner) || channel.Role == string(types.NewsletterRoleAdmin))
}

func (s social) PostChannel(ctx context.Context, jid types.JID, id, text string, revoke bool) (domain.ChannelPost, error) {
	var empty domain.ChannelPost
	if revoke && (id == "" || text != "") || !revoke && strings.TrimSpace(text) == "" {
		return empty, domain.ErrInvalidInput
	}
	info, err := s.Channel(ctx, jid)
	if err != nil {
		return empty, err
	}
	if !canPublish(info) {
		return empty, ErrChannelForbidden
	}
	msg := &waE2E.Message{Conversation: &text}
	if revoke {
		msg = s.client.BuildRevoke(jid, types.EmptyJID, id)
	} else if id != "" {
		msg = s.client.BuildEdit(jid, id, msg)
	}
	sent, err := s.client.SendMessage(ctx, jid, msg)
	if err != nil {
		return empty, channelError(err)
	}
	if sent.ID == "" || id != "" && sent.ID != id {
		return empty, domain.ErrRemoteFailure
	}
	return domain.ChannelPost{ID: sent.ID, ServerID: sent.ServerID}, nil
}
