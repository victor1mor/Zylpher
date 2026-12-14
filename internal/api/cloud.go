package api

import (
	"net/http"
	"strings"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
)

func (s *Server) handleSendHelloWorld(w http.ResponseWriter, r *http.Request) {
	if s.cloud == nil || r.PathValue("name") != s.cloud.Name() {
		writeDomainError(w, domain.ErrNotFound)
		return
	}
	var request struct {
		To string `json:"to"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	_, phone, err := engine.ParseDestination(request.To)
	if err != nil || strings.Contains(phone, "@") {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	id, err := s.cloud.SendHelloWorld(r.Context(), phone)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id, "status": "accepted"})
}
