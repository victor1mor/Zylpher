package api

import (
	"context"
	"net/http"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
)

func (s *Server) handleRequestHistory(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	chat, err := engine.ParseChatJID(r.PathValue("jid"))
	if err != nil || r.ContentLength != 0 || r.URL.RawQuery != "" {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	session, err := s.sessions.Get(r.Context(), r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	release, err := s.sessions.BeginSend(session)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	defer release()
	source, ok := s.engine.(interface {
		RequestHistory(context.Context, domain.Session, string) (string, error)
	})
	if !ok {
		writeDomainError(w, domain.ErrHistoryDisabled)
		return
	}
	id, err := source.RequestHistory(r.Context(), session, chat.String())
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "requested", "request_id": id, "limit": engine.HistoryRequestLimit})
}
