package api

import (
	"context"
	"encoding/base64"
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
	_, err = sdk.ListTextHistory(ctx, "default", "9876@g.us", client.ListTextHistoryParams{Cursor: *first.NextCursor, Search: "first"})
	requireClientError(t, err, http.StatusBadRequest, "invalid_input")
	pinned, err := sdk.ListTextHistory(ctx, "default", "9876@g.us", client.ListTextHistoryParams{LocalPinned: true})
	if err != nil || len(pinned.Items) != 1 || pinned.Items[0].LocalPinned == nil || !*pinned.Items[0].LocalPinned || pinned.NextCursor == nil {
		t.Fatalf("pinned page = %+v, err = %v", pinned, err)
	}
	_, err = sdk.ListTextHistory(ctx, "default", "9876@g.us", client.ListTextHistoryParams{Cursor: *pinned.NextCursor})
	requireClientError(t, err, http.StatusBadRequest, "invalid_input")
	const oldFormat = `{"session":"default","chat":"9876@g.us","timestamp":"1970-01-01T00:00:12.345Z","from":"1234@lid","id":"first"}`
	oldCursor := base64.RawURLEncoding.EncodeToString([]byte(oldFormat))
	for _, cursor := range []string{*first.NextCursor, oldCursor} {
		next, err := sdk.ListTextHistory(ctx, "default", "9876@g.us", client.ListTextHistoryParams{Cursor: cursor})
		if err != nil || len(next.Items) != 1 || next.Items[0].ID != "second" || next.NextCursor != nil {
			t.Fatalf("unfiltered second page = %+v, err = %v", next, err)
		}
	}
	empty, err := sdk.ListTextHistory(ctx, "default", "7654@lid", client.ListTextHistoryParams{})
	if err != nil || empty.Items == nil || len(empty.Items) != 0 || empty.NextCursor != nil {
		t.Fatalf("empty page = %+v, err = %v", empty, err)
	}

	const from = "1970-01-01T00:00:12.340Z"
	const to = "1970-01-01T00:00:12.350Z"
	filtered, err := sdk.ListTextHistory(ctx, "default", "9876@g.us", client.ListTextHistoryParams{From: from, To: to})
	if err != nil || len(filtered.Items) != 1 || filtered.Items[0].ID != "first" ||
		filtered.Items[0].Text != "first text within period" || filtered.NextCursor == nil {
		t.Fatalf("filtered first page = %+v, err = %v", filtered, err)
	}
	next, err := sdk.ListTextHistory(ctx, "default", "9876@g.us", client.ListTextHistoryParams{
		Cursor: *filtered.NextCursor, From: "1969-12-31T21:00:12.340-03:00", To: "1970-01-01T01:00:12.350+01:00",
	})
	if err != nil || len(next.Items) != 1 || next.Items[0].ID != "second" || next.NextCursor != nil {
		t.Fatalf("filtered next page with equivalent offsets = %+v, err = %v", next, err)
	}
	for _, params := range []client.ListTextHistoryParams{{From: from}, {To: to}} {
		page, err := sdk.ListTextHistory(ctx, "default", "9876@g.us", params)
		if err != nil || page.NextCursor == nil {
			t.Fatalf("page with one bound = %+v, err = %v", page, err)
		}
		params.Cursor = *page.NextCursor
		if _, err := sdk.ListTextHistory(ctx, "default", "9876@g.us", params); err != nil {
			t.Fatalf("next page with one bound: %v", err)
		}
	}

	const target = "/sessions/default/chats/9876@g.us/messages"
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.Header.Set("Authorization", "Bearer test-key")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if res.Code != http.StatusOK || res.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("HTTP %d, Cache-Control = %q", res.Code, res.Header().Get("Cache-Control"))
	}

	req = httptest.NewRequest(http.MethodGet, target+"?download=true", nil)
	req.Header.Set("Authorization", "Bearer test-key")
	res = httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if res.Code != 200 || res.Header().Get("Content-Disposition") != `attachment; filename="historico.json"` || res.Header().Get("Cache-Control") != "no-store" || !json.Valid(res.Body.Bytes()) {
		t.Fatalf("export: %d %+v", res.Code, res.Header())
	}

	suffix := "?cursor=" + url.QueryEscape(*first.NextCursor)
	filteredSuffix := "?cursor=" + url.QueryEscape(*filtered.NextCursor)
	for _, tc := range []struct {
		target string
		status int
		code   string
	}{
		{target, 401, "unauthorized"},
		{target + "?download=yes", 400, "invalid_input"},
		{target + "?download=true&download=false", 400, "invalid_input"},
		{target + "?local_pinned=yes", 400, "invalid_input"},
		{target + "?local_pinned=true&local_pinned=false", 400, "invalid_input"},
		{target + "?cursor=invalid", 400, "invalid_input"},
		{target + "?cursor=", 400, "invalid_input"},
		{target + suffix + "&cursor=other", 400, "invalid_input"},
		{target + "?from=", 400, "invalid_input"},
		{target + "?from=" + from + "&from=" + from, 400, "invalid_input"},
		{target + "?to=" + to + "&to=" + to, 400, "invalid_input"},
		{target + "?to=2026-12-09T00:00:00", 400, "invalid_input"},
		{target + "?from=2026-02-30T00:00:00Z", 400, "invalid_input"},
		{target + "?from=2026-12-09T00:00:00.1234Z", 400, "invalid_input"},
		{target + "?from=2026-12-09T00:00:00-04:60", 400, "invalid_input"},
		{target + "?from=" + to + "&to=" + from, 400, "invalid_input"},
		{target + "?from=" + from + "&to=" + from, 400, "invalid_input"},
		{target + filteredSuffix, 400, "invalid_input"},
		{target + filteredSuffix + "&from=" + from, 400, "invalid_input"},
		{target + filteredSuffix + "&to=" + to, 400, "invalid_input"},
		{target + filteredSuffix + "&from=1970-01-01T00:00:12.341Z&to=" + to, 400, "invalid_input"},
		{target + filteredSuffix + "&from=" + from + "&to=1970-01-01T00:00:12.349Z", 400, "invalid_input"},
		{target + "?cursor=" + oldCursor + "&from=" + from + "&to=" + to, 400, "invalid_input"},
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

func (e historyTestEngine) ListTextHistory(_ context.Context, _ domain.Session, chat string, period domain.TextHistoryPeriod, after *domain.TextHistoryPosition) ([]domain.ReceivedText, *domain.TextHistoryPosition, error) {
	switch chat {
	case "7654@lid":
		return []domain.ReceivedText{}, nil, nil
	case "9876@g.us":
		if after == nil {
			body := "first text"
			if period.FromMS != nil && *period.FromMS == 12340 && period.ToMS != nil && *period.ToMS == 12350 {
				body = "first text within period"
			}
			return []domain.ReceivedText{{TextHistoryPosition: e.boundary, Text: body, LocalPinned: period.LocalPinned}}, &e.boundary, nil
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
