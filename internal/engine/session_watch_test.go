// These tests prove that a linked session reaches its real status on its own, with no query and
// no start request.
package engine_test

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
	"github.com/victor1mor/Zylpher/internal/session"
)

const stuck = 500 * time.Millisecond

// quickWatch shortens the watcher. Call it before boot, so it is restored after the shutdown.
func quickWatch(t *testing.T, limit time.Duration) {
	t.Helper()
	interval, stuckLimit := session.WatchInterval, session.StuckLimit
	session.WatchInterval, session.StuckLimit = 50*time.Millisecond, limit
	t.Cleanup(func() { session.WatchInterval, session.StuckLimit = interval, stuckLimit })
}

// onStatus replaces the status handler. The first one, set by boot, only applies the status.
func (p *program) onStatus(handler func(status domain.SessionStatus, apply func() error)) {
	p.pool.SetStatusHandler(func(ctx context.Context, name string, status domain.SessionStatus) {
		handler(status, func() error { return p.manager.ApplyEngineStatus(ctx, name, status) })
	})
}

// Another program holding sessions.json makes one write fail, and nothing used to try again.
func TestWatchSavesStatusAfterFailedWrite(t *testing.T) {
	quickWatch(t, time.Hour)
	server := engine.NewFakeServer(t)
	dir := t.TempDir()
	p := working(t, server, dir)
	server.SetRefuse(true)
	server.Drop()
	p.waitSaved(domain.SessionStarting)

	// A directory in the way makes the replacement of the file fail on every system.
	path := filepath.Join(dir, "sessions.json")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	failed := make(chan error, 8)
	p.onStatus(func(_ domain.SessionStatus, apply func() error) {
		if err := apply(); err != nil {
			failed <- err
		}
	})
	server.SetRefuse(false)
	select {
	case <-failed:
	case <-time.After(15 * time.Second):
		t.Fatal("the write did not fail")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	p.waitSaved(domain.SessionWorking)
}

// A save that loses a race can leave STARTING on a good connection.
func TestWatchCorrectsStaleStarting(t *testing.T) {
	quickWatch(t, time.Hour)
	server := engine.NewFakeServer(t)
	p := working(t, server, t.TempDir())
	if err := p.manager.ApplyEngineStatus(t.Context(), sessionName, domain.SessionStarting); err != nil {
		t.Fatal(err)
	}
	p.waitSaved(domain.SessionWorking)
	if got := server.Dialed(); got != 1 {
		t.Fatalf("dials = %d, want 1: a good connection was replaced", got)
	}
}

// Reports go out one at a time and say the status of that moment, so a slow "dropped" report
// cannot land over "back". The watcher is left at its real pace, out of the way.
func TestSlowReportDoesNotOverwriteANewerStatus(t *testing.T) {
	server := engine.NewFakeServer(t)
	p := working(t, server, t.TempDir())
	entered, release := make(chan struct{}), make(chan struct{})
	var held atomic.Bool
	reports := make(chan domain.SessionStatus, 10)
	p.onStatus(func(status domain.SessionStatus, apply func() error) {
		if !held.Swap(true) {
			close(entered)
			<-release
		}
		_ = apply()
		reports <- status
	})
	server.Drop()
	<-entered
	p.wait("the engine is back", func() bool {
		status, _ := p.pool.Status(t.Context(), domain.Session{Name: sessionName})
		return status == domain.SessionWorking
	})
	time.Sleep(200 * time.Millisecond)
	close(release)
	var last domain.SessionStatus
	for range 2 {
		select {
		case last = <-reports:
		case <-time.After(5 * time.Second):
			t.Fatal("a report is missing")
		}
	}
	time.Sleep(200 * time.Millisecond)
	if last != domain.SessionWorking || p.saved() != domain.SessionWorking {
		t.Fatalf("last report = %s, saved = %s, want %s", last, p.saved(), domain.SessionWorking)
	}
}

// whatsmeow also reports the drop in its own goroutine. The engine then believes it is down, so
// a query cannot correct the status: only a new connection tells.
func TestWatchReconnectsAfterLateDisconnectedEvent(t *testing.T) {
	quickWatch(t, stuck)
	server := engine.NewFakeServer(t)
	p := working(t, server, t.TempDir())
	server.LateDisconnected(p.pool, sessionName)
	p.waitSaved(domain.SessionStarting)
	p.check(domain.SessionStarting)
	p.waitSaved(domain.SessionWorking)
	if got := server.Dialed(); got != 2 {
		t.Fatalf("dials = %d, want 2", got)
	}
}

// After code 515 whatsmeow dials only once, and reports nothing when that fails.
func TestWatchRecoversFailedRestartOfTheStream(t *testing.T) {
	quickWatch(t, stuck)
	server := engine.NewFakeServer(t)
	p := working(t, server, t.TempDir())
	server.SetRefuse(true)
	server.SendStreamError("515")
	p.wait("the new dial", func() bool { return server.Dialed() == 2 })
	p.waitSaved(domain.SessionStarting)
	server.SetRefuse(false)
	p.waitSaved(domain.SessionWorking)
}

// After the limit the manager takes the connection over, and whatsmeow stops dialing.
func TestWatchTakesOverLongOutageWithoutDialingTwice(t *testing.T) {
	quickWatch(t, stuck)
	server := engine.NewFakeServer(t)
	p := working(t, server, t.TempDir())
	server.SetSilent(true)
	server.Drop()
	p.wait("whatsmeow dials again", func() bool { return server.Dialed() == 2 })
	p.wait("the manager takes over", func() bool { return server.Dialed() == 3 })
	time.Sleep(3 * stuck)
	p.check(domain.SessionStarting)
	server.SetSilent(false)
	p.waitSaved(domain.SessionWorking)
	time.Sleep(3 * stuck)
	if got := server.PeakAttempts(); got != 1 {
		t.Fatalf("attempts at once = %d, want 1", got)
	}
}

func TestWatchLeavesPairingAlone(t *testing.T) {
	quickWatch(t, stuck)
	server := engine.NewFakeServer(t)
	p := boot(t, server, t.TempDir(), domain.SessionStopped, false)
	if _, err := p.manager.Start(t.Context(), sessionName); err != nil {
		t.Fatal(err)
	}
	var code string
	p.wait("a QR code", func() bool {
		qr, ready, err := p.pool.QRCode(t.Context(), domain.Session{Name: sessionName})
		code = qr
		return ready && err == nil
	})
	// A code on screen is not a linked device, so the watcher has nothing to bring back.
	if p.pool.Linked(sessionName) {
		t.Fatal("linked while pairing")
	}
	time.Sleep(3 * stuck)
	if qr, _, _ := p.pool.QRCode(t.Context(), domain.Session{Name: sessionName}); qr != code || server.Dialed() != 1 {
		t.Fatalf("the pairing changed: dials = %d, same code = %t", server.Dialed(), qr == code)
	}

	// Only a query finds the end of the pairing, as before.
	server.Drop()
	time.Sleep(3 * stuck)
	if got := p.saved(); got != domain.SessionStarting || server.Dialed() != 1 {
		t.Fatalf("saved = %s, dials = %d, want %s and 1", got, server.Dialed(), domain.SessionStarting)
	}
	p.check(domain.SessionStopped)
	time.Sleep(3 * stuck)
	if server.Dialed() != 1 {
		t.Fatalf("dials = %d: a new pairing started on its own", server.Dialed())
	}
}

func TestWatchRespectsStopDuringTakeover(t *testing.T) {
	quickWatch(t, stuck)
	server := engine.NewFakeServer(t)
	p := working(t, server, t.TempDir())
	if !p.pool.Linked(sessionName) {
		t.Fatal("a paired session that is back is not linked")
	}
	server.SetSilent(true)
	server.Drop()
	p.wait("the manager takes over", func() bool { return server.Dialed() == 3 })
	stopped, err := p.manager.Stop(t.Context(), sessionName)
	if err != nil || stopped.Status != domain.SessionStopped {
		t.Fatalf("Stop = %s, %v", stopped.Status, err)
	}
	server.SetSilent(false)
	time.Sleep(3 * stuck)
	if got := p.saved(); got != domain.SessionStopped || server.Dialed() != 3 {
		t.Fatalf("saved = %s, dials = %d, want %s and 3", got, server.Dialed(), domain.SessionStopped)
	}
	if p.pool.Linked(sessionName) {
		t.Fatal("linked after stop")
	}
}

// whatsmeow keeps its logged-in flag after a drop, so a new socket is not a login. Nothing says
// WORKING until WhatsApp confirms it.
func TestTakeoverDoesNotTrustTheOldLogin(t *testing.T) {
	quickWatch(t, stuck)
	server := engine.NewFakeServer(t)
	p := working(t, server, t.TempDir())
	server.SetMute(true)
	server.Drop()
	p.wait("the manager takes over", func() bool { return server.Dialed() == 3 })
	time.Sleep(3 * stuck)
	p.check(domain.SessionStarting)
	server.SetMute(false)
	server.Drop()
	p.waitSaved(domain.SessionWorking)
}

// "Connected" can arrive after its connection is gone. Believing it hid the outage and made stop
// wait for a silent dial.
func TestLateConnectedIsNotBelieved(t *testing.T) {
	quickWatch(t, time.Hour)
	server := engine.NewFakeServer(t)
	p := working(t, server, t.TempDir())
	server.SetRefuse(true)
	server.Drop()
	p.waitSaved(domain.SessionStarting)
	server.LateConnected(p.pool, sessionName)
	time.Sleep(200 * time.Millisecond)
	if saved, got := p.saved(), p.query(); got != domain.SessionStarting || saved != got {
		t.Errorf("after a late connected: query = %s, saved = %s, want %s", got, saved, domain.SessionStarting)
	}
	dials := server.Dialed()
	server.SetRefuse(false)
	server.SetSilent(true)
	p.wait("a silent dial", func() bool { return server.Dialed() > dials })
	done := make(chan error, 1)
	go func() {
		_, err := p.manager.Stop(context.Background(), sessionName)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		server.SetSilent(false)
		<-done
		t.Fatal("stop waited for the silent dial")
	}
}

// A removed or refused device stays FAILED, whatever arrives late.
func TestLateDisconnectedKeepsRefusedSessionFailed(t *testing.T) {
	for _, reason := range []string{"401", "402"} {
		t.Run(reason, func(t *testing.T) {
			quickWatch(t, stuck)
			server := engine.NewFakeServer(t)
			p := working(t, server, t.TempDir())
			server.Fail(reason)
			p.waitSaved(domain.SessionFailed)
			// whatsmeow deletes a removed device right after it reports the refusal.
			time.Sleep(200 * time.Millisecond)
			reports := make(chan domain.SessionStatus, 10)
			p.onStatus(func(status domain.SessionStatus, apply func() error) {
				_ = apply()
				reports <- status
			})
			server.LateDisconnected(p.pool, sessionName)
			time.Sleep(200 * time.Millisecond)
			for len(reports) != 0 {
				if got := <-reports; got != domain.SessionFailed {
					t.Fatalf("reported %s over FAILED", got)
				}
			}
			engineSays, err := p.pool.Status(t.Context(), domain.Session{Name: sessionName})
			if err != nil || engineSays != domain.SessionFailed || p.saved() != domain.SessionFailed {
				t.Fatalf("engine = %s, %v, saved = %s, want %s", engineSays, err, p.saved(), domain.SessionFailed)
			}
			// A report applied out of order leaves STARTING saved. The watcher puts FAILED back.
			dials := server.Dialed()
			if err := p.manager.ApplyEngineStatus(t.Context(), sessionName, domain.SessionStarting); err != nil {
				t.Fatal(err)
			}
			p.waitSaved(domain.SessionFailed)
			time.Sleep(3 * stuck)
			if server.Dialed() != dials {
				t.Fatalf("dials = %d, want %d: a refused session was dialed again", server.Dialed(), dials)
			}
		})
	}
}

// After code 515 there is no "disconnected" event, and the single new dial may hang.
func TestStopDoesNotWaitForSilentRestartOfTheStream(t *testing.T) {
	server := engine.NewFakeServer(t)
	p := working(t, server, t.TempDir())
	server.SetSilent(true)
	server.SendStreamError("515")
	p.wait("the new dial", func() bool { return server.Dialed() == 2 })
	done := make(chan error, 1)
	go func() {
		_, err := p.manager.Stop(context.Background(), sessionName)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		server.SetSilent(false)
		<-done
		t.Fatal("stop waited for the silent dial")
	}
}

// An old "connected" can also arrive with the next connection already open and not logged in yet.
func TestLateConnectedDoesNotVouchForTheNextConnection(t *testing.T) {
	quickWatch(t, time.Hour)
	server := engine.NewFakeServer(t)
	p := working(t, server, t.TempDir())
	server.SetMute(true)
	server.Drop()
	p.wait("the next connection", func() bool { return server.Dialed() == 2 })
	p.waitSaved(domain.SessionStarting)
	time.Sleep(500 * time.Millisecond)
	reports := make(chan domain.SessionStatus, 10)
	p.onStatus(func(status domain.SessionStatus, apply func() error) {
		_ = apply()
		reports <- status
	})
	server.LateConnected(p.pool, sessionName)
	time.Sleep(200 * time.Millisecond)
	if len(reports) != 0 {
		t.Fatalf("reported %s before the login", <-reports)
	}
	// The saved state comes first: a query corrects it.
	if saved, got := p.saved(), p.query(); got != domain.SessionStarting || saved != got {
		t.Fatalf("after a late connected: query = %s, saved = %s, want %s", got, saved, domain.SessionStarting)
	}
}
