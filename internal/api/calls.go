package api

import (
	"context"
	"net/http"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
)

func (s *Server) handleRejectCall(w http.ResponseWriter, r *http.Request) {
	var body struct {
		From string `json:"from"`
		ID   string `json:"id"`
	}
	if !decodeStrictJSON(w, r, &body) {
		return
	}
	from, err := engine.ParseIndividualChat(body.From)
	if err != nil || !validMessageID(body.ID) || len(body.ID) > 256 {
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
	calls, ok := s.engine.(interface {
		RejectCall(context.Context, domain.Session, string, string) error
	})
	if !ok {
		writeDomainError(w, domain.ErrConflict)
		return
	}
	if err := calls.RejectCall(r.Context(), session, from.String(), body.ID); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
