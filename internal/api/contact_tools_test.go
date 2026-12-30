package api

import (
	"bytes"
	"context"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types"

	"github.com/victor1mor/Zylpher/client"
	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
)

func TestContactSearch(t *testing.T) {
	fake := engine.NewFake()
	fake.SetContacts("dir", []domain.Contact{{JID: "321@lid", Name: "Ação"}, {JID: "345@lid", Name: "Outros"}})
	fake.SetContacts("other", []domain.Contact{{JID: "987@lid", Name: "Ação"}})
	router := NewRouter(nil, nil, fake, nil)
	doJSON[domain.Session](t, router, "POST", "/sessions", `{"name":"dir"}`, 201)
	const search = "/sessions/dir/contacts/search"
	doJSON[domain.ErrorResponse](t, router, "POST", search, `{"query":"ação"}`, 409)
	doJSON[domain.Session](t, router, "POST", "/sessions/dir/start", "", 200)
	for _, query := range []string{`{"query":"  aÇÃO "}`, `{"query":"321"}`} {
		got := doJSON[[]domain.Contact](t, router, "POST", search, query, 200)
		if len(got) != 1 || got[0].JID != "321@lid" {
			t.Fatalf("wrong session or query match: %#v", got)
		}
	}
	for _, query := range []string{`{"query":""}`, `{"query":"x","limit":-1}`, `{"query":"x","limit":101}`, `{"query":"x","other":true}`} {
		doJSON[domain.ErrorResponse](t, router, "POST", search, query, 400)
	}
}

type contactTestProvider struct {
	*engine.Fake
	tools *contactTestTools
}

func (p contactTestProvider) ContactTools(session domain.Session) (engine.ContactTools, error) {
	if session.Name != "dir" {
		return nil, domain.ErrSessionNotWorking
	}
	return p.tools, nil
}

type contactTestTools struct {
	name, about string
	seconds     int
	changes     int
}

func (c *contactTestTools) Details(_ context.Context, jid types.JID) (domain.ContactDetails, error) {
	return domain.ContactDetails{JID: jid.String(), FullName: "Example"}, nil
}
func (c *contactTestTools) Blocked(_ context.Context, jid types.JID) (bool, error) {
	return jid.String() == "123@lid", nil
}
func (c *contactTestTools) RevokeQR(context.Context) (string, error) {
	c.changes++
	return "https://wa.me/qr/newExample", nil
}
func (c *contactTestTools) SetPrivacy(_ context.Context, field, value string) error {
	c.changes++
	if field != "read_receipts" || value != "none" {
		return domain.ErrInvalidInput
	}
	return nil
}
func (c *contactTestTools) Profile(_ context.Context, jid types.JID) (domain.ContactProfile, error) {
	if jid.IsEmpty() {
		jid = types.NewJID("321", types.HiddenUserServer)
	}
	return domain.ContactProfile{JID: jid.String(), About: c.about, PushName: c.name}, nil
}
func (c *contactTestTools) BusinessProfile(_ context.Context, jid types.JID) (domain.BusinessProfile, error) {
	if jid.IsEmpty() {
		return domain.BusinessProfile{JID: "456@lid", Address: "selfExample"}, nil
	}
	return domain.BusinessProfile{JID: jid.String()}, nil
}
func (c *contactTestTools) ResolveBusinessLink(_ context.Context, link string) (domain.BusinessLink, error) {
	if link != "https://wa.me/message/privateExample" {
		return domain.BusinessLink{}, domain.ErrInvalidInput
	}
	return domain.BusinessLink{JID: "123@lid", Draft: "draftExample"}, nil
}
func (c *contactTestTools) Avatar(_ context.Context, jid types.JID) (domain.ContactAvatar, error) {
	if !jid.IsEmpty() {
		return domain.ContactAvatar{}, engine.ErrContactForbidden
	}
	return domain.ContactAvatar{ID: "photo", URL: "https://cdn.whatsapp.net/photo"}, nil
}
func (c *contactTestTools) QR(context.Context) (string, error) {
	return "https://wa.me/qr/privateExample", nil
}
func (c *contactTestTools) ResolveQR(_ context.Context, link string) (domain.Contact, error) {
	if link != "https://wa.me/qr/privateExample" {
		return domain.Contact{}, domain.ErrRemoteFailure
	}
	return domain.Contact{JID: "123@lid", Name: "Example"}, nil
}
func (c *contactTestTools) Privacy(context.Context) (domain.ContactPrivacy, error) {
	return domain.ContactPrivacy{ReadReceipts: "none"}, nil
}
func (c *contactTestTools) SetName(_ context.Context, name string) error { c.name = name; return nil }
func (c *contactTestTools) SetAbout(_ context.Context, text string, seconds int) error {
	c.about = text
	c.seconds = seconds
	return nil
}

func TestContactToolsHTTP(t *testing.T) {
	var logs bytes.Buffer
	provider := contactTestProvider{engine.NewFake(), &contactTestTools{}}
	router := NewRouter(slog.New(slog.NewTextHandler(&logs, nil)), nil, provider, nil)
	doJSON[domain.Session](t, router, "POST", "/sessions", `{"name":"dir"}`, 201)
	doJSON[domain.Session](t, router, "POST", "/sessions/dir/start", "", 200)
	for _, tc := range []struct {
		method, path, body string
		status             int
		expected           string
	}{
		{"GET", "contacts/123@lid", "", 200, "Example"},
		{"GET", "contacts/123@g.us", "", 400, "invalid_input"},
		{"GET", "contacts/123@g.us/blocked", "", 400, "invalid_input"},
		{"GET", "contacts/123@lid/blocked", "", 200, `{"blocked":true}`},
		{"GET", "contacts/321@lid/blocked", "", 200, `{"blocked":false}`},
		{"GET", "contacts/123@lid/profile", "", 200, "123@lid"},
		{"GET", "contacts/123@lid/business", "", 200, "123@lid"},
		{"GET", "contacts/123@g.us/business", "", 400, "invalid_input"},
		{"GET", "profile/business", "", 200, "selfExample"},
		{"POST", "contacts/business/resolve", `{"link":"https://wa.me/message/privateExample"}`, 200, "draftExample"},
		{"POST", "contacts/business/resolve", `{"link":"secretExample","to":"other"}`, 400, "invalid_input"},
		{"GET", "contacts/123@lid/avatar", "", 403, "contact_forbidden"},
		{"GET", "profile/avatar", "", 200, "photo"},
		{"GET", "profile/qr", "", 200, "privateExample"},
		{"POST", "profile/qr/revoke", "", 400, "invalid_input"},
		{"PATCH", "privacy", `{"setting":"read_receipts","value":"none"}`, 400, "invalid_input"},
		{"POST", "contacts/qr/resolve", `{"link":"https://wa.me/qr/privateExample"}`, 200, "123@lid"},
		{"POST", "contacts/qr/resolve", `{"link":"secretExample"}`, 502, "remote_failure"},
		{"GET", "privacy", "", 200, `"read_receipts":"none"`},
		{"PATCH", "profile/name", `{"name":"privateName"}`, 204, ""},
		{"PATCH", "profile/about", `{"text":"privateAbout","duration_seconds":86400}`, 204, ""},
		{"GET", "profile", "", 200, "privateAbout"},
		{"PATCH", "profile/name", `{"name":"other","jid":"123@lid"}`, 400, "invalid_input"},
	} {
		req := httptest.NewRequest(tc.method, "/sessions/dir/"+tc.path, strings.NewReader(tc.body))
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != tc.status || !strings.Contains(res.Body.String(), tc.expected) || (tc.status < 300 && res.Header().Get("Cache-Control") != "no-store") {
			t.Fatalf("%s %s got %d %s", tc.method, tc.path, res.Code, res.Body)
		}
	}
	if provider.tools.name != "privateName" || provider.tools.seconds != 86400 || strings.Contains(logs.String(), "secretExample") || strings.Contains(logs.String(), "private") {
		t.Fatal("profile update or privacy mismatch")
	}
}

func TestContactPrivacyCondition(t *testing.T) {
	provider := contactTestProvider{engine.NewFake(), &contactTestTools{}}
	router := NewRouter(nil, nil, provider, nil)
	doJSON[domain.Session](t, router, "POST", "/sessions", `{"name":"dir"}`, 201)
	active := doJSON[domain.Session](t, router, "POST", "/sessions/dir/start", "", 200)
	server := httptest.NewServer(RequireAPIKey(router, "key"))
	defer server.Close()
	sdk, err := client.New(server.URL, "key", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if profile, err := sdk.GetContactBusinessProfile(ctx, "dir", "123@lid"); err != nil || profile.Jid != "123@lid" {
		t.Fatalf("contact business profile: %v", err)
	}
	if profile, err := sdk.GetBusinessProfile(ctx, "dir"); err != nil || profile.Address == nil || *profile.Address != "selfExample" {
		t.Fatalf("own business profile: %v", err)
	}
	link, err := sdk.ResolveBusinessLink(ctx, "dir", client.ResolveBusinessLinkRequest{Link: "https://wa.me/message/privateExample"})
	if err != nil || link.Draft == nil || *link.Draft != "draftExample" {
		t.Fatalf("business link: %v", err)
	}
	tag := `"` + active.UpdatedAt.Format(time.RFC3339Nano) + `"`
	const stale = `"2000-01-01T00:00:00Z"`
	change := client.SetPrivacySettingRequest{Setting: "read_receipts", Value: "none"}
	_, err = sdk.SetPrivacySetting(ctx, "dir", stale, change)
	requireClientError(t, err, 412, "session_changed")
	_, err = sdk.RevokeContactQR(ctx, "dir", stale)
	requireClientError(t, err, 412, "session_changed")
	if provider.tools.changes != 0 {
		t.Fatal("stale session reached the provider")
	}
	if got, err := sdk.SetPrivacySetting(ctx, "dir", tag, change); err != nil || got.Setting != change.Setting || got.Value != change.Value {
		t.Fatalf("privacy=%+v err=%v", got, err)
	}
	if got, err := sdk.RevokeContactQR(ctx, "dir", tag); err != nil || got.Link != "https://wa.me/qr/newExample" || provider.tools.changes != 2 {
		t.Fatalf("QR rotation failed: %v", err)
	}
}
