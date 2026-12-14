package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"net/url"
	"strings"
	"testing"

	"github.com/victor1mor/Zylpher/internal/domain"
)

func TestMediaViewOnceAndBoundaries(t *testing.T) {
	router, _, eng := newMediaRouter(t, 3)
	for _, tc := range []struct {
		query, mime string
		want        int
	}{
		{"kind=image&view_once=true&caption=" + url.QueryEscape(strings.Repeat("ó", 1024)), "image/jpeg", 200},
		{"kind=video&view_once=true", "video/mp4", 200},
		{"kind=audio&voice=true&view_once=true", "audio/ogg; codecs=opus", 200},
		{"kind=image&view_once=true&caption=" + url.QueryEscape(strings.Repeat("ó", 1025)), "image/png", 400},
		{"kind=image&view_once=true&view_once=false", "image/png", 400},
		{"kind=image&view_once=%zz", "image/png", 400},
		{"kind=image&view_once=1", "image/png", 400},
		{"kind=image&viewOnce=true", "image/png", 400},
		{"kind=image&hd=true", "image/png", 400},
		{"kind=video&view_once=true&gif=true", "video/mp4", 400},
		{"kind=video&view_once=true&video_note=true&duration_seconds=2", "video/mp4", 400},
		{"kind=audio&view_once=true", "audio/ogg", 400},
		{"kind=document&view_once=true", "image/png", 400},
	} {
		eng.last = domain.MediaMessageRequest{}
		response := sendMedia(t, router, "to=12345%40lid&"+tc.query, tc.mime, []byte("abc"))
		if response.Code != tc.want || (tc.want == 200 && !eng.last.ViewOnce) || (tc.want != 200 && eng.last.Data != nil) {
			t.Fatalf("%s: code %d view_once %t sent %t", tc.mime, response.Code, eng.last.ViewOnce, eng.last.Data != nil)
		}
	}
	if response := sendMedia(t, router, "to=12345%40lid&kind=image&view_once=true", "image/jpeg", []byte("abcd")); response.Code != 413 {
		t.Fatalf("over limit: %d", response.Code)
	}
}

func TestSendAlbum(t *testing.T) {
	router, _, _ := newMediaRouter(t, 10)
	for _, tc := range []struct {
		count, size int
		mime, extra string
		want        int
	}{
		{3, 3, "video/mp4", "", 200},
		{10, 1, "image/jpeg", "", 200},
		{2, 5, "image/jpeg", "", 200},
		{2, 6, "image/jpeg", "", 413},
		{1, 1, "image/jpeg", "", 400},
		{11, 1, "image/jpeg", "", 400},
		{2, 1, "audio/ogg", "", 400},
		{2, 0, "video/mp4", "", 400},
		{2, 1, "image/png", "&view_once=true", 400},
	} {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		for i := range tc.count {
			mime := tc.mime
			if i == 0 {
				mime = "image/jpeg"
			}
			part, err := writer.CreatePart(textproto.MIMEHeader{
				"Content-Disposition": {`form-data; name="media"; filename="example"`},
				"Content-Type":        {mime},
				"X-Zylpher-Caption":   {"Olá!"},
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := part.Write(bytes.Repeat([]byte("a"), tc.size)); err != nil {
				t.Fatal(err)
			}
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/sessions/default/messages/album?to=12345%40lid"+tc.extra, &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != tc.want {
			t.Fatalf("%+v: got %d %s", tc, res.Code, res.Body)
		}
		if res.Code == http.StatusOK {
			var result domain.AlbumResult
			if err := json.Unmarshal(res.Body.Bytes(), &result); err != nil || result.Status != "sent" || len(result.Items) != tc.count || result.AlbumID == "" {
				t.Fatalf("album response %s, err %v", res.Body, err)
			}
		}
	}
}
