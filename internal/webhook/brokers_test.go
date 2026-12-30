package webhook

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/sasl/scram"
	"github.com/victor1mor/Zylpher/internal/domain"
)

// scripts/prova_destinos.sh runs this twice in one private network namespace.
func TestPrivateBrokers(t *testing.T) {
	stage := os.Getenv("ZYLPHER_TEST_BROKERS")
	if stage == "" {
		t.Skip("use scripts/prova_destinos.sh")
	}
	ifaces, err := net.Interfaces()
	if err != nil || len(ifaces) != 1 || ifaces[0].Flags&net.FlagLoopback == 0 || (stage != "down" && stage != "up") {
		t.Fatal("expected a private loopback network and a valid test stage")
	}
	dir := os.Getenv("ZYLPHER_TEST_BROKER_DIR")
	password := os.Getenv("ZYLPHER_TEST_BROKER_PASSWORD")
	if !filepath.IsAbs(dir) || password == "" {
		t.Fatal("missing temporary test directory or password")
	}
	const rabbit, kafka, queue = "amqps://127.0.0.1:15671", "127.0.0.1:19094", "events"
	caFile := filepath.Join(dir, "cert.pem")
	env := map[string]string{
		"ZYLPHER_DESTINATIONS_CA_FILE": caFile,
		"ZYLPHER_RABBITMQ_URL":         rabbit, "ZYLPHER_RABBITMQ_QUEUE": queue,
		"ZYLPHER_RABBITMQ_USERNAME": "probe", "ZYLPHER_RABBITMQ_PASSWORD": password,
		"ZYLPHER_KAFKA_BROKERS": kafka, "ZYLPHER_KAFKA_TOPIC": queue,
		"ZYLPHER_KAFKA_USERNAME": "probe", "ZYLPHER_KAFKA_PASSWORD": password,
	}
	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()
	d := NewInactiveDispatcher(filepath.Join(dir, "outbox.db"))
	defer d.Close()
	if err := ConfigureDestinations(ctx, d, func(k string) string { return env[k] }); err != nil {
		t.Fatal(err)
	}
	event := domain.WebhookEvent{ID: "during-outage", Session: "probe", Event: "message.received", Payload: "synthetic"}
	if stage == "down" {
		if err := d.Dispatch(ctx, event); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"rabbitmq", "kafka"} {
			if _, err := d.targets[name].deliverNext(ctx, slog.Default()); err != nil {
				t.Fatal(err)
			}
			m, err := d.targets[name].Metrics(ctx)
			if err != nil || m.Pending != 1 || m.DeliveryFailures != 1 || m.Retries != 0 {
				t.Fatalf("%s during outage: %+v, %v", name, m, err)
			}
			t.Logf("%s down: pending=1 failures=1", name)
		}
		return
	}

	cert, err := os.ReadFile(caFile)
	roots := x509.NewCertPool()
	if err != nil || !roots.AppendCertsFromPEM(cert) {
		t.Fatal("invalid test CA")
	}
	secure := &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	conn, err := amqp.DialConfig(rabbit, amqp.Config{
		TLSClientConfig: secure.Clone(), SASL: []amqp.Authentication{&amqp.PlainAuth{Username: "probe", Password: password}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ch, err := conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	defer ch.Close()
	if _, err := ch.QueueDeclare(queue, true, false, false, false, nil); err != nil {
		t.Fatal(err)
	}
	auth := scram.Auth{User: "probe", Pass: password}
	reader, err := kgo.NewClient(kgo.SeedBrokers(kafka), kgo.DialTLSConfig(secure), kgo.SASL(auth.AsSha512Mechanism()),
		kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{queue: {0: kgo.NewOffset().AtStart()}}))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for _, name := range []string{"rabbitmq", "kafka"} {
		target := d.targets[name]
		if m, err := target.Metrics(ctx); err != nil || m.Pending != 1 {
			t.Fatalf("%s after restart: %+v, %v", name, m, err)
		}
		if _, err := target.deliverNext(ctx, slog.Default()); err != nil {
			t.Fatal(err)
		}
		if m, err := target.Metrics(ctx); err != nil || m != (QueueMetrics{Retries: 1}) {
			t.Fatalf("%s after retry: %+v, %v", name, m, err)
		}
	}
	want, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	got, ok, err := ch.Get(queue, true)
	if err != nil || !ok || got.MessageCount != 0 || got.DeliveryMode != amqp.Persistent || !bytes.Equal(got.Body, want) {
		t.Fatalf("RabbitMQ: expected exactly one matching persistent message: %v", err)
	}
	fetch := reader.PollFetches(ctx)
	if err := fetch.Err(); err != nil {
		t.Fatal(err)
	}
	if records := fetch.Records(); len(records) != 1 || records[0].Offset != 0 || !bytes.Equal(records[0].Value, want) {
		t.Fatal("Kafka: expected one matching record at offset zero")
	}
	fetch.EachPartition(func(p kgo.FetchTopicPartition) {
		if p.HighWatermark != 1 {
			t.Fatalf("Kafka: high watermark %d, want 1", p.HighWatermark)
		}
	})
	t.Log("RabbitMQ and Kafka: one identical event per broker, retries=1 pending=0")
}
