package engine

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

func (s social) Communities(ctx context.Context) ([]domain.Group, error) {
	list, err := s.client.GetJoinedGroups(ctx)
	if err != nil {
		return nil, groupQueryError(err)
	}
	parents := make([]*types.GroupInfo, 0)
	for _, info := range list {
		if info != nil && info.IsParent {
			parents = append(parents, info)
		}
	}
	return joinedGroups(parents), nil
}

func (s social) Community(ctx context.Context, parent types.JID) (domain.Community, error) {
	var empty domain.Community
	info, err := fetchGroupInfo(ctx, s.client, parent)
	if err != nil {
		return empty, err
	}
	if !info.IsParent {
		return empty, domain.ErrGroupNotFound
	}
	links, err := s.client.GetSubGroups(ctx, parent)
	if err != nil {
		return empty, groupQueryError(err)
	}
	details, err := communityDetails(info, links)
	if err == nil {
		details.AdminConfirmed = s.confirmedAdmin(info)
	}
	return details, err
}

func communityDetails(info *types.GroupInfo, links []*types.GroupLinkTarget) (domain.Community, error) {
	var empty domain.Community
	parent := info.JID
	result := domain.Community{Group: domain.Group{JID: parent.String(), Name: info.Name}, Description: info.Topic, Subgroups: []domain.CommunityGroup{}}
	announcements := false
	seen := map[types.JID]bool{parent: true}
	for _, child := range links {
		if child == nil || child.JID != types.NewJID(child.JID.User, types.GroupServer) || !validGroupID(child.JID.User) || seen[child.JID] || child.IsDefaultSubGroup && announcements {
			return empty, domain.ErrRemoteFailure
		}
		seen[child.JID] = true
		announcements = announcements || child.IsDefaultSubGroup
		result.Subgroups = append(result.Subgroups, domain.CommunityGroup{
			Group: domain.Group{JID: child.JID.String(), Name: child.Name}, Announcements: child.IsDefaultSubGroup,
		})
	}
	return result, nil
}

func communityAdmin(info *types.GroupInfo, phone, lid types.JID) bool {
	own := func(jid types.JID) bool { return !jid.IsEmpty() && (jid.ToNonAD() == phone || jid.ToNonAD() == lid) }
	if own(info.OwnerJID) || own(info.OwnerPN) {
		return true
	}
	for _, member := range info.Participants {
		if (member.IsAdmin || member.IsSuperAdmin) && (own(member.JID) || own(member.PhoneNumber) || own(member.LID)) {
			return true
		}
	}
	return false
}

func (s social) confirmedAdmin(info *types.GroupInfo) bool {
	return communityAdmin(info, s.client.Store.GetJID().ToNonAD(), s.client.Store.GetLID().ToNonAD())
}

func (s social) managedGroup(ctx context.Context, jid types.JID, parent bool) (*types.GroupInfo, error) {
	info, err := fetchGroupInfo(ctx, s.client, jid)
	if err != nil {
		return nil, err
	}
	if info.IsParent != parent || info.IsDefaultSubGroup {
		return nil, domain.ErrConflict
	}
	if !s.confirmedAdmin(info) {
		return nil, domain.ErrGroupAdminForbidden
	}
	return info, nil
}

func (s social) CreateCommunityGroup(ctx context.Context, parent types.JID, name string) (domain.Group, error) {
	var empty domain.Group
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 25 {
		return empty, domain.ErrInvalidInput
	}
	req := whatsmeow.ReqCreateGroup{Name: name, MemberAddMode: types.GroupMemberAddModeAdmin, MemberShareGroupHistoryMode: types.GroupMemberShareGroupHistoryModeAdmin}
	if parent.IsEmpty() {
		req.IsParent = true
	} else {
		if _, err := s.managedGroup(ctx, parent, true); err != nil {
			return empty, err
		}
		req.LinkedParentJID = parent
	}
	info, err := s.client.CreateGroup(ctx, req)
	if err != nil {
		return empty, groupAdminError(err)
	}
	if info == nil || info.JID.Server != types.GroupServer || !validGroupID(info.JID.User) || info.IsParent != req.IsParent ||
		info.IsDefaultSubGroup || info.LinkedParentJID != parent || info.JID == parent {
		return empty, domain.ErrRemoteFailure
	}
	return domain.Group{JID: info.JID.String(), Name: info.Name}, nil
}

func (s social) SetCommunityLink(ctx context.Context, parent, child types.JID, link bool) error {
	if parent == child || parent.IsEmpty() || child.IsEmpty() {
		return domain.ErrInvalidInput
	}
	root, err := s.managedGroup(ctx, parent, true)
	if err != nil {
		return err
	}
	info, err := s.managedGroup(ctx, child, false)
	if err != nil {
		return err
	}
	if link {
		if !info.LinkedParentJID.IsEmpty() {
			return domain.ErrConflict
		}
		return groupAdminError(s.client.LinkGroup(ctx, parent, child))
	}
	if info.LinkedParentJID != parent {
		return domain.ErrConflict
	}
	// Verify the association from both sides before removing it. If the
	// parent doesn't identify its announcements group, don't guess.
	links, err := s.client.GetSubGroups(ctx, parent)
	if err != nil {
		return groupQueryError(err)
	}
	details, err := communityDetails(root, links)
	if err != nil {
		return err
	}
	var target, announcements bool
	for _, group := range details.Subgroups {
		announcements = announcements || group.Announcements
		target = target || group.JID == child.String() && !group.Announcements
	}
	if !announcements || !target {
		return domain.ErrConflict
	}
	return groupAdminError(s.client.UnlinkGroup(ctx, parent, child))
}
