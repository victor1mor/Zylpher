package engine_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/victor1mor/Zylpher/internal/api"
	"github.com/victor1mor/Zylpher/internal/engine"
)

func TestVerifiedReplyChecksOriginalDevice(t *testing.T) {
	server := engine.NewFakeServer(t)
	p := working(t, server, t.TempDir())
	router := api.NewRouter(nil, p.manager, p.pool, nil)
	for _, tc := range []struct {
		owner  string
		status int
	}{
		{"", 400}, {"10000000000:2@s.whatsapp.net", 409}, {"10000000000@s.whatsapp.net", 409}, {"10000000000:1@s.whatsapp.net", 200},
	} {
		req := httptest.NewRequest("POST", "/sessions/default/messages/text/verified", strings.NewReader(`{"to":"300000000000@lid","text":"ok","owner":"`+tc.owner+`"}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Fatalf("want %d, got %d %s", tc.status, rec.Code, rec.Body.String())
		}
	}
	if server.MessageCount() != 1 {
		t.Fatalf("sent %d messages", server.MessageCount())
	}
}
