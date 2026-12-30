package cloud

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"unicode/utf8"

	"github.com/victor1mor/Zylpher/internal/domain"
)

// Caller already enforces the configured local size limit and validates stickers.
func (s *Sender) SendMedia(ctx context.Context, m domain.MediaMessageRequest) (string, error) {
	to := strings.TrimPrefix(strings.TrimSpace(m.To), "+")
	mt, _, err := mime.ParseMediaType(m.MimeType)
	if err != nil || !recipient.MatchString(to) || len(m.Data) == 0 || m.ViewOnce || m.Voice || m.GIF || m.VideoNoteSeconds != 0 || len(m.SDPreview) > 0 || !utf8.ValidString(m.Caption) || utf8.RuneCountInString(m.Caption) > 1024 || (m.FileName != "" && m.Kind != domain.MediaDocument) {
		return "", domain.ErrInvalidInput
	}
	valid := false
	limit := 16 << 20
	switch m.Kind {
	case domain.MediaImage:
		valid = (mt == "image/jpeg" || mt == "image/png") && http.DetectContentType(m.Data) == mt
		limit = 5 << 20
	case domain.MediaDocument:
		switch mt {
		case "application/pdf", "text/plain", "application/msword", "application/vnd.ms-excel", "application/vnd.ms-powerpoint", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "application/vnd.openxmlformats-officedocument.presentationml.presentation":
			valid = true
		}
		limit = 100 << 20
	case domain.MediaSticker:
		valid = m.Caption == "" && mt == "image/webp" && http.DetectContentType(m.Data) == mt
		limit = 100 << 10
		if m.Animated {
			limit = 500 << 10
		}
	case domain.MediaAudio:
		valid = m.Caption == "" && (mt == "audio/ogg" || mt == "audio/mpeg" || mt == "audio/mp4" || mt == "audio/aac" || mt == "audio/amr")
	case domain.MediaVideo:
		valid = mt == "video/mp4" || mt == "video/3gpp"
	}
	if !valid {
		return "", domain.ErrInvalidInput
	}
	if len(m.Data) > limit {
		return "", domain.ErrTooLarge
	}
	id, err := s.upload(ctx, mt, m.Data)
	if err != nil {
		return "", err
	}
	if m.Kind == domain.MediaImage {
		return s.SendImageByID(ctx, to, id, m.Caption)
	}
	content := map[string]string{"id": id}
	if m.Caption != "" {
		content["caption"] = m.Caption
	}
	if m.FileName != "" {
		content["filename"] = m.FileName
	}
	kind := string(m.Kind)
	return s.send(ctx, to, map[string]any{"recipient_type": "individual", "type": kind, kind: content})
}

func (s *Sender) upload(ctx context.Context, mt string, data []byte) (string, error) {
	var header bytes.Buffer
	writer := multipart.NewWriter(&header)
	if err := writer.WriteField("messaging_product", "whatsapp"); err != nil {
		return "", err
	}
	if err := writer.WriteField("type", mt); err != nil {
		return "", err
	}
	_, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {`form-data; name="file"; filename="media"`},
		"Content-Type":        {mt},
	})
	if err != nil {
		return "", err
	}
	// Split the envelope around the bytes to avoid duplicating a large attachment.
	n := header.Len()
	if err := writer.Close(); err != nil {
		return "", err
	}
	body := io.MultiReader(bytes.NewReader(header.Bytes()[:n]), bytes.NewReader(data), bytes.NewReader(header.Bytes()[n:]))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(s.url, "/messages")+"/media", body)
	if err != nil {
		return "", err
	}
	req.ContentLength = int64(header.Len() + len(data))
	req.Header.Set("Content-Type", writer.FormDataContentType())
	raw, err := s.graph(req)
	if err != nil {
		return "", err
	}
	var uploaded struct{ ID string }
	if json.Unmarshal(raw, &uploaded) != nil || !graphID.MatchString(uploaded.ID) {
		return "", domain.ErrRemoteFailure
	}
	return uploaded.ID, nil
}
