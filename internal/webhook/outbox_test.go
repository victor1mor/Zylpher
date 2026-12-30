package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
)

func TestDeliveryShutdownAcknowledgement(t *testing.T) {
	for _, ack := range []bool{true, false} {
		t.Run(fmt.Sprintf("ack=%t", ack), func(t *testing.T) {
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			path := filepath.Join(t.TempDir(), "webhooks.db")
			calls := 0
			open := func() *Dispatcher {
				q, err := NewInactiveDispatcher(path).openPersistentDispatcher(t.Context(), "test", func(context.Context, []byte) error {
					calls++
					stop() // Shutdown races the adapter returning its result.
					if !ack && calls == 1 {
						return context.Canceled
					}
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = q.Close() })
				return q
			}
			first := open()
			if err := first.Dispatch(ctx, domain.WebhookEvent{ID: "evt", Session: "work"}); err != nil {
				t.Fatal(err)
			}
			first.Run(ctx, slog.Default())
			if err := first.Close(); err != nil {
				t.Fatal(err)
			}
			reopened := open()
			if _, err := reopened.deliverNext(t.Context(), slog.Default()); err != nil {
				t.Fatal(err)
			}
			want := 1
			if !ack {
				want = 2
			}
			if m, err := reopened.Metrics(t.Context()); err != nil || m.Pending != 0 || calls != want {
				t.Fatalf("after restart: calls=%d want=%d metrics=%+v err=%v", calls, want, m, err)
			}
		})
	}
}

func TestPersistentDispatcherRestoresAndRetriesPendingEvent(t *testing.T) {
	const secret = "outbox-test-secret"
	type delivery struct {
		body string
		at   time.Time
	}
	received := make(chan delivery, 2)
	acknowledge := make(chan struct{})
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read event: %v", err)
		}
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write(body)
		if got := r.Header.Get("X-Zylpher-Signature"); got != fmt.Sprintf("sha256=%x", mac.Sum(nil)) {
			t.Error("invalid signature for the persisted body")
		}
		select {
		case received <- delivery{body: string(body), at: time.Now()}:
		case <-r.Context().Done():
			return
		}
		if attempts.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		select {
		case <-acknowledge:
			w.WriteHeader(http.StatusNoContent)
		case <-r.Context().Done():
		}
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "data #1", "webhooks.db")
	first, err := OpenPersistentDispatcher(ctx, path, server.URL, secret, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	event := domain.WebhookEvent{ID: "msg-1", Event: "message.received", Session: "default", Timestamp: 42, Payload: map[string]string{"text": "oi"}}
	if err := first.Dispatch(ctx, event); err != nil {
		_ = first.Close()
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-received:
		t.Fatal("persisting the event made an HTTP request")
	default:
	}

	reopened, err := OpenPersistentDispatcher(ctx, path, server.URL, secret, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		reopened.Run(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)))
	}()
	defer func() {
		cancel()
		<-done
		if err := reopened.Close(); err != nil {
			t.Error(err)
		}
	}()

	want, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	var firstAttempt time.Time
	for range 2 {
		select {
		case got := <-received:
			if got.body != string(want) {
				t.Fatalf("recovered body = %s, want %s", got.body, want)
			}
			if !firstAttempt.IsZero() && got.at.Sub(firstAttempt) < 900*time.Millisecond {
				t.Fatal("the failed delivery was retried without backoff")
			}
			firstAttempt = got.at
		case <-ctx.Done():
			t.Fatal("pending event was not recovered and retried")
		}
	}
	metrics, err := reopened.Metrics(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if metrics.Pending != 1 || metrics.DeliveryFailures != 1 || metrics.Retries != 1 || metrics.OldestAgeSeconds < 0.9 {
		t.Fatalf("metrics during retry = %+v", metrics)
	}
	close(acknowledge)

	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for metrics.Pending != 0 {
		select {
		case <-ticker.C:
		case <-ctx.Done():
			t.Fatal("successful retry did not clear the pending event")
		}
		metrics, err = reopened.Metrics(ctx)
		if err != nil {
			t.Fatal(err)
		}
	}
	if want := (QueueMetrics{DeliveryFailures: 1, Retries: 1}); metrics != want {
		t.Fatalf("metrics after delivery = %+v, want %+v", metrics, want)
	}
}

func TestPersistentDispatcherMetricsUpgradesLegacyQueue(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "legacy.db")
	const endpoint = "http://127.0.0.1/webhook"
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE webhook_outbox (
			id INTEGER PRIMARY KEY AUTOINCREMENT, destination BLOB NOT NULL, body BLOB NOT NULL,
			next_attempt INTEGER NOT NULL, attempts INTEGER NOT NULL DEFAULT 0
		);
		CREATE INDEX webhook_outbox_due ON webhook_outbox (destination, next_attempt, id);
	`); err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().Add(-45 * time.Second).UnixMilli()
	body := fmt.Appendf(nil, `{"id":"legacy","event":"message.received","timestamp":%d}`, stamp)
	destination := sha256.Sum256([]byte(endpoint))
	if _, err := db.ExecContext(ctx, `
		INSERT INTO webhook_outbox (destination, body, next_attempt, attempts) VALUES (?, ?, ?, 2)
	`, destination[:], body, time.Now().Add(time.Minute).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	other, err := OpenPersistentDispatcher(ctx, path, endpoint+"/different", "hook-secret", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if metrics, err := other.Metrics(ctx); err != nil || metrics != (QueueMetrics{}) {
		t.Fatalf("metrics for another receiver = %+v, err = %v", metrics, err)
	}
	d, err := OpenPersistentDispatcher(ctx, path, endpoint, "hook-secret", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.Dispatch(ctx, domain.WebhookEvent{ID: "new", Timestamp: time.Now().UnixMilli()}); err != nil {
		t.Fatal(err)
	}
	metrics, err := d.Metrics(ctx)
	if err != nil || metrics.Pending != 2 || metrics.DeliveryFailures != 0 || metrics.Retries != 0 ||
		metrics.OldestAgeSeconds < 44.9 || metrics.OldestAgeSeconds >= 120 {
		t.Fatalf("metrics after upgrading and reopening = %+v, err = %v", metrics, err)
	}
}

func TestSocketIOQueueRecoversWithoutConsumingHTTP(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "webhooks.db")
	const endpoint = "https://example.invalid/events"
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	httpQueue, err := OpenPersistentDispatcher(ctx, path, endpoint, "hook-secret", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer httpQueue.Close()
	if err := httpQueue.Dispatch(ctx, domain.WebhookEvent{ID: "http", Session: "keep"}); err != nil {
		t.Fatal(err)
	}

	event := domain.WebhookEvent{ID: "socket", Session: "remove", Payload: map[string]string{"text": "oi"}}
	want, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	var attempts int
	var due int64
	var queue *Dispatcher
	attempt := func(attemptCtx context.Context, url string, body []byte) error {
		attempts++
		if url != endpoint || !bytes.Equal(body, want) {
			t.Fatalf("Socket.IO received %q at %q", body, url)
		}
		if deadline, ok := attemptCtx.Deadline(); !ok || time.Until(deadline) > 5*time.Second {
			t.Fatal("missing delivery timeout")
		}
		if attempts == 1 {
			return context.DeadlineExceeded
		}
		if time.Now().UnixMilli() < due {
			t.Fatal("retry before persisted deadline")
		}
		if m, err := queue.Metrics(ctx); err != nil || m.Pending != 1 || m.Retries != 1 {
			t.Fatalf("before acknowledgement: %+v, err = %v", m, err)
		}
		return nil
	}
	open := func(url string) *Dispatcher {
		t.Helper()
		q, err := httpQueue.OpenPersistentSocketIODispatcher(ctx, url, attempt)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = q.Close() })
		return q
	}
	canceled, stop := context.WithCancel(ctx)
	stop()
	if q, err := httpQueue.OpenPersistentSocketIODispatcher(canceled, endpoint, attempt); err == nil {
		_ = q.Close()
		t.Fatal("opened a canceled destination")
	}
	queue = open(endpoint)
	if err := queue.Dispatch(ctx, event); err != nil || attempts != 0 {
		t.Fatalf("enqueue: attempts = %d, err = %v", attempts, err)
	}
	start := time.Now()
	if _, err := queue.deliverNext(ctx, log); err != nil {
		t.Fatal(err)
	}
	if m, err := queue.Metrics(ctx); err != nil || m.Pending != 1 || m.DeliveryFailures != 1 {
		t.Fatalf("after outage: %+v, err = %v", m, err)
	}
	if err := queue.Close(); err != nil {
		t.Fatal(err)
	}
	if m, err := open(endpoint + "/other").Metrics(ctx); err != nil || m.Pending != 0 {
		t.Fatalf("different Socket.IO receiver: %+v, err = %v", m, err)
	}
	previous := queue
	queue = open(endpoint)
	if err := previous.Close(); err != nil {
		t.Fatal(err)
	}
	if q, err := queue.OpenPersistentSocketIODispatcher(ctx, endpoint, attempt); err == nil {
		_ = q.Close()
		t.Fatal("a repeated Close freed a reopened destination")
	}
	var failures int
	err = queue.outbox.db.QueryRowContext(ctx, `
		SELECT attempts, next_attempt FROM webhook_outbox WHERE destination = ?
	`, queue.outbox.destination[:]).Scan(&failures, &due)
	if err != nil || failures != 1 || due < start.Add(time.Second).UnixMilli() {
		t.Fatalf("after restart: attempts = %d, next_attempt = %d, err = %v", failures, due, err)
	}
	for attempts < 2 {
		delay, err := queue.deliverNext(ctx, log)
		if err != nil {
			t.Fatal(err)
		}
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if m, err := queue.Metrics(ctx); err != nil || m != (QueueMetrics{Retries: 1}) {
		t.Fatalf("after acknowledgement: %+v, err = %v", m, err)
	}
	if err := queue.Dispatch(ctx, event); err != nil {
		t.Fatal(err)
	}
	if err := httpQueue.DeleteSession(ctx, event.Session); err != nil {
		t.Fatal(err)
	}
	if m, err := queue.Metrics(ctx); err != nil || m.Pending != 0 {
		t.Fatalf("Socket.IO after session deletion: %+v, err = %v", m, err)
	}
	if m, err := httpQueue.Metrics(ctx); err != nil || m.Pending != 1 {
		t.Fatalf("HTTP after session deletion: %+v, err = %v", m, err)
	}
}

func TestSocketIOQueueRejectsMissingAdapterOrInvalidEndpoint(t *testing.T) {
	owner := NewInactiveDispatcher(filepath.Join(t.TempDir(), "webhooks.db"))
	if q, err := owner.OpenPersistentSocketIODispatcher(t.Context(), "https://example.invalid", nil); err == nil {
		_ = q.Close()
		t.Fatal("accepted a missing Socket.IO adapter")
	}
	send := func(context.Context, string, []byte) error { return nil }
	if q, err := owner.OpenPersistentSocketIODispatcher(t.Context(), "/relative", send); err == nil {
		_ = q.Close()
		t.Fatal("accepted a relative Socket.IO URL")
	}
	if q, err := NewDispatcher("", "", nil).OpenPersistentSocketIODispatcher(t.Context(), "https://example.invalid", send); err == nil {
		_ = q.Close()
		t.Fatal("accepted a dispatcher without a queue")
	}
}

func TestDeleteSessionWaitsForSocketIO(t *testing.T) {
	for _, tc := range []struct {
		name         string
		httpActive   bool
		socketResult error
		failures     uint64
	}{
		{"HTTP active and Socket.IO failed", true, context.DeadlineExceeded, 1},
		{"HTTP inactive and Socket.IO acknowledged", false, nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			var workers sync.WaitGroup
			defer workers.Wait()
			defer cancel()
			log := slog.New(slog.NewTextHandler(io.Discard, nil))
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			}))
			t.Cleanup(server.Close)
			path := filepath.Join(t.TempDir(), "webhooks.db")
			httpQueue, err := OpenPersistentDispatcher(ctx, path, server.URL, "secret", server.Client())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = httpQueue.Close() })
			owner := httpQueue
			if !tc.httpActive {
				owner = NewInactiveDispatcher(path)
			}
			started := make(chan struct{})
			release := make(chan struct{})
			socket, err := owner.OpenPersistentSocketIODispatcher(ctx, server.URL, func(ctx context.Context, _ string, _ []byte) error {
				close(started)
				select {
				case <-release:
					return tc.socketResult
				case <-ctx.Done():
					return ctx.Err()
				}
			})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = socket.Close() })
			for _, dest := range []*Dispatcher{httpQueue, socket} {
				for _, session := range []string{"remove", "keep"} {
					if err := dest.Dispatch(ctx, domain.WebhookEvent{Session: session}); err != nil {
						t.Fatal(err)
					}
				}
			}
			if !tc.httpActive {
				if err := httpQueue.Close(); err != nil {
					t.Fatal(err)
				}
			}
			workers.Go(func() {
				if _, err := socket.deliverNext(ctx, log); err != nil {
					t.Error(err)
				}
			})
			select {
			case <-started:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			duplicate, err := owner.OpenPersistentSocketIODispatcher(ctx, server.URL, func(_ context.Context, _ string, body []byte) error {
				t.Errorf("duplicate before acknowledgement: %s", body)
				return nil
			})
			if err == nil {
				defer duplicate.Close()
				_, err = duplicate.deliverNext(ctx, log)
				t.Fatalf("opened a second consumer for the same destination: %v", err)
			}
			if tc.httpActive {
				if _, err := httpQueue.deliverNext(ctx, log); err != nil {
					t.Fatal(err)
				}
				if m, err := httpQueue.Metrics(ctx); err != nil || m.Pending != 1 {
					t.Fatalf("HTTP did not deliver alongside Socket.IO: %+v, err = %v", m, err)
				}
			}
			deleted := make(chan error, 1)
			workers.Go(func() { deleted <- owner.DeleteSession(ctx, "remove") })
			select {
			case err := <-deleted:
				t.Fatalf("deletion returned during Socket.IO delivery: %v", err)
			case <-time.After(100 * time.Millisecond):
			}
			close(release)
			if err := <-deleted; err != nil {
				t.Fatal(err)
			}
			workers.Wait()
			if m, err := socket.Metrics(ctx); err != nil || m.Pending != 1 || m.DeliveryFailures != tc.failures {
				t.Fatalf("Socket.IO after deletion: %+v, err = %v", m, err)
			}
			var total, kept int
			err = socket.outbox.db.QueryRowContext(ctx, `
				SELECT COUNT(*), COUNT(DISTINCT destination) FILTER (WHERE json_extract(CAST(body AS TEXT), '$.session') = 'keep')
				FROM webhook_outbox
			`).Scan(&total, &kept)
			if err != nil || total != 2 || kept != 2 {
				t.Fatalf("after deletion: total = %d, kept = %d, err = %v", total, kept, err)
			}
		})
	}
}
