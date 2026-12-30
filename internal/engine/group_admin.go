package engine

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"

	"github.com/victor1mor/Zylpher/internal/domain"
)

// GroupAdmin is scoped to a session. The caller holds BeginSend until the operation finishes.
type GroupAdmin interface {
	Rename(context.Context, types.JID, string) error
	SetDescription(context.Context, types.JID, string) error
	SetPhoto(context.Context, types.JID, []byte) error
	Permissions(context.Context, types.JID) (domain.GroupPermissions, error)
	SetPermission(context.Context, types.JID, string, bool) error
	Preview(context.Context, string) (domain.Group, error)
	Join(context.Context, string) (string, error)
	Leave(context.Context, types.JID) error
	Requests(context.Context, types.JID) ([]domain.GroupJoinRequest, error)
	Decide(context.Context, types.JID, types.JID, string) error
}

type groupAdmin struct{ client *whatsmeow.Client }

func (p *WhatsAppPool) GroupAdmin(session domain.Session) (GroupAdmin, error) {
	w := p.existing(session.Name)
	if w == nil {
		return nil, domain.ErrSessionNotWorking
	}
	return w.GroupAdmin(session)
}

func (w *WhatsApp) GroupAdmin(_ domain.Session) (GroupAdmin, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.loggingOut || w.client == nil || !w.client.IsConnected() || !w.client.IsLoggedIn() {
		return nil, domain.ErrSessionNotWorking
	}
	return groupAdmin{w.client}, nil
}

func groupAdminError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, whatsmeow.ErrInvalidImageFormat), errors.Is(err, whatsmeow.ErrInviteLinkInvalid):
		return domain.ErrInvalidInput
	case errors.Is(err, whatsmeow.ErrInviteLinkRevoked):
		return domain.ErrGroupNotFound
	}
	var iq *whatsmeow.IQError
	if errors.As(err, &iq) {
		switch iq.Code {
		case 401, 403:
			return domain.ErrGroupAdminForbidden
		case 404:
			return domain.ErrGroupNotFound
		case 409:
			return domain.ErrConflict
		}
	}
	return groupQueryError(err)
}

func (a groupAdmin) Rename(ctx context.Context, group types.JID, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 25 {
		return domain.ErrInvalidInput
	}
	return groupAdminError(a.client.SetGroupName(ctx, group, name))
}

func (a groupAdmin) SetDescription(ctx context.Context, group types.JID, description string) error {
	if utf8.RuneCountInString(description) > 2048 {
		return domain.ErrInvalidInput
	}
	return groupAdminError(a.client.SetGroupTopic(ctx, group, "", "", description))
}

func (a groupAdmin) SetPhoto(ctx context.Context, group types.JID, photo []byte) error {
	id, err := a.client.SetGroupPhoto(ctx, group, photo)
	if err == nil && id == "" {
		return domain.ErrRemoteFailure
	}
	return groupAdminError(err)
}

func (a groupAdmin) Permissions(ctx context.Context, group types.JID) (domain.GroupPermissions, error) {
	info, err := fetchGroupInfo(ctx, a.client, group)
	if err != nil {
		return domain.GroupPermissions{}, err
	}
	p := domain.GroupPermissions{
		OnlyAdminsCanEdit:    info.IsLocked,
		OnlyAdminsCanSend:    info.IsAnnounce,
		JoinApprovalRequired: info.IsJoinApprovalRequired,
	}
	if info.MemberAddMode == types.GroupMemberAddModeAdmin || info.MemberAddMode == types.GroupMemberAddModeAllMember {
		onlyAdmins := info.MemberAddMode == types.GroupMemberAddModeAdmin
		p.OnlyAdminsCanAdd = &onlyAdmins
	}
	return p, nil
}

func (a groupAdmin) SetPermission(ctx context.Context, group types.JID, permission string, enabled bool) error {
	switch permission {
	case "only_admins_can_edit":
		return groupAdminError(a.client.SetGroupLocked(ctx, group, enabled))
	case "only_admins_can_send":
		return groupAdminError(a.client.SetGroupAnnounce(ctx, group, enabled))
	case "join_approval_required":
		return groupAdminError(a.client.SetGroupJoinApprovalMode(ctx, group, enabled))
	case "only_admins_can_add":
		mode := types.GroupMemberAddModeAllMember
		if enabled {
			mode = types.GroupMemberAddModeAdmin
		}
		return groupAdminError(a.client.SetGroupMemberAddMode(ctx, group, mode))
	default:
		return domain.ErrInvalidInput
	}
}

var groupInviteLink = regexp.MustCompile(`^https://chat\.whatsapp\.com/[A-Za-z0-9_-]{1,128}$`)

func (a groupAdmin) Preview(ctx context.Context, link string) (domain.Group, error) {
	if !groupInviteLink.MatchString(link) {
		return domain.Group{}, domain.ErrInvalidInput
	}
	info, err := a.client.GetGroupInfoFromLink(ctx, link)
	if err != nil {
		return domain.Group{}, groupAdminError(err)
	}
	if info == nil || info.JID.Server != types.GroupServer || !validGroupID(info.JID.User) {
		return domain.Group{}, domain.ErrRemoteFailure
	}
	return domain.Group{JID: info.JID.String(), Name: info.Name}, nil
}

func (a groupAdmin) Join(ctx context.Context, link string) (string, error) {
	if !groupInviteLink.MatchString(link) {
		return "", domain.ErrInvalidInput
	}
	jid, err := a.client.JoinGroupWithLink(ctx, link)
	if err != nil {
		return "", groupAdminError(err)
	}
	if jid.Server != types.GroupServer || !validGroupID(jid.User) {
		return "", domain.ErrRemoteFailure
	}
	// The upstream also returns this JID when approval is pending.
	return jid.String(), nil
}

func (a groupAdmin) Leave(ctx context.Context, group types.JID) error {
	return groupAdminError(a.client.LeaveGroup(ctx, group))
}

func (a groupAdmin) Requests(ctx context.Context, group types.JID) ([]domain.GroupJoinRequest, error) {
	pending, err := a.client.GetGroupRequestParticipants(ctx, group)
	if err != nil {
		return nil, groupAdminError(err)
	}
	result := make([]domain.GroupJoinRequest, 0, len(pending))
	for _, request := range pending {
		participant, err := ParseIndividualChat(request.JID.String())
		if err != nil || request.RequestedAt.Unix() <= 0 {
			return nil, domain.ErrRemoteFailure
		}
		result = append(result, domain.GroupJoinRequest{JID: participant.String(), RequestedAt: request.RequestedAt.UTC()})
	}
	return result, nil
}

func (a groupAdmin) Decide(ctx context.Context, group, participant types.JID, decision string) error {
	action := whatsmeow.ParticipantRequestChange(decision)
	if action != whatsmeow.ParticipantChangeApprove && action != whatsmeow.ParticipantChangeReject {
		return domain.ErrInvalidInput
	}
	result, err := a.client.UpdateGroupRequestParticipants(ctx, group, []types.JID{participant}, action)
	_, err = groupParticipantChangeResult(participant, whatsmeow.ParticipantChange(action), result, err)
	return err
}
