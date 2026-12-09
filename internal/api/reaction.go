package api

import (
	"net/http"
	"regexp"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
)

// ponytail: Check sequence shape and length here. WhatsApp decides which emoji it supports.
const reactionSymbol = `[\p{So}‼⁉↔↕↖↗↘↙↩↪〰〽]️?[🏻-🏿]?`

var reactionEmoji = regexp.MustCompile(`^(?:[#*0-9]️?\x{20E3}|[🇦-🇿]{2}|🏴[\x{E0020}-\x{E007E}]+\x{E007F}|` + reactionSymbol + `(?:\x{200D}` + reactionSymbol + `)*)$`)

func (s *Server) handleSendReaction(w http.ResponseWriter, r *http.Request) {
	var request struct {
		ID    string `json:"id"`
		Chat  string `json:"chat"`
		Emoji string `json:"emoji"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	chat, err := engine.ParseIndividualChat(request.Chat)
	if err != nil || !validMessageID(request.ID) || len(request.Emoji) > 64 || !reactionEmoji.MatchString(request.Emoji) {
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
	if err := s.engine.SendReaction(r.Context(), session, chat.String(), request.ID, request.Emoji); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
