package api

import (
	"net/http"
	"path"
	"strings"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
)

func (s *Server) handleStatuses(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	session, err := s.sessions.Get(r.Context(), r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if session.Status != domain.SessionWorking {
		writeDomainError(w, domain.ErrSessionNotWorking)
		return
	}
	var result any
	if path.Base(r.Pattern) == "audience" {
		result, err = s.engine.GetStatusAudience(r.Context(), session)
	} else {
		result, err = s.engine.ListStatuses(r.Context(), session)
	}
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleStatusAction(w http.ResponseWriter, r *http.Request) {
	var body struct {
		From  string  `json:"from"`
		Text  *string `json:"text"`
		Emoji *string `json:"emoji"`
	}
	if !decodeStrictJSON(w, r, &body) {
		return
	}
	req := domain.StatusAction{ID: r.PathValue("id"), From: body.From, Action: path.Base(r.Pattern)}
	author, err := engine.ParseIndividualChat(req.From)
	if err != nil || author.String() != req.From || !validMessageID(req.ID) ||
		(req.Action == "reply") != (body.Text != nil) || (req.Action == "reaction") != (body.Emoji != nil) {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	if body.Text != nil {
		req.Text = *body.Text
		if strings.TrimSpace(req.Text) == "" {
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
	}
	if body.Emoji != nil {
		req.Emoji = *body.Emoji
		if len(req.Emoji) > 64 || (req.Emoji != "" && !reactionEmoji.MatchString(req.Emoji)) {
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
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
	if err := s.engine.InteractWithStatus(r.Context(), session, req); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
