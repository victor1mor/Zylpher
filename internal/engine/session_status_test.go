// These tests run the session manager over the real engine and the fake server, so they prove
// what a query answers and saves.
package engine_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
	"github.com/victor1mor/Zylpher/internal/session"
	"github.com/victor1mor/Zylpher/internal/storage"
)

const sessionName = "default"

type program struct {
	t        *testing.T
	server   *engine.FakeServer
	pool     *engine.WhatsAppPool
	manager  *session.Manager
	shutdown func()
}

// boot starts the program over dir like main does. A saved status is only written on the first
// boot, which also gives the client its device.
func boot(t *testing.T, server *engine.FakeServer, dir string, saved domain.SessionStatus, pair bool) *program {
	t.Helper()
	store := storage.NewFileSessionStore(filepath.Join(dir, "sessions.json"))
	if saved != "" {
		if err := store.Save(t.Context(), []domain.Session{{Name: sessionName, Status: saved}}); err != nil {
			t.Fatal(err)
		}
	}
	pool := engine.NewWhatsAppPool(dir)
	manager, err := session.NewManagerWithStoreAndEngine(t.Context(), store, pool)
	if err != nil {
		t.Fatal(err)
	}
	pool.SetStatusHandler(func(ctx context.Context, name string, status domain.SessionStatus) {
		_ = manager.ApplyEngineStatus(ctx, name, status)
	})
	server.Client(t, pool, sessionName, pair)
	ctx, cancel := context.WithCancel(context.Background())
	if err := manager.ReconnectActive(ctx); err != nil {
		t.Fatal(err)
	}
	closed := false
	p := &program{t: t, server: server, pool: pool, manager: manager, shutdown: func() {
		if !closed {
			closed = true
			cancel()
			manager.WaitReconnections()
			_ = pool.Close()
		}
	}}
	t.Cleanup(p.shutdown)
	return p
}

// working boots a paired session that was active and waits until it is back.
func working(t *testing.T, server *engine.FakeServer, dir string) *program {
	t.Helper()
	p := boot(t, server, dir, domain.SessionWorking, true)
	p.manager.WaitReconnections()
	p.waitSaved(domain.SessionWorking)
	return p
}

func (p *program) saved() domain.SessionStatus {
	p.t.Helper()
	got, err := p.manager.Get(p.t.Context(), sessionName)
	if err != nil {
		p.t.Fatal(err)
	}
	return got.Status
}

// query is what GET /api/sessions/{name} does.
func (p *program) query() domain.SessionStatus {
	p.t.Helper()
	got, err := p.manager.Refresh(p.t.Context(), sessionName)
	if err != nil {
		p.t.Fatal(err)
	}
	return got.Status
}

func (p *program) waitSaved(want domain.SessionStatus) {
	p.t.Helper()
	p.wait(string(want), func() bool { return p.saved() == want })
}

func (p *program) wait(what string, condition func() bool) {
	p.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !condition(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			p.t.Fatalf("did not happen: %s (saved %s)", what, p.saved())
		}
	}
}

// check queries and requires the answer and the saved status to stay as wanted.
func (p *program) check(want domain.SessionStatus) {
	p.t.Helper()
	if got := p.query(); got != want || p.saved() != want {
		p.t.Fatalf("query = %s, saved = %s, want %s", got, p.saved(), want)
	}
}

func TestQueryKeepsDroppedSessionStarting(t *testing.T) {
	server := engine.NewFakeServer(t)
	p := working(t, server, t.TempDir())
	server.SetSilent(true)
	server.Drop()
	p.waitSaved(domain.SessionStarting)
	p.check(domain.SessionStarting)
}

func TestQueryKeepsFailedSession(t *testing.T) {
	for _, reason := range []string{"402", "405"} {
		t.Run(reason, func(t *testing.T) {
			server := engine.NewFakeServer(t)
			p := working(t, server, t.TempDir())
			server.Fail(reason)
			p.waitSaved(domain.SessionFailed)
			server.Drop()
			p.check(domain.SessionFailed)
			started, err := p.manager.Start(t.Context(), sessionName)
			if err != nil || started.Status != domain.SessionWorking {
				t.Fatalf("Start after the failure = %s, %v, want %s", started.Status, err, domain.SessionWorking)
			}
		})
	}
}

// After code 515 whatsmeow dials only once, and reports nothing when that fails.
func TestQueryKeepsSessionActiveAfterFailedRestartOfTheStream(t *testing.T) {
	server := engine.NewFakeServer(t)
	dir := t.TempDir()
	p := working(t, server, dir)
	server.SetRefuse(true)
	server.SendStreamError("515")
	p.wait("the new dial", func() bool { return server.Dialed() == 2 })
	time.Sleep(200 * time.Millisecond)
	p.check(domain.SessionStarting)

	p.shutdown()
	server.SetRefuse(false)
	p = boot(t, server, dir, "", false)
	p.waitSaved(domain.SessionWorking)
}

func TestQueryDiscoversExpiredQRCode(t *testing.T) {
	server := engine.NewFakeServer(t)
	p := boot(t, server, t.TempDir(), domain.SessionStopped, false)
	start := func() {
		t.Helper()
		started, err := p.manager.Start(t.Context(), sessionName)
		if err != nil || started.Status != domain.SessionStarting {
			t.Fatalf("Start = %s, %v, want %s", started.Status, err, domain.SessionStarting)
		}
	}
	start()
	p.wait("a QR code", func() bool {
		_, ready, err := p.pool.QRCode(t.Context(), domain.Session{Name: sessionName})
		return ready && err == nil
	})
	// A lost connection ends the pairing just like an expired code.
	server.Drop()
	p.wait("the end of the pairing", func() bool { return p.query() == domain.SessionStopped })
	time.Sleep(200 * time.Millisecond)
	p.check(domain.SessionStopped)
	start()
}

// Events are delivered in parallel, so a late one can leave STARTING saved on a good connection.
func TestQueryCorrectsStartingOnGoodConnection(t *testing.T) {
	server := engine.NewFakeServer(t)
	p := working(t, server, t.TempDir())
	if err := p.manager.ApplyEngineStatus(t.Context(), sessionName, domain.SessionStarting); err != nil {
		t.Fatal(err)
	}
	p.check(domain.SessionWorking)
}

func TestQueryKeepsStoppedSessionThatNeverConnected(t *testing.T) {
	server := engine.NewFakeServer(t)
	p := boot(t, server, t.TempDir(), domain.SessionStopped, true)
	p.check(domain.SessionStopped)
}
