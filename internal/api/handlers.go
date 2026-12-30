package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	sessions, err := s.sessions.List(r.Context())
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sessions)
}

func (s *Server) handleGetSession(w http.ResponseWriter, r *http.Request) {
	session, err := s.sessions.Refresh(r.Context(), r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, session)
}

func (s *Server) handleGetSessionQR(w http.ResponseWriter, r *http.Request) {
	session, err := s.sessions.Get(r.Context(), r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	code, available, err := s.engine.QRCode(r.Context(), session)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if !available {
		writeError(w, http.StatusNotFound, "qr_unavailable", "QR code is not available")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"session": session.Name, "code": code})
}

func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}

	if s.cloud != nil && strings.EqualFold(strings.TrimSpace(request.Name), s.cloud.Name()) {
		writeDomainError(w, domain.ErrConflict)
		return
	}
	session, err := s.sessions.Create(r.Context(), request.Name)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, session)
}

func (s *Server) handleStartSession(w http.ResponseWriter, r *http.Request) {
	session, err := s.sessions.Start(r.Context(), r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, session)
}

func (s *Server) handleStopSession(w http.ResponseWriter, r *http.Request) {
	session, err := s.sessions.Stop(r.Context(), r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, session)
}

func (s *Server) handleLogoutSession(w http.ResponseWriter, r *http.Request) {
	session, err := s.sessions.Logout(r.Context(), r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, session)
}

func (s *Server) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	err := s.sessions.Delete(r.Context(), r.PathValue("name"), func(ctx context.Context, name string) error {
		if s.media != nil {
			if err := s.media.DeleteSession(name); err != nil {
				return err
			}
		}
		return s.webhook.DeleteSession(ctx, name)
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListChats(w http.ResponseWriter, r *http.Request) {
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
	chats, err := s.engine.ListChats(r.Context(), session)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, chats)
}

func (s *Server) handleDisappearingTimer(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Chat    string  `json:"chat"`
		Seconds *uint32 `json:"seconds"`
	}
	if !decodeStrictJSON(w, r, &request) {
		return
	}
	chat, err := engine.ParseChatJID(request.Chat)
	if err != nil || request.Seconds == nil {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	switch *request.Seconds {
	case 0, 86400, 604800, 7776000:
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
	if err := s.engine.SetDisappearingTimer(r.Context(), session, chat.String(), *request.Seconds); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSetChatArchived(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Chat     string `json:"chat"`
		Archived *bool  `json:"archived"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	chat, err := engine.ParseChatJID(request.Chat)
	if err != nil || request.Archived == nil {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	session, err := s.sessions.Get(r.Context(), r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if session.Status != domain.SessionWorking {
		writeDomainError(w, domain.ErrSessionNotWorking)
		return
	}
	release, err := s.sessions.BeginSend(session)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	defer release()
	err = s.engine.SetChatArchived(r.Context(), session, chat.String(), *request.Archived)
	if errors.Is(err, domain.ErrRemoteFailure) {
		writeError(w, http.StatusBadGateway, "remote_failure", "WhatsApp archive state update failed")
		return
	}
	if err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleCheckNumber(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Phone string `json:"phone"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	_, phone, err := engine.ParseDestination(request.Phone)
	if err != nil || strings.Contains(phone, "@") {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	session, err := s.sessions.Get(r.Context(), r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if session.Status != domain.SessionWorking {
		writeDomainError(w, domain.ErrSessionNotWorking)
		return
	}
	registered, err := s.engine.CheckNumber(r.Context(), session, phone)
	if errors.Is(err, domain.ErrRemoteFailure) {
		writeError(w, http.StatusBadGateway, "remote_failure", "WhatsApp number check failed")
		return
	}
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"registered": registered})
}

func (s *Server) handleMarkRead(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Sender string `json:"sender"`
		ID     string `json:"id"`
		Chat   string `json:"chat"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	chat, author, err := engine.ParseReactionTarget(request.Chat, request.Sender)
	if err != nil || !validMessageID(request.ID) || (request.Sender != "" && author.IsEmpty()) {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	session, err := s.sessions.Get(r.Context(), r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if session.Status != domain.SessionWorking {
		writeDomainError(w, domain.ErrSessionNotWorking)
		return
	}
	release, err := s.sessions.BeginSend(session)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	defer release()
	err = s.engine.MarkRead(r.Context(), session, chat.String(), request.ID, request.Sender)
	if errors.Is(err, domain.ErrRemoteFailure) {
		writeError(w, http.StatusBadGateway, "remote_failure", "WhatsApp read receipt failed")
		return
	}
	if err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSendChatPresence(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Chat  string `json:"chat"`
		State string `json:"state"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	chat, err := engine.ParseChatJID(request.Chat)
	if err != nil || (request.State != "composing" && request.State != "paused" && request.State != "recording") {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	session, err := s.sessions.Get(r.Context(), r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if session.Status != domain.SessionWorking {
		writeDomainError(w, domain.ErrSessionNotWorking)
		return
	}
	release, err := s.sessions.BeginSend(session)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	defer release()
	err = s.engine.SendChatPresence(r.Context(), session, chat.String(), request.State)
	if errors.Is(err, domain.ErrRemoteFailure) {
		writeError(w, http.StatusBadGateway, "remote_failure", "WhatsApp chat presence failed")
		return
	}
	if err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListContacts(w http.ResponseWriter, r *http.Request) {
	session, err := s.sessions.Get(r.Context(), r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if session.Status != domain.SessionWorking {
		writeDomainError(w, domain.ErrSessionNotWorking)
		return
	}
	contacts, err := s.engine.ListContacts(r.Context(), session)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, contacts)
}

func (s *Server) handleListGroups(w http.ResponseWriter, r *http.Request) {
	session, err := s.sessions.Get(r.Context(), r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if session.Status != domain.SessionWorking {
		writeDomainError(w, domain.ErrSessionNotWorking)
		return
	}
	groups, err := s.engine.ListGroups(r.Context(), session)
	if err != nil {
		writeGroupQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, groups)
}

func (s *Server) handleCreateGroup(w http.ResponseWriter, r *http.Request) {
	var request domain.CreateGroupRequest
	if !decodeStrictJSON(w, r, &request) {
		return
	}
	request.Name = strings.TrimSpace(request.Name)
	participant, err := engine.ParseIndividualChat(request.Participant)
	if err != nil || (request.HistorySharing != "" && request.HistorySharing != "admin_share" && request.HistorySharing != "all_member_share") || request.Name == "" || utf8.RuneCountInString(request.Name) > 25 {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	request.Participant = participant.String()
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

	group, err := s.engine.CreateGroup(r.Context(), session, request)
	if errors.Is(err, domain.ErrRemoteFailure) {
		writeError(w, http.StatusBadGateway, "remote_failure", "WhatsApp group creation could not be confirmed")
		return
	}
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, group)
}

func (s *Server) handleGetGroup(w http.ResponseWriter, r *http.Request) {
	session, jid, ok := s.groupTarget(w, r)
	if !ok {
		return
	}
	group, err := s.engine.GetGroup(r.Context(), session, jid)
	if err != nil {
		writeGroupQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, group)
}

func (s *Server) handleGetGroupInviteLink(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	session, jid, ok := s.groupTarget(w, r)
	if !ok {
		return
	}
	link, err := s.engine.GetGroupInviteLink(r.Context(), session, jid)
	if err != nil {
		writeGroupQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, domain.GroupInvite{Link: link})
}

func (s *Server) handleRevokeGroupInviteLink(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	session, jid, ok := s.groupTarget(w, r)
	if !ok {
		return
	}
	release, err := s.sessions.BeginSend(session)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	defer release()

	link, err := s.engine.RevokeGroupInviteLink(r.Context(), session, jid)
	switch {
	case errors.Is(err, domain.ErrGroupInviteForbidden):
		writeError(w, http.StatusForbidden, "group_invite_forbidden", "session cannot revoke the group invite link")
	case errors.Is(err, domain.ErrRemoteFailure):
		writeError(w, http.StatusBadGateway, "remote_failure", "WhatsApp invite revocation could not be confirmed")
	case err != nil:
		writeDomainError(w, err)
	default:
		writeJSON(w, http.StatusOK, domain.GroupInvite{Link: link})
	}
}

func (s *Server) handleListGroupParticipants(w http.ResponseWriter, r *http.Request) {
	session, jid, ok := s.groupTarget(w, r)
	if !ok {
		return
	}
	participants, err := s.engine.ListGroupParticipants(r.Context(), session, jid)
	if err != nil {
		writeGroupQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, participants)
}

func (s *Server) handleGroupMembership(w http.ResponseWriter, r *http.Request) {
	add := r.Method == http.MethodPost
	participantJID := r.PathValue("participant")
	if add {
		var request domain.GroupParticipantRequest
		if !decodeJSON(w, r, &request) {
			return
		}
		participantJID = request.JID
	}
	participant, err := engine.ParseIndividualChat(participantJID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	session, group, ok := s.groupTarget(w, r)
	if !ok {
		return
	}
	release, err := s.sessions.BeginSend(session)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	defer release()

	if add {
		result, err := s.engine.AddGroupParticipant(r.Context(), session, group, participant.String())
		if err != nil {
			writeGroupMembershipError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
		return
	}
	if err := s.engine.RemoveGroupParticipant(r.Context(), session, group, participant.String()); err != nil {
		writeGroupMembershipError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeGroupMembershipError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrRemoteFailure):
		writeError(w, http.StatusBadGateway, "remote_failure", "WhatsApp group membership change could not be confirmed")
	case errors.Is(err, domain.ErrGroupAdminForbidden):
		writeError(w, http.StatusForbidden, "group_admin_forbidden", "session cannot change group participants")
	default:
		writeDomainError(w, err)
	}
}

func (s *Server) handleSetGroupAdmin(w http.ResponseWriter, r *http.Request) {
	var request domain.GroupAdminRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	participant, err := engine.ParseIndividualChat(r.PathValue("participant"))
	if err != nil || request.IsAdmin == nil {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	session, jid, ok := s.groupTarget(w, r)
	if !ok {
		return
	}
	release, err := s.sessions.BeginSend(session)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	defer release()

	err = s.engine.SetGroupAdmin(r.Context(), session, jid, participant.String(), *request.IsAdmin)
	if errors.Is(err, domain.ErrRemoteFailure) {
		writeError(w, http.StatusBadGateway, "remote_failure", "WhatsApp group admin change could not be confirmed")
		return
	}
	if err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) groupTarget(w http.ResponseWriter, r *http.Request) (domain.Session, string, bool) {
	jid, err := engine.ParseGroupJID(r.PathValue("jid"))
	if err != nil {
		writeDomainError(w, err)
		return domain.Session{}, "", false
	}
	session, err := s.sessions.Get(r.Context(), r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return domain.Session{}, "", false
	}
	if session.Status != domain.SessionWorking {
		writeDomainError(w, domain.ErrSessionNotWorking)
		return domain.Session{}, "", false
	}
	return session, jid.String(), true
}

func writeGroupQueryError(w http.ResponseWriter, err error) {
	if errors.Is(err, domain.ErrRemoteFailure) {
		if recorder, ok := w.(errorRecorder); ok {
			recorder.recordError(err)
		}
		writeError(w, http.StatusBadGateway, "remote_failure", "WhatsApp group query failed")
		return
	}
	writeDomainError(w, err)
}

func (s *Server) handleSendText(w http.ResponseWriter, r *http.Request) {
	var request domain.TextMessageRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	s.sendText(w, r, request)
}

func (s *Server) handleVerifiedText(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Owner string `json:"owner"`
		To    string `json:"to"`
		Text  string `json:"text"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Owner) == "" || strings.HasSuffix(strings.TrimSpace(body.To), "@g.us") {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	if s.cloud != nil && r.PathValue("name") == s.cloud.Name() {
		writeDomainError(w, domain.ErrConflict)
		return
	}
	s.sendText(w, r, domain.TextMessageRequest{Owner: body.Owner, To: body.To, Text: body.Text})
}

func (s *Server) sendText(w http.ResponseWriter, r *http.Request, request domain.TextMessageRequest) {
	_, to, err := engine.ParseDestination(request.To)
	if err != nil || strings.TrimSpace(request.Text) == "" {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	request.To = to
	if s.cloud != nil && r.PathValue("name") == s.cloud.Name() {
		if strings.HasSuffix(r.URL.Path, "/conditional") {
			writeError(w, 412, "session_changed", "session version changed")
			return
		}
		s.sendCloudText(w, r, request)
		return
	}
	if !validTextContext(request) {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}

	session, err := s.sessions.Get(r.Context(), r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if session.Status != domain.SessionWorking {
		writeDomainError(w, domain.ErrSessionNotWorking)
		return
	}

	release, ok := s.reserveSend(w, r, session)
	if !ok {
		return
	}
	defer release()

	result, err := s.engine.SendText(r.Context(), session, request)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	s.writeSentText(w, r, result)
}

func (s *Server) reserveSend(w http.ResponseWriter, r *http.Request, session domain.Session) (func(), bool) {
	version := ""
	if strings.HasSuffix(r.URL.Path, "/conditional") || len(r.Header.Values("If-Match")) > 0 {
		value := r.Header.Get("If-Match")
		if len(r.Header.Values("If-Match")) != 1 || len(value) < 3 || value[0] != '"' || value[len(value)-1] != '"' {
			writeDomainError(w, domain.ErrInvalidInput)
			return nil, false
		}
		version = value[1 : len(value)-1]
		if _, err := time.Parse(time.RFC3339Nano, version); err != nil {
			writeDomainError(w, domain.ErrInvalidInput)
			return nil, false
		}
	}
	release, err := s.sessions.BeginSendAt(session, version)
	if errors.Is(err, domain.ErrPrecondition) {
		writeError(w, http.StatusPreconditionFailed, "session_changed", "session version changed")
		return nil, false
	}
	if err != nil {
		writeDomainError(w, err)
		return nil, false
	}
	return release, true
}

func (s *Server) writeSentText(w http.ResponseWriter, r *http.Request, result domain.MessageResult) {
	s.dispatchWebhook(r, domain.WebhookEvent{
		ID:        result.ID,
		Event:     "message.sent",
		Session:   result.Session,
		Timestamp: result.Timestamp.UnixMilli(),
		Payload:   result,
	})
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleEditText(w http.ResponseWriter, r *http.Request) {
	var request struct {
		ID   string `json:"id"`
		Chat string `json:"chat"`
		Text string `json:"text"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	chat, err := engine.ParseChatJID(request.Chat)
	if err != nil || !validMessageID(request.ID) || strings.TrimSpace(request.Text) == "" {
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
	if err := s.engine.EditText(r.Context(), session, chat.String(), request.ID, request.Text); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRevokeMessage(w http.ResponseWriter, r *http.Request) {
	var request struct {
		ID   string `json:"id"`
		Chat string `json:"chat"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	chat, err := engine.ParseChatJID(request.Chat)
	if err != nil || !validMessageID(request.ID) {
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
	if err := s.engine.RevokeMessage(r.Context(), session, chat.String(), request.ID); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func validMessageID(id string) bool {
	return id != "" && !strings.ContainsFunc(id, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	})
}

func (s *Server) dispatchWebhook(r *http.Request, event domain.WebhookEvent) {
	if s.webhook == nil {
		return
	}

	// WhatsApp already accepted the send, even if the HTTP caller disconnected.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
	defer cancel()
	if err := s.webhook.Dispatch(ctx, event); err != nil {
		s.log.Warn("webhook dispatch failed", "event", event.Event)
	}
}
