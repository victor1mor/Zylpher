package cloud

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/victor1mor/Zylpher/internal/config"
	"github.com/victor1mor/Zylpher/internal/domain"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSendText(t *testing.T) {
	cfg := config.Cloud{Session: "cloud", GraphVersion: "v27.0", PhoneNumberID: "123", AccessToken: "fake-token"}
	const to = "12025550123"
	message := " Olá!\n" + strings.Repeat("á", 4090)
	status, reply := http.StatusOK, `{"messages":[{"id":"wamid.test"}]}`
	requests := 0
	sender, err := New(cfg, transport(func(r *http.Request) (*http.Response, error) {
		requests++
		if r.Method != http.MethodPost || r.URL.String() != "https://graph.facebook.com/v27.0/123/messages" ||
			r.Header.Get("Authorization") != "Bearer fake-token" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("unexpected Graph request method, URL or headers")
		}
		var payload map[string]any
		want := map[string]any{
			"messaging_product": "whatsapp", "recipient_type": "individual", "to": to,
			"type": "text", "text": map[string]any{"body": message},
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || !reflect.DeepEqual(payload, want) {
			t.Errorf("unexpected Graph payload, error = %v", err)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(reply))}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	if id, err := sender.SendText(t.Context(), "+"+to, message); err != nil || id != "wamid.test" {
		t.Fatalf("send = %q, %v", id, err)
	}
	for _, tc := range []struct{ to, text string }{
		{to, " \n"}, {to, message + "a"}, {to, "\xff"}, {to + "@s.whatsapp.net", message}, {"123", message},
	} {
		if id, err := sender.SendText(t.Context(), tc.to, tc.text); err != domain.ErrInvalidInput || id != "" || requests != 1 {
			t.Fatalf("invalid input = %q, %v, requests = %d", id, err, requests)
		}
	}
	for _, tc := range []struct {
		status int
		reply  string
	}{
		{http.StatusUnauthorized, `{"error":{"message":"fake-token"}}`},
		{http.StatusOK, `{"messages":[{"id":"wamid."}]}`},
	} {
		status, reply = tc.status, tc.reply
		if id, err := sender.SendText(t.Context(), to, message); err != domain.ErrRemoteFailure || id != "" {
			t.Fatalf("provider failure = %q, %v", id, err)
		}
	}
}

func TestSendImageByID(t *testing.T) {
	cfg := config.Cloud{Session: "cloud", GraphVersion: "v27.0", PhoneNumberID: "123", AccessToken: "fake-token"}
	const to, mediaID = "12025550123", "1479537139650973"
	caption := " Olá!\n" + strings.Repeat("á", 1018)
	image := map[string]any{"id": mediaID, "caption": caption}
	want := map[string]any{
		"messaging_product": "whatsapp", "recipient_type": "individual", "to": to,
		"type": "image", "image": image,
	}
	requests := 0
	status, reply := http.StatusOK, `{"messages":[{"id":"wamid.image"}]}`
	sender, err := New(cfg, transport(func(r *http.Request) (*http.Response, error) {
		requests++
		if r.Method != http.MethodPost || r.URL.String() != "https://graph.facebook.com/v27.0/123/messages" ||
			r.Header.Get("Authorization") != "Bearer fake-token" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("unexpected Graph request method, URL or headers")
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || !reflect.DeepEqual(payload, want) {
			t.Errorf("unexpected Graph image payload, error = %v", err)
		}
		if status == 0 {
			return nil, context.DeadlineExceeded
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(reply))}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	if id, err := sender.SendImageByID(t.Context(), " +"+to+" ", mediaID, caption); err != nil || id != "wamid.image" || requests != 1 {
		t.Fatalf("image = %q, %v, requests = %d", id, err, requests)
	}
	delete(image, "caption")
	if id, err := sender.SendImageByID(t.Context(), to, mediaID, ""); err != nil || id != "wamid.image" || requests != 2 {
		t.Fatalf("uncaptioned image = %q, %v, requests = %d", id, err, requests)
	}
	for _, tc := range []struct{ to, mediaID, caption string }{
		{"12345@g.us", mediaID, ""}, {"123", mediaID, ""}, {to, "", ""}, {to, "https://example.org/image.jpg", ""},
		{to, "123\n", ""}, {to, mediaID, caption + "a"}, {to, mediaID, "\xff"},
	} {
		if id, err := sender.SendImageByID(t.Context(), tc.to, tc.mediaID, tc.caption); err != domain.ErrInvalidInput || id != "" || requests != 2 {
			t.Fatalf("invalid image = %q, %v, requests = %d", id, err, requests)
		}
	}
	for _, tc := range []struct {
		status int
		reply  string
		want   error
	}{
		{http.StatusBadRequest, `{"error":{"message":"expired media fake-token"}}`, domain.ErrRemoteFailure},
		{http.StatusOK, `{"messages":[]}`, domain.ErrRemoteFailure},
		{0, "", domain.ErrSendTimedOut},
	} {
		status, reply = tc.status, tc.reply
		before := requests
		if id, err := sender.SendImageByID(t.Context(), to, mediaID, ""); err != tc.want || id != "" || requests != before+1 {
			t.Fatalf("provider failure = %q, %v, requests = %d", id, err, requests-before)
		}
	}
}
