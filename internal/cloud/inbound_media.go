package cloud

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/victor1mor/Zylpher/internal/config"
	"github.com/victor1mor/Zylpher/internal/domain"
)

type inboundFile struct {
	ID, SHA256, Caption, Filename string
	MIME                          string `json:"mime_type"`
	Voice, Animated               bool
	kind                          domain.MediaKind
	sum                           [sha256.Size]byte
}

func cloudChecksum(value string) ([sha256.Size]byte, bool) {
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != sha256.Size {
		raw, err = base64.StdEncoding.DecodeString(value)
	}
	if err != nil || len(raw) != sha256.Size {
		return [sha256.Size]byte{}, false
	}
	return [sha256.Size]byte(raw), true
}

func (f *inboundFile) prepare(kind domain.MediaKind) bool {
	mt, _, err := mime.ParseMediaType(f.MIME)
	sum, ok := cloudChecksum(f.SHA256)
	if err != nil || !ok || f.Voice && kind != domain.MediaAudio || f.Animated && kind != domain.MediaSticker ||
		strings.ContainsAny(f.Filename, "/\\\r\n\x00") {
		return false
	}
	f.kind, f.sum, f.MIME = kind, sum, mt
	switch kind {
	case domain.MediaImage:
		return mt == "image/jpeg" || mt == "image/png" || mt == "image/webp"
	case domain.MediaVideo:
		return mt == "video/mp4" || mt == "video/3gpp"
	case domain.MediaAudio:
		return strings.HasPrefix(mt, "audio/")
	case domain.MediaSticker:
		return mt == "image/webp"
	case domain.MediaDocument:
		return strings.HasPrefix(mt, "application/") || mt == "text/plain"
	}
	return false
}

func (h inbound) download(ctx context.Context, id string, f *inboundFile) (domain.ReceivedMedia, error) {
	var empty domain.ReceivedMedia
	if h.store == nil {
		return empty, domain.ErrRemoteFailure
	}
	hash := sha256.Sum256([]byte(id))
	localID := "cloud_" + hex.EncodeToString(hash[:])
	// Replaying a batch after a downstream failure must not extend retention.
	cached, _, err := h.store.Open(h.sender.Name(), localID)
	if err == nil {
		if cached.ID != localID || cached.Kind != f.kind || cached.SHA256 != hex.EncodeToString(f.sum[:]) || cached.MimeType != f.MIME {
			return empty, domain.ErrRemoteFailure
		}
		return cached.ReceivedMedia, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return empty, err
	}

	// Never use a URL from the webhook. Ask Graph to verify phone ownership.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.graph+f.ID+"?phone_number_id="+h.phone, nil)
	if err != nil {
		return empty, domain.ErrRemoteFailure
	}
	raw, err := h.sender.graph(req)
	if err != nil {
		return empty, err
	}
	var ref struct {
		ID, URL, SHA256 string
		Size            json.Number `json:"file_size"`
		MIME            string      `json:"mime_type"`
	}
	if p, valid := domain.InspectJSON(raw); !valid || p.Once || p.Temporary || json.Unmarshal(raw, &ref) != nil || ref.ID != f.ID {
		return empty, domain.ErrRemoteFailure
	}
	mt, _, err := mime.ParseMediaType(ref.MIME)
	sum, ok := cloudChecksum(ref.SHA256)
	if err != nil || mt != f.MIME || !ok || sum != f.sum {
		return empty, domain.ErrRemoteFailure
	}
	size, err := ref.Size.Int64()
	if err != nil || size <= 0 {
		return empty, domain.ErrRemoteFailure
	}
	if size > min(h.store.MaxBytes(), int64(config.MaxMediaBytes)) {
		return empty, domain.ErrTooLarge
	}
	u, err := url.Parse(ref.URL)
	if err != nil || u.Scheme != "https" || u.Host != "lookaside.fbsbx.com" || u.User != nil || u.Fragment != "" ||
		u.EscapedPath() != "/whatsapp_business/attachments/" {
		return empty, domain.ErrRemoteFailure
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || q.Has("mid") && (len(q["mid"]) != 1 || q.Get("mid") != f.ID) {
		return empty, domain.ErrRemoteFailure
	}
	req, err = http.NewRequestWithContext(ctx, http.MethodGet, ref.URL, nil)
	if err != nil {
		return empty, domain.ErrRemoteFailure
	}
	req.Header.Set("Authorization", "Bearer "+h.sender.accessToken)
	res, err := h.sender.http.Do(req)
	if err != nil {
		return empty, domain.ErrRemoteFailure
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.ContentLength >= 0 && res.ContentLength != size {
		return empty, domain.ErrRemoteFailure
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, size+1))
	if err != nil || int64(len(data)) != size || sha256.Sum256(data) != sum {
		return empty, domain.ErrRemoteFailure
	}
	return h.store.Save(h.sender.Name(), domain.ReceivedMedia{
		ID: localID, Kind: f.kind, MimeType: mt, FileName: f.Filename, Voice: f.Voice, Animated: f.Animated,
	}, data)
}
