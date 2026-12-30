package media

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	_ "modernc.org/sqlite"
)

func TestPresignedCatalogRestart(t *testing.T) {
	ctx := t.Context()
	disk := NewStore(t.TempDir(), 1024)
	save := func(body string) Item {
		t.Helper()
		_, err := disk.Save("demo", domain.ReceivedMedia{ID: "file", Kind: domain.MediaImage}, []byte(body))
		if err != nil {
			t.Fatal(err)
		}
		item, _, err := disk.Open("demo", "file")
		if err != nil {
			t.Fatal(err)
		}
		return item
	}
	old, next := save("initial-bytes"), save("new-bytes")
	next.StoredAt = old.StoredAt // Same session, ID and timestamp, different content.
	var objects sync.Map
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("signature") != "synthetic-token" {
			http.Error(w, "denied", 403)
			return
		}
		switch r.Method {
		case http.MethodPut:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
			}
			objects.Store(r.URL.Path, body)
		case http.MethodGet:
			body, ok := objects.Load(r.URL.Path)
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Write(body.([]byte))
		case http.MethodDelete:
			objects.Delete(r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "catalog.db")
	var db *sql.DB
	var remote PresignedStore
	var deny string
	calls := map[string]int{}
	reopen := func() {
		t.Helper()
		if db != nil {
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
		}
		var err error
		db, err = sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		db.SetMaxOpenConns(1)
		remote = PresignedStore{
			Transport: server.Client().Transport,
			URL: func(_ context.Context, method, key string) (string, error) {
				calls[method]++
				if method == deny {
					return server.URL + "/" + key + "?signature=denied", nil
				}
				return server.URL + "/" + key + "?signature=synthetic-token", nil
			},
		}
		if err := remote.UseCatalog(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	reopen()
	defer func() { db.Close() }()
	check := func(session string, want ...Item) {
		t.Helper()
		items, err := remote.Versions(ctx, session, "file")
		if err != nil || !slices.Equal(items, want) {
			t.Fatalf("versions for %s = %+v, %v, want %+v", session, items, err, want)
		}
		if len(want) != 0 {
			if _, err := remote.Get(ctx, session, items[0]); err != nil {
				t.Fatalf("read recovered metadata: %v", err)
			}
		}
	}
	for _, session := range []string{"demo", "other"} {
		if err := remote.Put(ctx, session, old, []byte("initial-bytes")); err != nil {
			t.Fatal(err)
		}
	}
	if err := disk.Delete("demo", "file"); err != nil {
		t.Fatal(err)
	}
	deny = http.MethodPut
	changed := old
	changed.FileName = "retry.jpg"
	if err := remote.Put(ctx, "demo", changed, []byte("initial-bytes")); err == nil {
		t.Fatal("accepted a rejected retry")
	}
	if err := remote.Put(ctx, "demo", next, []byte("new-bytes")); err == nil {
		t.Fatal("accepted a rejected upload")
	}
	reopen()
	check("demo", old)
	deny = ""
	if err := remote.Put(ctx, "demo", changed, []byte("initial-bytes")); err != nil {
		t.Fatal(err)
	}
	check("demo", changed)
	// The object store accepts the bytes, then SQLite fails before confirmation.
	if _, err := db.ExecContext(ctx, `CREATE TEMP TRIGGER fail_confirm BEFORE UPDATE OF confirmed
		ON media_objects BEGIN SELECT RAISE(ABORT, 'lost confirmation'); END`); err != nil {
		t.Fatal(err)
	}
	if err := remote.Put(ctx, "demo", next, []byte("new-bytes")); err == nil || !strings.Contains(err.Error(), "lost confirmation") {
		t.Fatalf("wanted a local confirmation failure, got %v", err)
	}
	reopen()
	puts := calls[http.MethodPut]
	key := "/" + next.objectKey("demo")
	content, ok := objects.LoadAndDelete(key)
	if !ok {
		t.Fatal("PUT did not reach the server")
	}
	if err := remote.Reconcile(ctx, "demo", "file"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing object: %v", err)
	}
	check("demo", changed)
	for _, damaged := range []string{"new-bytez", "new"} {
		objects.Store(key, []byte(damaged))
		if err := remote.Reconcile(ctx, "demo", "file"); !errors.Is(err, domain.ErrRemoteFailure) {
			t.Fatalf("corrupt object: %v", err)
		}
		check("demo", changed)
	}
	objects.Store(key, content)
	deny = http.MethodGet
	if err := remote.Reconcile(ctx, "demo", "file"); !errors.Is(err, domain.ErrRemoteFailure) {
		t.Fatalf("denied GET: %v", err)
	}
	deny = ""
	reopen()
	check("demo", changed)
	gets := calls[http.MethodGet]
	for range 2 {
		if err := remote.Reconcile(ctx, "demo", "file"); err != nil {
			t.Fatal(err)
		}
	}
	if calls[http.MethodGet] != gets+1 || calls[http.MethodPut] != puts {
		t.Fatal("recovery must read only the pending version and never upload it")
	}
	reopen()
	check("demo", next, changed)
	now := old.StoredAt.Add(time.Hour)
	deny = http.MethodDelete
	if ok, err := remote.Expire(ctx, "demo", old, time.Hour, now); ok || err == nil {
		t.Fatal("accepted a rejected deletion")
	}
	reopen()
	check("demo", next, changed)
	deny = ""
	if ok, err := remote.Expire(ctx, "demo", old, time.Hour, now); !ok || err != nil {
		t.Fatalf("retry deletion: %v, %v", ok, err)
	}
	reopen()
	check("demo", next)
	check("other", old)
	check("absent")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"signature=", "synthetic-token", "initial-bytes", "new-bytes", server.URL} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("catalog persisted credentials or payload")
		}
	}
}

func TestPresignedMedia(t *testing.T) {
	disk := NewStore(t.TempDir(), 1024)
	_, err := disk.Save("demo", domain.ReceivedMedia{ID: "m1", Kind: domain.MediaImage}, []byte("foto"))
	if err != nil {
		t.Fatal(err)
	}
	item, data, err := disk.Open("demo", "m1")
	if err != nil {
		t.Fatal(err)
	}
	var objects sync.Map
	failDelete := true
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("X-Amz-Signature") != "test-"+r.Method || !strings.HasPrefix(r.URL.Path, "/bucket/demo/m1/") {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		switch r.Method {
		case http.MethodPut:
			body, err := io.ReadAll(r.Body)
			if err != nil || len(body) != len(data) {
				t.Error("invalid upload")
			}
			objects.Store(r.URL.Path, body)
		case http.MethodGet:
			body, ok := objects.Load(r.URL.Path)
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Write(body.([]byte))
		case http.MethodDelete:
			if failDelete {
				failDelete = false
				http.Error(w, r.URL.RawQuery, http.StatusServiceUnavailable)
				return
			}
			objects.Delete(r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer server.Close()
	calls := 0
	remote := PresignedStore{
		Transport: server.Client().Transport,
		URL: func(_ context.Context, method, key string) (string, error) {
			calls++
			return server.URL + "/bucket/" + key + "?X-Amz-Signature=test-" + method, nil
		},
	}
	ctx := t.Context()
	if err := remote.Put(ctx, "demo", item, []byte("fOto")); err == nil || calls != 0 {
		t.Fatal("corrupt upload reached signer")
	}
	if _, err := remote.Get(ctx, "../demo", item); err == nil || calls != 0 {
		t.Fatal("invalid key reached signer")
	}
	newer := item
	newer.StoredAt = item.StoredAt.Add(time.Second)
	other, err := disk.Save("demo", item.ReceivedMedia, []byte("nova"))
	if err != nil {
		t.Fatal(err)
	}
	replacement := Item{ReceivedMedia: other, StoredAt: item.StoredAt}
	for _, version := range []Item{item, newer} {
		if err := remote.Put(ctx, "demo", version, data); err != nil {
			t.Fatal(err)
		}
	}
	now := item.StoredAt.Add(time.Hour)
	if removed, err := remote.Expire(ctx, "demo", newer, time.Hour, now); err != nil || removed || calls != 2 {
		t.Fatalf("expired early: %v, %v, %d requests", removed, err, calls)
	}
	if err := remote.Put(ctx, "demo", replacement, []byte("nova")); err != nil {
		t.Fatal(err)
	}
	if removed, err := remote.Expire(ctx, "demo", item, time.Hour, now); removed || err == nil || strings.Contains(err.Error(), "Signature") {
		t.Fatalf("failed delete = %v, %v", removed, err)
	}
	if got, err := remote.Get(ctx, "demo", item); err != nil || string(got) != "foto" {
		t.Fatalf("get after failed delete = %q, %v", got, err)
	}
	if removed, err := remote.Expire(ctx, "demo", item, time.Hour, now); !removed || err != nil {
		t.Fatalf("retry delete = %v, %v", removed, err)
	}
	if _, err := remote.Get(ctx, "demo", item); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("get expired = %v", err)
	}
	if got, err := remote.Get(ctx, "demo", newer); err != nil || string(got) != "foto" {
		t.Fatalf("get replacement = %q, %v", got, err)
	}
	if got, err := remote.Get(ctx, "demo", replacement); err != nil || string(got) != "nova" {
		t.Fatalf("get replacement with same timestamp = %q, %v", got, err)
	}
	if _, _, err := disk.Open("demo", item.ID); err != nil {
		t.Fatal(err)
	}
}

func TestPresignedMediaRefusesBadResponses(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/unexpected", http.StatusTemporaryRedirect)
		case "/unexpected":
			t.Error("followed a redirect")
		case "/truncated":
			w.Header().Set("Content-Length", "5")
			io.WriteString(w, "foto")
		default:
			w.(http.Flusher).Flush()
			io.WriteString(w, r.URL.Path[1:])
		}
	}))
	defer server.Close()
	info, err := NewStore(t.TempDir(), 1024).Save("demo", domain.ReceivedMedia{ID: "m1", Kind: domain.MediaImage}, []byte("foto"))
	if err != nil {
		t.Fatal(err)
	}
	item := Item{ReceivedMedia: info, StoredAt: time.Now()}
	for _, path := range []string{"fot", "foto+", "fOto", "truncated", "redirect", "bad-url", "signer-error", "http"} {
		remote := PresignedStore{Transport: server.Client().Transport, URL: func(context.Context, string, string) (string, error) {
			switch path {
			case "bad-url":
				return "https://%secret", nil
			case "signer-error":
				return "", errors.New("secret")
			case "http":
				return "http://127.0.0.1/?signature=secret", nil
			}
			return server.URL + "/" + path + "?X-Amz-Signature=secret", nil
		}}
		got, err := remote.Get(t.Context(), "demo", item)
		if got != nil || err == nil || strings.Contains(err.Error(), "secret") || (path == "http" && !errors.Is(err, domain.ErrInvalidInput)) {
			t.Errorf("get %s = %q, %v", path, got, err)
		}
	}
}
