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

// How often the linked active sessions are checked, and how long after it was last seen working
// the manager takes a session over. The limit is just under three checks, so an offline session
// gets at least a minute to come back on its own. Variables so tests can shorten them.
var WatchInterval, StuckLimit = 30 * time.Second, 85 * time.Second

// reconnection is the background work that brings back one session active before a restart.
type reconnection struct {
	cancel context.CancelFunc
	done   chan struct{}
}

type Manager struct {
	mu           sync.RWMutex
	sessions     map[string]domain.Session
	manualStops  map[string]bool
	changing     map[string]chan struct{} // closed when a manual start or stop finishes
	reports      map[string]uint64        // includes events that repeat the current status
	loggingOut   map[string]bool
	deleting     map[string]bool
	sending      map[string]int
	store        *storage.FileSessionStore
	engine       engine.Engine
	eventHandler domain.EventHandler

	reconnectCtx  context.Context
	reconnections map[string]*reconnection
	watched       chan struct{} // closed when the watcher ends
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
		engine: eng, reconnections: make(map[string]*reconnection), changing: make(map[string]chan struct{}),
		reports: make(map[string]uint64),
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

func (m *Manager) skipStatusLocked(name string) bool {
	return m.manualStops[name] || m.loggingOut[name] || m.changing[name] != nil || m.reconnections[name] != nil
}

// Restore the lock before the caller's deferred cleanup, even if the engine panics.
func (m *Manager) unlocked(call func()) {
	m.mu.Unlock()
	defer m.mu.Lock()
	call()
}

func (m *Manager) statusLocked(ctx context.Context, session domain.Session) (domain.SessionStatus, error) {
	before := m.reports[session.Name]
	var status domain.SessionStatus
	var err error
	m.unlocked(func() { status, err = m.engine.Status(ctx, session) })
	if m.reports[session.Name] != before {
		return m.sessions[session.Name].Status, nil
	}
	return status, err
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
	if m.skipStatusLocked(name) || session.Status == domain.SessionFailed {
		return session, nil
	}
	status, err := m.statusLocked(ctx, session)
	current, exists := m.sessions[name]
	if !exists || current.CreatedAt != session.CreatedAt {
		return domain.Session{}, domain.ErrNotFound
	}
	if current != session || m.skipStatusLocked(name) {
		return current, nil
	}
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
		if m.loggingOut[name] || m.changing[name] != nil || session.Status == domain.SessionStarting || session.Status == domain.SessionWorking {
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
	if m.watched == nil {
		m.watched = make(chan struct{})
		go m.watch(ctx, m.watched)
	}
	var failures []error
	for _, session := range m.sortedSessionsLocked() {
		if m.skipStatusLocked(session.Name) {
			continue
		}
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
	ctx, watched := m.reconnectCtx, m.watched
	m.mu.RUnlock()
	// The watcher uses the engine and starts attempts, so it has to end first.
	if ctx != nil && ctx.Err() != nil {
		<-watched
	}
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

// watch brings the saved status of the linked active sessions back to the truth. A status report
// can be lost or arrive out of order, and whatsmeow can give up without reporting.
func (m *Manager) watch(ctx context.Context, done chan<- struct{}) {
	defer close(done)
	ticker := time.NewTicker(WatchInterval)
	// fine holds, for each linked session, the last check that did not find it offline.
	fine := make(map[string]time.Time)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		sessions, _ := m.List(ctx)
		for _, session := range sessions {
			m.check(ctx, session, fine)
		}
	}
}

// check asks the engine without holding the manager, which must not wait for a busy client.
func (m *Manager) check(ctx context.Context, seen domain.Session, fine map[string]time.Time) {
	name := seen.Name
	if seen.Status != domain.SessionWorking && seen.Status != domain.SessionStarting || !m.engine.Linked(name) {
		// A session linked again later, such as by a new pairing, gets the whole limit.
		delete(fine, name)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sessions[name] != seen || m.skipStatusLocked(name) {
		return
	}
	status, err := m.statusLocked(ctx, seen)
	// Nobody stopped the session, so STOPPED is never saved here.
	if err != nil || status == domain.SessionStopped {
		return
	}
	// The answer is stale if the session changed while the engine was asked.
	if ctx.Err() != nil || m.sessions[name] != seen || m.skipStatusLocked(name) {
		return
	}
	if status == domain.SessionWorking || fine[name].IsZero() {
		fine[name] = time.Now()
	}
	if status != seen.Status {
		if _, err := m.setStatusLocked(ctx, seen, status); err != nil {
			slog.Warn("failed to persist engine status", "session", name, "error", err)
		}
	} else if status == domain.SessionStarting && time.Since(fine[name]) >= StuckLimit {
		m.startReconnectionLocked(seen)
		// The limit counts again after the attempt.
		delete(fine, name)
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
		err := m.reconnectOnce(ctx, session)
		switch {
		case errors.Is(err, engine.ErrCannotReconnect):
			// Recording FAILED also cancels this attempt.
			slog.Warn("WhatsApp session cannot reconnect", "session", session.Name, "error", err)
			return
		case ctx.Err() != nil:
			return
		case err == nil:
			if attempt > 1 {
				slog.Info("WhatsApp session reconnected", "session", session.Name, "attempts", attempt)
			}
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

func (m *Manager) reconnectOnce(ctx context.Context, session domain.Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	status, err := m.tryConnectLocked(ctx, session)
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case err == nil:
		m.finishReconnectionLocked(ctx, session.Name, status)
	case errors.Is(err, engine.ErrCannotReconnect):
		m.finishReconnectionLocked(ctx, session.Name, domain.SessionFailed)
	default:
		// Save STARTING before asking again so a late login or refusal wins.
		m.finishReconnectionLocked(ctx, session.Name, domain.SessionStarting)
		now, queryErr := m.statusLocked(ctx, session)
		if queryErr == nil && (now == domain.SessionWorking || now == domain.SessionFailed) {
			m.finishReconnectionLocked(ctx, session.Name, now)
			return nil
		}
	}
	return err
}

func (m *Manager) tryConnectLocked(ctx context.Context, session domain.Session) (domain.SessionStatus, error) {
	var err error
	m.unlocked(func() { err = m.engine.Connect(ctx, session) })
	if err != nil {
		return "", err
	}
	status, err := m.statusLocked(ctx, session)
	if err == nil && status != domain.SessionStarting && status != domain.SessionWorking {
		err = errors.New("engine did not reach WORKING")
	}
	return status, err
}

func (m *Manager) finishReconnectionLocked(ctx context.Context, name string, status domain.SessionStatus) {
	if err := m.applyEngineStatusLocked(ctx, name, status); err != nil && ctx.Err() == nil {
		slog.Warn("failed to persist reconnected session", "session", name, "error", err)
	}
}

func (m *Manager) ApplyEngineStatus(ctx context.Context, name string, status domain.SessionStatus) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.applyEngineStatusLocked(ctx, name, status)
}

func (m *Manager) applyEngineStatusLocked(ctx context.Context, name string, status domain.SessionStatus) error {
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
	m.reports[name]++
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

// Reserve just this session while the engine runs without the manager lock.
func (m *Manager) beginChangeLocked(name string) func() {
	done := make(chan struct{})
	m.changing[name] = done
	return func() {
		delete(m.changing, name)
		close(done)
	}
}

func (m *Manager) waitChangeLocked(ctx context.Context, name string) error {
	created := m.sessions[name].CreatedAt
	for done := m.changing[name]; done != nil; done = m.changing[name] {
		m.mu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
		}
		m.mu.Lock()
		if err := ctx.Err(); err != nil {
			return err
		}
		if m.sessions[name].CreatedAt != created {
			return domain.ErrNotFound
		}
	}
	return nil
}

func (m *Manager) connectLocked(ctx context.Context, session domain.Session) (domain.Session, error) {
	starting, err := m.setStatusLocked(ctx, session, domain.SessionStarting)
	if err != nil {
		return domain.Session{}, err
	}
	delete(m.manualStops, session.Name)

	// A requested start goes on even if the HTTP caller disconnects.
	defer m.beginChangeLocked(session.Name)()
	ctx = context.WithoutCancel(ctx)
	status, err := m.tryConnectLocked(ctx, starting)
	if current := m.sessions[session.Name]; current != starting {
		// The engine already reported a newer state while the call was in flight.
		if err == nil && current.Status != domain.SessionStarting && current.Status != domain.SessionWorking {
			err = errors.New("engine did not reach WORKING")
		}
		return current, err
	}
	if err != nil {
		failed, persistErr := m.setStatusLocked(ctx, starting, domain.SessionFailed)
		if persistErr != nil {
			return domain.Session{}, persistErr
		}
		return failed, err
	}
	if status == domain.SessionStarting {
		return starting, nil
	}
	return m.setStatusLocked(ctx, starting, domain.SessionWorking)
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

	if err := m.waitChangeLocked(ctx, name); err != nil {
		return domain.Session{}, err
	}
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
	defer m.beginChangeLocked(name)()
	m.haltReconnectionLocked(name)
	session = m.sessions[name]
	m.unlocked(func() { err = m.engine.Disconnect(ctx, session) })
	session = m.sessions[name]
	if err != nil {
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
	if err := m.waitChangeLocked(ctx, name); err != nil {
		m.mu.Unlock()
		return domain.Session{}, err
	}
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
	return m.BeginSendAt(session, "")
}

// BeginSendAt checks the displayed session version under the same lock as the send reservation.
func (m *Manager) BeginSendAt(session domain.Session, version string) (release func(), err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, exists := m.sessions[session.Name]
	if version != "" && (!exists || !current.CreatedAt.Equal(session.CreatedAt) || current.UpdatedAt.Format(time.RFC3339Nano) != version) {
		return nil, domain.ErrPrecondition
	}
	if !exists || !current.CreatedAt.Equal(session.CreatedAt) {
		return nil, domain.ErrNotFound
	}
	if current.Status != domain.SessionWorking || m.changing[session.Name] != nil || m.deleting[strings.ToLower(session.Name)] {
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
	if session.Status != domain.SessionStopped || m.loggingOut[name] || m.changing[name] != nil || m.sending[name] != 0 {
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
	delete(m.reports, name)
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
