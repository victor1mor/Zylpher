package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/client"
	"github.com/victor1mor/Zylpher/internal/cloud"
	"github.com/victor1mor/Zylpher/internal/config"
	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/session"
	"github.com/victor1mor/Zylpher/internal/webhook"
)

func TestCloudHelloWorld(t *testing.T) {
	conf := config.Cloud{
		Session: "cloud-teste", GraphVersion: "v27.0",
		PhoneNumberID: "123456789", AccessToken: "meta-test-token",
	}
	sender, err := cloud.New(conf, cloudTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodPost || r.URL.String() != "https://graph.facebook.com/v27.0/123456789/messages" ||
			r.Header.Get("Authorization") != "Bearer meta-test-token" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("unexpected Graph request method, URL or headers")
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		expected := map[string]any{
			"messaging_product": "whatsapp", "to": "12025550123", "type": "template",
			"template": map[string]any{"name": "hello_world", "language": map[string]any{"code": "en_US"}},
		}
		reply := `{"messages":[{"id":"wamid.test"}]}`
		status := http.StatusOK
		if payload["to"] == "12025550124" {
			status, reply = http.StatusUnauthorized, `{"error":{"message":"meta-test-token"}}`
		} else if payload["to"] == "12025550125" {
			reply = `{"messages":[]}`
		} else if !reflect.DeepEqual(payload, expected) {
			t.Errorf("unexpected Graph payload: %v", payload)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(reply)), Header: http.Header{}}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouterWithCloud(nil, nil, nil, nil, nil, sender)
	server := httptest.NewServer(RequireAPIKey(router, "local-test-key"))
	t.Cleanup(server.Close)
	sdk, err := client.New(server.URL, "local-test-key", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	got, err := sdk.SendHelloWorld(ctx, "cloud-teste", client.SendHelloWorldRequest{To: "+12025550123"})
	if err != nil || got.ID != "wamid.test" || got.Status != "accepted" {
		t.Fatalf("template result = %+v, error = %v", got, err)
	}
	for _, tc := range []struct {
		name, to, code string
		status         int
	}{
		{"cloud-teste", "12025550123@s.whatsapp.net", "invalid_input", 400},
		{"default", "12025550123", "not_found", 404},
		{"cloud-teste", "12025550124", "remote_failure", 502},
		{"cloud-teste", "12025550125", "remote_failure", 502},
	} {
		_, err := sdk.SendHelloWorld(ctx, tc.name, client.SendHelloWorldRequest{To: tc.to})
		requireClientError(t, err, tc.status, tc.code)
		if strings.Contains(err.Error(), "meta-test-token") {
			t.Fatal("Meta error exposed the provider token")
		}
	}
	_, err = sdk.CreateSession(ctx, client.CreateSessionRequest{Name: "CLOUD-TESTE"})
	requireClientError(t, err, http.StatusConflict, "conflict")
}

func TestCloudText(t *testing.T) {
	const path = "/sessions/cloud/messages/text"
	const body = `{"to":" +12025550123 ","text":" oi "}`
	conf := config.Cloud{Session: "cloud", GraphVersion: "v27.0", PhoneNumberID: "123", AccessToken: "meta-test-token"}
	calls, events := 0, 0
	sender, err := cloud.New(conf, cloudTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		switch payload["to"] {
		case "12025550124":
			return nil, context.DeadlineExceeded
		case "12025550125":
			return &http.Response{StatusCode: http.StatusUnauthorized, Body: io.NopCloser(strings.NewReader(conf.AccessToken))}, nil
		}
		if payload["to"] != "12025550123" || payload["type"] != "text" || !reflect.DeepEqual(payload["text"], map[string]any{"body": " oi "}) {
			t.Errorf("unexpected Graph text: %v", payload)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.test"}]}`))}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	var sent domain.MessageResult
	event := domain.WebhookEvent{Payload: &sent}
	hooks := webhook.NewDispatcher("https://example.org", "secret", &http.Client{Transport: cloudTransport(func(r *http.Request) (*http.Response, error) {
		events++
		if err := json.NewDecoder(r.Body).Decode(&event); err != nil {
			t.Error(err)
		}
		return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody}, nil
	})})
	var logs bytes.Buffer
	sessions := session.NewManager()
	router := NewRouterWithCloud(slog.New(slog.NewTextHandler(&logs, nil)), sessions, nil, hooks, nil, sender)
	got := doJSON[domain.MessageResult](t, router, http.MethodPost, path, body, http.StatusOK)
	if got.ID != "wamid.test" || got.To != "12025550123" || got.Session != "cloud" || got.Status != "sent" ||
		got.Timestamp.IsZero() || got.Timestamp.Location() != time.UTC {
		t.Fatalf("Cloud result = %+v", got)
	}
	if calls != 1 || events != 1 || event.Event != "message.sent" || event.ID != got.ID || event.Session != got.Session ||
		event.Timestamp != got.Timestamp.UnixMilli() || sent != got {
		t.Fatalf("calls = %d, events = %d, webhook = %+v, payload = %+v", calls, events, event, sent)
	}
	for _, invalid := range []string{
		`{"to":"12025550123@s.whatsapp.net","text":"oi"}`,
		`{"to":"12345@g.us","text":"oi"}`,
		`{"to":"12345@lid","text":"oi"}`,
		`{"to":"12025550123","text":"oi","context":{"forward":{"count":1}}}`,
		`{"to":"12025550123","text":" "}`,
		`{"to":"12025550123","text":"` + strings.Repeat("a", 4097) + `"}`,
	} {
		doJSON[domain.ErrorResponse](t, router, http.MethodPost, path, invalid, http.StatusBadRequest)
	}
	doJSON[domain.ErrorResponse](t, router, http.MethodPost, "/sessions/CLOUD/messages/text", body, http.StatusNotFound)
	timeout := doJSON[domain.ErrorResponse](t, router, http.MethodPost, path, `{"to":"12025550124","text":"oi"}`, http.StatusGatewayTimeout)
	failed := doJSON[domain.ErrorResponse](t, router, http.MethodPost, path, `{"to":"12025550125","text":"oi"}`, http.StatusBadGateway)
	if timeout.Error != "send_timeout" || failed.Error != "remote_failure" || strings.Contains(failed.Message+logs.String(), conf.AccessToken) {
		t.Fatal("incorrect Cloud error or leaked token")
	}
	if _, err := sessions.Create(t.Context(), conf.Session); err != nil {
		t.Fatal(err)
	}
	conflict := doJSON[domain.ErrorResponse](t, router, http.MethodPost, path, body, http.StatusConflict)
	if conflict.Error != "conflict" || calls != 3 || events != 1 {
		t.Fatalf("conflict = %+v, calls = %d, events = %d", conflict, calls, events)
	}

	doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"qr"}`, http.StatusCreated)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions/qr/start", "", http.StatusOK)
	qr := doJSON[domain.MessageResult](t, router, http.MethodPost, "/sessions/qr/messages/text",
		`{"to":"12345@g.us","text":"oi","context":{"forward":{"count":1}}}`, http.StatusOK)
	if qr.Session != "qr" || qr.To != "12345@g.us" || sent != qr || calls != 3 || events != 2 {
		t.Fatalf("QR = %+v, calls = %d, events = %d", qr, calls, events)
	}
}

type cloudTransport func(*http.Request) (*http.Response, error)

func (f cloudTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
