package api

import (
	"bytes"
	"errors"
	"image/jpeg"
	"io"
	"mime"
	"net/http"

	"go.mau.fi/whatsmeow/types"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
)

type groupAdminProvider interface {
	GroupAdmin(domain.Session) (engine.GroupAdmin, error)
}

func (s *Server) registerGroupAdmin(mux *http.ServeMux) {
	const groups = "/sessions/{name}/groups/"
	const target = groups + "{jid}/"
	mux.HandleFunc("PATCH "+target+"name", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		if !decodeStrictJSON(w, r, &body) {
			return
		}
		s.withGroupAdmin(w, r, func(a engine.GroupAdmin, jid types.JID) (any, error) {
			return nil, a.Rename(r.Context(), jid, body.Name)
		})
	})
	mux.HandleFunc("PATCH "+target+"description", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Description *string `json:"description"`
		}
		if !decodeStrictJSON(w, r, &body) {
			return
		}
		if body.Description == nil {
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
		s.withGroupAdmin(w, r, func(a engine.GroupAdmin, jid types.JID) (any, error) {
			return nil, a.SetDescription(r.Context(), jid, *body.Description)
		})
	})
	mux.HandleFunc("PUT "+target+"photo", s.handleGroupPhoto)
	mux.HandleFunc("DELETE "+target+"photo", func(w http.ResponseWriter, r *http.Request) {
		s.withGroupAdmin(w, r, func(a engine.GroupAdmin, jid types.JID) (any, error) {
			return nil, a.SetPhoto(r.Context(), jid, nil)
		})
	})
	mux.HandleFunc("GET "+target+"permissions", func(w http.ResponseWriter, r *http.Request) {
		s.withGroupAdmin(w, r, func(a engine.GroupAdmin, jid types.JID) (any, error) {
			return a.Permissions(r.Context(), jid)
		})
	})
	mux.HandleFunc("PATCH "+target+"permissions", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Permission string `json:"permission"`
			Enabled    *bool  `json:"enabled"`
		}
		if !decodeStrictJSON(w, r, &body) {
			return
		}
		if body.Enabled == nil {
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
		s.withGroupAdmin(w, r, func(a engine.GroupAdmin, jid types.JID) (any, error) {
			return nil, a.SetPermission(r.Context(), jid, body.Permission, *body.Enabled)
		})
	})
	mux.HandleFunc("POST "+groups+"invites/preview", func(w http.ResponseWriter, r *http.Request) {
		var body domain.GroupInvite
		if !decodeStrictJSON(w, r, &body) {
			return
		}
		s.withGroupAdmin(w, r, func(a engine.GroupAdmin, _ types.JID) (any, error) {
			return a.Preview(r.Context(), body.Link)
		})
	})
	mux.HandleFunc("POST "+groups+"invites/join", func(w http.ResponseWriter, r *http.Request) {
		var body domain.GroupInvite
		if !decodeStrictJSON(w, r, &body) {
			return
		}
		s.withGroupAdmin(w, r, func(a engine.GroupAdmin, _ types.JID) (any, error) {
			jid, err := a.Join(r.Context(), body.Link)
			return map[string]string{"jid": jid}, err
		})
	})
	mux.HandleFunc("POST "+target+"leave", func(w http.ResponseWriter, r *http.Request) {
		s.withGroupAdmin(w, r, func(a engine.GroupAdmin, jid types.JID) (any, error) {
			return nil, a.Leave(r.Context(), jid)
		})
	})
	mux.HandleFunc("GET "+target+"requests", func(w http.ResponseWriter, r *http.Request) {
		s.withGroupAdmin(w, r, func(a engine.GroupAdmin, jid types.JID) (any, error) {
			return a.Requests(r.Context(), jid)
		})
	})
	mux.HandleFunc("PATCH "+target+"requests/{participant}", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Action string `json:"action"`
		}
		if !decodeStrictJSON(w, r, &body) {
			return
		}
		participant, err := engine.ParseIndividualChat(r.PathValue("participant"))
		if err != nil {
			writeDomainError(w, err)
			return
		}
		s.withGroupAdmin(w, r, func(a engine.GroupAdmin, jid types.JID) (any, error) {
			return nil, a.Decide(r.Context(), jid, participant, body.Action)
		})
	})
}

func (s *Server) withGroupAdmin(w http.ResponseWriter, r *http.Request, run func(engine.GroupAdmin, types.JID) (any, error)) {
	w.Header().Set("Cache-Control", "no-store")
	var group types.JID
	if raw := r.PathValue("jid"); raw != "" {
		jid, err := engine.ParseGroupJID(raw)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		group = jid
	}
	session, release := s.reserveWorkingSession(w, r)
	if release == nil {
		return
	}
	defer release()
	provider, ok := s.engine.(groupAdminProvider)
	if !ok {
		writeError(w, http.StatusNotImplemented, "group_admin_unavailable", "engine does not support group administration")
		return
	}
	admin, err := provider.GroupAdmin(session)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	result, err := run(admin, group)
	switch {
	case errors.Is(err, domain.ErrGroupAdminForbidden):
		writeError(w, http.StatusForbidden, "group_admin_forbidden", "session cannot perform this group operation")
	case errors.Is(err, domain.ErrRemoteFailure):
		if recorder, ok := w.(errorRecorder); ok {
			recorder.recordError(err)
		}
		writeError(w, http.StatusBadGateway, "remote_failure", "WhatsApp group operation could not be confirmed")
	case err != nil:
		writeDomainError(w, err)
	case result == nil:
		w.WriteHeader(http.StatusNoContent)
	default:
		writeJSON(w, http.StatusOK, result)
	}
}

const maxGroupPhoto = 4 << 20

func (s *Server) handleGroupPhoto(w http.ResponseWriter, r *http.Request) {
	kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || (kind != "image/jpeg" && kind != "application/octet-stream") {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	photo, err := io.ReadAll(io.LimitReader(r.Body, maxGroupPhoto+1))
	if err != nil {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	if len(photo) > maxGroupPhoto {
		writeDomainError(w, domain.ErrTooLarge)
		return
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(photo))
	if err != nil || cfg.Width > 2048 || cfg.Height > 2048 {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	decoded, err := jpeg.Decode(bytes.NewReader(photo))
	if err != nil {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	// Strip EXIF (including GPS), comments and trailing bytes from the public photo.
	var clean bytes.Buffer
	if err := jpeg.Encode(&clean, decoded, &jpeg.Options{Quality: 90}); err != nil {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	if clean.Len() > maxGroupPhoto {
		writeDomainError(w, domain.ErrTooLarge)
		return
	}
	s.withGroupAdmin(w, r, func(a engine.GroupAdmin, jid types.JID) (any, error) {
		return nil, a.SetPhoto(r.Context(), jid, clean.Bytes())
	})
}
