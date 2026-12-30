package api

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os/exec"
	"runtime/trace"
	"strconv"
	"strings"
	"time"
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

// Only one full-size JPEG is decoded at a time, outside the session send lock.
var hdDecodeSlot = make(chan struct{}, 1)

func sdPreview(ctx context.Context, data []byte) ([]byte, error) {
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	long := max(cfg.Width, cfg.Height)
	if err != nil || long < 1280 || long > 4096 || min(cfg.Width, cfg.Height) < 720 ||
		!bytes.HasSuffix(data, []byte{0xff, 0xd9}) {
		return nil, domain.ErrInvalidInput
	}
	select {
	case hdDecodeSlot <- struct{}{}:
		defer func() { <-hdDecodeSlot }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	src, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil || src.Bounds().Dx() != cfg.Width || src.Bounds().Dy() != cfg.Height {
		return nil, domain.ErrInvalidInput
	}
	width, height := (cfg.Width*640+long/2)/long, (cfg.Height*640+long/2)/long
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	// ponytail: sample pixel centers for the small preview. The original JPEG is sent verbatim.
	for y := range height {
		sy := (2*y + 1) * cfg.Height / (2 * height)
		for x := range width {
			dst.Set(x, y, src.At((2*x+1)*cfg.Width/(2*width), sy))
		}
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, dst, &jpeg.Options{Quality: 80}); err != nil {
		return nil, err
	}
	return encoded.Bytes(), nil
}

var errVideoEncoderUnavailable = errors.New("video encoder unavailable")

// ponytail: accept only flat, fast-start MP4 with 32-bit boxes. Fragmented
// uploads and arbitrary track layouts need a full demuxer with seeking.
func mp4Box(data []byte, kind string) ([]byte, []byte) {
	if len(data) < 8 || string(data[4:8]) != kind {
		return nil, nil
	}
	n := binary.BigEndian.Uint32(data)
	if n < 8 || uint64(n) > uint64(len(data)) {
		return nil, nil
	}
	return data[8:n], data[n:]
}

type videoOutput struct {
	buf      bytes.Buffer
	limit    int64
	overflow bool
}

func (o *videoOutput) Write(p []byte) (int, error) {
	if int64(o.buf.Len()+len(p)) > o.limit {
		o.overflow = true
		return 0, domain.ErrTooLarge
	}
	return o.buf.Write(p)
}

func sdVideo(ctx context.Context, data []byte, limit int64) ([]byte, uint32, error) {
	brand, rest := mp4Box(data, "ftyp")
	movie, rest := mp4Box(rest, "moov")
	header, _ := mp4Box(movie, "mvhd")
	if _, after := mp4Box(rest, "free"); after != nil {
		rest = after
	}
	samples, tail := mp4Box(rest, "mdat")
	if len(brand) < 8 || string(brand[:4]) != "isom" || len(header) < 20 || header[0] != 0 || len(samples) == 0 || len(tail) != 0 {
		return nil, 0, domain.ErrInvalidInput
	}
	scale, duration := uint64(binary.BigEndian.Uint32(header[12:])), uint64(binary.BigEndian.Uint32(header[16:]))
	if duration == 0 || duration > 10*scale {
		return nil, 0, domain.ErrInvalidInput
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	select {
	case stickerEncoderSlot <- struct{}{}:
		defer func() { <-stickerEncoderSlot }()
	case <-ctx.Done():
		return nil, 0, errVideoEncoderUnavailable
	}
	// Require exactly one H.264 stream. Crop fails instead of resizing an
	// unexpected source. Pass timestamps through so gaps never duplicate frames.
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-v", "error", "-xerror",
		"-abort_on", "empty_output", "-nostats", "-progress", "pipe:2", "-max_alloc", "33554432",
		"-protocol_whitelist", "pipe", "-f", "mov", "-enable_drefs", "0", "-use_absolute_path", "0",
		"-max_streams", "1", "-codec_whitelist", "h264", "-max_pixels", "1048576", "-threads", "1",
		"-filter_threads", "1", "-i", "pipe:0", "-map", "0:v:0", "-map_metadata", "-1", "-map_chapters", "-1",
		"-vf", "crop=w='if(eq(iw,1280)*eq(ih,720),iw,0)':h=ih,scale=640:360", "-fps_mode", "passthrough",
		"-frames:v", "301", "-c:v", "libx264", "-preset", "veryfast", "-threads", "1", "-bf", "0", "-pix_fmt", "yuv420p",
		"-movflags", "+frag_keyframe+empty_moov+default_base_moof", "-f", "mp4", "pipe:1")
	out, diag := videoOutput{limit: limit}, videoOutput{limit: 64 << 10}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(data), &out, &diag
	err := cmd.Run()
	progress := diag.buf.String()
	if out.overflow {
		return nil, 0, domain.ErrTooLarge
	}
	if cmd.Process == nil || ctx.Err() != nil || strings.Contains(progress, "Unknown encoder") ||
		strings.Contains(progress, "Error selecting an encoder") {
		return nil, 0, errVideoEncoderUnavailable
	}
	if err != nil || out.buf.Len() == 0 || !strings.HasSuffix(strings.TrimSpace(progress), "progress=end") {
		return nil, 0, domain.ErrInvalidInput
	}
	// Check the actual encode as well as the container duration. Frame 301
	// is a rejection sentinel, never a truncated preview.
	var frames, micros int64
	for _, field := range strings.Fields(progress) {
		key, value, _ := strings.Cut(field, "=")
		switch key {
		case "frame":
			frames, _ = strconv.ParseInt(value, 10, 64)
		case "out_time_us":
			micros, _ = strconv.ParseInt(value, 10, 64)
		}
	}
	// Older FFmpeg reports the last frame's start rather than its end.
	declared := int64(duration * 1_000_000 / scale)
	if frames < 1 || frames > 300 || micros <= 0 || micros > 10_000_000 ||
		micros > declared+1000 || micros < declared-declared/frames-1000 {
		return nil, 0, domain.ErrInvalidInput
	}
	return out.buf.Bytes(), uint32((duration + scale - 1) / scale), nil
}

// handleSendMedia sends one raw attachment using the options in the query string.
func (s *Server) handleSendMedia(w http.ResponseWriter, r *http.Request) {
	// Query() silently drops malformed parameters, including privacy flags.
	query, queryErr := url.ParseQuery(r.URL.RawQuery)
	if queryErr != nil {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	for key, values := range query {
		switch key {
		case "to", "kind", "caption", "file_name", "duration_seconds", "pack_name":
		case "view_once", "voice", "gif", "video_note", "hd":
			if values[0] != "true" && values[0] != "false" {
				writeDomainError(w, domain.ErrInvalidInput)
				return
			}
		default:
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
		if len(values) != 1 || !utf8.ValidString(values[0]) {
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
	}
	_, to, err := engine.ParseDestination(query.Get("to"))
	kind := domain.MediaKind(query.Get("kind"))
	voice := query.Get("voice") == "true"
	viewOnce := query.Get("view_once") == "true"
	hd := query.Get("hd") == "true"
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
	hdType := kind == domain.MediaImage && contentType == "image/jpeg" || kind == domain.MediaVideo && contentType == "video/mp4"
	if err != nil || !typeOK || utf8.RuneCountInString(caption) > maxCaptionRunes || !validFileName(fileName) ||
		(hd && (!hdType || len(r.Header.Values("Content-Type")) != 1 || viewOnce || gif || note || query.Has("file_name"))) ||
		(viewOnce && (gif || note || fileName != "" || !(kind == domain.MediaImage || kind == domain.MediaVideo || voice))) ||
		(caption != "" && (kind == domain.MediaAudio || kind == domain.MediaSticker)) ||
		(kind == domain.MediaSticker && fileName != "") ||
		(kind == domain.MediaStickerPack && (fileName != "" || packName == "" || utf8.RuneCountInString(packName) > 128 || strings.ContainsFunc(packName, unicode.IsControl))) ||
		(kind != domain.MediaStickerPack && query.Has("pack_name")) ||
		(note && (seconds < 1 || seconds > 60 || caption != "" || fileName != "")) ||
		(!note && query.Has("duration_seconds")) {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}

	viaCloud := s.cloud != nil && r.PathValue("name") == s.cloud.Name()
	var session domain.Session
	if viaCloud {
		if strings.HasSuffix(r.URL.Path, "/conditional") {
			writeError(w, 412, "session_changed", "session version changed")
			return
		}
		if !s.cloudAvailable(w, r) {
			return
		}
		if voice || viewOnce || hd || gif || note || kind == domain.MediaStickerPack || strings.Contains(to, "@") || (fileName != "" && kind != domain.MediaDocument) {
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
	} else {
		session, err = s.sessions.Get(r.Context(), r.PathValue("name"))
		if err != nil {
			writeDomainError(w, err)
			return
		}
		if session.Status != domain.SessionWorking {
			writeDomainError(w, domain.ErrSessionNotWorking)
			return
		}
	}

	ctx, task := trace.NewTask(r.Context(), "media.send")
	defer task.End()
	readBody := trace.StartRegion(ctx, "media.read_body")
	maxBytes := s.maxMediaBytes()
	if viaCloud && kind == domain.MediaImage {
		maxBytes = min(maxBytes, 5<<20)
	}
	if hd || (viaCloud && kind != domain.MediaDocument) {
		maxBytes = min(maxBytes, 16<<20)
	}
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
	var preview []byte
	var videoSeconds uint32
	if hd {
		if kind == domain.MediaVideo {
			preview, videoSeconds, err = sdVideo(ctx, data, maxBytes)
		} else {
			preview, err = sdPreview(ctx, data)
		}
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, errVideoEncoderUnavailable) {
			writeError(w, http.StatusServiceUnavailable, "video_encoder_unavailable", "HD video conversion requires FFmpeg with libx264")
			return
		}
		if err != nil {
			writeDomainError(w, err)
			return
		}
		if int64(len(preview)) > maxBytes {
			writeDomainError(w, domain.ErrTooLarge)
			return
		}
	}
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

	if viaCloud {
		id, err := s.cloud.SendMedia(ctx, domain.MediaMessageRequest{To: to, Kind: kind, MimeType: contentType, Caption: caption, FileName: fileName, Animated: animated, Data: data})
		s.writeCloudResult(w, r, to, id, err)
		return
	}
	release, ok := s.reserveSend(w, r, session)
	if !ok {
		return
	}
	defer release()

	result, err := s.engine.SendMedia(ctx, session, domain.MediaMessageRequest{
		To: to, Kind: kind, MimeType: contentType, Caption: caption, FileName: fileName, Voice: voice, Data: data,
		Animated: animated, GIF: gif, VideoNoteSeconds: uint32(seconds), ViewOnce: viewOnce,
		PackName: packName, PackStickers: packStickers, SDPreview: preview, HDVideoSeconds: videoSeconds,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if result.Status == "partial" {
		writeJSON(w, http.StatusOK, result)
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
	if s.cloud != nil && r.PathValue("name") == s.cloud.Name() {
		return s.cloud.Name(), id, s.cloudAvailable(w, r)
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
