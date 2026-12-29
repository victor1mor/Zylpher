package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
	"github.com/victor1mor/Zylpher/internal/session"
	"github.com/victor1mor/Zylpher/internal/storage"
	"github.com/victor1mor/Zylpher/internal/webhook"
)

func TestHealth(t *testing.T) {
	router := newTestRouter()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusOK)
	}
	if contentType := res.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
		t.Fatalf("content type = %q, want application/json", contentType)
	}
	if body := strings.TrimSpace(res.Body.String()); body != `{"status":"ok"}` {
		t.Fatalf("body = %s, want %s", body, `{"status":"ok"}`)
	}
}

func TestSessionsFlow(t *testing.T) {
	router := newTestRouter()

	created := doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"default"}`, http.StatusCreated)
	if created.Name != "default" || created.Status != domain.SessionStopped {
		t.Fatalf("created session = %#v", created)
	}

	started := doJSON[domain.Session](t, router, http.MethodPost, "/sessions/default/start", "", http.StatusOK)
	if started.Status != domain.SessionWorking {
		t.Fatalf("started status = %s, want %s", started.Status, domain.SessionWorking)
	}

	stopped := doJSON[domain.Session](t, router, http.MethodPost, "/sessions/default/stop", "", http.StatusOK)
	if stopped.Status != domain.SessionStopped {
		t.Fatalf("stopped status = %s, want %s", stopped.Status, domain.SessionStopped)
	}

	got := doJSON[domain.Session](t, router, http.MethodGet, "/sessions/default", "", http.StatusOK)
	if got.Name != "default" || got.Status != domain.SessionStopped {
		t.Fatalf("session = %#v", got)
	}
	doJSON[domain.ErrorResponse](t, router, http.MethodGet, "/sessions/default/qr", "", http.StatusNotFound)

	sessions := doJSON[[]domain.Session](t, router, http.MethodGet, "/sessions", "", http.StatusOK)
	if len(sessions) != 1 || sessions[0].Name != "default" {
		t.Fatalf("sessions = %#v, want default", sessions)
	}
}

func TestStoppedSessionIgnoresStaleEngineStatus(t *testing.T) {
	for _, source := range []string{"status_poll", "late_event"} {
		t.Run(source, func(t *testing.T) {
			eng := staleStatusEngine{engine.NewFake()}
			store := storage.NewFileSessionStore(filepath.Join(t.TempDir(), "sessions.json"))
			manager, err := session.NewManagerWithStoreAndEngine(t.Context(), store, eng)
			if err != nil {
				t.Fatal(err)
			}
			router := NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), manager, eng, nil)
			doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"default"}`, http.StatusCreated)
			doJSON[domain.Session](t, router, http.MethodPost, "/sessions/default/start", "", http.StatusOK)
			stopped := doJSON[domain.Session](t, router, http.MethodPost, "/sessions/default/stop", "", http.StatusOK)
			if stopped.Status != domain.SessionStopped {
				t.Fatalf("stop status = %s, want STOPPED", stopped.Status)
			}

			if source == "late_event" {
				if err := manager.ApplyEngineStatus(t.Context(), "default", domain.SessionWorking); err != nil {
					t.Fatal(err)
				}
				sessions := doJSON[[]domain.Session](t, router, http.MethodGet, "/sessions", "", http.StatusOK)
				if len(sessions) != 1 || sessions[0].Status != domain.SessionStopped {
					t.Fatalf("sessions after late event = %#v, want one STOPPED session", sessions)
				}
			}

			got := doJSON[domain.Session](t, router, http.MethodGet, "/sessions/default", "", http.StatusOK)
			if got.Status != domain.SessionStopped || !got.UpdatedAt.Equal(stopped.UpdatedAt) {
				t.Fatalf("session after stop = %#v, want %#v", got, stopped)
			}
			repeatedStop := doJSON[domain.Session](t, router, http.MethodPost, "/sessions/default/stop", "", http.StatusOK)
			if repeatedStop.Status != domain.SessionStopped || !repeatedStop.UpdatedAt.Equal(stopped.UpdatedAt) {
				t.Fatalf("session after repeated stop = %#v, want %#v", repeatedStop, stopped)
			}
			persisted, err := store.Load(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if saved := persisted["default"]; saved.Status != domain.SessionStopped || !saved.UpdatedAt.Equal(stopped.UpdatedAt) {
				t.Fatalf("saved session = %#v, want %#v", saved, stopped)
			}

			restarted := doJSON[domain.Session](t, router, http.MethodPost, "/sessions/default/start", "", http.StatusOK)
			if restarted.Status != domain.SessionWorking {
				t.Fatalf("restart status = %s, want WORKING", restarted.Status)
			}
			if err := manager.ApplyEngineStatus(t.Context(), "default", domain.SessionStarting); err != nil {
				t.Fatal(err)
			}
			sessions := doJSON[[]domain.Session](t, router, http.MethodGet, "/sessions", "", http.StatusOK)
			if len(sessions) != 1 || sessions[0].Status != domain.SessionStarting {
				t.Fatalf("sessions after reconnect event = %#v, want one STARTING session", sessions)
			}
		})
	}
}

func TestLogoutSession(t *testing.T) {
	eng := &logoutTestEngine{Fake: engine.NewFake(), fail: true}
	store := storage.NewFileSessionStore(filepath.Join(t.TempDir(), "sessions.json"))
	manager, err := session.NewManagerWithStoreAndEngine(t.Context(), store, eng)
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(nil, manager, eng, nil)
	for _, name := range []string{"default", "other"} {
		doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"`+name+`"}`, http.StatusCreated)
		doJSON[domain.Session](t, router, http.MethodPost, "/sessions/"+name+"/start", "", http.StatusOK)
	}
	active := doJSON[domain.Session](t, router, http.MethodGet, "/sessions/default", "", http.StatusOK)
	other := doJSON[domain.Session](t, router, http.MethodGet, "/sessions/other", "", http.StatusOK)
	const target = "/sessions/default/logout"
	failed := doJSON[domain.ErrorResponse](t, router, http.MethodPost, target, "", http.StatusBadGateway)
	if failed.Error != "logout_failed" {
		t.Fatalf("logout failure = %+v", failed)
	}
	saved, err := store.Load(t.Context())
	if err != nil || saved["default"] != active {
		t.Fatalf("after failed logout: %v, %v", saved["default"], err)
	}

	eng.fail = false
	stopped := doJSON[domain.Session](t, router, http.MethodPost, target, "", http.StatusOK)
	if stopped.Status != domain.SessionStopped || stopped.CreatedAt != active.CreatedAt {
		t.Fatalf("logout session = %+v", stopped)
	}
	if repeated := doJSON[domain.Session](t, router, http.MethodPost, target, "", http.StatusOK); repeated != stopped {
		t.Fatalf("repeated logout changed session: %+v", repeated)
	}
	saved, err = store.Load(t.Context())
	if err != nil || saved["default"] != stopped || saved["other"] != other {
		t.Fatalf("after logout: %v, %v", saved, err)
	}
	if got := doJSON[domain.Session](t, router, http.MethodGet, "/sessions/other", "", http.StatusOK); got != other {
		t.Fatalf("other session changed: %+v", got)
	}
}

type logoutTestEngine struct {
	*engine.Fake
	fail bool
}

func (e *logoutTestEngine) Logout(ctx context.Context, session domain.Session) error {
	if e.fail {
		return domain.ErrLogoutFailed
	}
	return e.Fake.Logout(ctx, session)
}

type staleStatusEngine struct{ *engine.Fake }

// WhatsApp can retain its logged-in flag after the socket is disconnected.
func (staleStatusEngine) Disconnect(ctx context.Context, _ domain.Session) error {
	return ctx.Err()
}

func TestCreateSessionErrors(t *testing.T) {
	router := newTestRouter()

	doJSON[domain.ErrorResponse](t, router, http.MethodPost, "/sessions", `{`, http.StatusBadRequest)
	doJSON[domain.ErrorResponse](t, router, http.MethodPost, "/sessions", `{"name":" "}`, http.StatusBadRequest)
	doJSON[domain.ErrorResponse](t, router, http.MethodPost, "/sessions", `{"name":"bad name"}`, http.StatusBadRequest)
	doJSON[domain.ErrorResponse](t, router, http.MethodPost, "/sessions", `{"name":"large","padding":"`+strings.Repeat("a", maxBodyBytes)+`"}`, http.StatusBadRequest)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"default"}`, http.StatusCreated)
	doJSON[domain.ErrorResponse](t, router, http.MethodPost, "/sessions", `{"name":"default"}`, http.StatusConflict)
}

func TestStartMissingSession(t *testing.T) {
	router := newTestRouter()
	doJSON[domain.ErrorResponse](t, router, http.MethodPost, "/sessions/missing/start", "", http.StatusNotFound)
}

func TestSendTextFlow(t *testing.T) {
	router := newTestRouter()
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"default"}`, http.StatusCreated)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions/default/start", "", http.StatusOK)

	result := doJSON[domain.MessageResult](t, router, http.MethodPost, "/sessions/default/messages/text", `{"to":"+5511999999999","text":"oi"}`, http.StatusOK)
	if result.Session != "default" || result.To != "5511999999999" || result.Status != "sent" || result.ID == "" || result.Timestamp.IsZero() {
		t.Fatalf("message result = %#v", result)
	}

	group := doJSON[domain.MessageResult](t, router, http.MethodPost, "/sessions/default/messages/text", `{"to":" 120363012345678901@g.us ","text":"alerta"}`, http.StatusOK)
	if group.To != "120363012345678901@g.us" || group.Status != "sent" {
		t.Fatalf("group message result = %#v", group)
	}
}

func TestSendTextDispatchesWebhook(t *testing.T) {
	received := make(chan domain.WebhookEvent, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var event domain.WebhookEvent
		if err := json.NewDecoder(r.Body).Decode(&event); err != nil {
			t.Errorf("decode webhook: %v", err)
		}
		received <- event
	}))
	defer server.Close()

	router := NewRouter(
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		session.NewManager(),
		engine.NewFake(),
		webhook.NewDispatcher(server.URL, "test-secret", server.Client()),
	)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"default"}`, http.StatusCreated)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions/default/start", "", http.StatusOK)
	result := doJSON[domain.MessageResult](t, router, http.MethodPost, "/sessions/default/messages/text", `{"to":"5511999999999","text":"oi"}`, http.StatusOK)

	event := <-received
	if event.Event != "message.sent" || event.ID != result.ID || event.Session != "default" {
		t.Fatalf("webhook event = %#v", event)
	}
}

func TestSendTextFailureDoesNotDispatchWebhook(t *testing.T) {
	called := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called <- struct{}{}
	}))
	defer server.Close()

	router := NewRouter(
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		session.NewManager(),
		sendErrorEngine{Fake: engine.NewFake(), err: domain.ErrRemoteFailure},
		webhook.NewDispatcher(server.URL, "test-secret", server.Client()),
	)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"default"}`, http.StatusCreated)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions/default/start", "", http.StatusOK)
	doJSON[domain.ErrorResponse](t, router, http.MethodPost, "/sessions/default/messages/text", `{"to":"5511999999999","text":"oi"}`, http.StatusBadGateway)

	select {
	case <-called:
		t.Fatal("webhook was dispatched after a send failure")
	default:
	}
}

func TestSendTextErrors(t *testing.T) {
	router := newTestRouter()
	doJSON[domain.ErrorResponse](t, router, http.MethodPost, "/sessions/missing/messages/text", `{"to":"5511999999999","text":"oi"}`, http.StatusNotFound)
	doJSON[domain.ErrorResponse](t, router, http.MethodPost, "/sessions/missing/messages/text", `{`, http.StatusBadRequest)
	doJSON[domain.ErrorResponse](t, router, http.MethodPost, "/sessions/missing/messages/text", `{"to":"","text":"oi"}`, http.StatusBadRequest)

	doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"default"}`, http.StatusCreated)
	doJSON[domain.ErrorResponse](t, router, http.MethodPost, "/sessions/default/messages/text", `{"to":"5511999999999","text":"oi"}`, http.StatusConflict)
	for _, body := range []string{
		`{"to":"+0123456789","text":"oi"}`,
		`{"to":"5511 99999999","text":"oi"}`,
		`{"to":"5511999999999999","text":"oi"}`,
		`{"to":"120363012345678901","text":"oi"}`,
		`{"to":"120363012345678901:1@g.us","text":"oi"}`,
		`{"to":"status@broadcast","text":"oi"}`,
	} {
		doJSON[domain.ErrorResponse](t, router, http.MethodPost, "/sessions/default/messages/text", body, http.StatusBadRequest)
	}
}

func TestSendTextMapsEngineErrors(t *testing.T) {
	for _, tt := range []struct {
		err        error
		wantStatus int
		wantCode   string
	}{
		{domain.ErrSessionNotWorking, http.StatusConflict, "session_not_working"},
		{domain.ErrInvalidInput, http.StatusBadRequest, "invalid_input"},
		{domain.ErrSendTimedOut, http.StatusGatewayTimeout, "send_timeout"},
		{domain.ErrRemoteFailure, http.StatusBadGateway, "remote_failure"},
		{domain.ErrGroupNotFound, http.StatusNotFound, "group_not_found"},
		// A Brazilian mobile registered without the ninth digit, dialed with it.
		{fmt.Errorf("send WhatsApp text: %w", domain.ErrRecipientNotOnWhatsApp), http.StatusUnprocessableEntity, "recipient_not_on_whatsapp"},
	} {
		t.Run(tt.wantCode, func(t *testing.T) {
			manager := session.NewManager()
			router := NewRouter(
				slog.New(slog.NewTextHandler(io.Discard, nil)),
				manager,
				sendErrorEngine{Fake: engine.NewFake(), err: tt.err},
				nil,
			)
			doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"default"}`, http.StatusCreated)
			doJSON[domain.Session](t, router, http.MethodPost, "/sessions/default/start", "", http.StatusOK)
			response := doJSON[domain.ErrorResponse](t, router, http.MethodPost, "/sessions/default/messages/text", `{"to":"5511999999999","text":"oi"}`, tt.wantStatus)
			if response.Error != tt.wantCode {
				t.Fatalf("error code = %q, want %q", response.Error, tt.wantCode)
			}
		})
	}
}

type sendErrorEngine struct {
	*engine.Fake
	err error
}

func (e sendErrorEngine) SendText(context.Context, domain.Session, domain.TextMessageRequest) (domain.MessageResult, error) {
	return domain.MessageResult{}, e.err
}

func newTestRouter() http.Handler {
	return NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), session.NewManager(), engine.NewFake(), nil)
}

func doJSON[T any](t *testing.T, handler http.Handler, method string, path string, body string, wantStatus int) T {
	t.Helper()

	var reader *bytes.Reader
	if body == "" {
		reader = bytes.NewReader(nil)
	} else {
		reader = bytes.NewReader([]byte(body))
	}
	req := httptest.NewRequest(method, path, reader)
	res := httptest.NewRecorder()

	handler.ServeHTTP(res, req)

	if res.Code != wantStatus {
		t.Fatalf("%s %s status = %d, want %d; body: %s", method, path, res.Code, wantStatus, res.Body.String())
	}

	var value T
	if err := json.NewDecoder(res.Body).Decode(&value); err != nil {
		t.Fatalf("decode response: %v; body: %s", err, res.Body.String())
	}
	return value
}

func TestListGroups(t *testing.T) {
	fake := engine.NewFake()
	fake.SetGroups([]domain.Group{{JID: "120363012345678901@g.us", Name: "monitoramento"}})
	router := NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), session.NewManager(), fake, nil)

	doJSON[domain.ErrorResponse](t, router, http.MethodGet, "/sessions/missing/groups", "", http.StatusNotFound)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"default"}`, http.StatusCreated)
	stopped := doJSON[domain.ErrorResponse](t, router, http.MethodGet, "/sessions/default/groups", "", http.StatusConflict)
	if stopped.Error != "session_not_working" {
		t.Fatalf("stopped error = %#v", stopped)
	}
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions/default/start", "", http.StatusOK)

	req := httptest.NewRequest(http.MethodGet, "/sessions/default/groups", nil)
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", res.Code, res.Body.String())
	}
	if got := strings.TrimSpace(res.Body.String()); got != `[{"jid":"120363012345678901@g.us","name":"monitoramento"}]` {
		t.Fatalf("groups body = %s", got)
	}

	empty := NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), session.NewManager(), engine.NewFake(), nil)
	doJSON[domain.Session](t, empty, http.MethodPost, "/sessions", `{"name":"default"}`, http.StatusCreated)
	doJSON[domain.Session](t, empty, http.MethodPost, "/sessions/default/start", "", http.StatusOK)
	res = httptest.NewRecorder()
	empty.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/sessions/default/groups", nil))
	if got := strings.TrimSpace(res.Body.String()); res.Code != http.StatusOK || got != "[]" {
		t.Fatalf("empty groups = %d %s", res.Code, got)
	}
}

func TestListGroupParticipants(t *testing.T) {
	const group = "120363012345678901@g.us"
	const emptyGroup = "120363012345678902@g.us"
	fake := engine.NewFake()
	fake.SetGroups([]domain.Group{{JID: group}, {JID: emptyGroup}})
	fake.SetGroupParticipants(group, []domain.GroupParticipant{
		{JID: "12345@lid", IsAdmin: true, IsSuperAdmin: true},
		{JID: "67890@lid"},
	})
	router := NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), session.NewManager(), fake, nil)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"default"}`, http.StatusCreated)
	path := "/sessions/default/groups/" + group + "/participants"
	stopped := doJSON[domain.ErrorResponse](t, router, http.MethodGet, path, "", http.StatusConflict)
	if stopped.Error != "session_not_working" {
		t.Fatalf("stopped error = %#v", stopped)
	}
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions/default/start", "", http.StatusOK)
	for _, tt := range []struct{ path, body string }{
		{path, `[{"jid":"12345@lid","is_admin":true,"is_super_admin":true},{"jid":"67890@lid","is_admin":false,"is_super_admin":false}]`},
		{"/sessions/default/groups/" + emptyGroup + "/participants", `[]`},
	} {
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, tt.path, nil))
		if res.Code != http.StatusOK || strings.TrimSpace(res.Body.String()) != tt.body {
			t.Fatalf("%s: status = %d, body = %s", tt.path, res.Code, res.Body.String())
		}
	}
	for _, tt := range []struct {
		path, code string
		status     int
	}{
		{"/sessions/default/groups/12345@lid/participants", "invalid_input", http.StatusBadRequest},
		{"/sessions/default/groups/999@g.us/participants", "group_not_found", http.StatusNotFound},
		{"/sessions/missing/groups/" + group + "/participants", "not_found", http.StatusNotFound},
	} {
		response := doJSON[domain.ErrorResponse](t, router, http.MethodGet, tt.path, "", tt.status)
		if response.Error != tt.code {
			t.Fatalf("%s error = %#v, want %s", tt.path, response, tt.code)
		}
	}
}

func TestGetGroupInviteLink(t *testing.T) {
	const group = "120363012345678901@g.us"
	const deniedGroup = "120363012345678902@g.us"
	fake := engine.NewFake()
	fake.SetGroups([]domain.Group{{JID: group}})
	router := NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), session.NewManager(), groupInviteQueryTestEngine{fake}, nil)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"default"}`, http.StatusCreated)
	path := "/sessions/default/groups/" + group + "/invite"
	if result := doJSON[domain.ErrorResponse](t, router, http.MethodGet, path, "", http.StatusConflict); result.Error != "session_not_working" {
		t.Fatalf("stopped request = %#v", result)
	}
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions/default/start", "", http.StatusOK)
	for i := 0; i < 2; i++ {
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, path, nil))
		if res.Code != http.StatusOK || res.Header().Get("Cache-Control") != "no-store" ||
			strings.TrimSpace(res.Body.String()) != `{"link":"https://chat.whatsapp.com/synthetic-test-invite"}` {
			t.Fatalf("invite query %d: HTTP %d, Cache-Control %q", i+1, res.Code, res.Header().Get("Cache-Control"))
		}
	}
	post := httptest.NewRecorder()
	router.ServeHTTP(post, httptest.NewRequest(http.MethodPost, path+"/revoke", nil))
	var rotated domain.GroupInvite
	if err := json.Unmarshal(post.Body.Bytes(), &rotated); err != nil || post.Code != http.StatusOK ||
		post.Header().Get("Cache-Control") != "no-store" || rotated.Link != "https://chat.whatsapp.com/synthetic-test-invite-1" {
		t.Fatalf("revocation response: HTTP %d, Cache-Control %q", post.Code, post.Header().Get("Cache-Control"))
	}
	if latest := doJSON[domain.GroupInvite](t, router, http.MethodGet, path, "", http.StatusOK); latest != rotated {
		t.Fatal("reading the invite after revocation did not return the replacement")
	}
	denied := doJSON[domain.ErrorResponse](t, router, http.MethodPost, "/sessions/default/groups/"+deniedGroup+"/invite/revoke", "", http.StatusForbidden)
	if denied.Error != "group_invite_forbidden" {
		t.Fatalf("denied revocation = %#v", denied)
	}
	for _, tt := range []struct {
		path, code string
		status     int
	}{
		{"/sessions/default/groups/12345@lid/invite", "invalid_input", http.StatusBadRequest},
		{"/sessions/missing/groups/" + group + "/invite", "not_found", http.StatusNotFound},
		{"/sessions/default/groups/999@g.us/invite", "group_not_found", http.StatusNotFound},
		{"/sessions/default/groups/" + deniedGroup + "/invite", "group_invite_forbidden", http.StatusForbidden},
	} {
		response := doJSON[domain.ErrorResponse](t, router, http.MethodGet, tt.path, "", tt.status)
		if response.Error != tt.code {
			t.Fatalf("%s error = %#v, want %s", tt.path, response, tt.code)
		}
	}
}

type groupInviteQueryTestEngine struct{ *engine.Fake }

func (e groupInviteQueryTestEngine) GetGroupInviteLink(ctx context.Context, session domain.Session, groupJID string) (string, error) {
	if groupJID == "120363012345678902@g.us" {
		return "", domain.ErrGroupInviteForbidden
	}
	return e.Fake.GetGroupInviteLink(ctx, session, groupJID)
}

func (e groupInviteQueryTestEngine) RevokeGroupInviteLink(ctx context.Context, session domain.Session, groupJID string) (string, error) {
	if groupJID == "120363012345678902@g.us" {
		return "", domain.ErrGroupInviteForbidden
	}
	return e.Fake.RevokeGroupInviteLink(ctx, session, groupJID)
}

func TestGroupMembership(t *testing.T) {
	const group = "120363012345678901@g.us"
	const participant = "12345@lid"
	const inviteRequired = "67890@lid"
	fake := engine.NewFake()
	fake.SetGroups([]domain.Group{{JID: group}})
	router := NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), session.NewManager(), groupInviteTestEngine{fake}, nil)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"default"}`, http.StatusCreated)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions/default/start", "", http.StatusOK)
	path := "/sessions/default/groups/" + group + "/participants"
	result := doJSON[domain.GroupParticipantAddResult](t, router, http.MethodPost, path, `{"jid":"`+participant+`"}`, http.StatusOK)
	if result.Status != domain.GroupParticipantAdded {
		t.Fatalf("add result = %#v", result)
	}
	result = doJSON[domain.GroupParticipantAddResult](t, router, http.MethodPost, path, `{"jid":"`+inviteRequired+`"}`, http.StatusOK)
	if result.Status != domain.GroupParticipantInviteRequired {
		t.Fatalf("invite result = %#v", result)
	}
	members := doJSON[[]domain.GroupParticipant](t, router, http.MethodGet, path, "", http.StatusOK)
	if len(members) != 1 || members[0].JID != participant {
		t.Fatalf("participants after add = %#v", members)
	}
	wrong := doJSON[domain.ErrorResponse](t, router, http.MethodPost, path, `{"jid":["12345@lid","67890@lid"]}`, http.StatusBadRequest)
	if wrong.Error != "invalid_json" {
		t.Fatalf("multiple JIDs = %#v", wrong)
	}
	res := httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest(http.MethodDelete, path+"/12345%40lid", nil))
	if res.Code != http.StatusNoContent || res.Body.Len() != 0 {
		t.Fatalf("remove status = %d, body = %s", res.Code, res.Body.String())
	}
	if members := doJSON[[]domain.GroupParticipant](t, router, http.MethodGet, path, "", http.StatusOK); len(members) != 0 {
		t.Fatalf("participants after remove = %#v", members)
	}
	missing := doJSON[domain.ErrorResponse](t, router, http.MethodDelete, path+"/"+participant, "", http.StatusNotFound)
	if missing.Error != "group_participant_not_found" {
		t.Fatalf("remove absent member = %#v", missing)
	}
}

type groupInviteTestEngine struct{ *engine.Fake }

func (e groupInviteTestEngine) AddGroupParticipant(ctx context.Context, session domain.Session, groupJID, participantJID string) (domain.GroupParticipantAddResult, error) {
	if participantJID == "67890@lid" {
		return domain.GroupParticipantAddResult{Status: domain.GroupParticipantInviteRequired}, nil
	}
	return e.Fake.AddGroupParticipant(ctx, session, groupJID, participantJID)
}

func TestSetGroupAdmin(t *testing.T) {
	const group = "120363012345678901@g.us"
	const participant = "12345@lid"
	fake := engine.NewFake()
	fake.SetGroups([]domain.Group{{JID: group}})
	fake.SetGroupParticipants(group, []domain.GroupParticipant{{JID: participant}})
	eng := groupAdminTestEngine{Fake: fake}
	router := NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), session.NewManager(), eng, nil)
	for _, name := range []string{"admin", "member", "stopped"} {
		doJSON[domain.Session](t, router, http.MethodPost, "/sessions", fmt.Sprintf(`{"name":%q}`, name), http.StatusCreated)
	}
	for _, name := range []string{"admin", "member"} {
		doJSON[domain.Session](t, router, http.MethodPost, "/sessions/"+name+"/start", "", http.StatusOK)
	}
	listPath := "/sessions/admin/groups/" + group + "/participants"
	for _, isAdmin := range []bool{true, false} {
		body := fmt.Sprintf(`{"is_admin":%t}`, isAdmin)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest(http.MethodPatch, listPath+"/"+participant, strings.NewReader(body)))
		if res.Code != http.StatusNoContent || res.Body.Len() != 0 {
			t.Fatalf("PATCH is_admin=%t: status = %d, body = %s", isAdmin, res.Code, res.Body.String())
		}
		members := doJSON[[]domain.GroupParticipant](t, router, http.MethodGet, listPath, "", http.StatusOK)
		if len(members) != 1 || members[0] != (domain.GroupParticipant{JID: participant, IsAdmin: isAdmin}) {
			t.Fatalf("participant after is_admin=%t: %#v", isAdmin, members)
		}
	}
	for _, tt := range []struct {
		path, body, code string
		status           int
	}{
		{listPath + "/" + participant, `{}`, "invalid_input", http.StatusBadRequest},
		{listPath + "/" + participant, `{"is_admin":"false"}`, "invalid_json", http.StatusBadRequest},
		{listPath + "/" + group, `{"is_admin":true}`, "invalid_input", http.StatusBadRequest},
		{listPath + "/987@lid", `{"is_admin":true}`, "group_participant_not_found", http.StatusNotFound},
		{"/sessions/stopped/groups/" + group + "/participants/" + participant, `{"is_admin":true}`, "session_not_working", http.StatusConflict},
		{"/sessions/member/groups/" + group + "/participants/" + participant, `{"is_admin":true}`, "group_admin_forbidden", http.StatusForbidden},
	} {
		response := doJSON[domain.ErrorResponse](t, router, http.MethodPatch, tt.path, tt.body, tt.status)
		if response.Error != tt.code {
			t.Fatalf("%s error = %#v, want %s", tt.path, response, tt.code)
		}
	}
	members := doJSON[[]domain.GroupParticipant](t, router, http.MethodGet, listPath, "", http.StatusOK)
	if len(members) != 1 || members[0].IsAdmin {
		t.Fatalf("denied promotion changed participant: %#v", members)
	}
}

type groupAdminTestEngine struct{ *engine.Fake }

func (e groupAdminTestEngine) SetGroupAdmin(ctx context.Context, session domain.Session, groupJID, participant string, isAdmin bool) error {
	if session.Name == "member" {
		return domain.ErrGroupAdminForbidden
	}
	return e.Fake.SetGroupAdmin(ctx, session, groupJID, participant, isAdmin)
}

func TestListGroupsMapsEngineErrors(t *testing.T) {
	for _, tt := range []struct {
		err         error
		wantStatus  int
		wantCode    string
		wantMessage string
	}{
		{domain.ErrSessionNotWorking, http.StatusConflict, "session_not_working", "session must be WORKING"},
		{fmt.Errorf("%w: list WhatsApp groups: timeout", domain.ErrRemoteFailure), http.StatusBadGateway, "remote_failure", "WhatsApp group query failed"},
	} {
		t.Run(tt.wantCode, func(t *testing.T) {
			var logs bytes.Buffer
			router := NewRouter(
				slog.New(slog.NewTextHandler(&logs, nil)),
				session.NewManager(),
				groupErrorEngine{Fake: engine.NewFake(), err: tt.err},
				nil,
			)
			doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"default"}`, http.StatusCreated)
			doJSON[domain.Session](t, router, http.MethodPost, "/sessions/default/start", "", http.StatusOK)
			for _, path := range []string{"/sessions/default/groups", "/sessions/default/groups/123@g.us", "/sessions/default/groups/123@g.us/participants"} {
				logs.Reset()
				response := doJSON[domain.ErrorResponse](t, router, http.MethodGet, path, "", tt.wantStatus)
				if response.Error != tt.wantCode || response.Message != tt.wantMessage {
					t.Fatalf("%s error = %#v, want %q and %q", path, response, tt.wantCode, tt.wantMessage)
				}
				if tt.wantStatus == http.StatusBadGateway && !strings.Contains(logs.String(), fmt.Sprintf("error=%q", tt.err)) {
					t.Errorf("%s missing group error in log: %s", path, logs.String())
				}
			}
		})
	}
}

type groupErrorEngine struct {
	*engine.Fake
	err error
}

func (e groupErrorEngine) ListGroups(context.Context, domain.Session) ([]domain.Group, error) {
	return nil, e.err
}

func (e groupErrorEngine) GetGroup(context.Context, domain.Session, string) (domain.GroupDetails, error) {
	return domain.GroupDetails{}, e.err
}

func (e groupErrorEngine) ListGroupParticipants(context.Context, domain.Session, string) ([]domain.GroupParticipant, error) {
	return nil, e.err
}
