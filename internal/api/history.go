package api

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
)

const maxHistoryCursorLength = 4096

var historyBoundPattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}[Tt][0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,3})?([Zz]|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$`)

type textHistoryCursor struct {
	Session string `json:"session"`
	Chat    string `json:"chat"`
	domain.TextHistoryPeriod
	domain.TextHistoryPosition
}

type textHistoryResponse struct {
	Items      []domain.ReceivedText `json:"items"`
	NextCursor string                `json:"next_cursor,omitempty"`
}

func (s *Server) handleListTextHistory(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	_, chat, err := engine.ParseDestination(r.PathValue("jid"))
	if err != nil || !strings.Contains(chat, "@") {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(query["cursor"]) > 1 {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	for _, flag := range []string{"download", "local_pinned"} {
		if query.Has(flag) && (len(query[flag]) != 1 || (query.Get(flag) != "true" && query.Get(flag) != "false")) {
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
	}
	from, err := parseHistoryBound(query["from"])
	if err != nil {
		writeDomainError(w, err)
		return
	}
	to, err := parseHistoryBound(query["to"])
	if err != nil || (from != nil && to != nil && *from >= *to) {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	search := query.Get("search")
	if query.Has("search") && (len(query["search"]) != 1 || strings.TrimSpace(search) == "" || !utf8.ValidString(search) || utf8.RuneCountInString(search) > 128 || strings.ContainsRune(search, 0)) {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	period := domain.TextHistoryPeriod{FromMS: from, ToMS: to, Search: search, LocalPinned: query.Get("local_pinned") == "true"}
	session, err := s.sessions.Get(ctx, r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	var after *domain.TextHistoryPosition
	if query.Has("cursor") {
		cursor, err := parseTextHistoryCursor(query.Get("cursor"), session.Name, chat, period)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		after = cursor
	}
	if session.Status != domain.SessionWorking {
		writeDomainError(w, domain.ErrSessionNotWorking)
		return
	}
	items, next, err := s.engine.ListTextHistory(ctx, session, chat, period, after)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	response := textHistoryResponse{Items: items}
	if next != nil {
		cursor := textHistoryCursor{Session: session.Name, Chat: chat, TextHistoryPeriod: period, TextHistoryPosition: *next}
		raw, err := json.Marshal(cursor)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		response.NextCursor = base64.RawURLEncoding.EncodeToString(raw)
	}
	if query.Get("download") == "true" {
		w.Header().Set("Content-Disposition", `attachment; filename="historico.json"`)
	}
	writeJSON(w, http.StatusOK, response)
}

func parseHistoryBound(values []string) (*int64, error) {
	if len(values) == 0 {
		return nil, nil
	}
	if len(values) != 1 || !historyBoundPattern.MatchString(values[0]) {
		return nil, domain.ErrInvalidInput
	}
	at, err := time.Parse(time.RFC3339, strings.ToUpper(values[0]))
	if err != nil {
		return nil, domain.ErrInvalidInput
	}
	millis := at.UnixMilli()
	return &millis, nil
}

func parseTextHistoryCursor(value, session, chat string, period domain.TextHistoryPeriod) (*domain.TextHistoryPosition, error) {
	if len(value) > maxHistoryCursorLength {
		return nil, domain.ErrInvalidInput
	}
	var cursor textHistoryCursor
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || json.Unmarshal(raw, &cursor) != nil ||
		cursor.Session != session || cursor.Chat != chat || cursor.Search != period.Search || cursor.LocalPinned != period.LocalPinned ||
		!sameHistoryBound(cursor.FromMS, period.FromMS) || !sameHistoryBound(cursor.ToMS, period.ToMS) ||
		cursor.Timestamp.IsZero() || cursor.From == "" || cursor.ID == "" {
		return nil, domain.ErrInvalidInput
	}
	return &cursor.TextHistoryPosition, nil
}

func sameHistoryBound(a, b *int64) bool {
	return a == b || (a != nil && b != nil && *a == *b)
}
