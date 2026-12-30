package engine

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

func TestSocialChannelMedia(t *testing.T) {
	server := newFakeServer(t)
	w := server.connect(t)
	waitUntil(t, "device working", w.client.IsLoggedIn)
	hidden := proto.String("private-marker")
	doc := &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{Caption: proto.String("sheet"), FileName: hidden}}
	timer := &waE2E.ContextInfo{Expiration: proto.Uint32(5)}
	expiringDoc := &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{Caption: hidden, ContextInfo: timer}}
	cases := []struct {
		msg                 *waE2E.Message
		kind, caption, text string
	}{
		{textMessage("notice"), "", "", "notice"},
		{&waE2E.Message{ImageMessage: &waE2E.ImageMessage{Caption: proto.String("photo"), URL: hidden, DirectPath: hidden, MediaKey: []byte("private-marker")}}, "image", "photo", ""},
		{&waE2E.Message{VideoMessage: &waE2E.VideoMessage{Caption: proto.String("movie")}}, "video", "movie", ""},
		{&waE2E.Message{AudioMessage: &waE2E.AudioMessage{URL: hidden}}, "audio", "", ""},
		{&waE2E.Message{StickerMessage: &waE2E.StickerMessage{URL: hidden}}, "sticker", "", ""},
		{doc, "document", "sheet", ""},
		{&waE2E.Message{DocumentWithCaptionMessage: &waE2E.FutureProofMessage{Message: doc}}, "document", "sheet", ""},
		{&waE2E.Message{ImageMessage: &waE2E.ImageMessage{ViewOnce: proto.Bool(true), Caption: hidden}}, "", "", ""},
		{&waE2E.Message{ViewOnceMessageV2: &waE2E.FutureProofMessage{Message: doc}}, "", "", ""},
		{&waE2E.Message{SpoilerMessage: &waE2E.FutureProofMessage{Message: doc}}, "", "", ""},
		{&waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: hidden, ViewOnce: proto.Bool(true)}}, "", "", ""},
		{&waE2E.Message{DocumentWithCaptionMessage: &waE2E.FutureProofMessage{Message: expiringDoc}}, "", "", ""},
		{&waE2E.Message{VideoMessage: &waE2E.VideoMessage{Caption: hidden, ContextInfo: timer}}, "", "", ""},
		{nil, "", "", ""},
	}
	var rows []waBinary.Node
	for i, tc := range cases {
		id := strconv.Itoa(i + 1)
		row := waBinary.Node{Tag: "message", Attrs: waBinary.Attrs{"server_id": id, "id": id, "type": "post", "t": "1"}}
		if tc.msg != nil {
			body, err := proto.Marshal(tc.msg)
			if err != nil {
				t.Fatal(err)
			}
			row.Content = []waBinary.Node{{Tag: "plaintext", Content: body}}
		}
		rows = append(rows, row)
	}
	server.set(func(s *fakeServer) {
		s.contactReply = func(iq waBinary.Node) waBinary.Node {
			page := waBinary.Node{Tag: "messages", Content: rows}
			if _, ok := iq.GetOptionalChildByTag("message_updates"); ok {
				return waBinary.Node{Tag: "message_updates", Content: []waBinary.Node{page}}
			}
			return page
		}
	})
	for _, updates := range []bool{false, true} {
		got, err := (social{w.client}).ChannelMessages(t.Context(), types.NewJID("7", types.NewsletterServer), 25, 0, updates)
		if err != nil || len(got) != len(cases) {
			t.Fatalf("channel updates=%v: count=%d err=%v", updates, len(got), err)
		}
		for i, tc := range cases {
			raw, err := json.Marshal(got[i])
			var fields map[string]any
			if err != nil || json.Unmarshal(raw, &fields) != nil || strings.Contains(string(raw), *hidden) {
				t.Fatalf("invalid or unsafe channel row %d", i)
			}
			for key := range fields {
				switch key {
				case "id", "server_id", "type", "timestamp", "views", "forwards", "reactions", "text", "caption", "media_kind":
				default:
					t.Fatalf("unexpected field %q in channel row %d", key, i)
				}
			}
			for name, want := range map[string]string{"media_kind": tc.kind, "caption": tc.caption, "text": tc.text, "type": "post"} {
				if value, present := fields[name]; present != (want != "") || present && value != want {
					t.Errorf("updates=%t row %d incorrect %s", updates, i, name)
				}
			}
		}
	}
}

func TestSocialCommunityAdminConfirmation(t *testing.T) {
	server := newFakeServer(t)
	w := server.connect(t)
	waitUntil(t, "device working", w.client.IsLoggedIn)
	server.set(func(s *fakeServer) {
		s.contactReply = func(waBinary.Node) waBinary.Node { return waBinary.Node{Tag: "sub_groups"} }
	})
	for _, own := range []bool{true, false} {
		attrs := waBinary.Attrs{"id": "8"}
		if own {
			attrs["creator"] = w.client.Store.GetJID().ToNonAD()
		}
		server.SetGroupReply(waBinary.Node{Tag: "group", Attrs: attrs, Content: []waBinary.Node{{Tag: "parent"}}})
		got, err := (social{w.client}).Community(t.Context(), types.NewJID("8", types.GroupServer))
		raw, marshalErr := json.Marshal(got)
		var row map[string]any
		if err != nil || marshalErr != nil || json.Unmarshal(raw, &row) != nil || row["admin_confirmed"] != own {
			t.Fatalf("incorrect community role, own=%t err=%v", own, err)
		}
	}
}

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
