package engine

import (
	"errors"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/types"

	"github.com/victor1mor/Zylpher/internal/domain"
)

func TestContactTools(t *testing.T) {
	ctx := t.Context()
	server := newFakeServer(t)
	w := server.connect(t)
	waitUntil(t, "device working", w.client.IsLoggedIn)
	tools, err := w.ContactTools(domain.Session{Name: "default"})
	if err != nil {
		t.Fatal(err)
	}
	device := w.client.Store
	pn, lid := device.GetJID().ToNonAD(), device.GetLID().ToNonAD()
	if err := device.LIDs.PutLIDMapping(ctx, lid, pn); err != nil {
		t.Fatal(err)
	}
	if err := device.Contacts.PutContactName(ctx, pn, "Example", "Example"); err != nil {
		t.Fatal(err)
	}
	for _, jid := range []types.JID{lid, pn} {
		details, err := tools.Details(ctx, jid)
		if err != nil || details.JID != jid.String() || details.LID != lid.String() || details.PhoneJID != pn.String() || details.FullName != "Example" {
			t.Fatalf("bad name or mapping (%v)", err)
		}
	}
	unknown := types.NewJID("32", types.HiddenUserServer)
	if _, err := tools.Details(ctx, unknown); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown contact: %v", err)
	}
	second := server.newWhatsApp(t)
	other := contactTools{second.client, second.container}
	if _, err := other.Details(ctx, lid); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("contact leaked into another device: %v", err)
	}
	profile, err := tools.Profile(ctx, types.EmptyJID)
	if err != nil || profile.JID != pn.String() {
		t.Fatalf("wrong profile: %v", err)
	}
	if _, err := tools.Privacy(ctx); !errors.Is(err, domain.ErrRemoteFailure) {
		t.Fatalf("missing privacy settings must fail: %v", err)
	}
	if _, err := tools.QR(ctx); !errors.Is(err, domain.ErrRemoteFailure) {
		t.Fatalf("missing share code must fail: %v", err)
	}
	if _, err := tools.ResolveQR(ctx, "https://wa.me.invalid/qr/private"); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("untrusted QR: %v", err)
	}
	if _, err := tools.ResolveQR(ctx, "https://wa.me/qr/private"); !errors.Is(err, domain.ErrRemoteFailure) {
		t.Fatalf("unconfirmed QR: %v", err)
	}
	if err := tools.SetName(ctx, strings.Repeat("a", 26)); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("long name: %v", err)
	}
	if err := tools.SetName(ctx, "New"); !errors.Is(err, domain.ErrRemoteFailure) {
		t.Fatalf("unsynced name: %v", err)
	}
	if err := tools.SetAbout(ctx, "About", 0); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("missing duration: %v", err)
	}
	if err := tools.SetAbout(ctx, "About", 86400); !errors.Is(err, domain.ErrRemoteFailure) {
		t.Fatalf("unconfirmed about: %v", err)
	}
}

func TestContactAvatar(t *testing.T) {
	const good = "https://cdn.whatsapp.net/photo?example"
	photo, err := contactAvatar(&types.ProfilePictureInfo{ID: "x", URL: good, DirectPath: "secret"})
	if err != nil || photo != (domain.ContactAvatar{ID: "x", URL: good}) {
		t.Fatal("missing valid avatar")
	}
	for _, raw := range []string{"http://cdn.whatsapp.net/x", "https://cdn.whatsapp.net.invalid/x", "https://cdn.whatsapp.net@invalid.example/x", "file:///tmp/a", "https://invalid.example@cdn.whatsapp.net/x"} {
		if _, err := contactAvatar(&types.ProfilePictureInfo{ID: "x", URL: raw}); !errors.Is(err, domain.ErrRemoteFailure) {
			t.Fatal("invalid avatar URL accepted")
		}
	}
	if contactError(whatsmeow.ErrProfilePictureUnauthorized) != ErrContactForbidden || contactError(whatsmeow.ErrProfilePictureNotSet) != domain.ErrNotFound {
		t.Fatal("hidden and missing avatars must be distinguished")
	}
}

func TestContactControlsProtocol(t *testing.T) {
	ctx := t.Context()
	server := newFakeServer(t)
	w := server.connect(t)
	waitUntil(t, "device working", w.client.IsLoggedIn)
	tools, err := w.ContactTools(domain.Session{Name: "default"})
	if err != nil {
		t.Fatal(err)
	}
	peer := types.NewJID("2002", types.HiddenUserServer)
	other := types.NewJID("2003", types.HiddenUserServer)
	phone := types.NewJID("2004", types.DefaultUserServer)
	reply := func(setting, code string, accept bool, item waBinary.Node) {
		server.set(func(s *fakeServer) {
			s.contactReply = func(iq waBinary.Node) waBinary.Node {
				switch iq.Attrs["xmlns"] {
				case "blocklist":
					return waBinary.Node{Tag: "list", Content: []waBinary.Node{item}}
				case "privacy":
					if iq.Attrs["type"] == "set" {
						change := iq.GetChildByTag("privacy", "category")
						if change.Attrs["name"] != "readreceipts" || change.Attrs["value"] != "none" {
							t.Error("unexpected privacy write")
						}
						if accept {
							setting = "none"
						}
					}
					return waBinary.Node{Tag: "privacy", Content: []waBinary.Node{
						{Tag: "category", Attrs: waBinary.Attrs{"name": "readreceipts", "value": setting}},
						{Tag: "category", Attrs: waBinary.Attrs{"name": "profile", "value": "contact_blacklist"}},
					}}
				case "w:qr":
					qr := iq.GetChildByTag("qr")
					if qr.Attrs["action"] == "revoke" && accept {
						code = "newQR"
					}
					return waBinary.Node{Tag: "qr", Attrs: waBinary.Attrs{"code": code}}
				}
				return waBinary.Node{Tag: "other"}
			}
		})
	}
	reply("all", "oldQR", true, waBinary.Node{Tag: "item", Attrs: waBinary.Attrs{"jid": peer}})
	for jid, want := range map[types.JID]bool{peer: true, other: false} {
		if got, err := tools.Blocked(ctx, jid); err != nil || got != want {
			t.Fatalf("blocked=%v, want %v, err=%v", got, want, err)
		}
	}
	if _, err := tools.Blocked(ctx, phone); err != domain.ErrConflict {
		t.Fatalf("unmapped phone: %v", err)
	}
	if err := w.client.Store.LIDs.PutLIDMapping(ctx, peer, phone); err != nil {
		t.Fatal(err)
	}
	if got, err := tools.Blocked(ctx, phone); err != nil || !got {
		t.Fatalf("mapped contact: blocked=%v err=%v", got, err)
	}
	for _, attrs := range []waBinary.Attrs{
		{"jid": types.JID{User: peer.User, Server: peer.Server, Device: 1}},
		{"jid": other, "pn_jid": types.JID{User: phone.User, Server: phone.Server, Device: 1}},
	} {
		reply("all", "oldQR", true, waBinary.Node{Tag: "item", Attrs: attrs})
		if blocked, err := tools.Blocked(ctx, phone); err != domain.ErrRemoteFailure {
			t.Fatalf("non-canonical entry returned blocked=%v, err=%v", blocked, err)
		}
	}
	if link, err := tools.RevokeQR(ctx); err != nil || link != whatsmeow.ContactQRLinkPrefix+"newQR" {
		t.Fatalf("QR rotation: %v", err)
	}
	for field, value := range map[string]string{"profile": "contacts", "online": "match_last_seen"} {
		if err := tools.SetPrivacy(ctx, field, value); err != domain.ErrConflict {
			t.Fatalf("unsupported existing state for %s: %v", field, err)
		}
	}
	for field, value := range map[string]string{"status": "all", "read_receipts": "contacts", "last_seen": "contact_blacklist", "defense": "off"} {
		if err := tools.SetPrivacy(ctx, field, value); err != domain.ErrInvalidInput {
			t.Fatalf("invalid change %s: %v", field, err)
		}
	}
	if err := tools.SetPrivacy(ctx, "read_receipts", "none"); err != nil {
		t.Fatal(err)
	}
	reply("all", "sameQR", false, waBinary.Node{Tag: "item"})
	if _, err := tools.Blocked(ctx, peer); err != domain.ErrRemoteFailure {
		t.Fatalf("malformed blocklist: %v", err)
	}
	if _, err := tools.RevokeQR(ctx); err != domain.ErrRemoteFailure {
		t.Fatalf("unchanged contact QR: %v", err)
	}
	if err := tools.SetPrivacy(ctx, "read_receipts", "none"); err != domain.ErrRemoteFailure {
		t.Fatalf("unchanged privacy despite transport success: %v", err)
	}
}

func TestContactBusinessProtocol(t *testing.T) {
	ctx := t.Context()
	server := newFakeServer(t)
	w := server.connect(t)
	waitUntil(t, "device working", w.client.IsLoggedIn)
	tools, err := w.ContactTools(domain.Session{Name: "default"})
	if err != nil {
		t.Fatal(err)
	}
	peer := types.NewJID("2002", types.HiddenUserServer)
	self := w.client.Store.GetJID().ToNonAD()
	server.set(func(s *fakeServer) {
		s.contactReply = func(iq waBinary.Node) waBinary.Node {
			if iq.Attrs["xmlns"] == "w:qr" {
				code := iq.GetChildByTag("qr").Attrs["code"]
				target := peer
				if code == "bad" {
					target = types.NewJID("5", types.GroupServer)
				} else if code != "example" {
					t.Error("unexpected code")
				}
				return waBinary.Node{Tag: "qr", Attrs: waBinary.Attrs{"jid": target, "notify": "Example"}, Content: []waBinary.Node{
					{Tag: "message", Content: []byte("Draft")},
					{Tag: "business", Attrs: waBinary.Attrs{"verified_name": "Example Store"}},
				}}
			}
			requested := iq.GetChildByTag("business_profile", "profile").Attrs["jid"]
			if requested != self {
				requested = peer
			}
			return waBinary.Node{Tag: "business_profile", Content: []waBinary.Node{
				{Tag: "profile", Attrs: waBinary.Attrs{"jid": requested}, Content: []waBinary.Node{
					{Tag: "address", Content: []byte("Store")},
					{Tag: "email", Content: []byte("demo@example.invalid")},
					{Tag: "categories", Content: []waBinary.Node{{Tag: "category", Attrs: waBinary.Attrs{"id": "1"}, Content: []byte("Example")}}},
					{Tag: "business_hours", Attrs: waBinary.Attrs{"timezone": "UTC"}, Content: []waBinary.Node{
						{Tag: "business_hours_config", Attrs: waBinary.Attrs{"day_of_week": "mon", "mode": "specific_hours", "open_time": "0900", "close_time": "1700"}},
					}},
				}},
			}}
		}
	})
	for _, jid := range []types.JID{peer, types.EmptyJID} {
		want := jid
		if want.IsEmpty() {
			want = self
		}
		p, err := tools.BusinessProfile(ctx, jid)
		if err != nil || p.JID != want.String() || p.TimeZone != "UTC" || p.Address != "Store" || p.Email != "demo@example.invalid" || len(p.Hours) != 1 || p.Hours[0].Open != "0900" || len(p.Categories) != 1 || p.Categories[0].Name != "Example" {
			t.Fatalf("business profile: %+v %v", p, err)
		}
	}
	if _, err := tools.BusinessProfile(ctx, types.NewJID("2003", types.HiddenUserServer)); err != domain.ErrRemoteFailure {
		t.Fatalf("wrong account: %v", err)
	}
	for _, link := range []string{"http://wa.me/message/example", "https://wa.me/qr/example", "https://wa.me/message/example?to=other", "https://wa.me.evil.invalid/message/example"} {
		if _, err := tools.ResolveBusinessLink(ctx, link); err != domain.ErrInvalidInput {
			t.Fatalf("invalid link: %v", err)
		}
	}
	if _, err := tools.ResolveBusinessLink(ctx, "https://wa.me/message/bad"); err != domain.ErrRemoteFailure {
		t.Fatalf("group target: %v", err)
	}
	got, err := tools.ResolveBusinessLink(ctx, "https://wa.me/message/example")
	if err != nil || got.JID != peer.String() || got.Name != "Example" || got.Draft != "Draft" || got.VerifiedName != "Example Store" {
		t.Fatalf("resolve: %+v %v", got, err)
	}
}
