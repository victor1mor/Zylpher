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
	var body struct {
		ID     string  `json:"id"`
		Chat   string  `json:"chat"`
		Emoji  *string `json:"emoji"`
		Sender string  `json:"sender"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	_, _, err := engine.ParseReactionTarget(body.Chat, body.Sender)
	if err != nil || !validMessageID(body.ID) || body.Emoji == nil || len(*body.Emoji) > 64 ||
		(*body.Emoji != "" && !reactionEmoji.MatchString(*body.Emoji)) {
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
	request := domain.ReactionRequest{ID: body.ID, Chat: body.Chat, Emoji: *body.Emoji, Sender: body.Sender}
	if err := s.engine.SendReaction(r.Context(), session, request); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
