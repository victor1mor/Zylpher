package engine

import (
	"errors"
	"strings"
	"testing"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

func TestSocialChannelBoundaries(t *testing.T) {
	for _, raw := range []string{"", "7", "7@lid", "7@g.us", "07@newsletter", "0@newsletter", "7:1@newsletter", "-7@newsletter", " 7@newsletter", "18446744073709551616@newsletter"} {
		if _, err := ParseChannelJID(raw); !errors.Is(err, domain.ErrInvalidInput) {
			t.Fatalf("accepted channel %q", raw)
		}
	}
	id, err := ParseChannelJID("7@newsletter")
	if err != nil {
		t.Fatal(err)
	}
	meta := &types.NewsletterMetadata{ID: id}
	meta.ThreadMeta.Name.Text = "Channel"
	meta.State.Type = types.NewsletterStateActive
	for _, role := range []types.NewsletterRole{"", types.NewsletterRoleGuest, types.NewsletterRoleSubscriber, types.NewsletterRoleOwner, types.NewsletterRoleAdmin} {
		if role != "" {
			meta.ViewerMeta = &types.NewsletterViewerMetadata{Role: role}
		}
		channel, err := channelInfo(meta, id)
		if err != nil || channel.Name != "Channel" || canPublish(channel) != (role == types.NewsletterRoleOwner || role == types.NewsletterRoleAdmin) {
			t.Fatalf("invalid permission role=%q", role)
		}
	}
	meta.State.Type = types.NewsletterStateSuspended
	channel, err := channelInfo(meta, id)
	if err != nil || canPublish(channel) {
		t.Fatal("allowed inactive channel")
	}
	if _, err := channelInfo(meta, types.NewJID("8", types.NewsletterServer)); !errors.Is(err, domain.ErrRemoteFailure) {
		t.Fatal("accepted another channel")
	}
	if _, err := channelInfo(nil, id); !errors.Is(err, domain.ErrRemoteFailure) {
		t.Fatal("accepted missing role metadata")
	}
	if !errors.Is(channelError(whatsmeow.ErrIQForbidden), ErrChannelForbidden) {
		t.Fatal("permission was lost")
	}
	driver := social{}
	ctx := t.Context()
	if _, err := driver.PreviewChannel(ctx, "https://example.invalid/channel/code"); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatal("accepted untrusted link")
	}
	if _, err := driver.CreateChannel(ctx, " ", ""); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatal("blank name accepted")
	}
	if _, err := driver.ChannelMessages(ctx, id, 101, 0, false); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatal("unbounded page")
	}
	if _, err := driver.PostChannel(ctx, id, "", "", true); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatal("revoke without id")
	}
	if _, err := driver.PostChannel(ctx, id, "", "", false); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatal("empty publication")
	}
}

func TestSocialCommunityBoundaries(t *testing.T) {
	parent := types.NewJID("8", types.GroupServer)
	lid := types.NewJID("9", types.HiddenUserServer)
	other := types.NewJID("10", types.HiddenUserServer)
	info := &types.GroupInfo{JID: parent, Participants: []types.GroupParticipant{{JID: lid}, {JID: other, IsAdmin: true}}}
	announcement := &types.GroupLinkTarget{JID: types.NewJID("10", types.GroupServer), GroupIsDefaultSub: types.GroupIsDefaultSub{IsDefaultSubGroup: true}}
	ordinary := &types.GroupLinkTarget{JID: types.NewJID("11", types.GroupServer)}
	if result, err := communityDetails(info, []*types.GroupLinkTarget{ordinary, announcement}); err != nil || len(result.Subgroups) != 2 || !result.Subgroups[1].Announcements {
		t.Fatal("announcement subgroup missing")
	}
	for _, bad := range [][]*types.GroupLinkTarget{{nil}, {{JID: parent}}, {ordinary, ordinary}, {announcement, {JID: ordinary.JID, GroupIsDefaultSub: announcement.GroupIsDefaultSub}}} {
		if _, err := communityDetails(info, bad); !errors.Is(err, domain.ErrRemoteFailure) {
			t.Fatal("accepted ambiguous subgroups")
		}
	}
	if communityAdmin(info, types.EmptyJID, lid) {
		t.Fatal("another admin or empty phone granted access")
	}
	info.Participants[0].IsSuperAdmin = true
	if !communityAdmin(info, types.EmptyJID, lid) {
		t.Fatal("missing superadmin role")
	}
	info.Participants = nil
	info.OwnerJID = lid
	if !communityAdmin(info, types.EmptyJID, lid) {
		t.Fatal("missing owner role")
	}
	driver := social{}
	if err := driver.SetCommunityLink(t.Context(), parent, parent, true); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatal("linked to self")
	}
	if _, err := driver.CreateCommunityGroup(t.Context(), parent, strings.Repeat("a", 26)); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatal("accepted oversized name")
	}
	pool := &WhatsAppPool{}
	if _, err := pool.Social(domain.Session{Name: "absent"}); !errors.Is(err, domain.ErrSessionNotWorking) {
		t.Fatal("created missing session")
	}
}
