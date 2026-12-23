package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/client"
	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
	"github.com/victor1mor/Zylpher/internal/media"
	"github.com/victor1mor/Zylpher/internal/session"
	"github.com/victor1mor/Zylpher/internal/storage"
	"github.com/victor1mor/Zylpher/internal/webhook"
)

func TestDeleteSessionAfterRestart(t *testing.T) {
	if os.Getenv("ZYLPHER_DELETE_PROOF_CHILD") == "1" {
		main()
		return
	}
	ctx := t.Context()
	dir := t.TempDir()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const target, control, attachment = "default", "control", "photo"
	targetDB := filepath.Join(dir, "whatsapp.db")
	controlDB := filepath.Join(dir, fmt.Sprintf("whatsapp-%x.db", sha256.Sum256([]byte(control))))
	for _, path := range []string{targetDB, controlDB} {
		device, err := engine.NewWhatsApp(ctx, path)
		check(err)
		check(device.Close())
	}
	controlBytes, err := os.ReadFile(controlDB)
	check(err)
	store := media.NewStore(filepath.Join(dir, "media"), 64)
	names := []string{target, control}
	for _, name := range names {
		_, err := store.Save(name, domain.ReceivedMedia{ID: attachment, Kind: domain.MediaImage, MimeType: "image/png"}, []byte(name))
		check(err)
	}
	queuePath := filepath.Join(dir, "webhooks.db")
	endpoints := []string{"http://127.0.0.1/old", "http://127.0.0.1/new"}
	for _, endpoint := range endpoints {
		queue, err := webhook.OpenPersistentDispatcher(ctx, queuePath, endpoint, "proof-secret", nil)
		check(err)
		for _, name := range names {
			check(queue.Dispatch(ctx, domain.SessionStatusEvent(domain.Session{Name: name})))
		}
		check(queue.Close())
	}

	sdk, stop := startDeleteProof(t, dir)
	for _, name := range names {
		_, err := sdk.CreateSession(ctx, client.CreateSessionRequest{Name: name})
		check(err)
	}
	controlSession, err := sdk.GetSession(ctx, control)
	check(err)
	check(sdk.DeleteSession(ctx, target))
	stop()

	sdk, _ = startDeleteProof(t, dir)
	_, err = sdk.GetSession(ctx, target)
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
		t.Fatalf("deleted session lookup after restart: %v", err)
	}
	sessions, err := sdk.ListSessions(ctx)
	check(err)
	if len(sessions) != 1 || sessions[0] != controlSession {
		t.Fatalf("sessions after restart: %+v, want only %+v", sessions, controlSession)
	}
	for _, path := range []string{targetDB, filepath.Join(dir, "media", target)} {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("deleted data still present at %s: %v", path, err)
		}
	}
	gotControlDB, err := os.ReadFile(controlDB)
	check(err)
	if !bytes.Equal(gotControlDB, controlBytes) {
		t.Fatal("control credential database changed")
	}
	_, data, err := store.Open(control, attachment)
	check(err)
	if string(data) != control {
		t.Fatalf("control attachment: %q", data)
	}
	db, err := sql.Open("sqlite", queuePath)
	check(err)
	defer db.Close()
	var total, retained, receivers int
	check(db.QueryRowContext(ctx, `
		SELECT count(*), count(CASE WHEN json_extract(CAST(body AS TEXT), '$.session') = ? THEN 1 END),
			count(DISTINCT destination)
		FROM webhook_outbox
	`, control).Scan(&total, &retained, &receivers))
	if total != 2 || retained != 2 || receivers != 2 {
		t.Fatalf("outbox after restart: total=%d, control=%d, receivers=%d, want 2 each", total, retained, receivers)
	}
	_, err = sdk.CreateSession(ctx, client.CreateSessionRequest{Name: target})
	check(err)
	fresh, err := engine.NewWhatsApp(ctx, targetDB)
	check(err)
	defer fresh.Close()
	if !fresh.NeedsPairing() {
		t.Fatal("recreated session reused the previous pairing")
	}
}

func TestAPIOpensWhileNetworkIsSilent(t *testing.T) {
	// The proxy accepts connections and never answers, so nothing reaches WhatsApp.
	proxy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	requests := make(chan string, 1)
	go func() {
		conn, err := proxy.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		line, _ := bufio.NewReader(conn).ReadString('\n')
		requests <- line
		<-t.Context().Done()
	}()
	dir := t.TempDir()
	sessions := storage.NewFileSessionStore(filepath.Join(dir, "sessions.json"))
	if err := sessions.Save(t.Context(), []domain.Session{{Name: "default", Status: domain.SessionWorking}}); err != nil {
		t.Fatal(err)
	}

	address := "http://" + proxy.Addr().String()
	sdk, child := startProof(t, dir, "HTTPS_PROXY="+address, "https_proxy="+address, "NO_PROXY=", "no_proxy=")
	select {
	case line := <-requests:
		if !strings.HasPrefix(line, "CONNECT ") {
			t.Fatalf("unexpected proxy request %q", line)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the session was not reconnected")
	}
	session, err := sdk.GetSession(t.Context(), "default")
	if err != nil || string(session.Status) != string(domain.SessionStarting) {
		t.Fatalf("session = %+v, error = %v, want %s", session, err, domain.SessionStarting)
	}

	// Shutting down during the attempt is quick and keeps the session active for the next start.
	if err := interrupt(child.Process); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- child.Wait() }()
	select {
	case err := <-exited:
		if err != nil {
			t.Fatalf("shutdown: %v", err)
		}
	case <-time.After(10 * time.Second):
		_ = child.Process.Kill()
		<-exited
		t.Fatal("shutdown waited for the attempt")
	}
	saved, err := sessions.Load(t.Context())
	if err != nil || saved["default"].Status != domain.SessionStarting {
		t.Fatalf("saved session = %+v, error = %v, want %s", saved["default"], err, domain.SessionStarting)
	}
}

// slowEngine takes a while to let go of a canceled attempt.
type slowEngine struct {
	*engine.Fake
	started  chan struct{}
	released atomic.Bool
}

func (e *slowEngine) Connect(ctx context.Context, _ domain.Session) error {
	close(e.started)
	<-ctx.Done()
	time.Sleep(100 * time.Millisecond)
	e.released.Store(true)
	return ctx.Err()
}

func TestEndingReconnectionsWaitsForEngine(t *testing.T) {
	store := storage.NewFileSessionStore(filepath.Join(t.TempDir(), "sessions.json"))
	if err := store.Save(t.Context(), []domain.Session{{Name: "default", Status: domain.SessionWorking}}); err != nil {
		t.Fatal(err)
	}
	eng := &slowEngine{Fake: engine.NewFake(), started: make(chan struct{})}
	sessions, err := session.NewManagerWithStoreAndEngine(t.Context(), store, eng)
	if err != nil {
		t.Fatal(err)
	}
	end := startReconnections(slog.New(slog.DiscardHandler), sessions)
	<-eng.started
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		end()
	}()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("ending the reconnections did not cancel the attempt")
	}
	if !eng.released.Load() {
		t.Fatal("shutdown went on while an attempt was using the engine")
	}
}

func startDeleteProof(t *testing.T, dir string) (*client.Client, func()) {
	t.Helper()
	sdk, cmd := startProof(t, dir)
	return sdk, func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}
}

func startProof(t *testing.T, dir string, env ...string) (*client.Client, *exec.Cmd) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	listener.Close()
	const key = "delete-proof-key"
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestDeleteSessionAfterRestart$")
	cmd.Env = append(os.Environ(), "ZYLPHER_DELETE_PROOF_CHILD=1", "ZYLPHER_ADDR="+addr, "ZYLPHER_DATA_DIR="+dir,
		"ZYLPHER_API_KEY="+key, "ZYLPHER_WEBHOOK_URL=", "ZYLPHER_WEBHOOK_SECRET=", "ZYLPHER_MEDIA_MAX_BYTES=64", "ZYLPHER_MEDIA_TTL=1h")
	cmd.Env = append(cmd.Env, env...)
	allowInterrupt(cmd)
	var logs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &logs, &logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stop := sync.OnceFunc(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	t.Cleanup(stop)
	sdk, err := client.New("http://"+addr, key, &http.Client{Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := sdk.GetHealth(t.Context()); err == nil {
			return sdk, cmd
		}
		time.Sleep(25 * time.Millisecond)
	}
	stop()
	t.Fatalf("Zylpher failed to start: %s", &logs)
	return nil, nil
}
