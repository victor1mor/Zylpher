package session

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
	"github.com/victor1mor/Zylpher/internal/storage"
)

const (
	reconnectMinDelay = 2 * time.Second
	reconnectMaxDelay = time.Minute
)

// reconnection is the background work that brings back one session active before a restart.
type reconnection struct {
	cancel context.CancelFunc
	done   chan struct{}
}

type Manager struct {
	mu           sync.RWMutex
	sessions     map[string]domain.Session
	manualStops  map[string]bool
	loggingOut   map[string]bool
	deleting     map[string]bool
	sending      map[string]int
	store        *storage.FileSessionStore
	engine       engine.Engine
	eventHandler domain.EventHandler

	reconnectCtx  context.Context
	reconnections map[string]*reconnection
}

func NewManager() *Manager {
	return NewManagerWithEngine(nil)
}

func NewManagerWithEngine(eng engine.Engine) *Manager {
	if eng == nil {
		eng = engine.NewFake()
	}
	return &Manager{
		sessions: make(map[string]domain.Session), manualStops: make(map[string]bool),
		loggingOut: make(map[string]bool), deleting: make(map[string]bool), sending: make(map[string]int),
		engine: eng, reconnections: make(map[string]*reconnection),
	}
}

func NewManagerWithStore(ctx context.Context, store *storage.FileSessionStore) (*Manager, error) {
	return NewManagerWithStoreAndEngine(ctx, store, nil)
}

func NewManagerWithStoreAndEngine(ctx context.Context, store *storage.FileSessionStore, eng engine.Engine) (*Manager, error) {
	if eng == nil {
		eng = engine.NewFake()
	}
	if store == nil {
		return NewManagerWithEngine(eng), nil
	}
	sessions, err := store.Load(ctx)
	if err != nil {
		return nil, err
	}
	manager := NewManagerWithEngine(eng)
	manager.sessions, manager.store = sessions, store
	return manager, nil
}

func (m *Manager) SetEventHandler(handler domain.EventHandler) {
	m.mu.Lock()
	m.eventHandler = handler
	m.mu.Unlock()
}

func (m *Manager) List(ctx context.Context) ([]domain.Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.sortedSessionsLocked(), nil
}

func (m *Manager) Get(ctx context.Context, name string) (domain.Session, error) {
	if err := ctx.Err(); err != nil {
		return domain.Session{}, err
	}
	name, err := normalizeSessionName(name)
	if err != nil {
		return domain.Session{}, domain.ErrInvalidInput
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	session, exists := m.sessions[name]
	if !exists {
		return domain.Session{}, domain.ErrNotFound
	}
	return session, nil
}

func (m *Manager) Refresh(ctx context.Context, name string) (domain.Session, error) {
	if err := ctx.Err(); err != nil {
		return domain.Session{}, err
	}
	name, err := normalizeSessionName(name)
	if err != nil {
		return domain.Session{}, domain.ErrInvalidInput
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	session, exists := m.sessions[name]
	if !exists {
		return domain.Session{}, domain.ErrNotFound
	}
	// Between reconnection attempts the engine reports STOPPED, which is not the session's state.
	// A failure stays until the session is started or stopped, whatever the engine says.
	if m.manualStops[name] || m.loggingOut[name] || m.reconnections[name] != nil || session.Status == domain.SessionFailed {
		return session, nil
	}
	status, err := m.engine.Status(ctx, session)
	if err != nil {
		return session, err
	}
	if status == session.Status {
		return session, nil
	}
	return m.setStatusLocked(context.WithoutCancel(ctx), session, status)
}

func (m *Manager) Create(ctx context.Context, name string) (domain.Session, error) {
	if err := ctx.Err(); err != nil {
		return domain.Session{}, err
	}
	name, err := normalizeSessionName(name)
	if err != nil {
		return domain.Session{}, domain.ErrInvalidInput
	}

	now := time.Now().UTC()
	session := domain.Session{
		Name:      name,
		Status:    domain.SessionStopped,
		CreatedAt: now,
		UpdatedAt: now,
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.sessions[name]; exists || m.deleting[strings.ToLower(name)] {
		return domain.Session{}, domain.ErrConflict
	}
	m.sessions[name] = session
	if err := m.saveLocked(ctx); err != nil {
		delete(m.sessions, name)
		return domain.Session{}, err
	}
	return session, nil
}

func (m *Manager) Start(ctx context.Context, name string) (domain.Session, error) {
	if err := ctx.Err(); err != nil {
		return domain.Session{}, err
	}

	name, err := normalizeSessionName(name)
	if err != nil {
		return domain.Session{}, domain.ErrInvalidInput
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for {
		session, exists := m.sessions[name]
		if !exists {
			return domain.Session{}, domain.ErrNotFound
		}
		if m.loggingOut[name] || session.Status == domain.SessionStarting || session.Status == domain.SessionWorking {
			return domain.Session{}, domain.ErrConflict
		}
		if m.reconnections[name] == nil {
			return m.connectLocked(ctx, session)
		}
		// The session just failed for good. Let its last attempt release the engine first.
		m.haltReconnectionLocked(name)
	}
}

// ReconnectActive starts bringing back every session that was active and returns without waiting.
// Attempts continue until the session connects, fails for good, is stopped or ctx is canceled.
func (m *Manager) ReconnectActive(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	m.reconnectCtx = ctx
	var failures []error
	for _, session := range m.sortedSessionsLocked() {
		switch session.Status {
		case domain.SessionWorking:
			if _, err := m.setStatusLocked(ctx, session, domain.SessionStarting); err != nil {
				failures = append(failures, fmt.Errorf("mark session %q as starting: %w", session.Name, err))
			}
		case domain.SessionStarting:
		default:
			continue
		}
		m.startReconnectionLocked(session)
	}
	return errors.Join(failures...)
}

// WaitReconnections waits until no session is being brought back.
// While offline that only happens after the ReconnectActive context is canceled.
func (m *Manager) WaitReconnections() {
	m.mu.RLock()
	pending := make([]*reconnection, 0, len(m.reconnections))
	for _, r := range m.reconnections {
		pending = append(pending, r)
	}
	m.mu.RUnlock()
	for _, r := range pending {
		<-r.done
	}
}

func (m *Manager) startReconnectionLocked(session domain.Session) {
	if m.reconnectCtx == nil || m.reconnections[session.Name] != nil {
		return
	}
	ctx, cancel := context.WithCancel(m.reconnectCtx)
	r := &reconnection{cancel: cancel, done: make(chan struct{})}
	m.reconnections[session.Name] = r
	go func() {
		defer close(r.done)
		defer cancel()
		m.reconnect(ctx, session)
		m.mu.Lock()
		delete(m.reconnections, session.Name)
		m.mu.Unlock()
	}()
}

// haltReconnectionLocked cancels the attempts of a session and waits for them to release the engine.
// It unlocks the manager while waiting, so callers must read the session again.
func (m *Manager) haltReconnectionLocked(name string) {
	for r := m.reconnections[name]; r != nil; r = m.reconnections[name] {
		r.cancel()
		m.mu.Unlock()
		<-r.done
		m.mu.Lock()
	}
}

func (m *Manager) reconnect(ctx context.Context, session domain.Session) {
	delay := reconnectMinDelay
	for attempt := 1; ; attempt++ {
		status, err := m.tryConnect(ctx, session)
		if ctx.Err() != nil {
			return
		}
		switch {
		case err == nil:
			if attempt > 1 {
				slog.Info("WhatsApp session reconnected", "session", session.Name, "attempts", attempt)
			}
			m.finishReconnection(ctx, session.Name, status)
			return
		case errors.Is(err, engine.ErrCannotReconnect):
			slog.Warn("WhatsApp session cannot reconnect", "session", session.Name, "error", err)
			m.finishReconnection(ctx, session.Name, domain.SessionFailed)
			return
		case attempt == 1:
			slog.Warn("WhatsApp session is offline, retrying in background", "session", session.Name, "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(2*delay, reconnectMaxDelay)
	}
}

func (m *Manager) tryConnect(ctx context.Context, session domain.Session) (domain.SessionStatus, error) {
	if err := m.engine.Connect(ctx, session); err != nil {
		return "", err
	}
	status, err := m.engine.Status(ctx, session)
	if err == nil && status != domain.SessionStarting && status != domain.SessionWorking {
		err = errors.New("engine did not reach WORKING")
	}
	return status, err
}

// finishReconnection records the outcome unless the attempt was canceled in the meantime.
func (m *Manager) finishReconnection(ctx context.Context, name string, status domain.SessionStatus) {
	if err := m.ApplyEngineStatus(ctx, name, status); err != nil && ctx.Err() == nil {
		slog.Warn("failed to persist reconnected session", "session", name, "error", err)
	}
}

func (m *Manager) ApplyEngineStatus(ctx context.Context, name string, status domain.SessionStatus) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	session, exists := m.sessions[name]
	if !exists {
		return domain.ErrNotFound
	}
	if m.manualStops[name] || m.loggingOut[name] {
		return nil
	}
	if session.Status != status {
		if _, err := m.setStatusLocked(ctx, session, status); err != nil {
			return err
		}
	}
	if r := m.reconnections[name]; r != nil && status == domain.SessionFailed {
		r.cancel()
	}
	return nil
}

func (m *Manager) connectLocked(ctx context.Context, session domain.Session) (domain.Session, error) {
	starting, err := m.setStatusLocked(ctx, session, domain.SessionStarting)
	if err != nil {
		return domain.Session{}, err
	}
	delete(m.manualStops, session.Name)

	// ponytail: global manager lock during connection; use per-session locks in Phase 5.
	// A requested start goes on even if the HTTP caller disconnects.
	if err := m.engine.Connect(context.WithoutCancel(ctx), starting); err != nil {
		failed, persistErr := m.setStatusLocked(context.WithoutCancel(ctx), starting, domain.SessionFailed)
		if persistErr != nil {
			return domain.Session{}, persistErr
		}
		return failed, err
	}

	status, err := m.engine.Status(ctx, starting)
	if err != nil || (status != domain.SessionWorking && status != domain.SessionStarting) {
		failed, persistErr := m.setStatusLocked(context.WithoutCancel(ctx), starting, domain.SessionFailed)
		if persistErr != nil {
			return domain.Session{}, persistErr
		}
		if err != nil {
			return failed, err
		}
		return failed, errors.New("engine did not reach WORKING")
	}
	if status == domain.SessionStarting {
		return starting, nil
	}
	return m.setStatusLocked(context.WithoutCancel(ctx), starting, domain.SessionWorking)
}

func (m *Manager) Stop(ctx context.Context, name string) (domain.Session, error) {
	if err := ctx.Err(); err != nil {
		return domain.Session{}, err
	}

	name, err := normalizeSessionName(name)
	if err != nil {
		return domain.Session{}, domain.ErrInvalidInput
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.haltReconnectionLocked(name)
	session, exists := m.sessions[name]
	if !exists {
		return domain.Session{}, domain.ErrNotFound
	}
	if m.loggingOut[name] {
		return domain.Session{}, domain.ErrConflict
	}
	if m.manualStops[name] {
		return session, nil
	}
	if err := m.engine.Disconnect(ctx, session); err != nil {
		failed, persistErr := m.setStatusLocked(context.WithoutCancel(ctx), session, domain.SessionFailed)
		if persistErr != nil {
			return domain.Session{}, persistErr
		}
		return failed, err
	}
	stopped, err := m.setStatusLocked(context.WithoutCancel(ctx), session, domain.SessionStopped)
	if err == nil {
		// Keep residual engine status from overriding a requested stop until the next start.
		m.manualStops[name] = true
	}
	return stopped, err
}

func (m *Manager) Logout(ctx context.Context, name string) (domain.Session, error) {
	if err := ctx.Err(); err != nil {
		return domain.Session{}, err
	}
	name, err := normalizeSessionName(name)
	if err != nil {
		return domain.Session{}, domain.ErrInvalidInput
	}
	m.mu.Lock()
	session, exists := m.sessions[name]
	if !exists {
		m.mu.Unlock()
		return domain.Session{}, domain.ErrNotFound
	}
	if m.loggingOut[name] {
		m.mu.Unlock()
		return domain.Session{}, domain.ErrConflict
	}
	m.loggingOut[name] = true
	m.haltReconnectionLocked(name)
	session = m.sessions[name]
	m.mu.Unlock()

	err = m.engine.Logout(ctx, session)

	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.loggingOut, name)
	if err != nil {
		// Still linked: a failed logout leaves the session as it was, so keep bringing it back.
		if current := m.sessions[name]; current.Status == domain.SessionStarting {
			m.startReconnectionLocked(current)
		}
		return domain.Session{}, err
	}
	if session.Status != domain.SessionStopped {
		session, err = m.setStatusLocked(context.WithoutCancel(ctx), session, domain.SessionStopped)
	}
	if err == nil {
		m.manualStops[name] = true
	}
	return session, err
}

// BeginSend keeps a message and its webhook associated with the same session until release.
func (m *Manager) BeginSend(session domain.Session) (release func(), err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, exists := m.sessions[session.Name]
	if !exists || !current.CreatedAt.Equal(session.CreatedAt) {
		return nil, domain.ErrNotFound
	}
	if current.Status != domain.SessionWorking || m.deleting[strings.ToLower(session.Name)] {
		return nil, domain.ErrSessionNotWorking
	}
	m.sending[session.Name]++
	return func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.sending[session.Name]--
		if m.sending[session.Name] == 0 {
			delete(m.sending, session.Name)
		}
	}, nil
}

func (m *Manager) Delete(ctx context.Context, name string, purge func(context.Context, string) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	name, err := normalizeSessionName(name)
	if err != nil {
		return domain.ErrInvalidInput
	}
	folded := strings.ToLower(name)
	m.mu.Lock()
	session, exists := m.sessions[name]
	if !exists {
		m.mu.Unlock()
		return domain.ErrNotFound
	}
	if session.Status != domain.SessionStopped || m.loggingOut[name] || m.sending[name] != 0 {
		m.mu.Unlock()
		return domain.ErrConflict
	}
	// Media directories use the session name and can alias on case-insensitive filesystems.
	for other := range m.sessions {
		if other != name && strings.EqualFold(other, name) {
			m.mu.Unlock()
			return fmt.Errorf("%w: session names differ only by case", domain.ErrConflict)
		}
	}
	m.loggingOut[name], m.deleting[folded] = true, true
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.loggingOut, name)
		delete(m.deleting, folded)
		m.mu.Unlock()
	}()

	if err := m.engine.Logout(ctx, session); err != nil {
		return err
	}
	m.mu.Lock()
	m.manualStops[name] = true
	m.mu.Unlock()

	// Once unlinked, finish local cleanup even if the HTTP caller disconnects.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	if err := m.engine.DeleteCredentials(name); err != nil {
		return err
	}
	if err := purge(ctx, name); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, name)
	if err := m.saveLocked(ctx); err != nil {
		m.sessions[name] = session
		return err
	}
	delete(m.manualStops, name)
	return nil
}

func (m *Manager) setStatusLocked(ctx context.Context, session domain.Session, status domain.SessionStatus) (domain.Session, error) {
	previous := session
	session.Status = status
	session.UpdatedAt = time.Now().UTC()
	m.sessions[session.Name] = session
	if err := m.saveLocked(ctx); err != nil {
		m.sessions[session.Name] = previous
		return domain.Session{}, err
	}
	if m.eventHandler != nil {
		m.eventHandler(domain.SessionStatusEvent(session))
	}
	return session, nil
}

func (m *Manager) saveLocked(ctx context.Context) error {
	if m.store == nil {
		return nil
	}
	// ponytail: full-file rewrite under the manager lock; split per-session when throughput matters.
	return m.store.Save(ctx, m.sortedSessionsLocked())
}

func (m *Manager) sortedSessionsLocked() []domain.Session {
	sessions := make([]domain.Session, 0, len(m.sessions))
	for _, session := range m.sessions {
		sessions = append(sessions, session)
	}
	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].Name < sessions[j].Name
	})
	return sessions
}

func normalizeSessionName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 64 {
		return "", domain.ErrInvalidInput
	}
	for _, char := range name {
		if (char < 'a' || char > 'z') && (char < 'A' || char > 'Z') && (char < '0' || char > '9') && char != '_' && char != '-' {
			return "", domain.ErrInvalidInput
		}
	}
	return name, nil
}
