package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/victor1mor/Zylpher/client"
	"github.com/victor1mor/Zylpher/internal/cloud"
	"github.com/victor1mor/Zylpher/internal/config"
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

type cloudTransport func(*http.Request) (*http.Response, error)

func (f cloudTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
