package webhook

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
)

// ConfigureDestinations attaches optional workers before the first Dispatch or Run.
// A missing group stays disabled. A partially configured group aborts startup.
func ConfigureDestinations(ctx context.Context, d *Dispatcher, getenv func(string) string) (err error) {
	if d == nil || d.file == nil || d.targets != nil || getenv == nil {
		return errors.New("destinations require an unconfigured persistent or inactive dispatcher")
	}
	secure := &tls.Config{MinVersion: tls.VersionTLS12}
	if path := getenv("ZYLPHER_DESTINATIONS_CA_FILE"); path != "" {
		pem, readErr := os.ReadFile(path)
		secure.RootCAs, err = x509.SystemCertPool()
		if readErr != nil || err != nil || !secure.RootCAs.AppendCertsFromPEM(pem) {
			return errors.New("invalid ZYLPHER_DESTINATIONS_CA_FILE")
		}
	}
	targets := make(map[string]*Dispatcher)
	defer func() {
		if err != nil {
			for _, target := range targets {
				_ = target.Close()
			}
		}
	}()
	for _, group := range []struct{ name, prefix, required string }{
		{"socket.io", "ZYLPHER_SOCKETIO_", "URL TOKEN"},
		{"rabbitmq", "ZYLPHER_RABBITMQ_", "URL QUEUE USERNAME PASSWORD"},
		{"sqs", "ZYLPHER_SQS_", "QUEUE_URL REGION ACCESS_KEY_ID SECRET_ACCESS_KEY"},
		{"kafka", "ZYLPHER_KAFKA_", "BROKERS TOPIC USERNAME PASSWORD"},
	} {
		cfg := make(map[string]string)
		if group.name == "sqs" {
			if token := getenv(group.prefix + "SESSION_TOKEN"); token != "" {
				if strings.ContainsAny(token, "\r\n\x00") {
					return errors.New("invalid ZYLPHER_SQS_SESSION_TOKEN")
				}
				cfg["SESSION_TOKEN"] = token
			}
		}
		for _, key := range strings.Fields(group.required) {
			if value := getenv(group.prefix + key); value != "" {
				cfg[key] = value
			}
		}
		if len(cfg) == 0 {
			continue
		}
		for _, key := range strings.Fields(group.required) {
			if strings.TrimSpace(cfg[key]) == "" || strings.ContainsAny(cfg[key], "\r\n\x00") {
				return fmt.Errorf("missing or invalid %s%s", group.prefix, key)
			}
		}
		var target *Dispatcher
		switch group.name {
		case "socket.io":
			client := destinationHTTPClient(secure)
			target, err = d.OpenSocketIO(ctx, cfg["URL"], cfg["TOKEN"], client)
			if err == nil {
				target.outbox.closeTransport = client.CloseIdleConnections
			}
		case "rabbitmq":
			target, err = d.openRabbitMQ(ctx, cfg, secure)
		case "sqs":
			target, err = d.openSQS(ctx, cfg, secure)
		case "kafka":
			target, err = d.openKafka(ctx, cfg, secure)
		}
		if err != nil {
			return fmt.Errorf("configure %s: %w", group.name, err)
		}
		targets[group.name] = target
	}
	d.targets = targets
	return nil
}

func destinationHTTPClient(secure *tls.Config) *http.Client {
	return &http.Client{
		Transport:     &http.Transport{TLSClientConfig: secure},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
