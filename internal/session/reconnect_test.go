package session

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
	"github.com/victor1mor/Zylpher/internal/storage"
)

// networkEngine is a fake engine whose network can be down, back up or silent.
type networkEngine struct {
	*engine.Fake

	mu         sync.Mutex
	online     bool
	hang       bool
	connectErr error
	logoutErr  error
	attempts   []time.Time
	linger     time.Duration
	connecting int
	overlapped bool
}

func (e *networkEngine) Connect(ctx context.Context, session domain.Session) error {
	e.mu.Lock()
	e.attempts = append(e.attempts, time.Now())
	online, hang, connectErr, linger := e.online, e.hang, e.connectErr, e.linger
	e.connecting++
	e.overlapped = e.overlapped || e.connecting > 1
	e.mu.Unlock()
	defer e.set(func(e *networkEngine) { e.connecting-- })
	if hang {
		<-ctx.Done()
		time.Sleep(linger)
		return ctx.Err()
	}
	if connectErr != nil {
		return connectErr
	}
	if !online {
		return errors.New("network is unreachable")
	}
	return e.Fake.Connect(ctx, session)
}

func (e *networkEngine) Logout(ctx context.Context, session domain.Session) error {
	e.mu.Lock()
	err := e.logoutErr
	e.mu.Unlock()
	if err != nil {
		return err
	}
	return e.Fake.Logout(ctx, session)
}

func (e *networkEngine) set(change func(*networkEngine)) {
	e.mu.Lock()
	defer e.mu.Unlock()
	change(e)
}

func (e *networkEngine) tried() []time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]time.Time(nil), e.attempts...)
}

func bootManager(t *testing.T, eng engine.Engine, saved domain.SessionStatus) (*Manager, *storage.FileSessionStore) {
	t.Helper()
	store := storage.NewFileSessionStore(filepath.Join(t.TempDir(), "sessions.json"))
	if err := store.Save(t.Context(), []domain.Session{{Name: "default", Status: saved}}); err != nil {
		t.Fatal(err)
	}
	manager, err := NewManagerWithStoreAndEngine(t.Context(), store, eng)
	if err != nil {
		t.Fatal(err)
	}
	return manager, store
}

func wantStatus(t *testing.T, manager *Manager, store *storage.FileSessionStore, want domain.SessionStatus) {
	t.Helper()
	// Refresh is what the API reads.
	session, err := manager.Refresh(t.Context(), "default")
	if err != nil || session.Status != want {
		t.Fatalf("session = %s, error = %v, want %s", session.Status, err, want)
	}
	saved, err := store.Load(t.Context())
	if err != nil || saved["default"].Status != want {
		t.Fatalf("saved session = %s, error = %v, want %s", saved["default"].Status, err, want)
	}
}

func TestManagerRecoversWhenNetworkReturnsAfterBoot(t *testing.T) {
	for _, saved := range []domain.SessionStatus{domain.SessionWorking, domain.SessionStarting} {
		t.Run(string(saved), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				eng := &networkEngine{Fake: engine.NewFake()}
				manager, store := bootManager(t, eng, saved)
				if err := manager.ReconnectActive(ctx); err != nil {
					t.Logf("ReconnectActive: %v", err)
				}

				time.Sleep(8 * time.Hour)
				wantStatus(t, manager, store, domain.SessionStarting)

				eng.set(func(e *networkEngine) { e.online = true })
				time.Sleep(2 * time.Minute)
				wantStatus(t, manager, store, domain.SessionWorking)
			})
		})
	}
}

func TestManagerRetriesWithGrowingLimitedDelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		eng := &networkEngine{Fake: engine.NewFake()}
		manager, _ := bootManager(t, eng, domain.SessionWorking)
		_ = manager.ReconnectActive(ctx)
		time.Sleep(10 * time.Minute)

		tried := eng.tried()
		if len(tried) < 8 {
			t.Fatalf("attempts = %d, want at least 8", len(tried))
		}
		previous := time.Duration(0)
		for i := 1; i < len(tried); i++ {
			delay := tried[i].Sub(tried[i-1])
			if delay > time.Minute || delay < previous || (delay == previous && delay != time.Minute) {
				t.Fatalf("delay %d = %s after %s", i, delay, previous)
			}
			previous = delay
		}
	})
}

func TestManagerAnswersWhileReconnecting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		eng := &networkEngine{Fake: engine.NewFake(), hang: true}
		manager, store := bootManager(t, eng, domain.SessionWorking)
		start := time.Now()
		if err := manager.ReconnectActive(ctx); err != nil {
			t.Fatal(err)
		}
		wantStatus(t, manager, store, domain.SessionStarting)
		session, _ := manager.Get(ctx, "default")
		if _, err := manager.BeginSend(session); !errors.Is(err, domain.ErrSessionNotWorking) {
			t.Fatalf("BeginSend error = %v, want %v", err, domain.ErrSessionNotWorking)
		}
		if _, err := manager.Start(ctx, "default"); !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("Start error = %v, want %v", err, domain.ErrConflict)
		}
		if waited := time.Since(start); waited != 0 {
			t.Fatalf("manager was blocked for %s", waited)
		}
	})
}

func TestManagerRequestsCancelReconnection(t *testing.T) {
	requests := map[string]func(context.Context, *Manager) error{
		"stop":   func(ctx context.Context, m *Manager) error { _, err := m.Stop(ctx, "default"); return err },
		"logout": func(ctx context.Context, m *Manager) error { _, err := m.Logout(ctx, "default"); return err },
	}
	for name, request := range requests {
		for _, hang := range []bool{true, false} {
			phase := map[bool]string{true: "during attempt", false: "between attempts"}[hang]
			t.Run(name+" "+phase, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					ctx, cancel := context.WithCancel(t.Context())
					defer cancel()
					eng := &networkEngine{Fake: engine.NewFake(), hang: hang}
					manager, store := bootManager(t, eng, domain.SessionWorking)
					_ = manager.ReconnectActive(ctx)
					time.Sleep(3 * time.Second)

					start := time.Now()
					if err := request(ctx, manager); err != nil {
						t.Fatal(err)
					}
					if waited := time.Since(start); waited != 0 {
						t.Fatalf("%s waited %s for the attempt", name, waited)
					}
					attempts := len(eng.tried())
					eng.set(func(e *networkEngine) { e.online, e.hang = true, false })
					time.Sleep(time.Hour)
					wantStatus(t, manager, store, domain.SessionStopped)
					if got := len(eng.tried()); got != attempts {
						t.Fatalf("attempts after %s = %d, want %d", name, got, attempts)
					}

					if session, err := manager.Start(ctx, "default"); err != nil || session.Status != domain.SessionWorking {
						t.Fatalf("Start after %s = %s, %v", name, session.Status, err)
					}
				})
			})
		}
	}
}

func TestManagerKeepsReconnectingAfterFailedLogout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		eng := &networkEngine{Fake: engine.NewFake(), logoutErr: domain.ErrLogoutFailed}
		manager, store := bootManager(t, eng, domain.SessionWorking)
		_ = manager.ReconnectActive(ctx)
		time.Sleep(3 * time.Second)
		if _, err := manager.Logout(ctx, "default"); !errors.Is(err, domain.ErrLogoutFailed) {
			t.Fatalf("Logout error = %v, want %v", err, domain.ErrLogoutFailed)
		}
		eng.set(func(e *networkEngine) { e.online = true })
		time.Sleep(2 * time.Minute)
		wantStatus(t, manager, store, domain.SessionWorking)
	})
}

func TestManagerStopsRetryingAfterPermanentFailure(t *testing.T) {
	failures := map[string]func(context.Context, *Manager, *networkEngine){
		"reported by Connect": func(_ context.Context, _ *Manager, eng *networkEngine) {
			eng.set(func(e *networkEngine) { e.connectErr = engine.ErrCannotReconnect })
		},
		"reported by event": func(ctx context.Context, manager *Manager, _ *networkEngine) {
			_ = manager.ApplyEngineStatus(ctx, "default", domain.SessionFailed)
		},
	}
	for name, fail := range failures {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				eng := &networkEngine{Fake: engine.NewFake()}
				manager, store := bootManager(t, eng, domain.SessionWorking)
				_ = manager.ReconnectActive(ctx)
				time.Sleep(3 * time.Second)
				fail(ctx, manager, eng)
				time.Sleep(2 * time.Minute)

				attempts := len(eng.tried())
				eng.set(func(e *networkEngine) { e.online, e.connectErr = true, nil })
				time.Sleep(time.Hour)
				if got := len(eng.tried()); got != attempts {
					t.Fatalf("attempts after failure = %d, want %d", got, attempts)
				}
				saved, err := store.Load(ctx)
				if err != nil || saved["default"].Status != domain.SessionFailed {
					t.Fatalf("saved session = %s, error = %v", saved["default"].Status, err)
				}
				if session, err := manager.Start(ctx, "default"); err != nil || session.Status != domain.SessionWorking {
					t.Fatalf("Start after failure = %s, %v", session.Status, err)
				}
			})
		})
	}
}

func TestManagerShutdownKeepsSessionForNextBoot(t *testing.T) {
	for _, hang := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			eng := &networkEngine{Fake: engine.NewFake(), hang: hang}
			manager, store := bootManager(t, eng, domain.SessionWorking)
			_ = manager.ReconnectActive(ctx)
			time.Sleep(3 * time.Second)
			start := time.Now()
			cancel()
			manager.WaitReconnections()
			if waited := time.Since(start); waited != 0 {
				t.Fatalf("shutdown waited %s", waited)
			}

			eng.set(func(e *networkEngine) { e.online, e.hang = true, false })
			next, err := NewManagerWithStoreAndEngine(t.Context(), store, eng)
			if err != nil {
				t.Fatal(err)
			}
			_ = next.ReconnectActive(t.Context())
			synctest.Wait()
			wantStatus(t, next, store, domain.SessionWorking)
		})
	}
}

func TestManagerStartWaitsForLastAttempt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		// Releasing the engine takes a second after the attempt is canceled.
		eng := &networkEngine{Fake: engine.NewFake(), hang: true, linger: time.Second}
		manager, _ := bootManager(t, eng, domain.SessionWorking)
		_ = manager.ReconnectActive(ctx)
		time.Sleep(3 * time.Second)
		if err := manager.ApplyEngineStatus(ctx, "default", domain.SessionFailed); err != nil {
			t.Fatal(err)
		}
		eng.set(func(e *networkEngine) { e.online, e.hang = true, false })
		if session, err := manager.Start(ctx, "default"); err != nil || session.Status != domain.SessionWorking {
			t.Fatalf("Start = %s, %v", session.Status, err)
		}
		eng.set(func(e *networkEngine) {
			if e.overlapped {
				t.Error("Start used the engine before the last attempt released it")
			}
		})
	})
}
