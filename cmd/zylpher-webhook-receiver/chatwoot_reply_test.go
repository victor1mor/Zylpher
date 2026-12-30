package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"net"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/victor1mor/Zylpher/internal/api"
	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
	"github.com/victor1mor/Zylpher/internal/session"
)

type replyEngine struct {
	*engine.Fake
	t     *testing.T
	calls atomic.Int32
}

func (c integration) reply(ctx context.Context, db *sql.DB, digest [sha256.Size]byte, id int) error {
	return c.replyJob(ctx, db, digest, id, c.agentKey(id))
}

type chatwootPages struct {
	selected, original atomic.Value
	lookups            atomic.Int32
}

func (e *replyEngine) SendText(ctx context.Context, s domain.Session, req domain.TextMessageRequest) (domain.MessageResult, error) {
	if s.Name != "demo" || req.Owner != "202@s.whatsapp.net" || req.To != "101@lid" || req.Text != "  Já verificamos!\n" || req.Context != nil {
		e.t.Error("unexpected reply destination or content")
	}
	req.Owner = ""
	result, err := e.Fake.SendText(ctx, s, req)
	if e.calls.Add(1) == 2 {
		// Accepted by the engine, but the caller cannot tell.
		return domain.MessageResult{}, domain.ErrRemoteFailure
	}
	return result, err
}

func testChatwootReply(t *testing.T, db *sql.DB, open func() *sql.DB, route integration, digest, held [sha256.Size]byte, source string, pages *chatwootPages) {
	t.Helper()
	ctx := t.Context()
	driver := &replyEngine{Fake: engine.NewFake(), t: t}
	sessions := session.NewManagerWithEngine(driver)
	if _, err := sessions.Create(ctx, route.session); err != nil {
		t.Fatal(err)
	}
	if _, err := sessions.Start(ctx, route.session); err != nil {
		t.Fatal(err)
	}
	router := api.NewRouter(nil, sessions, driver, nil)
	server := httptest.NewServer(api.RequireAPIKey(router, "test-api-key"))
	defer server.Close()
	route.zylpherPort = uint16(server.Listener.Addr().(*net.TCPAddr).Port)
	route.apiKey, route.agent = "test-api-key", 23
	const chosen = 77
	reply := fmt.Sprintf(`{"id":77,"account_id":7,"conversation_id":11,"message_type":1,"private":false,
		"sender_type":"User","sender_id":23,"created_at":%d,"status":"sent","content_type":"text",
		"content":"  Já verificamos!\n","content_attributes":{"in_reply_to_external_id":%q,"in_reply_to":33},
		"to":"999@lid","session":"untrusted"}`, route.since.Unix(), source)
	original := fmt.Sprintf(`{"id":33,"message_type":0,"source_id":%q,"account_id":7,"conversation_id":11}`, source)
	load := func(body string) { pages.selected.Store(`{"payload":[` + original + "," + body + `]}`) }
	load(reply)
	if err := route.reply(ctx, db, held, chosen); err == nil {
		t.Fatal("replied without a confirmed original")
	}
	// Both references agree with each other, but not with the POST receipt.
	pages.selected.Store(strings.NewReplacer(`"id":33`, `"id":34`, `"in_reply_to":33`, `"in_reply_to":34`).Replace(pages.selected.Load().(string)))
	if err := route.reply(ctx, db, digest, chosen); err == nil || driver.calls.Load() != 0 {
		t.Fatalf("replaced Chatwoot receipt ID reached engine: %d calls", driver.calls.Load())
	}
	load(reply)
	for _, change := range []func(*integration){
		func(c *integration) { c.session = "different" },
		func(c *integration) { c.from = "999@lid" },
		func(c *integration) { c.conversation++ },
		func(c *integration) { c.agent++ },
	} {
		other := route
		change(&other)
		if err := other.reply(ctx, db, digest, chosen); err == nil {
			t.Fatal("accepted another route")
		}
	}
	for _, bad := range []string{
		strings.Replace(reply, `"private":false`, `"private":true`, 1),
		strings.Replace(reply, `"private":false`, `"private":true,"private":false`, 1),
		strings.Replace(reply, `"private":false,`, "", 1),
		strings.Replace(reply, `"message_type":1`, `"message_type":0`, 1),
		strings.Replace(reply, `"account_id":7`, `"account_id":9`, 1),
		strings.Replace(reply, `"conversation_id":11`, `"conversation_id":12`, 1),
		strings.Replace(reply, "User", "AgentBot", 1),
		strings.Replace(reply, source, "different", 1),
		strings.Replace(reply, `"in_reply_to":33`, `"in_reply_to":44`, 1),
		strings.Replace(reply, `"id":77`, `"id":78`, 1),
		`{"attachments":[{}],` + reply[1:],
		`{"source_id":"echo",` + reply[1:],
		reply + "," + reply,
	} {
		load(bad)
		if err := route.reply(ctx, db, digest, chosen); err == nil || driver.calls.Load() != 0 {
			t.Fatal("sent unsafe or unrelated reply")
		}
	}
	load(reply)
	wrong := route
	wrong.apiKey = "wrong-key"
	if err := wrong.reply(ctx, db, digest, chosen); err == nil || driver.calls.Load() != 0 {
		t.Fatal("wrong API key reached the engine")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = open()
	if err := route.reply(ctx, db, digest, chosen); err != nil || driver.calls.Load() != 1 {
		t.Fatalf("reply after correcting API key: %v", err)
	}
	uncertain := strings.Replace(reply, `"id":77`, `"id":78`, 1)
	load(uncertain)
	if err := route.reply(ctx, db, digest, 78); err == nil || driver.calls.Load() != 2 {
		t.Fatal("expected a lost acknowledgement")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = open()
	if err := route.reply(ctx, db, digest, 78); err == nil || driver.calls.Load() != 2 {
		t.Fatal("repeated an uncertain reply")
	}
	load(reply)
	if err := route.reply(ctx, db, digest, chosen); err != nil || driver.calls.Load() != 2 {
		t.Fatalf("repeated a confirmed reply: %v", err)
	}
	t.Run("LongConversation", func(t *testing.T) {
		answer := strings.Replace(reply, `"id":77`, `"id":79`, 1)
		var recent []string
		for id := 60; id < 79; id++ {
			recent = append(recent, fmt.Sprintf(`{"id":%d,"account_id":7,"conversation_id":11}`, id))
		}
		long := `{"payload":[` + strings.Join(recent, ",") + "," + answer + `]}`
		older := `{"payload":[` + original + `]}`
		pages.original.Store(older)
		for _, bad := range []string{
			strings.Replace(long, `"private":false`, `"private":true`, 1),
			strings.Replace(long, `"id":60`, `"id":60,"source_id":"`+source+`"`, 1),
			strings.Replace(long, `"id":60`, `"id":33,"source_id":"other"`, 1),
		} {
			pages.selected.Store(bad)
			if err := route.reply(t.Context(), db, digest, 79); err == nil || pages.lookups.Load() != 0 || driver.calls.Load() != 2 {
				t.Fatal("invalid or contradictory reply triggered a fallback or send")
			}
		}
		pages.selected.Store(long)
		for _, bad := range []string{
			`{"payload":[]}`,
			strings.Replace(older, source, "other", 1),
			strings.Replace(older, `"conversation_id":11`, `"conversation_id":12`, 1),
			strings.Replace(older, `"message_type":0`, `"message_type":null`, 1),
			strings.Replace(older, `"message_type":0`, `"message_type":0,"private":true`, 1),
			strings.Replace(older, `"message_type":0`, `"message_type":0,"status":"pending"`, 1),
			strings.Replace(older, `"message_type":0`, `"message_type":0,"status":"failed"`, 1),
			`{"payload":[` + original + "," + original + `]}`,
			`{"payload":[` + original + "," + answer + `]}`,
		} {
			pages.original.Store(bad)
			before := pages.lookups.Load()
			if err := route.reply(t.Context(), db, digest, 79); err == nil || driver.calls.Load() != 2 || pages.lookups.Load() != before+1 {
				t.Fatal("reply sent without one matching original")
			}
		}
		pages.original.Store(older)
		for range 2 {
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			db = open()
			before := pages.lookups.Load()
			if err := route.reply(t.Context(), db, digest, 79); err != nil || driver.calls.Load() != 3 || pages.lookups.Load() != before+1 {
				t.Fatalf("long conversation after restart: %v, sends=%d, extra reads=%d", err, driver.calls.Load()-2, pages.lookups.Load()-before)
			}
		}
	})
}
