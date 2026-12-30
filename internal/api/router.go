package api

import (
	"log/slog"
	"net/http"

	"github.com/victor1mor/Zylpher/internal/cloud"
	"github.com/victor1mor/Zylpher/internal/engine"
	"github.com/victor1mor/Zylpher/internal/media"
	"github.com/victor1mor/Zylpher/internal/session"
	"github.com/victor1mor/Zylpher/internal/webhook"
)

type Server struct {
	log      *slog.Logger
	sessions *session.Manager
	engine   engine.Engine
	webhook  *webhook.Dispatcher
	media    *media.Store
	cloud    *cloud.Sender
}

func NewRouter(log *slog.Logger, sessions *session.Manager, eng engine.Engine, webhooks *webhook.Dispatcher) http.Handler {
	return NewRouterWithMedia(log, sessions, eng, webhooks, nil)
}

// NewRouterWithMedia also serves the received attachments kept in store (nil disables them).
func NewRouterWithMedia(log *slog.Logger, sessions *session.Manager, eng engine.Engine, webhooks *webhook.Dispatcher, store *media.Store) http.Handler {
	return NewRouterWithCloud(log, sessions, eng, webhooks, store, nil)
}

func NewRouterWithCloud(log *slog.Logger, sessions *session.Manager, eng engine.Engine, webhooks *webhook.Dispatcher, store *media.Store, sender *cloud.Sender) http.Handler {
	if log == nil {
		log = slog.Default()
	}
	if sessions == nil {
		sessions = session.NewManager()
	}
	if eng == nil {
		eng = engine.NewFake()
	}

	server := &Server{log: log, sessions: sessions, engine: eng, webhook: webhooks, media: store, cloud: sender}
	mux := http.NewServeMux()
	server.registerGroupAdmin(mux)
	server.registerSocial(mux)
	server.registerContactTools(mux)
	server.registerLabels(mux)
	mux.HandleFunc("POST /sessions/{name}/chats/{jid}/history/request", server.handleRequestHistory)
	mux.HandleFunc("POST /sessions/{name}/calls/reject", server.handleRejectCall)
	mux.HandleFunc("GET /health", server.handleHealth)
	mux.HandleFunc("GET /metrics", server.handleMetrics)
	mux.HandleFunc("GET /sessions", server.handleListSessions)
	mux.HandleFunc("GET /sessions/{name}", server.handleGetSession)
	mux.HandleFunc("DELETE /sessions/{name}", server.handleDeleteSession)
	mux.HandleFunc("GET /sessions/{name}/qr", server.handleGetSessionQR)
	mux.HandleFunc("POST /sessions", server.handleCreateSession)
	mux.HandleFunc("POST /sessions/{name}/start", server.handleStartSession)
	mux.HandleFunc("POST /sessions/{name}/stop", server.handleStopSession)
	mux.HandleFunc("POST /sessions/{name}/logout", server.handleLogoutSession)
	mux.HandleFunc("GET /sessions/{name}/contacts", server.handleListContacts)
	mux.HandleFunc("GET /sessions/{name}/statuses", server.handleStatuses)
	mux.HandleFunc("GET /sessions/{name}/statuses/audience", server.handleStatuses)
	mux.HandleFunc("POST /sessions/{name}/statuses/{id}/view", server.handleStatusAction)
	mux.HandleFunc("POST /sessions/{name}/statuses/{id}/reply", server.handleStatusAction)
	mux.HandleFunc("POST /sessions/{name}/statuses/{id}/reaction", server.handleStatusAction)
	mux.HandleFunc("POST /sessions/{name}/numbers/check", server.handleCheckNumber)
	mux.HandleFunc("POST /sessions/{name}/messages/read", server.handleMarkRead)
	mux.HandleFunc("POST /sessions/{name}/presence", server.handleSendChatPresence)
	mux.HandleFunc("GET /sessions/{name}/chats", server.handleListChats)
	mux.HandleFunc("GET /sessions/{name}/chats/{jid}/messages", server.handleListTextHistory)
	mux.HandleFunc("GET /sessions/{name}/chats/{jid}/polls/{id}", server.handlePollTally)
	mux.HandleFunc("POST /sessions/{name}/chats/{jid}/polls/{id}/close-tally", server.handlePollTally)
	mux.HandleFunc("POST /sessions/{name}/chats/settings", server.handleChangeChat)
	mux.HandleFunc("POST /sessions/{name}/chats/archive", server.handleSetChatArchived)
	mux.HandleFunc("POST /sessions/{name}/chats/disappearing", server.handleDisappearingTimer)
	mux.HandleFunc("GET /sessions/{name}/groups", server.handleListGroups)
	mux.HandleFunc("POST /sessions/{name}/groups", server.handleCreateGroup)
	mux.HandleFunc("GET /sessions/{name}/groups/{jid}", server.handleGetGroup)
	mux.HandleFunc("GET /sessions/{name}/groups/{jid}/participants", server.handleListGroupParticipants)
	mux.HandleFunc("GET /sessions/{name}/groups/{jid}/invite", server.handleGetGroupInviteLink)
	mux.HandleFunc("POST /sessions/{name}/groups/{jid}/invite/revoke", server.handleRevokeGroupInviteLink)
	mux.HandleFunc("POST /sessions/{name}/groups/{jid}/participants", server.handleGroupMembership)
	mux.HandleFunc("PATCH /sessions/{name}/groups/{jid}/participants/{participant}", server.handleSetGroupAdmin)
	mux.HandleFunc("DELETE /sessions/{name}/groups/{jid}/participants/{participant}", server.handleGroupMembership)
	mux.HandleFunc("POST /sessions/{name}/messages/text", server.handleSendText)
	mux.HandleFunc("POST /sessions/{name}/messages/text/conditional", server.handleSendText)
	mux.HandleFunc("POST /sessions/{name}/messages/media/conditional", server.handleSendMedia)
	mux.HandleFunc("POST /sessions/{name}/messages/text/verified", server.handleVerifiedText)
	mux.HandleFunc("POST /sessions/{name}/messages/template", server.handleSendTemplate)
	mux.HandleFunc("POST /sessions/{name}/messages/template/custom", server.handleSendTemplate)
	mux.HandleFunc("POST /sessions/{name}/messages/edit", server.handleEditText)
	mux.HandleFunc("POST /sessions/{name}/messages/revoke", server.handleRevokeMessage)
	mux.HandleFunc("POST /sessions/{name}/messages/reaction", server.handleSendReaction)
	mux.HandleFunc("POST /sessions/{name}/messages/location", server.handleSendLocation)
	mux.HandleFunc("POST /sessions/{name}/messages/contact", server.handleSendContact)
	mux.HandleFunc("POST /sessions/{name}/messages/poll", server.handleSendPoll)
	mux.HandleFunc("POST /sessions/{name}/messages/poll/vote", server.handleSendPollVote)
	mux.HandleFunc("POST /sessions/{name}/messages/media", server.handleSendMedia)
	mux.HandleFunc("POST /sessions/{name}/messages/album", server.handleSendAlbum)
	mux.HandleFunc("GET /sessions/{name}/media/{id}", server.handleGetMedia)
	mux.HandleFunc("DELETE /sessions/{name}/media/{id}", server.handleDeleteMedia)
	return server.logServerErrors(mux)
}
