package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
)

func testSettings(provider, base string) map[string]string {
	return map[string]string{
		"ZYLPHER_INTEGRATION":         provider,
		"ZYLPHER_INTEGRATION_SESSION": "demo",
		"ZYLPHER_INTEGRATION_PEER":    "101@lid",
		"ZYLPHER_INTEGRATION_OWNER":   "202@s.whatsapp.net",
		"ZYLPHER_INTEGRATION_SINCE":   "2020-01-01T00:00:00Z",
		"ZYLPHER_INTEGRATION_URL":     base, "ZYLPHER_INTEGRATION_TOKEN": "mock-token",
		"ZYLPHER_INTEGRATION_TYPEBOT_ID":          "test-bot",
		"ZYLPHER_INTEGRATION_MODEL":               "test-model",
		"ZYLPHER_INTEGRATION_TRANSCRIPTION_MODEL": "test-speech",
		"ZYLPHER_INTEGRATION_ACCOUNT":             "7", "ZYLPHER_INTEGRATION_CONVERSATION": "11", "ZYLPHER_INTEGRATION_AGENT": "23",
		"ZYLPHER_INTEGRATION_REPLY": "true", "ZYLPHER_API_KEY": "mock-zylpher",
	}
}

func TestIntegrationConfig(t *testing.T) {
	if c, err := loadIntegration(func(string) string { return "" }); err != nil || c != nil {
		t.Fatal("integration active by default")
	}
	for key, invalid := range map[string][]string{
		"PEER": {"", "123@g.us", "202@s.whatsapp.net"}, "OWNER": {"", "101@lid", "bad@lid"},
		"URL":   {"http://example.invalid", "https://name:token@example.invalid", "https://example.invalid/path", "https://example.invalid?a=1", "https://example.invalid#fragment"},
		"REPLY": {"TRUE", "auto"}, "SINCE": {"", "yesterday"}, "TOKEN": {"", "token\n"}, "SESSION": {"..", ""},
		"ACCOUNT": {"0", "x", "9999999999999999999999"}, "CONVERSATION": {"-1"}, "AGENT": {"0"}, "PORT": {"65536", "0"},
	} {
		for _, value := range invalid {
			env := testSettings("chatwoot", "https://example.invalid")
			env["ZYLPHER_INTEGRATION_"+key] = value
			if _, err := loadIntegration(func(k string) string { return env[k] }); err == nil {
				t.Errorf("accepted %s = %q", key, value)
			}
		}
	}
}

func enqueue(t *testing.T, h http.Handler, m domain.ReceivedMessage) string {
	t.Helper()
	body, err := json.Marshal(domain.MessageReceivedEvent(m))
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, []byte("signed"))
	mac.Write(body)
	req := httptest.NewRequest(http.MethodPost, "/webhook", bytes.NewReader(body))
	req.Header.Set("X-Zylpher-Signature", fmt.Sprintf("sha256=%x", mac.Sum(nil)))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 204 {
		t.Fatalf("ack %d", w.Code)
	}
	source, _ := json.Marshal([4]string{m.Session, m.From, m.To, m.ID})
	return fmt.Sprintf("zylpher:%x", sha256.Sum256(source))
}

func integrationDB(t *testing.T, path string, c *integration) (*sql.DB, http.Handler) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	h, err := receiverWithIntegration(t.Context(), db, []byte("signed"), c)
	if err != nil {
		t.Fatal(err)
	}
	return db, h
}

func TestOperatorReconciliation(t *testing.T) {
	ctx := t.Context()
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			w.WriteHeader(http.StatusBadGateway)
		case 2:
			fmt.Fprint(w, `{"event":"message","conversation_id":"one","answer":"saved"}`)
		default:
			fmt.Fprint(w, `{"event":"message","conversation_id":"another","answer":"mismatch"}`)
		}
	}))
	defer provider.Close()
	env := testSettings("dify", provider.URL)
	delete(env, "ZYLPHER_INTEGRATION_REPLY")
	delete(env, "ZYLPHER_API_KEY")
	c, err := loadIntegration(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "events.db")
	db, h := integrationDB(t, path, nil)
	m := domain.ReceivedMessage{ID: "old", Session: c.session, From: c.from, To: c.to, Text: "private", Timestamp: time.Now().UTC()}
	enqueue(t, h, m)
	db.Close()
	db, h = integrationDB(t, path, c)
	enqueue(t, h, m)
	if worked, err := c.next(ctx, db); err != nil || worked {
		t.Fatal("exported old event")
	}
	m.ID = "new"
	key := enqueue(t, h, m)
	if _, err := c.next(ctx, db); err == nil {
		t.Fatal("accepted 502")
	}
	db.Close()
	db, h = integrationDB(t, path, c)
	if _, err := c.next(ctx, db); err == nil || calls.Load() != 1 {
		t.Fatal("repeated ambiguous request")
	}
	var output bytes.Buffer
	if err := c.resolve(ctx, db, "", "", &output); err != nil || output.String() != key+" sending -\n" {
		t.Fatalf("pending list: %s, %v", output.String(), err)
	}
	other := *c
	other.base = "https://example.invalid"
	if err := other.resolve(ctx, db, key, "", io.Discard); err == nil {
		t.Fatal("retry by unrelated route")
	}
	if err := c.resolve(ctx, db, key, "", io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := c.next(ctx, db); err != nil || calls.Load() != 2 {
		t.Fatalf("manual retry: %v", err)
	}
	if err := c.resolve(ctx, db, key, "", io.Discard); err == nil {
		t.Fatal("replayed confirmed event")
	}
	var answer string
	if err := db.QueryRow("SELECT answer FROM integration_jobs WHERE source=? AND state='done'", key).Scan(&answer); err != nil || answer != "saved" {
		t.Fatalf("answer %q %v", answer, err)
	}
	m.ID = "new2"
	key = enqueue(t, h, m)
	if _, err := c.next(ctx, db); err == nil {
		t.Fatal("accepted changed conversation")
	}
	if err := c.resolve(ctx, db, "", key, io.Discard); err != nil {
		t.Fatal(err)
	}
	if worked, err := c.next(ctx, db); worked || err != nil || calls.Load() != 3 {
		t.Fatal("skipped delivery repeated")
	}
}

func TestChatwootPollingRecovery(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "events.db")
	now := time.Now().UTC().Truncate(time.Second)
	for _, mode := range []string{"legacy", "second", "pending"} {
		t.Run(mode, func(t *testing.T) {
			var status atomic.Value
			status.Store("sent")
			if mode == "pending" {
				status.Store("pending")
			}
			const agentID = 77
			var sends atomic.Int32
			to := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				sends.Add(1)
				fmt.Fprint(w, `{"id":"answer","status":"sent","session":"demo","to":"101@lid"}`)
			}))
			defer to.Close()
			var key atomic.Value
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				original := fmt.Sprintf(`{"id":33,"message_type":0,"account_id":7,"conversation_id":11,"source_id":%q}`, key.Load())
				reply := fmt.Sprintf(`{"id":77,"account_id":7,"conversation_id":11,"sender_type":"User","sender_id":23,"message_type":1,"status":%q,"created_at":%d,"content_type":"text","content":"reply","private":false,"content_attributes":{"in_reply_to":33,"in_reply_to_external_id":%q}}`, status.Load(), now.Unix(), key.Load())
				switch r.URL.RawQuery {
				case "":
					fmt.Fprint(w, original)
				case "after=33":
					fmt.Fprintf(w, `{"payload":[%s,{"id":78,"account_id":7,"conversation_id":11,"private":true}]}`, reply)
				case "after=78":
					fmt.Fprint(w, `{"payload":[]}`)
				case "before=78":
					fmt.Fprintf(w, `{"payload":[%s,%s]}`, original, reply)
				default:
					t.Errorf("unexpected request %q", r.URL.RawQuery)
				}
			}))
			defer server.Close()
			env := testSettings("chatwoot", server.URL)
			env["ZYLPHER_INTEGRATION_PORT"] = strconv.Itoa(to.Listener.Addr().(*net.TCPAddr).Port)
			c, err := loadIntegration(func(k string) string { return env[k] })
			if err != nil {
				t.Fatal(err)
			}
			db, h := integrationDB(t, path, c)
			m := domain.ReceivedMessage{ID: mode, Session: c.session, From: c.from, To: c.to, Timestamp: now, Text: "message"}
			key.Store(enqueue(t, h, m))
			if _, err := c.next(ctx, db); err != nil {
				t.Fatal(err)
			}
			if mode == "legacy" {
				if _, err := db.Exec(`INSERT INTO integration_jobs(source,digest,route,state,agent_reply_id)
					SELECT 'chatwoot:7:77',digest,route,'ready',77 FROM integration_jobs WHERE source=?`, key.Load()); err != nil {
					t.Fatal(err)
				}
			}
			if err := c.pollReplies(ctx, db); err != nil {
				t.Fatal(err)
			}
			if mode == "pending" {
				if worked, err := c.next(ctx, db); err != nil || worked || sends.Load() != 0 {
					t.Fatal("sent a pending message")
				}
				if cursor, err := c.cursor(ctx, db); err != nil || cursor != "33" {
					t.Fatalf("advanced over pending reply: cursor=%q, err=%v", cursor, err)
				}
				status.Store("sent")
			}
			db.Close()
			db, _ = integrationDB(t, path, c)
			if err := c.pollReplies(ctx, db); err != nil {
				t.Fatal(err)
			}
			if worked, err := c.next(ctx, db); err != nil || !worked || sends.Load() != 1 {
				t.Fatalf("expected one send, worked=%v sends=%d err=%v", worked, sends.Load(), err)
			}
			if mode == "legacy" {
				// Crash after the delivery receipt, before the job was closed.
				if _, err := db.Exec(`UPDATE integration_jobs SET state='ready' WHERE source='chatwoot:7:77'`); err != nil {
					t.Fatal(err)
				}
				db.Close()
				db, _ = integrationDB(t, path, c)
				if worked, err := c.next(ctx, db); err != nil || !worked || sends.Load() != 1 {
					t.Fatalf("legacy claim lost: %v", err)
				}
			}
			if _, err := db.Exec("DELETE FROM integration_cursor WHERE route=?", c.route()); err != nil {
				t.Fatal(err)
			}
			if err := c.pollReplies(ctx, db); err != nil {
				t.Fatal(err)
			}
			if worked, err := c.next(ctx, db); err != nil || worked || sends.Load() != 1 {
				t.Fatal("replayed old or duplicated reply")
			}
			var count int
			if err := db.QueryRow(`SELECT count(*) FROM integration_jobs WHERE route=? AND agent_reply_id=?`, c.route(), agentID).Scan(&count); err != nil || count != 1 {
				t.Fatal("duplicate job")
			}
			db.Close()
		})
	}
}

func TestIntegrationRecovery(t *testing.T) {
	for _, mode := range []string{"chatwoot", "typebot", "dify", "openai", "audio"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			now := time.Now().UTC().Truncate(time.Second)
			var posts, sends, downloads atomic.Int32
			var source atomic.Value
			const clip = "OggS-test-voice"
			zylpher := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer mock-zylpher" {
					t.Error("missing engine authorization")
				}
				if mode == "audio" && r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/sessions/demo/media/audio") {
					downloads.Add(1)
					fmt.Fprint(w, clip)
					return
				}
				var body map[string]string
				if r.Method != "POST" || r.URL.Path != "/sessions/demo/messages/text/verified" || json.NewDecoder(r.Body).Decode(&body) != nil ||
					len(body) != 3 || body["to"] != "101@lid" || body["owner"] != "202:3@s.whatsapp.net" || body["text"] != "resposta" {
					t.Errorf("unexpected outbound reply: %v %s", body, r.URL.Path)
				}
				if sends.Add(1) == 1 {
					w.WriteHeader(401)
					fmt.Fprint(w, `{"error":"unauthorized"}`)
					return
				}
				fmt.Fprint(w, `{"status":"sent","id":"reply","session":"demo","to":"101@lid"}`)
			}))
			defer zylpher.Close()
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer mock-token" {
					t.Error("missing provider authorization")
				}
				if r.Method == "GET" && mode == "chatwoot" {
					original := fmt.Sprintf(`{"id":33,"message_type":0,"account_id":7,"conversation_id":11,"source_id":%q}`, source.Load())
					answer := fmt.Sprintf(`{"id":77,"account_id":7,"conversation_id":11,"sender_type":"User","sender_id":23,"message_type":1,"status":"sent","created_at":%d,"content_type":"text","content":"resposta","private":false,"content_attributes":{"in_reply_to":33,"in_reply_to_external_id":%q}}`, now.Unix(), source.Load())
					switch r.URL.RawQuery {
					case "after=33":
						fmt.Fprintf(w, `{"payload":[{"id":42,"account_id":7,"conversation_id":11,"private":true},%s]}`, answer)
					case "before=78":
						fmt.Fprintf(w, `{"payload":[%s,%s]}`, original, answer)
					case "after=77":
						fmt.Fprint(w, `{"payload":[]}`)
					default:
						t.Error("unexpected Chatwoot cursor")
					}
					return
				}
				if r.Method != "POST" {
					t.Error("expected POST")
				}
				n := posts.Add(1)
				if n == 1 {
					w.WriteHeader(429)
					return
				}
				var body map[string]any
				if mode != "audio" && json.NewDecoder(r.Body).Decode(&body) != nil {
					t.Error("missing JSON body")
				}
				switch mode {
				case "chatwoot":
					if r.URL.Path != "/api/v1/accounts/7/conversations/11/messages" || body["content"] != "oi" || body["source_id"] != source.Load() {
						t.Error("invalid Chatwoot message")
					}
					fmt.Fprintf(w, `{"id":33,"account_id":7,"conversation_id":11,"source_id":%q}`, source.Load())
				case "typebot":
					path := "/api/v1/typebots/test-bot/startChat"
					if n == 3 {
						path = "/api/v1/sessions/abc/continueChat"
					}
					input, _ := body["message"].(map[string]any)
					if r.URL.Path != path || input["type"] != "text" || input["text"] != "oi" {
						t.Error("invalid typebot request")
					}
					fmt.Fprint(w, `{"sessionId":"abc","input":{"type":"text input"},"messages":[{"type":"text","content":{"type":"richText","richText":[{"children":[{"text":"res"},{"text":"posta"}]}]}}]}`)
				case "dify":
					id := ""
					if n == 3 {
						id = "abc"
					}
					if r.URL.Path != "/v1/chat-messages" || body["response_mode"] != "blocking" || body["query"] != "oi" || body["conversation_id"] != id || strings.Contains(fmt.Sprint(body["user"]), "@") {
						t.Error("invalid Dify request")
					}
					fmt.Fprint(w, `{"event":"message","conversation_id":"abc","answer":"resposta"}`)
				case "openai":
					if r.URL.Path != "/v1/responses" || body["input"] != "oi" || body["store"] != false || body["model"] != "test-model" {
						t.Error("invalid Responses request")
					}
					fmt.Fprint(w, `{"status":"completed","output":[{"type":"reasoning"},{"type":"message","role":"assistant","status":"completed","content":[{"type":"output_text","text":"resposta"}]}]}`)
				case "audio":
					f, header, err := r.FormFile("file")
					if err != nil {
						t.Error(err)
						return
					}
					defer f.Close()
					data, err := io.ReadAll(f)
					if err != nil || r.URL.Path != "/v1/audio/transcriptions" || r.FormValue("model") != "test-speech" || header.Filename != "audio.ogg" || string(data) != clip {
						t.Error("invalid transcription request")
					}
					fmt.Fprint(w, `{"text":"resposta"}`)
				}
			}))
			defer provider.Close()
			env := testSettings(mode, provider.URL)
			env["ZYLPHER_INTEGRATION_PEER"] = "101:7@lid"
			env["ZYLPHER_INTEGRATION_OWNER"] = "202:3@s.whatsapp.net"
			if mode == "audio" {
				env["ZYLPHER_INTEGRATION"] = "openai"
			}
			env["ZYLPHER_INTEGRATION_PORT"] = strconv.Itoa(zylpher.Listener.Addr().(*net.TCPAddr).Port)
			c, err := loadIntegration(func(k string) string { return env[k] })
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "events.db")
			db, h := integrationDB(t, path, c)
			m := domain.ReceivedMessage{ID: mode + "1", Session: c.session, From: c.from, To: c.to, Text: "oi", Timestamp: now}
			if mode == "audio" {
				m.Text = ""
				m.Media = &domain.ReceivedMedia{ID: m.ID, Kind: domain.MediaAudio, MimeType: "audio/ogg; codecs=opus", Voice: true, Size: int64(len(clip)), SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(clip)))}
			}
			for _, change := range []func(*domain.ReceivedMessage){
				func(m *domain.ReceivedMessage) { m.ViewOnce = true },
				func(m *domain.ReceivedMessage) { m.Disappearing = true },
				func(m *domain.ReceivedMessage) { m.ExpiresAt = &now },
				func(m *domain.ReceivedMessage) { m.GroupJID = "test@g.us" },
				func(m *domain.ReceivedMessage) { m.To = "303@lid" },
			} {
				bad := m
				change(&bad)
				enqueue(t, h, bad)
			}
			if worked, err := c.next(ctx, db); err != nil || worked {
				t.Fatal("protected event queued")
			}
			source.Store(enqueue(t, h, m))
			enqueue(t, h, m)
			if posts.Load() != 0 {
				t.Fatal("provider called before worker")
			}
			if _, err := c.next(ctx, db); err == nil || posts.Load() != 1 {
				t.Fatalf("need rejection %v", err)
			}
			db.Close()
			db, h = integrationDB(t, path, c)
			if _, err := c.next(ctx, db); err != nil || posts.Load() != 2 {
				t.Fatalf("retry %v", err)
			}
			if mode == "chatwoot" {
				if err := c.pollReplies(ctx, db); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := c.next(ctx, db); err == nil || sends.Load() != 1 {
				t.Fatalf("need Zylpher auth rejection %v", err)
			}
			db.Close()
			db, h = integrationDB(t, path, c)
			if _, err := c.next(ctx, db); err != nil || sends.Load() != 2 || posts.Load() != 2 {
				t.Fatalf("unexpected repeated request: %v", err)
			}
			enqueue(t, h, m)
			if mode == "chatwoot" {
				if err := c.pollReplies(ctx, db); err != nil {
					t.Fatal(err)
				}
			}
			if worked, err := c.next(ctx, db); err != nil || worked {
				t.Fatalf("duplicate delivery: %v", err)
			}
			if mode == "dify" || mode == "typebot" {
				m.ID = mode + "2"
				enqueue(t, h, m)
				for range 2 {
					if _, err := c.next(ctx, db); err != nil {
						t.Fatal(err)
					}
				}
				if sends.Load() != 3 || posts.Load() != 3 {
					t.Fatal("second turn missing")
				}
			}
			if mode == "audio" {
				m.ID = "audio2"
				m.Media.ID = m.ID
				m.Media.SHA256 = strings.Repeat("0", 64)
				enqueue(t, h, m)
				if _, err := c.next(ctx, db); err == nil || downloads.Load() != 3 || posts.Load() != 2 {
					t.Fatalf("corrupt audio reached provider: %v", err)
				}
			}
		})
	}
}
