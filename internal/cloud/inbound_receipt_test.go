package cloud

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victor1mor/Zylpher/internal/config"
	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/media"
	"github.com/victor1mor/Zylpher/internal/webhook"
)

func TestCloudDurableReceipts(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	path := filepath.Join(dir, "outbox.sqlite")
	sum := sha256.Sum256([]byte("abc"))
	attempts := map[string]int{}
	graph := transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "lookaside.fbsbx.com" {
			return incomingResponse(200, "abc"), nil
		}
		id := strings.TrimPrefix(r.URL.Path, "/v24.0/")
		attempts[id]++
		if id == "43" && attempts[id] == 1 {
			return incomingResponse(503, ""), nil
		}
		return incomingResponse(200, fmt.Sprintf(`{"id":%q,"url":"https://lookaside.fbsbx.com/whatsapp_business/attachments/?mid=%s","file_size":3,"mime_type":"image/jpeg","sha256":"%x"}`, id, id, sum)), nil
	})
	var q *webhook.Dispatcher
	open := func() {
		var err error
		q, err = webhook.OpenPersistentDispatcher(ctx, path, "https://receiver.invalid", "test-key", nil)
		if err != nil {
			t.Fatal(err)
		}
		env := map[string]string{"ZYLPHER_SOCKETIO_URL": "https://socket.invalid", "ZYLPHER_SOCKETIO_TOKEN": "fixture"}
		if err := webhook.ConfigureDestinations(ctx, q, func(key string) string { return env[key] }); err != nil {
			t.Fatal(err)
		}
	}
	open()
	defer func() { _ = q.Close() }()
	callback := func(session, phone string) *callbackTest {
		cfg := config.Cloud{Session: session, GraphVersion: "v24.0", PhoneNumberID: phone, AccessToken: "test-graph"}
		sender, err := New(cfg, graph)
		if err != nil {
			t.Fatal(err)
		}
		store := media.NewStore(filepath.Join(dir, "media"), 64)
		handler, err := WithWebhook(http.NotFoundHandler(), sender, q, store, cfg, webhookEnv)
		if err != nil {
			t.Fatal(err)
		}
		return &callbackTest{handler: handler, store: store}
	}
	pending := func(want int64) {
		t.Helper()
		m, err := q.Metrics(ctx)
		if err != nil || m.Pending != want {
			t.Fatalf("pending=%d, want %d, err=%v", m.Pending, want, err)
		}
		targets, err := q.DestinationMetrics(ctx)
		if err != nil || targets["socket.io"].Pending != want {
			t.Fatalf("second queue pending=%d, want %d, err=%v", targets["socket.io"].Pending, want, err)
		}
	}
	image := func(id string) string {
		return fmt.Sprintf(`{"id":"wamid.%s","from_user_id":"XX.fixture","timestamp":"10","type":"image","image":{"id":%q,"mime_type":"image/jpeg","sha256":"%x"}}`, id, id, sum)
	}
	const text = `{"id":"wamid.first","from_user_id":"XX.fixture","timestamp":"10","type":"text","text":{"body":"private"}}`
	batch := changes(fmt.Sprintf(cloudChange, `"messages":[`+text+","+image("42")+","+image("43")+"]"))
	x := callback("official", "7")
	x.post(t, batch, 503)
	pending(2)
	id := fmt.Sprintf("cloud_%x", sha256.Sum256([]byte("wamid.42")))
	if err := x.store.Delete("official", id); err != nil {
		t.Fatal(err)
	}
	if err := q.Close(); err != nil {
		t.Fatal(err)
	}
	open()
	x = callback("official", "7")
	x.post(t, batch, 200)
	x.post(t, batch, 200)
	pending(3)
	if attempts["42"] != 1 || attempts["43"] != 2 {
		t.Fatalf("wrong downloads after replay: %v", attempts)
	}
	if _, _, err := x.store.Open("official", id); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("deleted media recreated")
	}

	// The receipt must outlive delivery or explicit removal of the queued copies.
	if err := q.DeleteSession(ctx, "official"); err != nil {
		t.Fatal(err)
	}
	x.post(t, batch, 200)
	pending(0)
	states := changes(fmt.Sprintf(cloudChange, `"statuses":[{"id":"wamid.first","timestamp":"11","recipient_id":"8","status":"delivered"},{"id":"wamid.first","timestamp":"11","recipient_id":"8","status":"read"}]`))
	x.post(t, states, 200)
	x.post(t, states, 200)
	pending(2)
	msg := changes(fmt.Sprintf(cloudChange, `"messages":[`+text+"]"))
	callback("second", "7").post(t, msg, 200)
	callback("official", "9").post(t, strings.ReplaceAll(msg, `"phone_number_id":"7"`, `"phone_number_id":"9"`), 200)
	pending(4)

	// Reject only the second copy. Neither the first copy nor its receipt may survive.
	db, err := sql.Open("sqlite", filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	retry := strings.ReplaceAll(msg, "wamid.first", "wamid.failed")
	for _, failure := range []string{"RAISE(ABORT,'fixture')", "RAISE(IGNORE)"} {
		if _, err := db.ExecContext(ctx, `CREATE TRIGGER reject_event BEFORE INSERT ON webhook_outbox
			WHEN EXISTS (SELECT 1 FROM webhook_outbox WHERE body = NEW.body)
			BEGIN SELECT `+failure+`; END`); err != nil {
			t.Fatal(err)
		}
		x.post(t, retry, 503)
		pending(4)
		if _, err := db.ExecContext(ctx, "DROP TRIGGER reject_event"); err != nil {
			t.Fatal(err)
		}
	}
	x.post(t, retry, 200)
	x.post(t, retry, 200)
	pending(5)
}
