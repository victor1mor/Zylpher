package engine_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/types"

	"github.com/victor1mor/Zylpher/internal/api"
	"github.com/victor1mor/Zylpher/internal/engine"
)

func TestGroupExpiration(t *testing.T) {
	chat := types.NewJID("123", types.GroupServer)
	group := func(children ...waBinary.Node) waBinary.Node {
		return waBinary.Node{Tag: "group", Attrs: waBinary.Attrs{"id": chat.User}, Content: children}
	}
	timer := func(value string) waBinary.Node {
		return waBinary.Node{Tag: "ephemeral", Attrs: waBinary.Attrs{"expiration": value}}
	}
	for _, tc := range []struct {
		name    string
		reply   waBinary.Node
		seconds uint32
		failure string
	}{
		{"zero", group(timer("0")), 0, ""},
		{"absent node", group(), 0, ""},
		{"one day", group(timer("86400")), 86400, ""},
		{"missing", group(waBinary.Node{Tag: "ephemeral"}), 0, "missing group expiration"},
		{"invalid", group(timer("private-data")), 0, "invalid group expiration"},
		{"overflow", group(timer("4294967297")), 0, "invalid group expiration"},
		{"duplicate", group(timer("86400"), timer("0")), 0, "multiple group timers"},
		{"wrong group", waBinary.Node{Tag: "group", Attrs: waBinary.Attrs{"id": "456"}}, 0, "mismatched group response"},
		{"no group", waBinary.Node{Tag: "unexpected"}, 0, "expected one group"},
		{"malformed", waBinary.Node{Tag: "group", Attrs: waBinary.Attrs{"id": chat.User}, Content: []byte("private-data")}, 0, "invalid group content"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := engine.NewFakeServer(t)
			server.SetGroupReply(tc.reply)
			p := working(t, server, t.TempDir())
			var logs bytes.Buffer
			router := api.NewRouter(slog.New(slog.NewTextHandler(&logs, nil)), p.manager, p.pool, nil)
			const base = "/sessions/default/"
			// The first send has no cached timer. The detail refreshes it before the media send.
			for _, req := range []*http.Request{
				httptest.NewRequest(http.MethodPost, base+"messages/text", strings.NewReader(`{"to":"`+chat.String()+`","text":"test"}`)),
				httptest.NewRequest(http.MethodGet, base+"groups/"+chat.String(), nil),
				httptest.NewRequest(http.MethodPost, base+"messages/media?to="+chat.String()+"&kind=document&file_name=test.pdf", strings.NewReader("%PDF")),
			} {
				if strings.HasSuffix(req.URL.Path, "/media") {
					req.Header.Set("Content-Type", "application/pdf")
				} else if req.Method == http.MethodPost {
					req.Header.Set("Content-Type", "application/json")
				}
				logs.Reset()
				res := httptest.NewRecorder()
				router.ServeHTTP(res, req)
				if tc.failure != "" {
					if res.Code != http.StatusBadGateway || !strings.Contains(logs.String(), tc.failure) ||
						strings.Contains(logs.String(), "private-data") || strings.Contains(logs.String(), chat.String()) ||
						strings.Contains(res.Body.String(), tc.failure) || server.MessageCount() != 0 {
						t.Errorf("%s: status=%d logs=%s sent=%d", req.URL.Path, res.Code, logs.String(), server.MessageCount())
					}
					continue
				}
				if res.Code != http.StatusOK {
					t.Errorf("%s: status=%d body=%s logs=%s", req.URL.Path, res.Code, res.Body, logs.String())
					continue
				}
				var result struct {
					ID      string  `json:"id"`
					Seconds *uint32 `json:"disappearing_seconds"`
				}
				if err := json.Unmarshal(res.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				if req.Method == http.MethodGet {
					if result.Seconds == nil || *result.Seconds != tc.seconds {
						t.Errorf("group detail: %s", res.Body)
					}
					// Media must reuse the validated timer and participant cache.
					server.SetGroupReply(waBinary.Node{Tag: "unexpected"})
				} else if got := p.pool.SentExpiration(t, sessionName, chat, result.ID); got != tc.seconds {
					t.Errorf("%s: expiration=%d want %d", req.URL.Path, got, tc.seconds)
				}
			}
			if tc.failure == "" && server.MessageCount() != 2 {
				t.Errorf("expected one text and one media message, got %d messages", server.MessageCount())
			}
		})
	}
}
