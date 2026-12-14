package api

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"runtime/trace"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
	"github.com/victor1mor/Zylpher/internal/media"
)

// defaultMaxMediaBytes applies when the router has no media store (sending only).
const defaultMaxMediaBytes = 16 << 20

const (
	maxCaptionRunes  = 1024
	maxFileNameRunes = 255
)

// allowedMedia lists the MIME types WhatsApp renders for each kind. Documents accept any type.
var allowedMedia = map[domain.MediaKind][]string{
	domain.MediaImage:       {"image/jpeg", "image/png", "image/webp"},
	domain.MediaAudio:       {"audio/ogg", "audio/mpeg", "audio/mp4", "audio/aac", "audio/amr"},
	domain.MediaVideo:       {"video/mp4", "video/3gpp"},
	domain.MediaSticker:     {"image/webp", "image/png", "image/jpeg"},
	domain.MediaStickerPack: {"application/zip"},
}

func (s *Server) maxMediaBytes() int64 {
	if s.media != nil {
		return s.media.MaxBytes()
	}
	return defaultMaxMediaBytes
}

// mediaType validates the Content-Type for the kind. Voice notes must be OGG/Opus.
func mediaType(kind domain.MediaKind, contentType string, voice bool) (string, bool) {
	mediatype, params, err := mime.ParseMediaType(contentType)
	if err != nil || !kind.Valid() {
		return "", false
	}
	if voice && (kind != domain.MediaAudio || mediatype != "audio/ogg") {
		return "", false
	}
	if allowed, limited := allowedMedia[kind]; limited {
		found := false
		for _, candidate := range allowed {
			if mediatype == candidate {
				found = true
				break
			}
		}
		if !found {
			return "", false
		}
	}
	return mime.FormatMediaType(mediatype, params), true
}

func validFileName(name string) bool {
	return utf8.RuneCountInString(name) <= maxFileNameRunes && !strings.ContainsAny(name, `/\`) && !strings.ContainsFunc(name, func(r rune) bool { return r < 0x20 })
}

// handleSendMedia sends one raw attachment using the options in the query string.
func (s *Server) handleSendMedia(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	_, to, err := engine.ParseDestination(query.Get("to"))
	kind := domain.MediaKind(query.Get("kind"))
	voice := query.Get("voice") == "true"
	gif := query.Get("gif") == "true"
	note := query.Get("video_note") == "true"
	var seconds uint64
	contentType, typeOK := mediaType(kind, r.Header.Get("Content-Type"), voice)
	baseType, _, _ := mime.ParseMediaType(contentType)
	convertSticker := kind == domain.MediaSticker && baseType != "image/webp"
	if gif || note {
		typeOK = typeOK && kind == domain.MediaVideo && baseType == "video/mp4" && !(gif && note)
	}
	if note {
		seconds, _ = strconv.ParseUint(query.Get("duration_seconds"), 10, 32)
	}
	caption := query.Get("caption")
	fileName := query.Get("file_name")
	packName := strings.TrimSpace(query.Get("pack_name"))
	if err != nil || !typeOK || utf8.RuneCountInString(caption) > maxCaptionRunes || !validFileName(fileName) ||
		(caption != "" && (kind == domain.MediaAudio || kind == domain.MediaSticker)) ||
		(kind == domain.MediaSticker && fileName != "") ||
		(kind == domain.MediaStickerPack && (fileName != "" || packName == "" || utf8.RuneCountInString(packName) > 128 || strings.ContainsFunc(packName, unicode.IsControl))) ||
		(kind != domain.MediaStickerPack && query.Has("pack_name")) ||
		(note && (seconds < 1 || seconds > 60 || caption != "" || fileName != "")) ||
		(!note && query.Has("duration_seconds")) {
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

	ctx, task := trace.NewTask(r.Context(), "media.send")
	defer task.End()
	readBody := trace.StartRegion(ctx, "media.read_body")
	maxBytes := s.maxMediaBytes()
	if kind == domain.MediaSticker && !convertSticker {
		maxBytes = min(maxBytes, engine.MaxAnimatedStickerBytes)
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBytes))
	readBody.End()
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		writeDomainError(w, domain.ErrTooLarge)
		return
	case err != nil:
		writeError(w, http.StatusBadRequest, "invalid_body", "could not read the media body")
		return
	case len(data) == 0:
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	animated := false
	var packStickers []domain.ReceivedPackSticker
	if kind == domain.MediaSticker {
		if convertSticker {
			data, err = makeSticker(ctx, data, baseType)
			if errors.Is(err, errStickerEncoderUnavailable) {
				writeError(w, http.StatusServiceUnavailable, "sticker_encoder_unavailable", "PNG and JPEG conversion requires FFmpeg with libwebp")
				return
			}
			if err != nil {
				writeDomainError(w, err)
				return
			}
			if int64(len(data)) > maxBytes {
				writeDomainError(w, domain.ErrTooLarge)
				return
			}
			contentType = "image/webp"
		}
		var valid bool
		animated, valid = engine.StickerFormat(data)
		if !animated && len(data) > engine.MaxStickerBytes {
			writeDomainError(w, domain.ErrTooLarge)
			return
		}
		if !valid {
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
	}
	if kind == domain.MediaStickerPack {
		data, packStickers, err = prepareStickerPack(data)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		if int64(len(data)) > maxBytes {
			writeDomainError(w, domain.ErrTooLarge)
			return
		}
	}

	release, err := s.sessions.BeginSend(session)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	defer release()

	result, err := s.engine.SendMedia(ctx, session, domain.MediaMessageRequest{
		To: to, Kind: kind, MimeType: contentType, Caption: caption, FileName: fileName, Voice: voice, Data: data,
		Animated: animated, GIF: gif, VideoNoteSeconds: uint32(seconds),
		PackName: packName, PackStickers: packStickers,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	webhookDispatch := trace.StartRegion(ctx, "media.webhook_dispatch")
	s.dispatchWebhook(r, domain.WebhookEvent{
		ID:        result.ID,
		Event:     "message.sent",
		Session:   session.Name,
		Timestamp: result.Timestamp.UnixMilli(),
		Payload:   result,
	})
	webhookDispatch.End()
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) mediaSession(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	if s.media == nil {
		writeError(w, http.StatusNotFound, "media_disabled", "media store is not enabled")
		return "", "", false
	}
	id := r.PathValue("id")
	if !media.ValidID(id) {
		writeDomainError(w, domain.ErrInvalidInput)
		return "", "", false
	}
	session, err := s.sessions.Get(r.Context(), r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return "", "", false
	}
	return session.Name, id, true
}

// handleGetMedia returns the bytes of a received attachment, never rendered by the browser.
func (s *Server) handleGetMedia(w http.ResponseWriter, r *http.Request) {
	session, id, ok := s.mediaSession(w, r)
	if !ok {
		return
	}
	item, data, err := s.media.Open(session, id)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	contentType := "application/octet-stream"
	if _, _, err := mime.ParseMediaType(item.MimeType); err == nil {
		contentType = item.MimeType
	}
	header := w.Header()
	header.Set("Content-Type", contentType)
	header.Set("Content-Length", strconv.Itoa(len(data)))
	header.Set("Content-Disposition", "attachment")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("X-Zylpher-SHA256", item.SHA256)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// handleDeleteMedia removes a fetched attachment from disk.
func (s *Server) handleDeleteMedia(w http.ResponseWriter, r *http.Request) {
	session, id, ok := s.mediaSession(w, r)
	if !ok {
		return
	}
	if err := s.media.Delete(session, id); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
