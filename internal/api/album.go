package api

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
)

func (s *Server) handleSendAlbum(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	_, to, parseErr := engine.ParseDestination(query.Get("to"))
	if err != nil || parseErr != nil || len(query) != 1 || len(query["to"]) != 1 {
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
	limit := s.maxMediaBytes()
	r.Body = http.MaxBytesReader(w, r.Body, limit+(64<<10))
	items, err := readAlbum(r, limit)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) || errors.Is(err, domain.ErrTooLarge) {
			writeDomainError(w, domain.ErrTooLarge)
		} else {
			writeDomainError(w, domain.ErrInvalidInput)
		}
		return
	}
	release, err := s.sessions.BeginSend(session)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	defer release()
	result, err := s.engine.SendAlbum(r.Context(), session, to, items)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	for _, sent := range result.Items {
		s.dispatchWebhook(r, domain.WebhookEvent{
			ID: sent.ID, Event: "message.sent", Session: session.Name, Timestamp: sent.Timestamp.UnixMilli(), Payload: sent,
		})
	}
	writeJSON(w, http.StatusOK, result)
}

func readAlbum(r *http.Request, remaining int64) ([]domain.MediaMessageRequest, error) {
	reader, err := r.MultipartReader()
	if err != nil {
		return nil, err
	}
	var items []domain.MediaMessageRequest
	for {
		part, err := reader.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if len(items) >= domain.MaxAlbumItems || part.FormName() != "media" ||
			len(part.Header.Values("Content-Type")) != 1 || len(part.Header.Values("Content-Disposition")) != 1 ||
			len(part.Header.Values("X-Zylpher-Caption")) > 1 || part.Header.Get("Content-Transfer-Encoding") != "" {
			return nil, domain.ErrInvalidInput
		}
		caption := part.Header.Get("X-Zylpher-Caption")
		contentType := part.Header.Get("Content-Type")
		major, _, _ := strings.Cut(contentType, "/")
		kind := domain.MediaKind(strings.ToLower(major))
		mimeType, ok := mediaType(kind, contentType, false)
		if !ok || (kind != domain.MediaImage && kind != domain.MediaVideo) ||
			!utf8.ValidString(caption) || utf8.RuneCountInString(caption) > maxCaptionRunes {
			return nil, domain.ErrInvalidInput
		}
		data, err := io.ReadAll(io.LimitReader(part, remaining+1))
		if err != nil {
			return nil, err
		}
		if len(data) == 0 {
			return nil, domain.ErrInvalidInput
		}
		remaining -= int64(len(data))
		if remaining < 0 {
			return nil, domain.ErrTooLarge
		}
		items = append(items, domain.MediaMessageRequest{Kind: kind, MimeType: mimeType, Caption: caption, Data: data})
	}
	if len(items) < 2 {
		return nil, domain.ErrInvalidInput
	}
	return items, nil
}
