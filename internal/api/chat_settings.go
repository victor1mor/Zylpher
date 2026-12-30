package api

import (
	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
	"net/http"
	"strings"
)

func (s *Server) handleChangeChat(w http.ResponseWriter, r *http.Request) {
	var c domain.ChatChange
	if !decodeStrictJSON(w, r, &c) {
		return
	}
	jid, err := engine.ParseChatJID(c.Chat)
	if err != nil || c.Enabled == nil {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	c.Chat = jid.String()
	group := strings.HasSuffix(c.Chat, "@g.us")
	switch c.Action {
	case "star":
		if _, _, err := engine.ParseReactionTarget(c.Chat, c.Sender); err != nil || (!group && c.Sender != "") || !validMessageID(c.ID) {
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
	case "pin", "mute", "unread", "block":
		if c.ID != "" || c.Sender != "" || group && c.Action == "block" {
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
	default:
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
	if err := s.engine.ChangeChat(r.Context(), session, c); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
