package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/webhook"
)

func TestChatwootLocal(t *testing.T) {
	ctx := t.Context()
	var attempts, accepted atomic.Int32
	var firstSource atomic.Value
	var pages chatwootPages
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			if r.URL.Path != "/api/v1/accounts/7/conversations/11/messages" || r.URL.Query().Get("before") == "" ||
				r.Header.Get("Authorization") != "Bearer test-token" {
				t.Error("unexpected Chatwoot read")
			}
			switch r.URL.RawQuery {
			case "before=34":
				pages.lookups.Add(1)
				fmt.Fprint(w, pages.original.Load())
			case "before=78", "before=79", "before=80":
				fmt.Fprint(w, pages.selected.Load())
			default:
				t.Error("unexpected Chatwoot cursor")
			}
			return
		}
		n := attempts.Add(1)
		if r.Method != http.MethodPost || r.URL.RequestURI() != "/api/v1/accounts/7/conversations/11/messages" ||
			r.Header.Get("Authorization") != "Bearer test-token" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("unexpected Chatwoot request")
		}
		var msg map[string]any
		if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
			t.Error(err)
		}
		source, _ := msg["source_id"].(string)
		if len(msg) != 5 || source == "" || msg["content"] != "  olá, mundo!\n" ||
			msg["message_type"] != "incoming" || msg["content_type"] != "text" || msg["private"] != false {
			t.Error("unexpected Chatwoot payload")
		}
		switch n {
		case 1:
			firstSource.Store(source)
			http.Error(w, "test-token", http.StatusServiceUnavailable)
		case 2:
			if source != firstSource.Load() {
				t.Error("retry changed source_id")
			}
			accepted.Add(1)
			fmt.Fprintf(w, `{"id":33,"account_id":7,"conversation_id":11,"source_id":%q}`, source)
		case 3:
			http.Redirect(w, r, "/redirect", http.StatusTemporaryRedirect)
		case 4:
			fmt.Fprint(w, `{"id":34,"account_id":7,"conversation_id":99,"source_id":"wrong"}`)
		case 5:
			fmt.Fprintf(w, `{"id":33,"id":34,"account_id":7,"conversation_id":11,"source_id":%q}`, source)
		default:
			t.Error("unexpected delivery")
		}
	}))
	defer mock.Close()
	now := time.Now().UTC().Truncate(time.Second)
	route := integration{
		base: mock.URL, account: 7, conversation: 11,
		token: "test-token", session: "demo", from: "101@lid", to: "202@s.whatsapp.net", since: now,
	}
	message := domain.ReceivedMessage{
		ID: "one", Session: route.session, From: route.from, To: route.to,
		Text: "  olá, mundo!\n", Timestamp: now,
	}
	path := filepath.Join(t.TempDir(), "events.db")
	open := func() *sql.DB {
		t.Helper()
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	db := open()
	handler, err := newReceiver(ctx, db, []byte("receiver-key"))
	if err != nil {
		t.Fatal(err)
	}
	receiver := httptest.NewServer(handler)
	defer receiver.Close()
	submit := func(event domain.WebhookEvent, key string) [sha256.Size]byte {
		t.Helper()
		sender := webhook.NewDispatcher(receiver.URL+"/webhook", key, receiver.Client())
		if err := sender.Dispatch(ctx, event); (err == nil) != (key == "receiver-key") {
			t.Fatalf("unexpected webhook result: %v", err)
		}
		body, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		return sha256.Sum256(body)
	}
	event := domain.MessageReceivedEvent(message)
	if err := route.forward(ctx, db, submit(event, "wrong-key")); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("unauthenticated event: %v", err)
	}
	raw, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		string(raw[:len(raw)-1]) + `,"payload":null}`,
		strings.Replace(string(raw), `"text":`, `"text":"other","text":`, 1),
		strings.Replace(string(raw), `"session":`, `"session":"other","session":`, 1),
	} {
		mac := hmac.New(sha256.New, []byte("receiver-key"))
		mac.Write([]byte(body))
		req := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(body))
		req.Header.Set("X-Zylpher-Signature", fmt.Sprintf("sha256=%x", mac.Sum(nil)))
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != http.StatusNoContent {
			t.Fatalf("signed duplicate field not stored: %d", res.Code)
		}
		if err := route.forward(ctx, db, sha256.Sum256([]byte(body))); err == nil || attempts.Load() != 0 {
			t.Fatal("sent ambiguous event with duplicate JSON keys")
		}
	}
	for _, change := range []func(*domain.ReceivedMessage){
		func(m *domain.ReceivedMessage) { m.GroupJID = "123@g.us" },
		func(m *domain.ReceivedMessage) { m.From = "303@lid" },
		func(m *domain.ReceivedMessage) { m.To = "404@lid" },
		func(m *domain.ReceivedMessage) { m.Session = "other" },
		func(m *domain.ReceivedMessage) { m.Timestamp = now.Add(-time.Hour) },
		func(m *domain.ReceivedMessage) { m.Media = &domain.ReceivedMedia{} },
		func(m *domain.ReceivedMessage) { m.MediaError = "no_store" },
		func(m *domain.ReceivedMessage) { m.Disappearing = true },
		func(m *domain.ReceivedMessage) { m.ViewOnce = true },
		func(m *domain.ReceivedMessage) { m.Text = " " },
	} {
		other := message
		change(&other)
		if err := route.forward(ctx, db, submit(domain.MessageReceivedEvent(other), "receiver-key")); err == nil {
			t.Error("accepted unrelated or protected message")
		}
	}
	sent := event
	sent.Event = "message.sent"
	if err := route.forward(ctx, db, submit(sent, "receiver-key")); err == nil || attempts.Load() != 0 {
		t.Fatal("forwarded an excluded event")
	}
	digest := submit(event, "receiver-key")
	if err := route.forward(ctx, db, digest); err == nil || !strings.Contains(err.Error(), "503") || strings.Contains(err.Error(), route.token) {
		t.Fatalf("unexpected error on first delivery: %v", err)
	}
	submit(event, "receiver-key")
	conflict := message
	conflict.Text = "different message with the same ID"
	conflictingDigest := submit(domain.MessageReceivedEvent(conflict), "receiver-key")
	var held [][sha256.Size]byte
	for _, id := range []string{"redirect", "invalid-receipt", "duplicate-receipt-id"} {
		message.ID = id
		held = append(held, submit(domain.MessageReceivedEvent(message), "receiver-key"))
	}
	receiver.Close()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = open()
	if err := route.forward(ctx, db, digest); err == nil || attempts.Load() != 1 || accepted.Load() != 0 {
		t.Fatal("retried an unconfirmed 503 before checking the destination")
	}
	changed := route
	changed.conversation++
	source := firstSource.Load().(string)
	if err := changed.confirmNotReceived(ctx, db, digest, source); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("accepted confirmation from the wrong destination")
	}
	if err := route.confirmNotReceived(ctx, db, digest, source); err != nil {
		t.Fatal(err)
	}
	if err := changed.forward(ctx, db, digest); err == nil || attempts.Load() != 1 {
		t.Fatal("retry escaped original conversation")
	}
	if err := route.forward(ctx, db, digest); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = open()
	if err := route.confirmNotReceived(ctx, db, digest, source); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("reopened a confirmed delivery")
	}
	if err := route.forward(ctx, db, digest); err != nil || attempts.Load() != 2 {
		t.Fatalf("duplicate after restart: %v, attempts = %d", err, attempts.Load())
	}
	if err := route.forward(ctx, db, conflictingDigest); err == nil || attempts.Load() != 2 {
		t.Fatal("accepted conflicting content under an already confirmed ID")
	}
	for _, d := range held {
		for range 2 {
			if err := route.forward(ctx, db, d); err == nil {
				t.Fatal("uncertain delivery reported success")
			}
		}
	}
	if attempts.Load() != 5 || accepted.Load() != 1 {
		t.Fatalf("unexpected total attempts: %d", attempts.Load())
	}
	t.Run("AgentReply", func(t *testing.T) {
		testChatwootReply(t, db, open, route, digest, held[0], source, &pages)
	})
}

func TestChatwootLegacyDelivery(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `CREATE TABLE chatwoot_deliveries (
		source TEXT PRIMARY KEY, digest BLOB NOT NULL, endpoint TEXT NOT NULL, state TEXT NOT NULL);
		INSERT INTO chatwoot_deliveries VALUES ('legacy', zeroblob(32), 'local', 'sent')`); err != nil {
		t.Fatal(err)
	}
	if claimed, err := claimDelivery(ctx, db, "legacy", "local", [sha256.Size]byte{}); err != nil || claimed {
		t.Fatalf("legacy success reopened: claimed=%t err=%v", claimed, err)
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM chatwoot_receipts").Scan(&count); err != nil || count != 0 {
		t.Fatalf("unexpected legacy receipts: count=%d err=%v", count, err)
	}
}
