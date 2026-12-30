package api

import (
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
)

func (s *Server) handleChangeChat(w http.ResponseWriter, r *http.Request) {
	var c domain.ChatChange
	if !decodeStrictJSON(w, r, &c) {
		return
	}
	jid, err := engine.ParseChatJID(c.Chat)
	if err != nil || c.Enabled == nil || (c.Action != "local_list" && c.List != "") {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	c.Chat = jid.String()
	group := strings.HasSuffix(c.Chat, "@g.us")
	switch c.Action {
	case "local_pin_message":
		author, err := engine.ParseIndividualChat(c.Sender)
		if err != nil || !validMessageID(c.ID) || len(c.ID) > 256 {
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
		c.Sender = author.String()
	case "local_list":
		if c.List == "" || c.List != strings.TrimSpace(c.List) || utf8.RuneCountInString(c.List) > 48 ||
			strings.ContainsFunc(c.List, unicode.IsControl) || c.ID != "" || c.Sender != "" {
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
	case "star":
		if _, _, err := engine.ParseReactionTarget(c.Chat, c.Sender); err != nil || (!group && c.Sender != "") || !validMessageID(c.ID) {
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
	case "pin", "mute", "unread", "block", "local_favorite", "local_alert", "local_unread":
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
	release, ok := s.reserveSend(w, r, session)
	if !ok {
		return
	}
	defer release()
	if err := s.engine.ChangeChat(r.Context(), session, c); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
