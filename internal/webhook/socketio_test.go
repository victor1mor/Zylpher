package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/victor1mor/Zylpher/internal/domain"
)

func TestSocketIOTLSDelivery(t *testing.T) {
	const token = "test-only-token"
	const success = `431[{"id":"evt-1","ok":true}]`
	event := domain.WebhookEvent{ID: "evt-1", Event: "message.received", Session: "work", Payload: "oi"}
	body, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, token, reply string
	}{
		{"incomplete handshake", token, `0{"sid":"engine"}`},
		{"rejected token", "wrong-token", `44{"message":"wrong-token"}`},
		{"wrong packet", token, `432[{"ok":true,"id":"evt-1"}]`},
		{"wrong event", token, `431[{"ok":true,"id":"other"}]`},
		{"negative", token, `431[{"ok":false,"id":"evt-1"}]`},
		{"duplicate ok", token, `431[{"ok":false,"ok":true,"id":"evt-1"}]`},
		{"duplicate id", token, `431[{"id":"other","ok":true,"id":"evt-1"}]`},
		{"duplicate escaped id", token, `431[{"id":"evt-1","ok":true,"\u0069d":"evt-1"}]`},
		{"uppercase ok", token, `431[{"OK":true,"id":"evt-1"}]`},
		{"uppercase id", token, `431[{"ok":true,"ID":"evt-1"}]`},
		{"uppercase alias", token, `431[{"ok":true,"ID":"other","id":"evt-1"}]`},
		{"no acknowledgement", token, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
			defer cancel()
			var attempts atomic.Int32
			done := make(chan struct{}, 2)
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				defer func() { done <- struct{}{} }()
				if r.URL.RequestURI() != "/socket.io/?EIO=4&transport=websocket" || r.Header.Get("Authorization") != "" {
					t.Error("unexpected Engine.IO request")
					return
				}
				c, err := websocket.Accept(w, r, nil)
				if err != nil {
					t.Error(err)
					return
				}
				defer c.CloseNow()
				write := func(packet string) {
					if err := c.Write(ctx, websocket.MessageText, []byte(packet)); err != nil {
						t.Error(err)
					}
				}
				expect := func(want string) {
					kind, packet, err := c.Read(ctx)
					if err != nil || kind != websocket.MessageText || string(packet) != want {
						t.Error("unexpected client packet")
					}
				}
				if strings.HasPrefix(tc.reply, "0") {
					write(tc.reply)
					if _, _, err := c.Read(ctx); err == nil {
						t.Error("sent credentials after an incomplete handshake")
					}
					return
				}
				write(`0{"sid":"engine","upgrades":[],"pingInterval":25000,"pingTimeout":20000,"maxPayload":1000000}`)
				expect(`40{"token":"` + tc.token + `"}`)
				if tc.token != token {
					write(tc.reply)
					if _, _, err := c.Read(ctx); err == nil {
						t.Error("received an event after refusing authentication")
					}
					return
				}
				write(`40{"sid":"socket"}`)
				expect(`421["zylpher.event",` + string(body) + `]`)
				write("2")
				expect("3")
				if attempts.Add(1) > 1 {
					write(success)
				} else if tc.reply != "" {
					write(tc.reply)
				} else {
					_, _, _ = c.Read(ctx)
				}
			}))
			defer server.Close()
			owner := NewInactiveDispatcher(filepath.Join(t.TempDir(), "webhooks.db"))
			q, err := owner.OpenSocketIO(ctx, server.URL, tc.token, server.Client())
			if err != nil {
				t.Fatal(err)
			}
			defer q.Close()
			attempt := q.outbox.attempt
			q.outbox.attempt = func(ctx context.Context, body []byte) error {
				err := attempt(ctx, body)
				if err != nil && strings.Contains(err.Error(), tc.token) {
					t.Error("token leaked in delivery error")
				}
				return err
			}
			if err := q.Dispatch(ctx, event); err != nil {
				t.Fatal(err)
			}
			var logs bytes.Buffer
			log := slog.New(slog.NewTextHandler(&logs, nil))
			run := func() {
				t.Helper()
				if delay, err := q.deliverNext(ctx, log); err != nil || delay != 0 {
					t.Fatalf("delivery: delay = %s, error = %v", delay, err)
				}
				select {
				case <-done:
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
				if strings.Contains(logs.String(), tc.token) {
					t.Fatal("token leaked in log")
				}
			}
			start := time.Now()
			run()
			if m, err := q.Metrics(ctx); err != nil || m.Pending != 1 || m.DeliveryFailures != 1 {
				t.Fatalf("missing valid ACK: %+v, err = %v", m, err)
			}
			if tc.reply == "" {
				if elapsed := time.Since(start); elapsed < 5*time.Second || elapsed > 8*time.Second {
					t.Fatalf("missing ACK took %s, want the queue's 5-second deadline", elapsed)
				}
				time.Sleep(time.Second)
				run()
				if m, err := q.Metrics(ctx); err != nil || m.Pending != 0 || m.Retries != 1 || attempts.Load() != 2 {
					t.Fatalf("after positive ACK: %+v, err = %v", m, err)
				}
			}
		})
	}
}

func TestSocketIOAliasesShareQueue(t *testing.T) {
	ctx := t.Context()
	owner := NewInactiveDispatcher(filepath.Join(t.TempDir(), "webhooks.db"))
	const origin = "https://example.invalid"
	first, err := owner.OpenPersistentSocketIODispatcher(ctx, origin, func(context.Context, string, []byte) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if err := first.Dispatch(ctx, domain.WebhookEvent{ID: "evt-1"}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/", "/socket.io/"} {
		if q, err := owner.OpenSocketIO(ctx, origin+path, "test-token", nil); err == nil {
			_ = q.Close()
			t.Errorf("opened a second consumer through %q", path)
		}
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/socket.io/", "/", ""} {
		q, err := owner.OpenSocketIO(ctx, origin+path, "test-token", nil)
		if err != nil {
			t.Fatal(err)
		}
		m, err := q.Metrics(ctx)
		if closeErr := q.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		if err != nil || m.Pending != 1 {
			t.Errorf("pending event not recovered through %q: %+v, err = %v", path, m, err)
		}
	}
}

func TestSocketIORejectsUnsafeEndpointAndRedirect(t *testing.T) {
	owner := NewInactiveDispatcher(filepath.Join(t.TempDir(), "webhooks.db"))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	const token = "test-only-token"
	for _, endpoint := range []string{"http://example.invalid", "https://user@example.invalid", "https://example.invalid/?token=" + token, "https://example.invalid/#token"} {
		if q, err := owner.OpenSocketIO(ctx, endpoint, token, nil); err == nil || strings.Contains(err.Error(), token) {
			_ = q.Close()
			t.Fatal("unsafe endpoint accepted or leaked")
		}
	}
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			http.Redirect(w, r, "/unexpected", http.StatusTemporaryRedirect)
		}
	}))
	defer server.Close()
	if q, err := owner.OpenSocketIO(ctx, server.URL, "", server.Client()); err == nil {
		_ = q.Close()
		t.Fatal("accepted empty token")
	}
	q, err := owner.OpenSocketIO(ctx, server.URL, token, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	if err := q.outbox.attempt(ctx, []byte(`{"id":"evt-1"}`)); err == nil || calls.Load() != 1 {
		t.Fatal("followed redirect or accepted it as acknowledgement")
	}
}
