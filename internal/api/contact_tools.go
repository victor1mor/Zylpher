package api

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"go.mau.fi/whatsmeow/types"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
)

type contactToolsProvider interface {
	ContactTools(domain.Session) (engine.ContactTools, error)
}

func (s *Server) reserveWorkingSession(w http.ResponseWriter, r *http.Request) (domain.Session, func()) {
	session, err := s.sessions.Get(r.Context(), r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return domain.Session{}, nil
	}
	release, ok := s.reserveSend(w, r, session)
	if !ok {
		return domain.Session{}, nil
	}
	return session, release
}

func (s *Server) registerContactTools(mux *http.ServeMux) {
	const base = "/sessions/{name}/"
	mux.HandleFunc("POST "+base+"contacts/search", s.handleContactSearch)
	mux.HandleFunc("GET "+base+"contacts/{jid}", func(w http.ResponseWriter, r *http.Request) {
		s.withContactTools(w, r, func(c engine.ContactTools, jid types.JID) (any, error) {
			return c.Details(r.Context(), jid)
		})
	})
	mux.HandleFunc("GET "+base+"contacts/{jid}/blocked", func(w http.ResponseWriter, r *http.Request) {
		s.withContactTools(w, r, func(c engine.ContactTools, jid types.JID) (any, error) {
			blocked, err := c.Blocked(r.Context(), jid)
			return map[string]bool{"blocked": blocked}, err
		})
	})
	profile := func(w http.ResponseWriter, r *http.Request) {
		s.withContactTools(w, r, func(c engine.ContactTools, jid types.JID) (any, error) {
			return c.Profile(r.Context(), jid)
		})
	}
	business := func(w http.ResponseWriter, r *http.Request) {
		s.withContactTools(w, r, func(c engine.ContactTools, jid types.JID) (any, error) {
			return c.BusinessProfile(r.Context(), jid)
		})
	}
	mux.HandleFunc("GET "+base+"contacts/{jid}/business", business)
	mux.HandleFunc("GET "+base+"profile/business", business)
	mux.HandleFunc("POST "+base+"contacts/business/resolve", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Link string `json:"link"`
		}
		if !decodeStrictJSON(w, r, &body) {
			return
		}
		s.withContactTools(w, r, func(c engine.ContactTools, _ types.JID) (any, error) {
			return c.ResolveBusinessLink(r.Context(), body.Link)
		})
	})
	avatar := func(w http.ResponseWriter, r *http.Request) {
		s.withContactTools(w, r, func(c engine.ContactTools, jid types.JID) (any, error) {
			return c.Avatar(r.Context(), jid)
		})
	}
	mux.HandleFunc("GET "+base+"contacts/{jid}/profile", profile)
	mux.HandleFunc("GET "+base+"contacts/{jid}/avatar", avatar)
	mux.HandleFunc("GET "+base+"profile", profile)
	mux.HandleFunc("GET "+base+"profile/avatar", avatar)
	mux.HandleFunc("GET "+base+"profile/qr", func(w http.ResponseWriter, r *http.Request) {
		s.withContactTools(w, r, func(c engine.ContactTools, _ types.JID) (any, error) {
			link, err := c.QR(r.Context())
			return map[string]string{"link": link}, err
		})
	})
	mux.HandleFunc("POST "+base+"profile/qr/revoke", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-Match") == "" || r.ContentLength != 0 || r.URL.RawQuery != "" {
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
		s.withContactTools(w, r, func(c engine.ContactTools, _ types.JID) (any, error) {
			link, err := c.RevokeQR(r.Context())
			return map[string]string{"link": link}, err
		})
	})
	mux.HandleFunc("POST "+base+"contacts/qr/resolve", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Link string `json:"link"`
		}
		if !decodeStrictJSON(w, r, &body) {
			return
		}
		s.withContactTools(w, r, func(c engine.ContactTools, _ types.JID) (any, error) {
			return c.ResolveQR(r.Context(), body.Link)
		})
	})
	mux.HandleFunc("GET "+base+"privacy", func(w http.ResponseWriter, r *http.Request) {
		s.withContactTools(w, r, func(c engine.ContactTools, _ types.JID) (any, error) {
			return c.Privacy(r.Context())
		})
	})
	mux.HandleFunc("PATCH "+base+"privacy", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Setting string `json:"setting"`
			Value   string `json:"value"`
		}
		if !decodeStrictJSON(w, r, &body) {
			return
		}
		if r.Header.Get("If-Match") == "" || r.URL.RawQuery != "" || body.Setting == "" || body.Value == "" {
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
		s.withContactTools(w, r, func(c engine.ContactTools, _ types.JID) (any, error) {
			return body, c.SetPrivacy(r.Context(), body.Setting, body.Value)
		})
	})
	mux.HandleFunc("PATCH "+base+"profile/name", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		if !decodeStrictJSON(w, r, &body) {
			return
		}
		s.withContactTools(w, r, func(c engine.ContactTools, _ types.JID) (any, error) {
			return nil, c.SetName(r.Context(), body.Name)
		})
	})
	mux.HandleFunc("PATCH "+base+"profile/about", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Text    string `json:"text"`
			Seconds int    `json:"duration_seconds"`
		}
		if !decodeStrictJSON(w, r, &body) {
			return
		}
		s.withContactTools(w, r, func(c engine.ContactTools, _ types.JID) (any, error) {
			return nil, c.SetAbout(r.Context(), body.Text, body.Seconds)
		})
	})
}

func (s *Server) withContactTools(w http.ResponseWriter, r *http.Request, run func(engine.ContactTools, types.JID) (any, error)) {
	w.Header().Set("Cache-Control", "no-store")
	var jid types.JID
	if raw := r.PathValue("jid"); raw != "" {
		parsed, err := engine.ParseIndividualChat(raw)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		jid = parsed
	}
	session, release := s.reserveWorkingSession(w, r)
	if release == nil {
		return
	}
	defer release()
	provider, ok := s.engine.(contactToolsProvider)
	if !ok {
		writeError(w, http.StatusNotImplemented, "contacts_unavailable", "engine does not support contact tools")
		return
	}
	tools, err := provider.ContactTools(session)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	result, err := run(tools, jid)
	switch {
	case errors.Is(err, engine.ErrContactForbidden):
		writeError(w, http.StatusForbidden, "contact_forbidden", "operation forbidden by WhatsApp")
	case errors.Is(err, domain.ErrRemoteFailure):
		if recorder, ok := w.(errorRecorder); ok {
			recorder.recordError(err)
		}
		writeError(w, http.StatusBadGateway, "remote_failure", "WhatsApp contact operation could not be confirmed")
	case err != nil:
		writeDomainError(w, err)
	case result == nil:
		w.WriteHeader(http.StatusNoContent)
	default:
		writeJSON(w, http.StatusOK, result)
	}
}

func (s *Server) handleContactSearch(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var body struct {
		Query string `json:"query"`
		Limit *int   `json:"limit"`
	}
	if !decodeStrictJSON(w, r, &body) {
		return
	}
	limit := 100
	if body.Limit != nil {
		limit = *body.Limit
	}
	query := strings.ToLower(strings.TrimSpace(body.Query))
	if query == "" || utf8.RuneCountInString(query) > 128 || limit < 1 || limit > 100 {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	session, release := s.reserveWorkingSession(w, r)
	if release == nil {
		return
	}
	defer release()
	contacts, err := s.engine.ListContacts(r.Context(), session)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	matched := make([]domain.Contact, 0, min(limit, len(contacts)))
	for _, c := range contacts {
		if strings.Contains(strings.ToLower(c.Name), query) || strings.Contains(c.JID, query) {
			matched = append(matched, c)
			if len(matched) == limit {
				break
			}
		}
	}
	writeJSON(w, http.StatusOK, matched)
}
