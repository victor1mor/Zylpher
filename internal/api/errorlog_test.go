package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
	"github.com/victor1mor/Zylpher/internal/session"
)

func TestInternalErrorIsLoggedWithoutFullNumber(t *testing.T) {
	var logs bytes.Buffer
	router := NewRouter(
		slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo})),
		session.NewManager(),
		sendErrorEngine{Fake: engine.NewFake(), err: errors.New("send WhatsApp text: unexpected failure for 5511987654321@s.whatsapp.net")},
		nil,
	)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"default"}`, http.StatusCreated)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions/default/start", "", http.StatusOK)
	logs.Reset()

	response := doJSON[domain.ErrorResponse](t, router, http.MethodPost, "/sessions/default/messages/text", `{"to":"5511987654321","text":"oi"}`, http.StatusInternalServerError)
	if response.Error != "internal_error" {
		t.Fatalf("error code = %q", response.Error)
	}

	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("want one log line, got %d: %s", len(lines), logs.String())
	}
	if strings.Contains(lines[0], "5511987654321") {
		t.Fatalf("log exposes the full number: %s", lines[0])
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &entry); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"level":   "ERROR",
		"msg":     "request failed",
		"method":  "POST",
		"route":   "POST /sessions/{name}/messages/text",
		"status":  float64(500),
		"session": "default",
		"error":   "send WhatsApp text: unexpected failure for ***4321@s.whatsapp.net",
	}
	for key, value := range want {
		if entry[key] != value {
			t.Errorf("log %s = %#v, want %#v", key, entry[key], value)
		}
	}
}

func TestClientErrorsAreNotLogged(t *testing.T) {
	var logs bytes.Buffer
	router := NewRouter(
		slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		session.NewManager(),
		sendErrorEngine{Fake: engine.NewFake(), err: domain.ErrRecipientNotOnWhatsApp},
		nil,
	)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"default"}`, http.StatusCreated)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions/default/start", "", http.StatusOK)
	logs.Reset()

	doJSON[domain.ErrorResponse](t, router, http.MethodPost, "/sessions/default/messages/text", `{"to":"5511987654321","text":"oi"}`, http.StatusUnprocessableEntity)
	if strings.Contains(logs.String(), "request failed") {
		t.Fatalf("4xx response was logged as a failure: %s", logs.String())
	}
}
