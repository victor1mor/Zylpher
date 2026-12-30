package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
)

func TestChatwootCompactReceiptRecovery(t *testing.T) {
	for _, tc := range []struct {
		name           string
		account, inbox int
		valid          bool
	}{{"confirmed", 7, 4, true}, {"wrong-account", 8, 4, false}, {"wrong-inbox", 7, 5, false}} {
		t.Run(tc.name, func(t *testing.T) {
			const conversation = "/api/v1/accounts/7/conversations/11"
			var posts, gets atomic.Int32
			var original atomic.Value
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == "POST" && r.URL.Path == conversation+"/messages":
					var body struct {
						Source string `json:"source_id"`
					}
					if posts.Add(1) != 1 || json.NewDecoder(r.Body).Decode(&body) != nil || body.Source == "" {
						t.Error("duplicate or invalid POST")
						w.WriteHeader(400)
						return
					}
					original.Store(body.Source)
					fmt.Fprintf(w, `{"id":33,"conversation_id":11,"inbox_id":4,"source_id":%q,"status":"sent"}`, body.Source)
				case r.Method == "GET" && r.URL.Path == conversation+"/messages":
					if r.URL.Query().Get("after") != "32" {
						t.Error("poll skipped reply")
					}
					fmt.Fprintf(w, `{"payload":[{"id":34,"account_id":7,"conversation_id":11,"sender":{"id":23,"type":"user"},"message_type":1,"private":false,"status":"sent","content_attributes":{"in_reply_to_external_id":%q}}]}`, original.Load())
				case r.Method == "GET" && r.URL.Path == conversation:
					if gets.Add(1) == 1 {
						w.WriteHeader(http.StatusServiceUnavailable)
						return
					}
					fmt.Fprintf(w, `{"id":11,"account_id":%d,"inbox_id":%d}`, tc.account, tc.inbox)
				default:
					t.Error("unexpected request")
					w.WriteHeader(404)
				}
			}))
			defer srv.Close()
			env := testSettings("chatwoot", srv.URL)
			c, err := loadIntegration(func(k string) string { return env[k] })
			if err != nil {
				t.Fatal(err)
			}
			ctx := t.Context()
			path := filepath.Join(t.TempDir(), "events.db")
			db, h := integrationDB(t, path, c)
			msg := domain.ReceivedMessage{Session: c.session, From: c.from, To: c.to, ID: "compact", Text: "oi", Timestamp: time.Now().UTC()}
			source := enqueue(t, h, msg)
			if _, err := c.next(ctx, db); err == nil || posts.Load() != 1 || gets.Load() != 1 {
				t.Fatalf("expected one POST and failed lookup, got %d POST, %d GET, %v", posts.Load(), gets.Load(), err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			db, h = integrationDB(t, path, c)
			if err := c.resolve(ctx, db, source, "", io.Discard); !errors.Is(err, sql.ErrNoRows) {
				t.Fatalf("manual retry allowed after accepted POST: %v", err)
			}
			// An earlier delivery may already have established a poll cursor.
			if _, err := db.Exec("INSERT INTO integration_cursor(route,cursor) VALUES(?, '32')", c.route()); err != nil {
				t.Fatal(err)
			}
			if err := c.pollReplies(ctx, db); err != nil {
				t.Fatal(err)
			}
			if cur, err := c.cursor(ctx, db); err != nil || cur != "32" {
				t.Fatalf("lost reply during verification: cursor=%q err=%v", cur, err)
			}
			var count int
			if err := db.QueryRow("SELECT count(*) FROM chatwoot_receipts").Scan(&count); err != nil || count != 0 {
				t.Fatal("unverified receipt could authorize a reply")
			}
			ok, err := c.next(ctx, db)
			if gets.Load() != 2 || posts.Load() != 1 || ok != tc.valid || (err == nil) != tc.valid {
				t.Fatalf("recovery: %d POST, %d GET, done=%t, err=%v", posts.Load(), gets.Load(), ok, err)
			}
			var confirmed bool
			if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM chatwoot_receipts JOIN chatwoot_deliveries USING(source) WHERE source=? AND message_id=33 AND state='sent')`, source).Scan(&confirmed); err != nil || confirmed != tc.valid {
				t.Fatalf("confirmed=%t, err=%v", confirmed, err)
			}
			if tc.valid {
				if err := db.QueryRow("SELECT count(*) FROM chatwoot_pending_receipts").Scan(&count); err != nil || count != 0 {
					t.Fatal("pending receipt retained after confirmation")
				}
				enqueue(t, h, msg)
				if ok, err := c.next(ctx, db); ok || err != nil || posts.Load() != 1 || gets.Load() != 2 {
					t.Fatal("confirmed message processed twice")
				}
				if err := c.pollReplies(ctx, db); err != nil {
					t.Fatal(err)
				}
				if err := db.QueryRow("SELECT count(*) FROM integration_jobs WHERE agent_reply_id=34 AND state='ready'").Scan(&count); err != nil || count != 1 {
					t.Fatal("agent reply missing after verification")
				}
			}
		})
	}
}
