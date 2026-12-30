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
}

func TestChatSettingValidation(t *testing.T) {
	router := newTestRouter()
	doJSON[domain.Session](t, router, "POST", "/sessions", `{"name":"demo"}`, 201)
	doJSON[domain.Session](t, router, "POST", "/sessions/demo/start", "", 200)
	doJSON[domain.ErrorResponse](t, router, "POST", "/sessions/demo/groups", `{"name":"A","participant":"123@lid","history_sharing":"all"}`, 400)
	doJSON[domain.CreatedGroup](t, router, "POST", "/sessions/demo/groups", `{"name":"A","participant":"123@lid","history_sharing":"admin_share"}`, 201)
	for _, body := range []string{
		`{"chat":"123@lid","action":"pin","enabled":true,"Enabled":false}`,
		`{"chat":"123@g.us","action":"block","enabled":true}`,
		`{"chat":"123@g.us","action":"star","enabled":true,"id":"m"}`,
		`{"chat":"123@lid","action":"pin"}`,
		`{"chat":"123@lid","action":"mute","enabled":true,"minutes":1}`,
	} {
		doJSON[domain.ErrorResponse](t, router, "POST", "/sessions/demo/chats/settings", body, 400)
	}
}
