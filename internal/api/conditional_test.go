package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/client"
	"github.com/victor1mor/Zylpher/internal/domain"
)

func TestSessionPrecondition(t *testing.T) {
	router := newTestRouter()
	doJSON[domain.Session](t, router, "POST", "/sessions", `{"name":"demo"}`, 201)
	version := func() string {
		active := doJSON[domain.Session](t, router, "POST", "/sessions/demo/start", "", 200)
		return `"` + active.UpdatedAt.Format(time.RFC3339Nano) + `"`
	}
	first := version()
	server := httptest.NewServer(RequireAPIKey(router, "key"))
	defer server.Close()
	sdk, err := client.New(server.URL, "key", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	text := func(tag string) error {
		_, err := sdk.SendConditionalText(t.Context(), "demo", tag, client.SendConditionalTextRequest{To: "1234@lid", Text: "teste"})
		return err
	}
	media := func(tag string) error {
		_, err := sdk.SendConditionalMedia(t.Context(), "demo", tag, client.SendConditionalMediaParams{To: "1234@lid", Kind: "document"}, "application/pdf", strings.NewReader("pdf"))
		return err
	}
	for _, send := range []func(string) error{text, media} {
		requireClientError(t, send(""), http.StatusBadRequest, "invalid_input")
		requireClientError(t, send("*"), http.StatusBadRequest, "invalid_input")
		if err := send(first); err != nil {
			t.Fatal(err)
		}
	}
	doJSON[domain.Session](t, router, "POST", "/sessions/demo/stop", "", 200)
	second := version()
	for _, send := range []func(string) error{text, media} {
		requireClientError(t, send(first), http.StatusPreconditionFailed, "session_changed")
		if err := send(second); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ path, body string }{
		{"/sessions/demo/chats/settings", `{"chat":"123@lid","action":"local_alert","enabled":true}`},
		{"/sessions/demo/chats/123@lid/history/request", ""},
	} {
		req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("If-Match", first)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != http.StatusPreconditionFailed {
			t.Fatalf("%s: %d %s", tc.path, res.Code, res.Body.String())
		}
	}
	name, sender, id := "Plantão", "1002@lid", "msg"
	for _, change := range []client.ChangeChatRequest{
		{Action: "local_list", List: &name},
		{Action: "local_pin_message", ID: &id, Sender: &sender},
		{Action: "local_favorite"}, {Action: "local_unread"}, {Action: "local_alert"}, {Action: "pin"},
	} {
		change.Chat, change.Enabled = "123@g.us", true
		if err := sdk.ChangeChat(t.Context(), "demo", change); err != nil {
			t.Fatalf("%s: %v", change.Action, err)
		}
	}
}

func TestChatSettingValidation(t *testing.T) {
	router := newTestRouter()
	doJSON[domain.Session](t, router, "POST", "/sessions", `{"name":"demo"}`, 201)
	doJSON[domain.Session](t, router, "POST", "/sessions/demo/start", "", 200)
	res := httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/sessions/demo/chats", nil))
	if res.Code != 200 || res.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("chat preferences: HTTP %d, Cache-Control = %q", res.Code, res.Header().Get("Cache-Control"))
	}
	doJSON[domain.ErrorResponse](t, router, "POST", "/sessions/demo/groups", `{"name":"A","participant":"123@lid","history_sharing":"all"}`, 400)
	doJSON[domain.CreatedGroup](t, router, "POST", "/sessions/demo/groups", `{"name":"A","participant":"123@lid","history_sharing":"admin_share"}`, 201)
	for _, body := range []string{
		`{"chat":"123@lid","action":"pin","enabled":true,"Enabled":false}`,
		`{"chat":"123@g.us","action":"block","enabled":true}`,
		`{"chat":"123@g.us","action":"star","enabled":true,"id":"m"}`,
		`{"chat":"123@lid","action":"pin"}`,
		`{"chat":"123@lid","action":"mute","enabled":true,"minutes":1}`,
		`{"chat":"123@lid","action":"pin","enabled":true,"list":"A"}`,
		`{"chat":"123@lid","action":"local_favorite","enabled":true,"id":"x"}`,
		`{"chat":"123@lid","action":"local_list","enabled":true}`,
		`{"chat":"123@lid","action":"local_list","enabled":true,"list":" A"}`,
		`{"chat":"123@lid","action":"local_list","enabled":true,"list":"A\nB"}`,
		`{"chat":"123@lid","action":"local_list","enabled":true,"list":"` + strings.Repeat("á", 49) + `"}`,
		`{"chat":"123@lid","action":"local_pin_message","enabled":true,"id":"m"}`,
		`{"chat":"123@lid","action":"local_pin_message","enabled":true,"id":"m","sender":"123@g.us"}`,
	} {
		doJSON[domain.ErrorResponse](t, router, "POST", "/sessions/demo/chats/settings", body, 400)
	}
}
