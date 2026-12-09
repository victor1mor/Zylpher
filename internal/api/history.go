package api

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
)

const maxHistoryCursorLength = 4096

type textHistoryCursor struct {
	Session string `json:"session"`
	Chat    string `json:"chat"`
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
	session, err := s.sessions.Get(ctx, r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	var after *domain.TextHistoryPosition
	if query.Has("cursor") {
		cursor, err := parseTextHistoryCursor(query.Get("cursor"), session.Name, chat)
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
	items, next, err := s.engine.ListTextHistory(ctx, session, chat, after)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	response := textHistoryResponse{Items: items}
	if next != nil {
		cursor := textHistoryCursor{Session: session.Name, Chat: chat, TextHistoryPosition: *next}
		raw, err := json.Marshal(cursor)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		response.NextCursor = base64.RawURLEncoding.EncodeToString(raw)
	}
	writeJSON(w, http.StatusOK, response)
}

func parseTextHistoryCursor(value, session, chat string) (*domain.TextHistoryPosition, error) {
	if len(value) > maxHistoryCursorLength {
		return nil, domain.ErrInvalidInput
	}
	var cursor textHistoryCursor
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || json.Unmarshal(raw, &cursor) != nil ||
		cursor.Session != session || cursor.Chat != chat ||
		cursor.Timestamp.IsZero() || cursor.From == "" || cursor.ID == "" {
		return nil, domain.ErrInvalidInput
	}
	return &cursor.TextHistoryPosition, nil
}
