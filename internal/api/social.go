package api

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
	"go.mau.fi/whatsmeow/types"
)

func (s *Server) registerSocial(mux *http.ServeMux) {
	const channels = "/sessions/{name}/channels"
	const channel = channels + "/{channel}"
	const communities = "/sessions/{name}/communities"
	const parent = communities + "/{community}"
	for pattern, action := range map[string]string{
		"GET " + channels:                                   "list",
		"POST " + channels:                                  "create",
		"POST " + channels + "/preview":                     "preview",
		"GET " + channel:                                    "channel",
		"PUT " + channel + "/follow":                        "follow",
		"DELETE " + channel + "/follow":                     "unfollow",
		"PATCH " + channel + "/mute":                        "mute",
		"GET " + channel + "/messages":                      "messages",
		"GET " + channel + "/updates":                       "updates",
		"POST " + channel + "/messages":                     "post",
		"PATCH " + channel + "/messages/{id}":               "edit",
		"DELETE " + channel + "/messages/{id}":              "revoke",
		"POST " + channel + "/messages/{serverId}/reaction": "reaction",
		"POST " + channel + "/messages/{serverId}/view":     "view",
		"GET " + communities:                                "communities",
		"POST " + communities:                               "createCommunity",
		"GET " + parent:                                     "community",
		"POST " + parent + "/groups":                        "createSubgroup",
		"PUT " + parent + "/groups/{child}":                 "link",
		"DELETE " + parent + "/groups/{child}":              "unlink",
	} {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) { s.handleSocial(w, r, action) })
	}
}

func socialPage(raw string, updates bool) (int, int, error) {
	query, err := url.ParseQuery(raw)
	if err != nil {
		return 0, 0, domain.ErrInvalidInput
	}
	limit, cursor := 25, 0
	field := "before"
	if updates {
		field = "after"
	}
	for key, values := range query {
		if len(values) != 1 {
			return 0, 0, domain.ErrInvalidInput
		}
		n, err := strconv.Atoi(values[0])
		if err != nil || n <= 0 {
			return 0, 0, domain.ErrInvalidInput
		}
		switch key {
		case "limit":
			if n > 100 {
				return 0, 0, domain.ErrInvalidInput
			}
			limit = n
		case field:
			cursor = n
		default:
			return 0, 0, domain.ErrInvalidInput
		}
	}
	return limit, cursor, nil
}

func (s *Server) handleSocial(w http.ResponseWriter, r *http.Request, action string) {
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	var jid types.JID
	var err error
	if target := r.PathValue("channel"); target != "" {
		jid, err = engine.ParseChannelJID(target)
	} else if target := r.PathValue("community"); target != "" {
		jid, err = engine.ParseGroupJID(target)
	}
	if err != nil {
		writeDomainError(w, err)
		return
	}
	var run func(engine.Social) (any, error)
	code := http.StatusOK
	invalid := func() { writeDomainError(w, domain.ErrInvalidInput) }
	switch action {
	case "list":
		run = func(c engine.Social) (any, error) { return c.Channels(ctx) }
	case "create":
		var body struct{ Name, Description string }
		if !decodeStrictJSON(w, r, &body) {
			return
		}
		code = http.StatusCreated
		run = func(c engine.Social) (any, error) { return c.CreateChannel(ctx, body.Name, body.Description) }
	case "preview":
		var body struct{ Invite string }
		if !decodeStrictJSON(w, r, &body) {
			return
		}
		run = func(c engine.Social) (any, error) { return c.PreviewChannel(ctx, body.Invite) }
	case "channel":
		run = func(c engine.Social) (any, error) { return c.Channel(ctx, jid) }
	case "follow", "unfollow":
		run = func(c engine.Social) (any, error) { return nil, c.SetChannelFollowing(ctx, jid, action == "follow") }
	case "mute":
		var body struct{ Muted *bool }
		if !decodeStrictJSON(w, r, &body) {
			return
		}
		if body.Muted == nil {
			invalid()
			return
		}
		run = func(c engine.Social) (any, error) { return nil, c.SetChannelMute(ctx, jid, *body.Muted) }
	case "messages", "updates":
		updates := action == "updates"
		count, cursor, err := socialPage(r.URL.RawQuery, updates)
		if err != nil {
			invalid()
			return
		}
		run = func(c engine.Social) (any, error) { return c.ChannelMessages(ctx, jid, count, cursor, updates) }
	case "post", "edit", "revoke":
		id := r.PathValue("id")
		if action != "post" && (!validMessageID(id) || len(id) > 128 || strings.ContainsAny(id, "/\\") || id == "." || id == "..") {
			invalid()
			return
		}
		var body struct{ Text string }
		if action != "revoke" {
			if !decodeStrictJSON(w, r, &body) {
				return
			}
			if strings.TrimSpace(body.Text) == "" {
				invalid()
				return
			}
		}
		run = func(c engine.Social) (any, error) { return c.PostChannel(ctx, jid, id, body.Text, action == "revoke") }
	case "reaction", "view":
		id, err := strconv.Atoi(r.PathValue("serverId"))
		if err != nil || id <= 0 || strconv.Itoa(id) != r.PathValue("serverId") {
			invalid()
			return
		}
		if action == "view" {
			run = func(c engine.Social) (any, error) { return nil, c.ViewChannel(ctx, jid, id) }
			break
		}
		var body struct{ Emoji *string }
		if !decodeStrictJSON(w, r, &body) {
			return
		}
		if body.Emoji == nil || len(*body.Emoji) > 64 || *body.Emoji != "" && !reactionEmoji.MatchString(*body.Emoji) {
			invalid()
			return
		}
		run = func(c engine.Social) (any, error) { return nil, c.ReactChannel(ctx, jid, id, *body.Emoji) }
	case "communities":
		run = func(c engine.Social) (any, error) { return c.Communities(ctx) }
	case "community":
		run = func(c engine.Social) (any, error) { return c.Community(ctx, jid) }
	case "createCommunity", "createSubgroup":
		var body struct{ Name string }
		if !decodeStrictJSON(w, r, &body) {
			return
		}
		code = http.StatusCreated
		run = func(c engine.Social) (any, error) { return c.CreateCommunityGroup(ctx, jid, body.Name) }
	case "link", "unlink":
		child, err := engine.ParseGroupJID(r.PathValue("child"))
		if err != nil || child == jid {
			invalid()
			return
		}
		run = func(c engine.Social) (any, error) { return nil, c.SetCommunityLink(ctx, jid, child, action == "link") }
	default:
		invalid()
		return
	}
	session, err := s.sessions.Get(ctx, r.PathValue("name"))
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
	provider, ok := s.engine.(interface {
		Social(domain.Session) (engine.Social, error)
	})
	if !ok {
		writeError(w, http.StatusNotImplemented, "social_unavailable", "channels and communities unavailable")
		return
	}
	driver, err := provider.Social(session)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	result, err := run(driver)
	switch {
	case errors.Is(err, engine.ErrChannelForbidden):
		writeError(w, http.StatusForbidden, "channel_forbidden", "session cannot perform this channel operation")
	case errors.Is(err, domain.ErrRemoteFailure):
		writeError(w, http.StatusBadGateway, "remote_failure", "WhatsApp operation could not be confirmed")
	case err != nil:
		writeDomainError(w, err)
	case result == nil:
		w.WriteHeader(http.StatusNoContent)
	default:
		writeJSON(w, code, result)
	}
}
