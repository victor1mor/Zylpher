package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/client"
	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
	"github.com/victor1mor/Zylpher/internal/session"
)

func TestTextHistoryRoute(t *testing.T) {
	ctx := t.Context()
	eng := historyTestEngine{
		Fake:     engine.NewFake(),
		boundary: domain.TextHistoryPosition{Timestamp: time.UnixMilli(12345).UTC(), From: "1234@lid", ID: "first"},
	}
	sessions := session.NewManagerWithEngine(eng)
	router := NewRouter(nil, sessions, eng, nil)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"default"}`, http.StatusCreated)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions/default/start", "", http.StatusOK)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"second"}`, http.StatusCreated)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions/second/start", "", http.StatusOK)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"stopped"}`, http.StatusCreated)

	router = RequireAPIKey(router, "test-key")
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	sdk, err := client.New(server.URL, "test-key", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	first, err := sdk.ListTextHistory(ctx, "default", "9876@g.us", client.ListTextHistoryParams{})
	if err != nil || len(first.Items) != 1 || first.Items[0].ID != "first" ||
		first.Items[0].From != eng.boundary.From || !first.Items[0].Timestamp.Equal(eng.boundary.Timestamp) ||
		first.Items[0].Text != "first text" || first.NextCursor == nil || *first.NextCursor == "" {
		t.Fatalf("first page = %+v, err = %v", first, err)
	}
	params := client.ListTextHistoryParams{Cursor: *first.NextCursor}
	next, err := sdk.ListTextHistory(ctx, "default", "9876@g.us", params)
	if err != nil || len(next.Items) != 1 || next.Items[0].ID != "second" || next.NextCursor != nil {
		t.Fatalf("second page = %+v, err = %v", next, err)
	}
	empty, err := sdk.ListTextHistory(ctx, "default", "7654@lid", client.ListTextHistoryParams{})
	if err != nil || empty.Items == nil || len(empty.Items) != 0 || empty.NextCursor != nil {
		t.Fatalf("empty page = %+v, err = %v", empty, err)
	}

	const target = "/sessions/default/chats/9876@g.us/messages"
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.Header.Set("Authorization", "Bearer test-key")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if res.Code != http.StatusOK || res.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("HTTP %d, Cache-Control = %q", res.Code, res.Header().Get("Cache-Control"))
	}

	suffix := "?cursor=" + url.QueryEscape(params.Cursor)
	for _, tc := range []struct {
		target string
		status int
		code   string
	}{
		{target, 401, "unauthorized"},
		{target + "?cursor=invalid", 400, "invalid_input"},
		{target + "?cursor=", 400, "invalid_input"},
		{target + suffix + "&cursor=other", 400, "invalid_input"},
		{"/sessions/default/chats/7654@lid/messages" + suffix, 400, "invalid_input"},
		{"/sessions/second/chats/9876@g.us/messages" + suffix, 400, "invalid_input"},
		{"/sessions/default/chats/12025550123/messages", 400, "invalid_input"},
		{"/sessions/missing/chats/9876@g.us/messages", 404, "not_found"},
		{"/sessions/stopped/chats/9876@g.us/messages", 409, "session_not_working"},
		{"/sessions/default/chats/9876@lid/messages", 409, "history_disabled"},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.target, nil)
		if tc.status != http.StatusUnauthorized {
			req.Header.Set("Authorization", "Bearer test-key")
		}
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		var failure domain.ErrorResponse
		if err := json.Unmarshal(res.Body.Bytes(), &failure); err != nil || res.Code != tc.status || failure.Error != tc.code {
			t.Fatalf("%s returned HTTP %d, code %q, err = %v, want %d %q", tc.target, res.Code, failure.Error, err, tc.status, tc.code)
		}
	}
}

type historyTestEngine struct {
	*engine.Fake
	boundary domain.TextHistoryPosition
}

func (e historyTestEngine) ListTextHistory(_ context.Context, _ domain.Session, chat string, after *domain.TextHistoryPosition) ([]domain.ReceivedText, *domain.TextHistoryPosition, error) {
	switch chat {
	case "7654@lid":
		return []domain.ReceivedText{}, nil, nil
	case "9876@g.us":
		if after == nil {
			return []domain.ReceivedText{{TextHistoryPosition: e.boundary, Text: "first text"}}, &e.boundary, nil
		}
		if *after == e.boundary {
			position := domain.TextHistoryPosition{Timestamp: e.boundary.Timestamp.Add(-time.Millisecond), From: "5678@lid", ID: "second"}
			return []domain.ReceivedText{{TextHistoryPosition: position, Text: "second text"}}, nil, nil
		}
		return nil, nil, domain.ErrInvalidInput
	default:
		return nil, nil, domain.ErrHistoryDisabled
	}
}
