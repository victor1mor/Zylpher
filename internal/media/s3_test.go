package media

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
)

func TestConfiguredObjectStore(t *testing.T) {
	for _, backend := range []string{"s3", "minio"} {
		t.Run(backend, func(t *testing.T) {
			var objects sync.Map
			var denyDelete, denyPut atomic.Bool
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				if !strings.HasPrefix(r.URL.Path, "/test-bucket/") || q.Get("X-Amz-Algorithm") != "AWS4-HMAC-SHA256" ||
					!strings.HasPrefix(q.Get("X-Amz-Credential"), "test-access/") || q.Get("X-Amz-Security-Token") != "token" ||
					q.Get("X-Amz-SignedHeaders") != "host" || len(q.Get("X-Amz-Signature")) != 64 {
					t.Error("missing signed S3 request")
					w.WriteHeader(http.StatusForbidden)
					return
				}
				switch r.Method {
				case http.MethodPut:
					if denyPut.Load() {
						w.WriteHeader(http.StatusForbidden)
						return
					}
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
					if denyDelete.Load() {
						http.Error(w, r.URL.RawQuery, http.StatusForbidden)
						return
					}
					objects.Delete(r.URL.Path)
					w.WriteHeader(http.StatusNoContent)
				}
			}))
			defer srv.Close()
			env := map[string]string{
				"ZYLPHER_MEDIA_BACKEND": backend, "ZYLPHER_S3_ENDPOINT": srv.URL,
				"ZYLPHER_S3_REGION": "us-east-1", "ZYLPHER_S3_BUCKET": "test-bucket",
				"ZYLPHER_S3_ACCESS_KEY_ID": "test-access", "ZYLPHER_S3_SECRET_ACCESS_KEY": "test-secret",
				"ZYLPHER_S3_SESSION_TOKEN": "token",
			}
			checkRemoteMedia(t, env, srv.Client().Transport)
			path := t.TempDir()
			get := func(name string) string { return env[name] }
			asDisk := func() (*Store, error) { return NewConfiguredStore(path, 4, func(string) string { return "" }) }
			disk := NewStore(path, 4)
			info := domain.ReceivedMedia{ID: "same", Kind: domain.MediaImage}
			if _, err := disk.Save("alpha", info, []byte("old")); err != nil {
				t.Fatal(err)
			}
			if other, err := NewConfiguredStore(path, 4, get); err == nil {
				other.Close()
				t.Error("remote mode accepted an existing disk attachment")
			}
			if _, raw, err := disk.Open("alpha", info.ID); err != nil || string(raw) != "old" {
				t.Fatal("switch modified local media")
			}
			if err := disk.Delete("alpha", info.ID); err != nil {
				t.Fatal(err)
			}
			open := func() *Store {
				t.Helper()
				store, err := NewConfiguredStore(path, 4, get)
				if err != nil {
					t.Fatal(err)
				}
				store.remote.Transport = srv.Client().Transport
				return store
			}
			store := open()
			save := func(session, body string) {
				t.Helper()
				if _, err := store.Save(session, info, []byte(body)); err != nil {
					t.Fatal(err)
				}
			}
			save("alpha", "old")
			cutoff := time.Now().UTC()
			time.Sleep(2 * time.Millisecond)
			save("alpha", "new")
			save("beta", "ctrl")
			if _, err := store.Save("alpha", info, []byte("oversize")); !errors.Is(err, domain.ErrTooLarge) {
				t.Fatalf("large upload: %v", err)
			}
			if err := store.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err := asDisk(); err == nil {
				t.Error("disk mode ignored remote attachments")
			}
			env["ZYLPHER_S3_BUCKET"] = "other-bucket"
			if _, err := NewConfiguredStore(path, 4, get); err == nil {
				t.Fatal("reused a catalog for another bucket")
			}
			env["ZYLPHER_S3_BUCKET"] = "test-bucket"
			store = open()
			defer store.Close()
			if count, err := store.Sweep(time.Hour, cutoff.Add(time.Hour)); err != nil || count != 1 {
				t.Fatalf("sweep = %d, %v", count, err)
			}
			denyDelete.Store(true)
			if err := store.DeleteSession("alpha"); err == nil || strings.Contains(err.Error(), "token") {
				t.Fatalf("failed delete = %v", err)
			}
			denyDelete.Store(false)
			if _, data, err := store.Open("alpha", "same"); err != nil || string(data) != "new" {
				t.Fatalf("open latest = %q, %v", data, err)
			}
			if err := store.DeleteSession("alpha"); err != nil {
				t.Fatal(err)
			}
			if _, _, err := store.Open("alpha", "same"); !errors.Is(err, domain.ErrNotFound) {
				t.Fatalf("open after delete = %v", err)
			}
			if _, data, err := store.Open("beta", "same"); err != nil || string(data) != "ctrl" {
				t.Fatalf("open control = %q, %v", data, err)
			}
			if err := store.Delete("beta", "same"); err != nil {
				t.Fatal(err)
			}
			if err := store.Delete("beta", "same"); !errors.Is(err, domain.ErrNotFound) {
				t.Fatalf("second delete = %v", err)
			}
			objects.Range(func(_, _ any) bool { t.Error("object leaked"); return false })
			if err := store.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err := asDisk(); err != nil {
				t.Fatalf("empty catalog blocked disk mode: %v", err)
			}
			store = open()
			denyPut.Store(true)
			if _, err := store.Save("beta", info, []byte("lost")); err == nil {
				t.Fatal("denied upload was confirmed")
			}
			if err := store.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err := asDisk(); err == nil {
				t.Fatal("disk mode ignored an unconfirmed remote upload")
			}
		})
	}
}

func TestCancelRemoteSweep(t *testing.T) {
	started := make(chan struct{}, 1)
	unblock := make(chan struct{})
	var deletes atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			if deletes.Add(1) == 1 {
				started <- struct{}{}
			}
			select {
			case <-r.Context().Done():
			case <-unblock:
			}
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer server.Close()
	defer close(unblock)
	env := map[string]string{
		"ZYLPHER_MEDIA_BACKEND": "minio", "ZYLPHER_S3_ENDPOINT": server.URL,
		"ZYLPHER_S3_REGION": "us-east-1", "ZYLPHER_S3_BUCKET": "test-bucket",
		"ZYLPHER_S3_ACCESS_KEY_ID": "test-access", "ZYLPHER_S3_SECRET_ACCESS_KEY": "test-secret",
	}
	store, err := NewConfiguredStore(t.TempDir(), 8, func(key string) string { return env[key] })
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	store.remote.Transport = server.Client().Transport
	for _, body := range []string{"old", "new"} {
		if _, err := store.Save("alpha", domain.ReceivedMedia{ID: "file", Kind: domain.MediaImage}, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	done := make(chan error, 1)
	go func() { _, err := store.Sweep(time.Hour, time.Now().Add(2*time.Hour)); done <- err }()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("DELETE not started")
	}
	store.Cancel()
	store.Cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) || deletes.Load() != 1 {
			t.Fatalf("sweep failed to stop: %v, calls %d", err, deletes.Load())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown blocked by sweep")
	}
	if items, err := store.remote.Versions(t.Context(), "alpha", "file"); err != nil || len(items) != 2 {
		t.Fatalf("catalog closed or unconfirmed deletions committed: %v", err)
	}
}

func TestConfiguredStoreDefaults(t *testing.T) {
	disk, err := NewConfiguredStore(t.TempDir(), 20, func(string) string { return "" })
	if err != nil || disk.remote != nil || disk.Close() != nil {
		t.Fatal("disk is not the default")
	}
	for _, backend := range []string{"unknown", "minio", "s3"} {
		_, err := NewConfiguredStore(t.TempDir(), 20, func(k string) string {
			if k == "ZYLPHER_MEDIA_BACKEND" {
				return backend
			}
			return ""
		})
		if err == nil {
			t.Errorf("invalid configuration accepted for %s", backend)
		}
	}
	env := map[string]string{
		"ZYLPHER_MEDIA_BACKEND": "s3", "ZYLPHER_S3_REGION": "eu-west-1", "ZYLPHER_S3_BUCKET": "test-bucket",
		"ZYLPHER_S3_ACCESS_KEY_ID": "test-access", "ZYLPHER_S3_SECRET_ACCESS_KEY": "test-secret",
	}
	get := func(k string) string { return env[k] }
	awsStore, err := NewConfiguredStore(t.TempDir(), 20, get)
	if err != nil {
		t.Fatal(err)
	}
	defer awsStore.Close()
	signed, err := awsStore.remote.URL(t.Context(), http.MethodGet, "demo/item")
	if err != nil || !strings.HasPrefix(signed, "https://test-bucket.s3.eu-west-1.amazonaws.com/demo/item?") {
		t.Fatal("unexpected regional AWS endpoint")
	}
	env["ZYLPHER_MEDIA_BACKEND"] = "minio"
	for _, endpoint := range []string{"", "http://127.0.0.1", "https://user:secret@example.org", "https://example.org/path", "https://example.org/?token=secret"} {
		env["ZYLPHER_S3_ENDPOINT"] = endpoint
		if _, err := NewConfiguredStore(t.TempDir(), 20, get); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal("accepted an unsafe endpoint or exposed its contents")
		}
	}
}

func TestObjectStoreSessionIsolation(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPut && strings.HasPrefix(req.URL.Path, "/test-bucket/a/") {
			close(entered)
			select {
			case <-release:
			case <-req.Context().Done():
			}
		}
		if req.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer server.Close()
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	env := map[string]string{
		"ZYLPHER_MEDIA_BACKEND": "minio", "ZYLPHER_S3_ENDPOINT": server.URL,
		"ZYLPHER_S3_REGION": "us-east-1", "ZYLPHER_S3_BUCKET": "test-bucket",
		"ZYLPHER_S3_ACCESS_KEY_ID": "test-access", "ZYLPHER_S3_SECRET_ACCESS_KEY": "test-secret",
	}
	store, err := NewConfiguredStore(t.TempDir(), 32, func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	store.remote.Transport = server.Client().Transport
	info := domain.ReceivedMedia{ID: "item", Kind: domain.MediaImage}
	saved, deleted, control := make(chan error, 1), make(chan error, 1), make(chan error, 1)
	save := func(name string, done chan error) {
		_, err := store.Save(name, info, []byte(name))
		done <- err
	}
	go save("a", saved)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("PUT did not start")
	}
	go func() { deleted <- store.DeleteSession("a") }()
	go save("b", control)
	select {
	case err := <-control:
		if err != nil {
			t.Fatal(err)
		}
	case <-deleted:
		t.Fatal("session deleted during its upload")
	case <-time.After(5 * time.Second):
		t.Fatal("blocked an independent session")
	}
	unblock()
	if err := <-saved; err != nil {
		t.Fatal(err)
	}
	if err := <-deleted; err != nil {
		t.Fatal(err)
	}
	if items, err := store.remote.Versions(t.Context(), "a", "item"); err != nil || len(items) != 0 {
		t.Fatalf("deleted session retained media: %v", err)
	}
}
