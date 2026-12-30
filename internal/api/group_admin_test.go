package api

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.mau.fi/whatsmeow/types"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
)

type groupPhotoEngine struct {
	*engine.Fake
	calls int
	photo []byte
}

func (f *groupPhotoEngine) GroupAdmin(session domain.Session) (engine.GroupAdmin, error) {
	if session.Name != "test" {
		return nil, domain.ErrSessionNotWorking
	}
	return groupPhotoMock{fake: f}, nil
}

type groupPhotoMock struct {
	engine.GroupAdmin
	fake *groupPhotoEngine
}

func (m groupPhotoMock) SetPhoto(_ context.Context, group types.JID, photo []byte) error {
	if group.String() != "123@g.us" {
		return domain.ErrGroupNotFound
	}
	m.fake.calls++
	m.fake.photo = photo
	return nil
}

func TestGroupPhoto(t *testing.T) {
	fake := &groupPhotoEngine{Fake: engine.NewFake()}
	router := NewRouter(nil, nil, fake, nil)
	doJSON[domain.Session](t, router, "POST", "/sessions", `{"name":"test"}`, 201)
	const path = "/sessions/test/groups/123@g.us/photo"
	doJSON[domain.ErrorResponse](t, router, "DELETE", path, "", 409)
	doJSON[domain.Session](t, router, "POST", "/sessions/test/start", "", 200)
	encode := func(width int) []byte {
		var body bytes.Buffer
		if err := jpeg.Encode(&body, image.NewGray(image.Rect(0, 0, width, 8)), nil); err != nil {
			t.Fatal(err)
		}
		return body.Bytes()
	}
	jpegData := encode(8)
	for _, tc := range []struct {
		mime   string
		data   []byte
		status int
	}{
		{"image/png", jpegData, 400},
		{"image/jpeg", nil, 400},
		{"image/jpeg", jpegData[:len(jpegData)-4], 400},
		{"image/jpeg", encode(2049), 400},
		{"image/jpeg", make([]byte, maxGroupPhoto+1), 413},
		{"image/jpeg", append(append([]byte(nil), jpegData...), []byte("private-trailer")...), 204},
	} {
		req := httptest.NewRequest(http.MethodPut, path, bytes.NewReader(tc.data))
		req.Header.Set("Content-Type", tc.mime)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != tc.status {
			t.Fatalf("photo %s (%d bytes) got %d", tc.mime, len(tc.data), res.Code)
		}
	}
	if img, err := jpeg.Decode(bytes.NewReader(fake.photo)); err != nil || img.Bounds().Dx() != 8 || fake.calls != 1 || bytes.Contains(fake.photo, []byte("private-trailer")) {
		t.Fatal("expected exactly one upload of the validated JPEG")
	}
	res := httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest(http.MethodDelete, path, nil))
	if res.Code != 204 || fake.calls != 2 || fake.photo != nil {
		t.Fatal("only DELETE may send nil to the provider")
	}
}
