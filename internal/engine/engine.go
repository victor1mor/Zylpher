package engine

import (
	"context"
	"errors"

	"github.com/victor1mor/Zylpher/internal/domain"
)

// ErrCannotReconnect marks a Connect failure that trying again will not fix, such as an unlinked device.
var ErrCannotReconnect = errors.New("session cannot reconnect on its own")

type Engine interface {
	// Connect gives up when ctx is canceled. An open connection does not depend on ctx.
	Connect(ctx context.Context, session domain.Session) error
	Disconnect(ctx context.Context, session domain.Session) error
	Logout(ctx context.Context, session domain.Session) error
	DeleteCredentials(name string) error
	Status(ctx context.Context, session domain.Session) (domain.SessionStatus, error)
	// Linked reports whether the engine holds a connection, up or down, for a paired device.
	Linked(name string) bool
	QRCode(ctx context.Context, session domain.Session) (string, bool, error)
	SendText(ctx context.Context, session domain.Session, request domain.TextMessageRequest) (domain.MessageResult, error)
	EditText(ctx context.Context, session domain.Session, chat, id, text string) error
	RevokeMessage(ctx context.Context, session domain.Session, chat, id string) error
	SendReaction(ctx context.Context, session domain.Session, request domain.ReactionRequest) error
	SendFormatted(ctx context.Context, session domain.Session, request domain.FormattedMessageRequest) (domain.MessageResult, error)
	PollTally(ctx context.Context, session domain.Session, chat, id string, closeAtMS *int64) (domain.PollTally, error)
	SendMedia(ctx context.Context, session domain.Session, request domain.MediaMessageRequest) (domain.MessageResult, error)
	SendAlbum(ctx context.Context, session domain.Session, to string, items []domain.MediaMessageRequest) (domain.AlbumResult, error)
	ListGroups(ctx context.Context, session domain.Session) ([]domain.Group, error)
	GetGroup(ctx context.Context, session domain.Session, groupJID string) (domain.GroupDetails, error)
	GetGroupInviteLink(ctx context.Context, session domain.Session, groupJID string) (string, error)
	RevokeGroupInviteLink(ctx context.Context, session domain.Session, groupJID string) (string, error)
	ListGroupParticipants(ctx context.Context, session domain.Session, groupJID string) ([]domain.GroupParticipant, error)
	SetGroupAdmin(ctx context.Context, session domain.Session, groupJID, participantJID string, isAdmin bool) error
	AddGroupParticipant(ctx context.Context, session domain.Session, groupJID, participantJID string) (domain.GroupParticipantAddResult, error)
	RemoveGroupParticipant(ctx context.Context, session domain.Session, groupJID, participantJID string) error
	CreateGroup(ctx context.Context, session domain.Session, request domain.CreateGroupRequest) (domain.CreatedGroup, error)
	ListContacts(ctx context.Context, session domain.Session) ([]domain.Contact, error)
	ListChats(ctx context.Context, session domain.Session) ([]domain.Chat, error)
	ListStatuses(ctx context.Context, session domain.Session) ([]domain.StatusUpdate, error)
	GetStatusAudience(ctx context.Context, session domain.Session) (domain.StatusAudience, error)
	InteractWithStatus(ctx context.Context, session domain.Session, request domain.StatusAction) error
	ListTextHistory(ctx context.Context, session domain.Session, chat string, period domain.TextHistoryPeriod, after *domain.TextHistoryPosition) ([]domain.ReceivedText, *domain.TextHistoryPosition, error)
	CheckNumber(ctx context.Context, session domain.Session, phone string) (bool, error)
	ChangeChat(context.Context, domain.Session, domain.ChatChange) error
	MarkRead(ctx context.Context, session domain.Session, chat, id, sender string) error
	SendChatPresence(ctx context.Context, session domain.Session, chat, state string) error
	SetChatArchived(ctx context.Context, session domain.Session, chat string, archived bool) error
	SetDisappearingTimer(ctx context.Context, session domain.Session, chat string, seconds uint32) error
}

type StatusHandler func(ctx context.Context, name string, status domain.SessionStatus)
