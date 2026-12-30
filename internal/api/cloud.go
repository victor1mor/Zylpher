package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
)

func (s *Server) sendCloudText(w http.ResponseWriter, r *http.Request, request domain.TextMessageRequest) {
	if request.Context != nil {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	if !s.cloudAvailable(w, r) {
		return
	}
	id, err := s.cloud.SendText(r.Context(), request.To, request.Text)
	s.writeCloudResult(w, r, request.To, id, err)
}

func (s *Server) cloudAvailable(w http.ResponseWriter, r *http.Request) bool {
	// A router constructed with an existing QR session must not redirect its messages.
	if _, err := s.sessions.Get(r.Context(), s.cloud.Name()); !errors.Is(err, domain.ErrNotFound) {
		if err == nil {
			err = domain.ErrConflict
		}
		writeDomainError(w, err)
		return false
	}
	return true
}

func (s *Server) writeCloudResult(w http.ResponseWriter, r *http.Request, to, id string, err error) {
	if err != nil {
		writeDomainError(w, err)
		return
	}
	s.writeSentText(w, r, domain.MessageResult{
		ID: id, Session: s.cloud.Name(), To: to, Status: "sent", Timestamp: time.Now().UTC(),
	})
}

func (s *Server) handleSendTemplate(w http.ResponseWriter, r *http.Request) {
	if s.cloud == nil || r.PathValue("name") != s.cloud.Name() {
		writeDomainError(w, domain.ErrNotFound)
		return
	}
	if !s.cloudAvailable(w, r) {
		return
	}
	var request struct {
		To         string
		Name       string
		Language   string
		Parameters []string
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	_, phone, err := engine.ParseDestination(request.To)
	if err != nil || strings.Contains(phone, "@") {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	var id string
	if strings.HasSuffix(r.URL.Path, "/template") {
		if request.Name != "" || request.Language != "" || len(request.Parameters) != 0 {
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
		id, err = s.cloud.SendHelloWorld(r.Context(), phone)
	} else {
		id, err = s.cloud.SendTemplate(r.Context(), phone, request.Name, request.Language, request.Parameters)
	}
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id, "status": "accepted"})
}
