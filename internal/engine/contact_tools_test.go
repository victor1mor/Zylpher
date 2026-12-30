package engine

import (
	"errors"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow"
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
