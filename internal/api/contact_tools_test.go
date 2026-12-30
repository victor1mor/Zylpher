package api

import (
	"bytes"
	"context"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow/types"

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
}

func (c *contactTestTools) Details(_ context.Context, jid types.JID) (domain.ContactDetails, error) {
	return domain.ContactDetails{JID: jid.String(), FullName: "Example"}, nil
}
func (c *contactTestTools) Profile(_ context.Context, jid types.JID) (domain.ContactProfile, error) {
	if jid.IsEmpty() {
		jid = types.NewJID("321", types.HiddenUserServer)
	}
	return domain.ContactProfile{JID: jid.String(), About: c.about, PushName: c.name}, nil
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
		{"GET", "contacts/123@lid/profile", "", 200, "123@lid"},
		{"GET", "contacts/123@lid/avatar", "", 403, "contact_forbidden"},
		{"GET", "profile/avatar", "", 200, "photo"},
		{"GET", "profile/qr", "", 200, "privateExample"},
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
