package webhook

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
)

func TestConfiguredRabbitMQ(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: server.TLS.Certificates})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	env := map[string]string{
		"ZYLPHER_DESTINATIONS_CA_FILE": testDestinationCA(t, server),
		"ZYLPHER_RABBITMQ_URL":         "amqps://" + listener.Addr().String() + "/work",
		"ZYLPHER_RABBITMQ_QUEUE":       "events", "ZYLPHER_RABBITMQ_USERNAME": "test", "ZYLPHER_RABBITMQ_PASSWORD": "password",
	}
	d := NewInactiveDispatcher(filepath.Join(t.TempDir(), "webhooks.db"))
	defer d.Close()
	if err := ConfigureDestinations(ctx, d, func(key string) string { return env[key] }); err != nil {
		t.Fatal(err)
	}
	event := domain.WebhookEvent{ID: "evt-1", Session: "work"}
	body, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Dispatch(ctx, event); err != nil {
		t.Fatal(err)
	}
	q := d.targets["rabbitmq"]
	for _, unroutable := range []bool{true, false} {
		done := make(chan error, 1)
		go func() {
			conn, err := listener.Accept()
			if err == nil {
				defer conn.Close()
				err = testRabbitPublication(conn, body, unroutable)
			}
			done <- err
		}()
		if _, err := q.deliverNext(ctx, slog.Default()); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		m, err := q.Metrics(ctx)
		if err != nil || m.DeliveryFailures != 1 || (m.Pending == 1) != unroutable {
			t.Fatalf("unroutable = %t, metrics = %+v, err = %v", unroutable, m, err)
		}
		if unroutable {
			time.Sleep(time.Second)
		}
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	if err := d.Dispatch(ctx, event); err != nil {
		t.Fatal(err)
	}
	if _, err := q.deliverNext(ctx, slog.Default()); err != nil {
		t.Fatal(err)
	}
	if m, err := q.Metrics(ctx); err != nil || m.Pending != 1 || m.DeliveryFailures != 2 || m.Retries != 1 {
		t.Fatalf("broker offline: %+v, err = %v", m, err)
	}
}

// Minimal AMQP 0-9-1 peer. An unroutable mandatory publish gets basic.return
// followed by a positive basic.ack, just like a successful exchange operation.
func testRabbitPublication(c net.Conn, want []byte, unroutable bool) error {
	if err := c.SetDeadline(time.Now().Add(6 * time.Second)); err != nil {
		return err
	}
	send := func(kind, channel byte, payload []byte) error {
		frame := binary.BigEndian.AppendUint32([]byte{kind, 0, channel}, uint32(len(payload)))
		_, err := c.Write(append(append(frame, payload...), 0xce))
		return err
	}
	read := func(kind byte) ([]byte, error) {
		var header [7]byte
		if _, err := io.ReadFull(c, header[:]); err != nil {
			return nil, err
		}
		n := binary.BigEndian.Uint32(header[3:])
		if header[0] != kind || n > 65536 {
			return nil, errors.New("unexpected AMQP frame")
		}
		data := make([]byte, n+1)
		if _, err := io.ReadFull(c, data); err != nil || data[n] != 0xce {
			return nil, errors.New("incomplete AMQP frame")
		}
		return data[:n], nil
	}
	var hello [8]byte
	if _, err := io.ReadFull(c, hello[:]); err != nil || string(hello[:]) != "AMQP\x00\x00\x09\x01" {
		return errors.New("missing AMQP header")
	}
	for _, step := range []struct {
		channel, class, method byte
		args                   string
		expect                 byte
		contains               string
	}{
		{0, 10, 10, "\x00\x09\x00\x00\x00\x00\x00\x00\x00\x05PLAIN\x00\x00\x00\x05en_US", 11, "\x00test\x00password"},
		{0, 10, 30, "\x00\x10\x00\x02\x00\x00\x00\x0a", 31, ""},
		{0, 10, 0, "", 40, "\x04work"},
		{0, 10, 41, "\x00", 10, ""},
		{1, 20, 11, "\x00\x00\x00\x00", 10, ""},
		{1, 85, 11, "", 40, "\x06events\x01"},
	} {
		if step.method != 0 {
			if err := send(1, step.channel, append([]byte{0, step.class, 0, step.method}, step.args...)); err != nil {
				return err
			}
		}
		payload, err := read(1)
		if err != nil || len(payload) < 4 || payload[3] != step.expect || !bytes.Contains(payload, []byte(step.contains)) {
			return fmt.Errorf("expected AMQP method %d after %d.%d: %v", step.expect, step.class, step.method, err)
		}
	}
	header, err := read(2)
	if err != nil || !bytes.Contains(header, []byte("application/json\x02")) {
		return errors.New("missing persistent JSON header")
	}
	body, err := read(3)
	if err != nil || !bytes.Equal(body, want) {
		return errors.New("wrong AMQP body")
	}
	if unroutable {
		for i, data := range [][]byte{[]byte("\x00\x3c\x00\x32\x01\x38\x08NO_ROUTE\x00\x06events"), header, body} {
			if err := send(byte(i+1), 1, data); err != nil {
				return err
			}
		}
	}
	return send(1, 1, []byte{0, 60, 0, 80, 0, 0, 0, 0, 0, 0, 0, 1, 0})
}
