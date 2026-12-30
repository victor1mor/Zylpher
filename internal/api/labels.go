package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
)

func (s *Server) registerLabels(mux *http.ServeMux) {
	const base = "/sessions/{name}/labels"
	mux.HandleFunc("GET "+base, s.handleLabels)
	mux.HandleFunc("PATCH "+base+"/{label}", s.handleLabels)
	mux.HandleFunc("PUT "+base+"/{label}/chats/{jid}", s.handleLabels)
	mux.HandleFunc("PUT "+base+"/{label}/chats/{jid}/messages/{id}", s.handleLabels)
}

func (s *Server) handleLabels(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var change *domain.LabelChange
	if id := r.PathValue("label"); id != "" {
		if !engine.ValidLabelID(id) {
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
		change = &domain.LabelChange{ID: id}
		if r.Method == "PATCH" {
			var body struct{ Revision, Name string }
			if !decodeStrictJSON(w, r, &body) {
				return
			}
			if strings.TrimSpace(body.Name) == "" {
				writeDomainError(w, domain.ErrInvalidInput)
				return
			}
			change.Name, change.Revision = body.Name, body.Revision
		} else {
			var body struct {
				Revision string
				Labeled  *bool
			}
			if !decodeStrictJSON(w, r, &body) {
				return
			}
			chat, err := engine.ParseChatJID(r.PathValue("jid"))
			message := r.PathValue("id")
			if err != nil || body.Labeled == nil || message != "" && (!validMessageID(message) || len(message) > 256 || strings.HasSuffix(chat.String(), "@g.us")) {
				writeDomainError(w, domain.ErrInvalidInput)
				return
			}
			change.Chat, change.MessageID, change.Revision, change.Labeled = chat.String(), message, body.Revision, body.Labeled
		}
		if change.Revision == "" {
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
	}
	session, release := s.reserveWorkingSession(w, r)
	if release == nil {
		return
	}
	defer release()
	labels, ok := s.engine.(interface {
		BusinessLabels(context.Context, domain.Session, *domain.LabelChange) ([]domain.BusinessLabel, error)
	})
	if !ok {
		writeDomainError(w, domain.ErrConflict)
		return
	}
	result, err := labels.BusinessLabels(r.Context(), session, change)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if change == nil {
		writeJSON(w, http.StatusOK, result)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
