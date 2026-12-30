package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
)

type Fake struct {
	mu             sync.Mutex
	next           int
	statuses       map[string]domain.SessionStatus
	groups         []domain.Group
	participants   map[string][]domain.GroupParticipant
	inviteVersions map[string]int
	contacts       map[string][]domain.Contact
}

func NewFake() *Fake {
	return &Fake{statuses: make(map[string]domain.SessionStatus)}
}

func (f *Fake) Connect(ctx context.Context, session domain.Session) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	f.statuses[session.Name] = domain.SessionWorking
	f.mu.Unlock()
	return nil
}

func (f *Fake) Disconnect(ctx context.Context, session domain.Session) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	f.statuses[session.Name] = domain.SessionStopped
	f.mu.Unlock()
	return nil
}

func (f *Fake) Logout(ctx context.Context, session domain.Session) error {
	return f.Disconnect(ctx, session)
}

// Linked is always true: the fake engine has no pairing step.
func (f *Fake) Linked(string) bool { return true }

func (f *Fake) Status(ctx context.Context, session domain.Session) (domain.SessionStatus, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	status, exists := f.statuses[session.Name]
	if !exists {
		return domain.SessionStopped, nil
	}
	return status, nil
}

func (f *Fake) QRCode(ctx context.Context, session domain.Session) (string, bool, error) {
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	return "", false, nil
}

func (f *Fake) DeleteCredentials(string) error { return nil }

// SetGroups defines the groups returned by ListGroups.
func (f *Fake) SetGroups(groups []domain.Group) {
	f.mu.Lock()
	f.groups = slices.Clone(groups)
	f.mu.Unlock()
}

func (f *Fake) ListGroups(ctx context.Context, _ domain.Session) ([]domain.Group, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.groups == nil {
		return []domain.Group{}, nil
	}
	return slices.Clone(f.groups), nil
}

func (f *Fake) GetGroup(ctx context.Context, session domain.Session, groupJID string) (domain.GroupDetails, error) {
	groups, err := f.ListGroups(ctx, session)
	if err != nil {
		return domain.GroupDetails{}, err
	}
	for _, group := range groups {
		if group.JID == groupJID {
			return domain.GroupDetails{Group: group}, nil
		}
	}
	return domain.GroupDetails{}, domain.ErrGroupNotFound
}

func (f *Fake) GetGroupInviteLink(ctx context.Context, _ domain.Session, groupJID string) (string, error) {
	return f.groupInviteLink(ctx, groupJID, false)
}

func (f *Fake) RevokeGroupInviteLink(ctx context.Context, _ domain.Session, groupJID string) (string, error) {
	return f.groupInviteLink(ctx, groupJID, true)
}

func (f *Fake) groupInviteLink(ctx context.Context, groupJID string, reset bool) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.ContainsFunc(f.groups, func(group domain.Group) bool { return group.JID == groupJID }) {
		return "", domain.ErrGroupNotFound
	}
	if reset {
		if f.inviteVersions == nil {
			f.inviteVersions = make(map[string]int)
		}
		f.inviteVersions[groupJID]++
	}
	const baseLink = "https://chat.whatsapp.com/synthetic-test-invite"
	if version := f.inviteVersions[groupJID]; version != 0 {
		return fmt.Sprintf("%s-%d", baseLink, version), nil
	}
	return baseLink, nil
}

func (f *Fake) SetGroupParticipants(groupJID string, participants []domain.GroupParticipant) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.participants == nil {
		f.participants = make(map[string][]domain.GroupParticipant)
	}
	f.participants[groupJID] = slices.Clone(participants)
}

func (f *Fake) ListGroupParticipants(ctx context.Context, _ domain.Session, groupJID string) ([]domain.GroupParticipant, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, group := range f.groups {
		if group.JID == groupJID {
			return append([]domain.GroupParticipant{}, f.participants[groupJID]...), nil
		}
	}
	return nil, domain.ErrGroupNotFound
}

func (f *Fake) SetGroupAdmin(ctx context.Context, _ domain.Session, groupJID, participantJID string, isAdmin bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.ContainsFunc(f.groups, func(group domain.Group) bool { return group.JID == groupJID }) {
		return domain.ErrGroupNotFound
	}
	members := f.participants[groupJID]
	for i := range members {
		if members[i].JID != participantJID {
			continue
		}
		if members[i].IsSuperAdmin && !isAdmin {
			return domain.ErrGroupAdminForbidden
		}
		members[i].IsAdmin = isAdmin
		return nil
	}
	return domain.ErrGroupParticipantNotFound
}

func (f *Fake) AddGroupParticipant(ctx context.Context, _ domain.Session, groupJID, participantJID string) (domain.GroupParticipantAddResult, error) {
	if err := f.setGroupMembership(ctx, groupJID, participantJID, true); err != nil {
		return domain.GroupParticipantAddResult{}, err
	}
	return domain.GroupParticipantAddResult{Status: domain.GroupParticipantAdded}, nil
}

func (f *Fake) RemoveGroupParticipant(ctx context.Context, _ domain.Session, groupJID, participantJID string) error {
	return f.setGroupMembership(ctx, groupJID, participantJID, false)
}

func (f *Fake) setGroupMembership(ctx context.Context, groupJID, participantJID string, add bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.ContainsFunc(f.groups, func(group domain.Group) bool { return group.JID == groupJID }) {
		return domain.ErrGroupNotFound
	}
	members := f.participants[groupJID]
	i := slices.IndexFunc(members, func(member domain.GroupParticipant) bool { return member.JID == participantJID })
	if add {
		if i >= 0 {
			return domain.ErrConflict
		}
		if f.participants == nil {
			f.participants = make(map[string][]domain.GroupParticipant)
		}
		f.participants[groupJID] = append(members, domain.GroupParticipant{JID: participantJID})
		return nil
	}
	if i < 0 {
		return domain.ErrGroupParticipantNotFound
	}
	f.participants[groupJID] = slices.Delete(members, i, i+1)
	return nil
}

func (f *Fake) CreateGroup(ctx context.Context, _ domain.Session, request domain.CreateGroupRequest) (domain.CreatedGroup, error) {
	if err := ctx.Err(); err != nil {
		return domain.CreatedGroup{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.next++
	group := domain.Group{JID: fmt.Sprintf("%d@g.us", f.next), Name: request.Name}
	f.groups = append(f.groups, group)
	if f.participants == nil {
		f.participants = make(map[string][]domain.GroupParticipant)
	}
	f.participants[group.JID] = []domain.GroupParticipant{{JID: request.Participant}}
	added := true
	return domain.CreatedGroup{Group: group, ParticipantAdded: &added}, nil
}

func (f *Fake) SetContacts(name string, contacts []domain.Contact) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.contacts == nil {
		f.contacts = make(map[string][]domain.Contact)
	}
	f.contacts[name] = slices.Clone(contacts)
}

func (f *Fake) ListContacts(ctx context.Context, session domain.Session) ([]domain.Contact, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]domain.Contact{}, f.contacts[session.Name]...), nil
}

func (f *Fake) ListChats(ctx context.Context, _ domain.Session) ([]domain.Chat, error) {
	return []domain.Chat{}, ctx.Err()
}

func (f *Fake) ListStatuses(ctx context.Context, _ domain.Session) ([]domain.StatusUpdate, error) {
	return []domain.StatusUpdate{}, ctx.Err()
}

func (f *Fake) GetStatusAudience(ctx context.Context, _ domain.Session) (domain.StatusAudience, error) {
	return domain.StatusAudience{Mode: "contacts"}, ctx.Err()
}

func (f *Fake) InteractWithStatus(context.Context, domain.Session, domain.StatusAction) error {
	return domain.ErrNotFound
}

func (f *Fake) PollTally(context.Context, domain.Session, string, string, *int64) (domain.PollTally, error) {
	return domain.PollTally{}, domain.ErrHistoryDisabled
}

func (f *Fake) ListTextHistory(context.Context, domain.Session, string, domain.TextHistoryPeriod, *domain.TextHistoryPosition) ([]domain.ReceivedText, *domain.TextHistoryPosition, error) {
	return nil, nil, domain.ErrHistoryDisabled
}

func (f *Fake) CheckNumber(ctx context.Context, _ domain.Session, _ string) (bool, error) {
	return false, ctx.Err()
}

func (f *Fake) ChangeChat(ctx context.Context, _ domain.Session, _ domain.ChatChange) error {
	return ctx.Err()
}

func (f *Fake) MarkRead(ctx context.Context, _ domain.Session, _, _, _ string) error {
	return ctx.Err()
}

func (f *Fake) SendChatPresence(ctx context.Context, _ domain.Session, _, _ string) error {
	return ctx.Err()
}

func (f *Fake) SetDisappearingTimer(ctx context.Context, _ domain.Session, _ string, _ uint32) error {
	return ctx.Err()
}

func (f *Fake) SetChatArchived(ctx context.Context, _ domain.Session, _ string, _ bool) error {
	return ctx.Err()
}

func (f *Fake) EditText(ctx context.Context, _ domain.Session, _, _, _ string) error {
	return ctx.Err()
}

func (f *Fake) RevokeMessage(ctx context.Context, _ domain.Session, _, _ string) error {
	return ctx.Err()
}

func (f *Fake) SendReaction(ctx context.Context, _ domain.Session, _ domain.ReactionRequest) error {
	return ctx.Err()
}

func (f *Fake) SendFormatted(ctx context.Context, session domain.Session, request domain.FormattedMessageRequest) (domain.MessageResult, error) {
	return f.SendText(ctx, session, domain.TextMessageRequest{To: request.To, Text: "formatted"})
}

func (f *Fake) SendAlbum(ctx context.Context, session domain.Session, to string, items []domain.MediaMessageRequest) (domain.AlbumResult, error) {
	parent, err := f.SendText(ctx, session, domain.TextMessageRequest{To: to, Text: "album"})
	if err != nil {
		return domain.AlbumResult{}, err
	}
	result := domain.AlbumResult{AlbumID: parent.ID, Status: "sent", Items: []domain.MessageResult{}}
	for _, item := range items {
		item.To = to
		sent, err := f.SendMedia(ctx, session, item)
		if err != nil {
			result.Status = "partial"
			break
		}
		result.Items = append(result.Items, sent)
	}
	return result, nil
}

func (f *Fake) SendMedia(ctx context.Context, session domain.Session, request domain.MediaMessageRequest) (domain.MessageResult, error) {
	if len(request.Data) == 0 || !request.Kind.Valid() {
		return domain.MessageResult{}, domain.ErrInvalidInput
	}
	return f.SendText(ctx, session, domain.TextMessageRequest{To: request.To, Text: string(request.Kind)})
}

func (f *Fake) SendText(ctx context.Context, session domain.Session, request domain.TextMessageRequest) (domain.MessageResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.MessageResult{}, err
	}
	if request.Owner != "" {
		return domain.MessageResult{}, domain.ErrConflict
	}
	if strings.TrimSpace(request.To) == "" || strings.TrimSpace(request.Text) == "" {
		return domain.MessageResult{}, domain.ErrInvalidInput
	}

	f.mu.Lock()
	f.next++
	id := fmt.Sprintf("fake-%s-%d", session.Name, f.next)
	f.mu.Unlock()

	// ponytail: fake engine only; replace behind Engine when a real WhatsApp driver exists.
	return domain.MessageResult{
		ID:        id,
		Session:   session.Name,
		To:        request.To,
		Status:    "sent",
		Timestamp: time.Now().UTC(),
	}, nil
}
