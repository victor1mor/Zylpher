package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"strings"
	"testing"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
	"github.com/victor1mor/Zylpher/internal/media"
	"github.com/victor1mor/Zylpher/internal/session"
)

// recordingEngine keeps the last media request, to check what reached the engine.
type recordingEngine struct {
	*engine.Fake
	last domain.MediaMessageRequest
}

func (e *recordingEngine) SendMedia(ctx context.Context, s domain.Session, request domain.MediaMessageRequest) (domain.MessageResult, error) {
	e.last = request
	return e.Fake.SendMedia(ctx, s, request)
}

func newMediaRouter(t *testing.T, maxBytes int64) (http.Handler, *media.Store, *recordingEngine) {
	t.Helper()
	store := media.NewStore(t.TempDir(), maxBytes)
	eng := &recordingEngine{Fake: engine.NewFake()}
	router := NewRouterWithMedia(slog.New(slog.NewTextHandler(io.Discard, nil)), session.NewManager(), eng, nil, store)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"default"}`, http.StatusCreated)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions/default/start", "", http.StatusOK)
	return router, store, eng
}

func sendMedia(t *testing.T, router http.Handler, query, contentType string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/sessions/default/messages/media?"+query, bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	return res
}

func TestSendMediaFlow(t *testing.T) {
	router, _, eng := newMediaRouter(t, 1024)
	res := sendMedia(t, router, "to=%2B5511999999999&kind=audio&voice=true", "audio/ogg; codecs=opus", []byte("OggS..."))
	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", res.Code, res.Body)
	}
	if eng.last.To != "5511999999999" || eng.last.Kind != domain.MediaAudio || !eng.last.Voice ||
		eng.last.MimeType != "audio/ogg; codecs=opus" || string(eng.last.Data) != "OggS..." {
		t.Fatalf("engine got %#v", eng.last)
	}

	res = sendMedia(t, router, "to=5511999999999&kind=document&file_name=nota.pdf&caption=segue", "application/pdf", []byte("%PDF"))
	if res.Code != http.StatusOK || eng.last.FileName != "nota.pdf" || eng.last.Caption != "segue" {
		t.Fatalf("document: status %d, engine %#v", res.Code, eng.last)
	}
	res = sendMedia(t, router, "to=5511999999999&kind=video&gif=true", "video/mp4", []byte("mp4"))
	if res.Code != http.StatusOK || !eng.last.GIF || eng.last.VideoNoteSeconds != 0 {
		t.Fatalf("gif: status %d, engine %#v", res.Code, eng.last)
	}
	res = sendMedia(t, router, "to=5511999999999&kind=video&video_note=true&duration_seconds=2", "video/mp4", []byte("mp4"))
	if res.Code != http.StatusOK || eng.last.GIF || eng.last.VideoNoteSeconds != 2 {
		t.Fatalf("video note: status %d, engine %#v", res.Code, eng.last)
	}
}

func TestCreateStickerFromImage(t *testing.T) {
	router, _, eng := newMediaRouter(t, 1<<20)
	const query = "to=5511999999999&kind=sticker"
	if res := sendMedia(t, router, query, "image/png", []byte("invalid")); res.Code != http.StatusBadRequest {
		t.Fatalf("invalid PNG: status %d", res.Code)
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("FFmpeg required for the conversion proof")
	}
	source := image.NewRGBA(image.Rect(0, 0, 40, 20))
	source.Set(20, 10, color.White)
	for _, fixture := range []struct {
		mimeType string
		encode   func(io.Writer, image.Image) error
	}{
		{"image/png", png.Encode},
		{"image/jpeg", func(w io.Writer, img image.Image) error { return jpeg.Encode(w, img, nil) }},
	} {
		var input bytes.Buffer
		if err := fixture.encode(&input, source); err != nil {
			t.Fatal(err)
		}
		res := sendMedia(t, router, query, fixture.mimeType, input.Bytes())
		if res.Code == http.StatusServiceUnavailable && strings.Contains(res.Body.String(), "sticker_encoder_unavailable") {
			t.Skip("FFmpeg installation does not provide a working libwebp encoder")
		}
		animated, valid := engine.StickerFormat(eng.last.Data)
		if res.Code != http.StatusOK || eng.last.Kind != domain.MediaSticker ||
			eng.last.MimeType != "image/webp" || animated || !valid {
			t.Fatalf("%s: status %d, payload %s, expected static WebP", fixture.mimeType, res.Code, res.Body)
		}
	}
}

func TestSendStickerPack(t *testing.T) {
	router, _, eng := newMediaRouter(t, 1<<20)
	sticker, err := base64.StdEncoding.DecodeString("UklGRi4AAABXRUJQVlA4TCIAAAAv/8F/AAdQumr0q/8BgUCyv/cMRfQ/4z//+c9//vOf//wf")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"azul.webp", "../azul.webp"} {
		var input bytes.Buffer
		archive := zip.NewWriter(&input)
		tray, err := archive.Create("tray.png")
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(tray, image.NewRGBA(image.Rect(0, 0, 252, 252))); err != nil {
			t.Fatal(err)
		}
		for _, fileName := range []string{name, "vermelho.webp", "verde.webp"} {
			file, err := archive.Create(fileName)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := file.Write(sticker); err != nil {
				t.Fatal(err)
			}
		}
		if err := archive.Close(); err != nil {
			t.Fatal(err)
		}
		res := sendMedia(t, router, "to=5511999999999&kind=sticker_pack&pack_name=Cores", "application/zip", input.Bytes())
		if name == "azul.webp" {
			if res.Code != http.StatusOK || eng.last.PackName != "Cores" || len(eng.last.PackStickers) != 3 {
				t.Fatalf("valid pack: status %d, body %s", res.Code, res.Body)
			}
		} else if res.Code != http.StatusBadRequest {
			t.Fatalf("invalid pack: status %d, body %s", res.Code, res.Body)
		}
	}
}

func TestReplyDestinationForTextAndMedia(t *testing.T) {
	for _, tc := range []struct {
		from, want string
	}{
		{"5511999999999@s.whatsapp.net", "5511999999999@s.whatsapp.net"},
		{"12345678901234567@lid", "12345678901234567@lid"},
		{"12345678901234567:3@lid", "12345678901234567@lid"},
		{"120363012345678901@g.us", "120363012345678901@g.us"},
		{"5511999999999-1600000000@g.us", "5511999999999-1600000000@g.us"},
		{"120363012345678901:1@g.us", ""},
		{"status@broadcast", ""},
		{"not-a-contact@lid", ""},
	} {
		t.Run(tc.from, func(t *testing.T) {
			router, _, eng := newMediaRouter(t, 1024)
			body, err := json.Marshal(domain.TextMessageRequest{To: tc.from, Text: "oi"})
			if err != nil {
				t.Fatal(err)
			}
			const textPath = "/sessions/default/messages/text"
			if tc.want == "" {
				doJSON[domain.ErrorResponse](t, router, http.MethodPost, textPath, string(body), http.StatusBadRequest)
			} else {
				response := doJSON[domain.MessageResult](t, router, http.MethodPost, textPath, string(body), http.StatusOK)
				if response.To != tc.want {
					t.Fatalf("text target = %q, want %q", response.To, tc.want)
				}
			}
			res := sendMedia(t, router, "to="+url.QueryEscape(tc.from)+"&kind=image", "image/jpeg", []byte("jpeg"))
			wantStatus := http.StatusOK
			if tc.want == "" {
				wantStatus = http.StatusBadRequest
			}
			if res.Code != wantStatus || eng.last.To != tc.want {
				t.Fatalf("media status = %d, target = %q, want %d and %q", res.Code, eng.last.To, wantStatus, tc.want)
			}
		})
	}
}

func TestSendMediaRefusesInvalid(t *testing.T) {
	router, _, _ := newMediaRouter(t, 8)
	for _, c := range []struct {
		query, contentType string
		body               []byte
		want               int
	}{
		{"to=5511999999999&kind=sticker", "image/webp", []byte("x"), http.StatusBadRequest},
		{"to=5511999999999&kind=image", "text/html", []byte("x"), http.StatusBadRequest},
		{"to=5511999999999&kind=image&voice=true", "image/png", []byte("x"), http.StatusBadRequest},
		{"to=5511999999999&kind=audio&voice=true", "audio/mpeg", []byte("x"), http.StatusBadRequest},
		{"to=5511999999999&kind=video&gif=true", "video/3gpp", []byte("x"), http.StatusBadRequest},
		{"to=5511999999999&kind=video&gif=true&video_note=true&duration_seconds=2", "video/mp4", []byte("x"), http.StatusBadRequest},
		{"to=5511999999999&kind=video&video_note=true", "video/mp4", []byte("x"), http.StatusBadRequest},
		{"to=5511999999999&kind=video&video_note=true&duration_seconds=61", "video/mp4", []byte("x"), http.StatusBadRequest},
		{"to=5511999999999&kind=audio&caption=oi", "audio/mpeg", []byte("x"), http.StatusBadRequest},
		{"to=5511999999999&kind=document&file_name=../x", "application/pdf", []byte("x"), http.StatusBadRequest},
		{"to=123&kind=image", "image/png", []byte("x"), http.StatusBadRequest},
		{"to=5511999999999&kind=image", "image/png", nil, http.StatusBadRequest},
		{"to=5511999999999&kind=image", "image/png", []byte("grande demais"), http.StatusRequestEntityTooLarge},
	} {
		if res := sendMedia(t, router, c.query, c.contentType, c.body); res.Code != c.want {
			t.Fatalf("%s (%s): status %d, want %d, body %s", c.query, c.contentType, res.Code, c.want, res.Body)
		}
	}
}

func TestSendMediaNeedsWorkingSession(t *testing.T) {
	router := NewRouterWithMedia(slog.New(slog.NewTextHandler(io.Discard, nil)), session.NewManager(), engine.NewFake(), nil, nil)
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"default"}`, http.StatusCreated)
	if res := sendMedia(t, router, "to=5511999999999&kind=image", "image/png", []byte("x")); res.Code != http.StatusConflict {
		t.Fatalf("status = %d", res.Code)
	}
}

func TestGetAndDeleteMedia(t *testing.T) {
	router, store, _ := newMediaRouter(t, 1024)
	saved, err := store.Save("default", domain.ReceivedMedia{ID: "3EB0AA", Kind: domain.MediaImage, MimeType: "image/jpeg"}, []byte("jpeg"))
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/sessions/default/media/3EB0AA", nil)
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if res.Code != http.StatusOK || res.Body.String() != "jpeg" {
		t.Fatalf("get = %d %q", res.Code, res.Body)
	}
	for header, want := range map[string]string{
		"Content-Type":           "image/jpeg",
		"X-Content-Type-Options": "nosniff",
		"Content-Disposition":    "attachment",
		"X-Zylpher-SHA256":       saved.SHA256,
	} {
		if got := res.Header().Get(header); got != want {
			t.Fatalf("%s = %q, want %q", header, got, want)
		}
	}

	req = httptest.NewRequest(http.MethodDelete, "/sessions/default/media/3EB0AA", nil)
	res = httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if res.Code != http.StatusNoContent {
		t.Fatalf("delete = %d", res.Code)
	}
	doJSON[domain.ErrorResponse](t, router, http.MethodGet, "/sessions/default/media/3EB0AA", "", http.StatusNotFound)
	doJSON[domain.ErrorResponse](t, router, http.MethodGet, "/sessions/missing/media/3EB0AA", "", http.StatusNotFound)
	doJSON[domain.ErrorResponse](t, router, http.MethodGet, "/sessions/default/media/a.b", "", http.StatusBadRequest)
}

func TestMediaDisabledWithoutStore(t *testing.T) {
	router := newTestRouter()
	response := doJSON[domain.ErrorResponse](t, router, http.MethodGet, "/sessions/default/media/abc", "", http.StatusNotFound)
	if response.Error != "media_disabled" {
		t.Fatalf("error = %q", response.Error)
	}
}
