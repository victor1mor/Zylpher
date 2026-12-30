package webhook

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/twmb/franz-go/pkg/kfake"
	"github.com/victor1mor/Zylpher/internal/domain"
)

func testDestinationCA(t *testing.T, server *httptest.Server) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.pem")
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	if err := os.WriteFile(path, cert, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestConfiguredFanout(t *testing.T) {
	checkConfiguredFanout(t, false)
}

func TestConfiguredFanoutTLSFailure(t *testing.T) {
	checkConfiguredFanout(t, true)
}

func checkConfiguredFanout(t *testing.T, rejectTLS bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	var tlsStarted, tlsFinished, tlsFailed atomic.Int32
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		TLSHandshakeStart: func() { tlsStarted.Add(1) },
		TLSHandshakeDone: func(_ tls.ConnectionState, err error) {
			tlsFinished.Add(1)
			if err != nil {
				tlsFailed.Add(1)
			}
		},
	})
	defer func() {
		t.Logf("TLS started=%d finished=%d failed=%d", tlsStarted.Load(), tlsFinished.Load(), tlsFailed.Load())
	}()
	event := domain.WebhookEvent{ID: "evt-1", Session: "work", Event: "message.received", Payload: "oi"}
	body, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	var httpCalls, socketCalls, sqsCalls atomic.Int32
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/webhook":
			got, err := io.ReadAll(r.Body)
			if err != nil || !bytes.Equal(got, body) || r.Header.Get("X-Zylpher-Signature") == "" {
				t.Error("incorrect HTTP webhook")
			}
			httpCalls.Add(1)
			w.WriteHeader(http.StatusNoContent)
		case "/socket.io/":
			c, err := websocket.Accept(w, r, nil)
			if err != nil {
				t.Error(err)
				return
			}
			defer c.CloseNow()
			for _, step := range []struct{ send, want string }{
				{`0{"sid":"e","upgrades":[],"pingInterval":25000,"pingTimeout":20000,"maxPayload":1000000}`, `40{"token":"socket-token"}`},
				{`40{"sid":"s"}`, `421["zylpher.event",` + string(body) + `]`},
			} {
				if err := c.Write(ctx, websocket.MessageText, []byte(step.send)); err != nil {
					t.Error(err)
					return
				}
				if _, got, err := c.Read(ctx); err != nil || string(got) != step.want {
					t.Error("incorrect Socket.IO packet")
					return
				}
			}
			socketCalls.Add(1)
			if err := c.Write(ctx, websocket.MessageText, []byte(`431[{"ok":true,"id":"evt-1"}]`)); err != nil {
				t.Error(err)
			}
		case "/":
			var msg struct{ QueueUrl, MessageBody, MessageDeduplicationId, MessageGroupId string }
			if err := json.NewDecoder(r.Body).Decode(&msg); err != nil || msg.MessageBody != string(body) ||
				!strings.HasSuffix(msg.QueueUrl, "/000000000000/events.fifo") || msg.MessageGroupId == "" || msg.MessageDeduplicationId == "" ||
				!strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") || r.Header.Get("X-Amz-Security-Token") != "session-token" {
				t.Error("incorrect SQS request")
			}
			w.Header().Set("Content-Type", "application/x-amz-json-1.0")
			if sqsCalls.Add(1) == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			fmt.Fprintf(w, `{"MessageId":"accepted","MD5OfMessageBody":"%x"}`, md5.Sum(body))
		default:
			t.Errorf("unexpected request path %q", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	var offline atomic.Bool
	if rejectTLS {
		offline.Store(true)
		server.TLS = &tls.Config{GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
			if offline.Load() {
				return nil, errors.New("simulated TLS outage")
			}
			return nil, nil
		}}
	}
	server.StartTLS()
	defer server.Close()
	env := map[string]string{
		"ZYLPHER_DESTINATIONS_CA_FILE": testDestinationCA(t, server),
		"ZYLPHER_SOCKETIO_URL":         server.URL, "ZYLPHER_SOCKETIO_TOKEN": "socket-token",
		"ZYLPHER_SQS_QUEUE_URL": server.URL + "/000000000000/events.fifo", "ZYLPHER_SQS_REGION": "us-east-1",
		"ZYLPHER_SQS_ACCESS_KEY_ID": "test-key", "ZYLPHER_SQS_SECRET_ACCESS_KEY": "test-secret", "ZYLPHER_SQS_SESSION_TOKEN": "session-token",
	}
	d, err := OpenPersistentDispatcher(ctx, filepath.Join(t.TempDir(), "webhooks.db"), server.URL+"/webhook", "secret", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := ConfigureDestinations(ctx, d, func(key string) string { return env[key] }); err != nil {
		t.Fatal(err)
	}
	// Abort the second row and prove SQLite rolls the first one back too.
	if _, err := d.outbox.db.ExecContext(ctx, `CREATE TRIGGER fail_copy BEFORE INSERT ON webhook_outbox
		WHEN EXISTS (SELECT 1 FROM webhook_outbox) BEGIN SELECT RAISE(ABORT,'second copy'); END`); err != nil {
		t.Fatal(err)
	}
	if err := d.Dispatch(ctx, event); err == nil {
		t.Fatal("partial enqueue succeeded")
	}
	var count int
	if err := d.outbox.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM webhook_outbox").Scan(&count); err != nil || count != 0 {
		t.Fatalf("partial fanout: %d rows, err = %v", count, err)
	}
	if _, err := d.outbox.db.ExecContext(ctx, "DROP TRIGGER fail_copy"); err != nil {
		t.Fatal(err)
	}
	if err := d.Dispatch(ctx, event); err != nil {
		t.Fatal(err)
	}
	if m, err := d.DestinationMetrics(ctx); err != nil || len(m) != 2 || m["socket.io"].Pending != 1 || m["sqs"].Pending != 1 {
		t.Fatalf("after fanout: %+v, err = %v", m, err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	wantSocket, wantSQS := QueueMetrics{}, QueueMetrics{Retries: 1, DeliveryFailures: 1}
	if rejectTLS {
		// Fail both transports before an HTTP handler can see the event.
		for name, target := range d.targets {
			if _, err := target.deliverNext(ctx, log); err != nil {
				t.Fatal(err)
			}
			m, err := target.Metrics(ctx)
			if err != nil || m.Pending != 1 || m.DeliveryFailures != 1 || m.Retries != 0 ||
				socketCalls.Load() != 0 || sqsCalls.Load() != 0 {
				t.Fatalf("%s after TLS failure: %+v, err = %v", name, m, err)
			}
		}
		if tlsFailed.Load() != 2 {
			t.Fatalf("expected two TLS failures, got %d", tlsFailed.Load())
		}
		offline.Store(false)
		wantSocket = QueueMetrics{Retries: 1, DeliveryFailures: 1}
		wantSQS = QueueMetrics{Retries: 2, DeliveryFailures: 2}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		d.Run(ctx, log)
	}()
	defer func() { cancel(); <-done }()
	for {
		m, err := d.DestinationMetrics(ctx)
		if err != nil {
			t.Fatal(err)
		}
		h, err := d.Metrics(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if h.Pending == 0 && m["socket.io"].Pending == 0 && m["sqs"].Pending == 0 {
			if h != (QueueMetrics{}) || m["socket.io"] != wantSocket || m["sqs"] != wantSQS ||
				httpCalls.Load() != 1 || socketCalls.Load() != 1 || sqsCalls.Load() != 2 {
				t.Fatalf("HTTP = %+v, destinations = %+v, calls = %d/%d/%d", h, m, httpCalls.Load(), socketCalls.Load(), sqsCalls.Load())
			}
			break
		}
		select {
		case <-ctx.Done():
			t.Fatalf("pending after retry: HTTP = %+v, destinations = %+v", h, m)
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func TestConfiguredKafka(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	cluster, err := kfake.NewCluster(kfake.NumBrokers(1), kfake.SeedTopics(1, "events"),
		kfake.EnableSASL(), kfake.Superuser("SCRAM-SHA-512", "producer", "test-password"),
		kfake.TLS(&tls.Config{Certificates: server.TLS.Certificates}))
	if err != nil {
		t.Fatal(err)
	}
	defer cluster.Close()
	env := map[string]string{
		"ZYLPHER_DESTINATIONS_CA_FILE": testDestinationCA(t, server),
		"ZYLPHER_KAFKA_BROKERS":        strings.Join(cluster.ListenAddrs(), ","), "ZYLPHER_KAFKA_TOPIC": "events",
		"ZYLPHER_KAFKA_USERNAME": "producer", "ZYLPHER_KAFKA_PASSWORD": "test-password",
	}
	d := NewInactiveDispatcher(filepath.Join(t.TempDir(), "webhooks.db"))
	defer d.Close()
	if err := ConfigureDestinations(ctx, d, func(key string) string { return env[key] }); err != nil {
		t.Fatal(err)
	}
	if !d.Enabled() {
		t.Fatal("configuration without HTTP did not enable delivery")
	}
	for _, down := range []bool{false, true} {
		if down {
			cluster.Close()
		}
		if err := d.Dispatch(ctx, domain.WebhookEvent{ID: "evt", Session: "work"}); err != nil {
			t.Fatal(err)
		}
		if _, err := d.targets["kafka"].deliverNext(ctx, slog.Default()); err != nil {
			t.Fatal(err)
		}
		m, err := d.DestinationMetrics(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !down {
			if m["kafka"] != (QueueMetrics{}) || cluster.PartitionInfo("events", 0).HighWatermark != 1 {
				t.Fatalf("Kafka did not accept the event: %+v", m)
			}
		} else if m["kafka"].Pending != 1 || m["kafka"].DeliveryFailures != 1 {
			t.Fatalf("Kafka lost event during outage: %+v", m)
		}
	}
	if err := d.DeleteSession(ctx, "work"); err != nil {
		t.Fatal(err)
	}
	if m, err := d.DestinationMetrics(ctx); err != nil || m["kafka"].Pending != 0 {
		t.Fatalf("Kafka after deletion: %+v, err = %v", m, err)
	}
}

func TestDestinationConfigurationIsAtomic(t *testing.T) {
	d := NewInactiveDispatcher(filepath.Join(t.TempDir(), "webhooks.db"))
	defer d.Close()
	env := map[string]string{
		"ZYLPHER_SOCKETIO_URL": "https://example.invalid", "ZYLPHER_SOCKETIO_TOKEN": "secret",
		"ZYLPHER_KAFKA_PASSWORD": "secret",
	}
	getenv := func(key string) string { return env[key] }
	if err := ConfigureDestinations(t.Context(), d, getenv); err == nil || strings.Contains(err.Error(), "secret") || d.Enabled() {
		t.Fatal("partial configuration was accepted, enabled delivery or leaked a secret")
	}
	delete(env, "ZYLPHER_KAFKA_PASSWORD")
	if err := ConfigureDestinations(t.Context(), d, getenv); err != nil {
		t.Fatal(err)
	}
}
