package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
)

var liveProvider = flag.Bool("zylpher-live-provider", false, "send synthetic messages to a dedicated provider")

// Exercise recovery without forcing a real service to rate-limit the account.
type probeRateLimit struct{}

func (probeRateLimit) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		r.Body.Close()
	}
	return &http.Response{StatusCode: 429, Body: http.NoBody, Request: r}, nil
}

// Interrupt only the first scope lookup after a compact Chatwoot receipt.
// A second POST is a test failure, never a second message in the inbox.
type probeReceipt struct {
	conversation string
	posts, reads int
}

func (p *probeReceipt) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method == http.MethodPost {
		p.posts++
		if p.posts > 1 {
			r.Body.Close()
			return nil, fmt.Errorf("duplicate probe POST")
		}
	}
	if r.Method == http.MethodGet && r.URL.String() == p.conversation {
		p.reads++
		if p.reads == 1 {
			return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: http.NoBody, Request: r}, nil
		}
	}
	return http.DefaultTransport.RoundTrip(r)
}

// This writes synthetic messages. Only use a disposable inbox or test application.
func TestLiveProvider(t *testing.T) {
	if !*liveProvider {
		t.Skip("see docs/provas/integracoes.md for explicit provider opt-in")
	}
	provider := os.Getenv("ZYLPHER_PROBE_PROVIDER")
	turns := 1
	client := &botHTTP
	switch provider {
	case "chatwoot":
		client = &chatwootHTTP
	case "typebot", "dify":
		turns = 2
	case "openai":
	default:
		t.Fatal("missing or unknown ZYLPHER_PROBE_PROVIDER")
	}
	cfg := testSettings(provider, os.Getenv("ZYLPHER_PROBE_URL"))
	for _, key := range []string{"TOKEN", "TYPEBOT_ID", "MODEL", "ACCOUNT", "CONVERSATION"} {
		cfg["ZYLPHER_INTEGRATION_"+key] = os.Getenv("ZYLPHER_PROBE_" + key)
	}
	cfg["ZYLPHER_INTEGRATION_REPLY"] = "false"
	cfg["ZYLPHER_INTEGRATION_TRANSCRIPTION_MODEL"] = ""
	c, err := loadIntegration(func(k string) string { return cfg[k] })
	if err != nil || c.autoReply {
		t.Fatal("invalid provider probe settings")
	}
	path := filepath.Join(t.TempDir(), "probe.db")
	ctx := t.Context()
	db, h := integrationDB(t, path, c)
	for i := 1; i <= turns; i++ {
		now := time.Now().UTC()
		m := domain.ReceivedMessage{ID: fmt.Sprint(now.UnixNano()), Session: c.session, From: c.from, To: c.to, Timestamp: now, Text: "Zylpher integration test. Please reply with OK."}
		source := enqueue(t, h, m)
		if i == 1 {
			original := client.Transport
			client.Transport = probeRateLimit{}
			_, err = c.next(ctx, db)
			client.Transport = original
			if err == nil || !strings.HasSuffix(err.Error(), "HTTP 429") {
				t.Fatal("missing simulated rate limit")
			}
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		db, h = integrationDB(t, path, c)
		var probe probeReceipt
		if provider == "chatwoot" {
			probe.conversation = strings.TrimSuffix(c.endpoint(), "/messages")
			original := client.Transport
			defer func() { client.Transport = original }()
			client.Transport = &probe
		}
		ok, err := c.next(ctx, db)
		if probe.reads == 1 {
			if ok || err == nil || !strings.HasSuffix(err.Error(), "HTTP 503") {
				t.Fatal("missing Chatwoot scope interruption")
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			db, h = integrationDB(t, path, c)
			ok, err = c.next(ctx, db)
		}
		if !ok || err != nil {
			t.Fatalf("turn %d: %v", i, err)
		}
		enqueue(t, h, m)
		if ok, err := c.next(ctx, db); err != nil || ok {
			t.Fatal("unexpected reprocessing")
		}
		if provider == "chatwoot" {
			if probe.posts != 1 || probe.reads != 0 && probe.reads != 2 {
				t.Fatalf("unexpected Chatwoot attempts: %d POST, %d scope GET", probe.posts, probe.reads)
			}
			t.Logf("Chatwoot: %d POST, %d scope GET before page verification", probe.posts, probe.reads)
			// A full receipt may omit the scope lookup until the first page.
			probe.conversation = ""
			var id int
			if err := db.QueryRow("SELECT message_id FROM chatwoot_receipts WHERE source=?", source).Scan(&id); err != nil || id < 1 {
				t.Fatal("missing receipt")
			}
			messages, err := c.readPage(ctx, db, fmt.Sprintf("before=%d", id+1))
			if err != nil {
				t.Fatal(err)
			}
			hits := 0
			for _, r := range messages {
				if r.Source == source {
					if r.ID != id || !r.incomingReceipt() {
						t.Fatal("conflicting Chatwoot receipt")
					}
					hits++
				}
			}
			if hits != 1 {
				t.Fatal("receipt not found exactly once")
			}
			newer, err := c.readPage(ctx, db, fmt.Sprintf("after=%d", id))
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range newer {
				if r.Source == source {
					t.Fatal("duplicate source after Chatwoot receipt")
				}
			}
		} else {
			var answer string
			if err := db.QueryRow("SELECT answer FROM integration_jobs WHERE source=? AND state='done'", source).Scan(&answer); err != nil || answer == "" {
				t.Fatal("missing answer")
			}
			if i < turns {
				if cur, err := c.cursor(ctx, db); err != nil || cur == "" {
					t.Fatal("first turn must wait for text")
				}
			}
		}
	}
}
