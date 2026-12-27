package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
	"github.com/victor1mor/Zylpher/internal/storage"
)

// linkedEngine answers the watcher as told, and can hold its questions.
type linkedEngine struct {
	*networkEngine
	unlinked bool
	answer   domain.SessionStatus
	hold     chan struct{} // when set, Status waits for it
	asked    int

	logoutHold chan struct{} // when set, Logout waits for it
}

func (e *linkedEngine) Logout(ctx context.Context, session domain.Session) error {
	e.mu.Lock()
	hold := e.logoutHold
	e.mu.Unlock()
	if hold != nil {
		<-hold
	}
	return e.networkEngine.Logout(ctx, session)
}

func (e *linkedEngine) Linked(string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return !e.unlinked
}

func (e *linkedEngine) Status(context.Context, domain.Session) (domain.SessionStatus, error) {
	e.mu.Lock()
	e.asked++
	answer, hold := e.answer, e.hold
	e.mu.Unlock()
	if hold != nil {
		<-hold
	}
	return answer, nil
}

func (e *linkedEngine) questions() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.asked
}

// watched boots a session that is back, with every later question answered by answer.
func watched(t *testing.T, ctx context.Context, answer domain.SessionStatus) (*Manager, *linkedEngine) {
	t.Helper()
	eng := &linkedEngine{
		networkEngine: &networkEngine{Fake: engine.NewFake(), online: true},
		answer:        domain.SessionWorking,
	}
	manager, _ := bootManager(t, eng, domain.SessionWorking)
	if err := manager.ReconnectActive(ctx); err != nil {
		t.Fatal(err)
	}
	synctest.Wait()
	eng.mu.Lock()
	eng.answer = answer
	eng.mu.Unlock()
	return manager, eng
}

func status(t *testing.T, manager *Manager) domain.SessionStatus {
	t.Helper()
	got, err := manager.Get(t.Context(), "default")
	if err != nil {
		t.Fatal(err)
	}
	return got.Status
}

func TestWatchRepeatsNoEventWhenNothingChanged(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		manager, eng := watched(t, ctx, domain.SessionWorking)
		events := 0
		manager.SetEventHandler(func(domain.WebhookEvent) { events++ })
		attempts := len(eng.tried())
		time.Sleep(time.Hour)
		if events != 0 || len(eng.tried()) != attempts || eng.questions() < 100 {
			t.Fatalf("events = %d, attempts = %d, questions = %d", events, len(eng.tried())-attempts, eng.questions())
		}
	})
}

// A paired session is never saved as STOPPED by the watcher, and it is taken over only after
// the limit.
func TestWatchReconnectsOnlyAfterTheLimit(t *testing.T) {
	for _, answer := range []domain.SessionStatus{domain.SessionStarting, domain.SessionStopped} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			manager, eng := watched(t, ctx, answer)
			if err := manager.ApplyEngineStatus(ctx, "default", domain.SessionStarting); err != nil {
				t.Fatal(err)
			}
			attempts := len(eng.tried())
			time.Sleep(StuckLimit - time.Second)
			if got := len(eng.tried()) - attempts; got != 0 || status(t, manager) != domain.SessionStarting {
				t.Fatalf("answer %s: attempts = %d, status = %s before the limit", answer, got, status(t, manager))
			}
			time.Sleep(2 * WatchInterval)
			want := 1
			if answer == domain.SessionStopped {
				want = 0 // an engine without the session has nothing to take over
			}
			if got := len(eng.tried()) - attempts; (got == 0) != (want == 0) {
				t.Fatalf("answer %s: attempts = %d after the limit", answer, got)
			}
		})
	}
}

func TestWatchLeavesOtherSessionsAlone(t *testing.T) {
	for name, leave := range map[string]func(context.Context, *Manager, *linkedEngine) error{
		"stopped": func(ctx context.Context, m *Manager, _ *linkedEngine) error {
			_, err := m.Stop(ctx, "default")
			return err
		},
		"logged out": func(ctx context.Context, m *Manager, _ *linkedEngine) error {
			_, err := m.Logout(ctx, "default")
			return err
		},
		"failed": func(ctx context.Context, m *Manager, _ *linkedEngine) error {
			return m.ApplyEngineStatus(ctx, "default", domain.SessionFailed)
		},
		"unpaired": func(ctx context.Context, m *Manager, e *linkedEngine) error {
			e.mu.Lock()
			e.unlinked = true
			e.mu.Unlock()
			return m.ApplyEngineStatus(ctx, "default", domain.SessionStarting)
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				manager, eng := watched(t, ctx, domain.SessionWorking)
				if err := leave(ctx, manager, eng); err != nil {
					t.Fatal(err)
				}
				want, attempts := status(t, manager), len(eng.tried())
				time.Sleep(time.Hour)
				if got := status(t, manager); got != want || len(eng.tried()) != attempts {
					t.Fatalf("status = %s, want %s; attempts = %d", got, want, len(eng.tried())-attempts)
				}
			})
		})
	}
}

// An answer asked before a request arrived is discarded, and the manager is not held meanwhile.
func TestWatchDiscardsAnswerOlderThanARequest(t *testing.T) {
	for _, remove := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			manager, eng := watched(t, ctx, domain.SessionStarting)
			release := make(chan struct{})
			eng.mu.Lock()
			eng.hold = release
			eng.mu.Unlock()
			time.Sleep(WatchInterval)
			synctest.Wait()
			asked := eng.questions()

			if _, err := manager.Stop(ctx, "default"); err != nil {
				t.Fatal(err)
			}
			if remove {
				if err := manager.Delete(ctx, "default", func(context.Context, string) error { return nil }); err != nil {
					t.Fatal(err)
				}
			}
			close(release)
			synctest.Wait()
			if asked == 0 {
				t.Fatal("the watcher did not ask")
			}
			sessions, err := manager.List(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if remove && len(sessions) != 0 || !remove && sessions[0].Status != domain.SessionStopped {
				t.Fatalf("sessions = %+v", sessions)
			}
		})
	}
}

// A code scanned late leaves a session STARTING for long. Its first connection is not cut short.
func TestWatchGivesTimeToANewPairing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		manager, eng := watched(t, ctx, domain.SessionWorking)
		// The session was seen working before, and then lost its device.
		time.Sleep(2 * WatchInterval)
		eng.set(func(*networkEngine) { eng.unlinked, eng.answer = true, domain.SessionStarting })
		if err := manager.ApplyEngineStatus(ctx, "default", domain.SessionStarting); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * StuckLimit)
		attempts := len(eng.tried())
		eng.set(func(*networkEngine) { eng.unlinked = false })
		time.Sleep(StuckLimit - time.Second)
		if got := len(eng.tried()) - attempts; got != 0 {
			t.Fatalf("attempts = %d within the limit of a new pairing", got)
		}
	})
}

// A logout releases the manager while the engine works. The watcher must not act in between.
func TestWatchWaitsForLogout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		manager, eng := watched(t, ctx, domain.SessionStarting)
		release := make(chan struct{})
		eng.set(func(*networkEngine) { eng.logoutHold = release })
		attempts := len(eng.tried())
		done := make(chan error, 1)
		go func() {
			_, err := manager.Logout(ctx, "default")
			done <- err
		}()
		time.Sleep(10 * StuckLimit)
		if got := len(eng.tried()) - attempts; got != 0 || status(t, manager) != domain.SessionWorking {
			t.Errorf("attempts = %d, status = %s during a logout", got, status(t, manager))
		}
		close(release)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	})
}

// Saving STARTING can fail at boot. The session must not stay WORKING for the whole outage.
func TestReconnectionSavesStartingAfterFailedWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		path := filepath.Join(t.TempDir(), "sessions.json")
		store := storage.NewFileSessionStore(path)
		if err := store.Save(ctx, []domain.Session{{Name: "default", Status: domain.SessionWorking}}); err != nil {
			t.Fatal(err)
		}
		manager, err := NewManagerWithStoreAndEngine(ctx, store, &networkEngine{Fake: engine.NewFake()})
		if err != nil {
			t.Fatal(err)
		}
		// A directory in the way makes the replacement of the file fail.
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := manager.ReconnectActive(ctx); err == nil {
			t.Fatal("the write did not fail")
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Minute)
		wantStatus(t, manager, store, domain.SessionStarting)
	})
}

// The engine is closed right after the reconnections end, so the watcher has to be done with it.
func TestWaitReconnectionsWaitsForWatcher(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		manager, eng := watched(t, ctx, domain.SessionStarting)
		release := make(chan struct{})
		eng.mu.Lock()
		eng.hold = release
		eng.mu.Unlock()
		time.Sleep(WatchInterval)
		synctest.Wait()
		cancel()
		done := false
		go func() {
			manager.WaitReconnections()
			done = true
		}()
		synctest.Wait()
		if done {
			t.Error("did not wait for the engine to answer")
		}
		close(release)
		synctest.Wait()
		if !done || status(t, manager) != domain.SessionWorking {
			t.Fatalf("done = %t, status = %s", done, status(t, manager))
		}
		asked := eng.questions()
		time.Sleep(time.Hour)
		if eng.questions() != asked {
			t.Fatal("the watcher went on after the shutdown")
		}
	})
}

// The limit must give a session at least a minute and still act on the third check.
func TestWatchLimitIsBetweenTwoAndThreeChecks(t *testing.T) {
	if StuckLimit <= 2*WatchInterval || StuckLimit >= 3*WatchInterval {
		t.Fatalf("StuckLimit = %s with WatchInterval = %s", StuckLimit, WatchInterval)
	}
}

// lateLogin confirms the login just as the manager gives the attempt up.
type lateLogin struct {
	*engine.Fake
	manager *Manager
	tries   int
}

func (e *lateLogin) Connect(ctx context.Context, session domain.Session) error {
	e.tries++
	if err := e.Fake.Connect(ctx, session); err != nil {
		return err
	}
	if err := e.manager.ApplyEngineStatus(ctx, session.Name, domain.SessionWorking); err != nil {
		return err
	}
	return errors.New("connection timeout")
}

func TestReconnectionKeepsLoginThatArrivedWhileGivingUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		eng := &lateLogin{Fake: engine.NewFake()}
		manager, store := bootManager(t, eng, domain.SessionWorking)
		eng.manager = manager
		if err := manager.ReconnectActive(ctx); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Second)
		wantStatus(t, manager, store, domain.SessionWorking)
		if eng.tries != 1 {
			t.Fatalf("attempts = %d, want 1", eng.tries)
		}
	})
}

// A session taken over, back and dropped again gets the whole limit again.
func TestWatchCountsTheLimitAgainAfterATakeover(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		manager, eng := watched(t, ctx, domain.SessionWorking)
		time.Sleep(2 * WatchInterval)
		eng.set(func(*networkEngine) { eng.answer = domain.SessionStarting })
		if err := manager.ApplyEngineStatus(ctx, "default", domain.SessionStarting); err != nil {
			t.Fatal(err)
		}
		attempts := len(eng.tried())
		for len(eng.tried()) == attempts {
			time.Sleep(time.Second)
		}
		time.Sleep(StuckLimit - time.Second)
		if got := len(eng.tried()) - attempts; got != 1 {
			t.Fatalf("takeovers = %d within one limit, want 1", got)
		}
	})
}

// loginWhileAsked confirms the login right after the engine answered that it was not there yet.
type loginWhileAsked struct {
	*engine.Fake
	manager *Manager
	asked   int
}

func (e *loginWhileAsked) Connect(context.Context, domain.Session) error {
	return errors.New("connection timeout")
}

func (e *loginWhileAsked) Status(ctx context.Context, session domain.Session) (domain.SessionStatus, error) {
	if e.asked++; e.asked == 1 {
		if err := e.manager.ApplyEngineStatus(ctx, session.Name, domain.SessionWorking); err != nil {
			return "", err
		}
	}
	return domain.SessionStarting, nil
}

// STARTING is recorded before the engine is asked, so a login that arrives later stays saved.
func TestReconnectionKeepsLoginThatArrivedAfterTheAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		eng := &loginWhileAsked{Fake: engine.NewFake()}
		manager, _ := bootManager(t, eng, domain.SessionStarting)
		eng.manager = manager
		if err := manager.ReconnectActive(ctx); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if got := status(t, manager); got != domain.SessionWorking {
			t.Fatalf("status = %s, want %s", got, domain.SessionWorking)
		}
	})
}

// refusedWhileGivingUp refuses the device just as the manager gives the attempt up.
type refusedWhileGivingUp struct {
	*engine.Fake
	tries int
}

func (e *refusedWhileGivingUp) Connect(context.Context, domain.Session) error {
	e.tries++
	return errors.New("connection timeout")
}

func (e *refusedWhileGivingUp) Status(context.Context, domain.Session) (domain.SessionStatus, error) {
	return domain.SessionFailed, nil
}

func TestReconnectionKeepsRefusalThatArrivedWhileGivingUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		eng := &refusedWhileGivingUp{Fake: engine.NewFake()}
		manager, store := bootManager(t, eng, domain.SessionStarting)
		if err := manager.ReconnectActive(ctx); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Hour)
		wantStatus(t, manager, store, domain.SessionFailed)
		if eng.tries != 1 {
			t.Fatalf("attempts = %d, want 1: a refused session was dialed again", eng.tries)
		}
	})
}
