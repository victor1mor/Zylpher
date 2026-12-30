package session

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
	"github.com/victor1mor/Zylpher/internal/storage"
)

func TestManagerCreateListStartStop(t *testing.T) {
	ctx := context.Background()
	manager := NewManager()

	created, err := manager.Create(ctx, "default")
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if created.Status != domain.SessionStopped {
		t.Fatalf("created status = %s, want %s", created.Status, domain.SessionStopped)
	}

	got, err := manager.Get(ctx, "default")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if got.Name != "default" {
		t.Fatalf("got name = %s, want default", got.Name)
	}

	started, err := manager.Start(ctx, "default")
	if err != nil {
		t.Fatalf("Start returned error: %v", err)
	}
	if started.Status != domain.SessionWorking {
		t.Fatalf("started status = %s, want %s", started.Status, domain.SessionWorking)
	}

	stopped, err := manager.Stop(ctx, "default")
	if err != nil {
		t.Fatalf("Stop returned error: %v", err)
	}
	if stopped.Status != domain.SessionStopped {
		t.Fatalf("stopped status = %s, want %s", stopped.Status, domain.SessionStopped)
	}

	sessions, err := manager.List(ctx)
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if len(sessions) != 1 || sessions[0].Name != "default" {
		t.Fatalf("sessions = %#v, want default", sessions)
	}
}

func TestManagerCreateRejectsDuplicateAndBlankName(t *testing.T) {
	ctx := context.Background()
	manager := NewManager()

	if _, err := manager.Create(ctx, " "); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("blank Create error = %v, want %v", err, domain.ErrInvalidInput)
	}
	if _, err := manager.Create(ctx, "default"); err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if _, err := manager.Create(ctx, "default"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("duplicate Create error = %v, want %v", err, domain.ErrConflict)
	}
}

func TestManagerStartMissingSession(t *testing.T) {
	_, err := NewManager().Start(context.Background(), "missing")
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Start error = %v, want %v", err, domain.ErrNotFound)
	}
}

func TestManagerRespectsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := NewManager().Create(ctx, "default")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Create error = %v, want %v", err, context.Canceled)
	}
}

func TestManagerConcurrentCreate(t *testing.T) {
	ctx := context.Background()
	manager := NewManager()
	var wg sync.WaitGroup

	for i := range 50 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, err := manager.Create(ctx, "session-"+strconv.Itoa(i)); err != nil {
				t.Errorf("Create(%d) returned error: %v", i, err)
			}
		}(i)
	}
	wg.Wait()

	sessions, err := manager.List(ctx)
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if len(sessions) != 50 {
		t.Fatalf("len(sessions) = %d, want 50", len(sessions))
	}
}

func TestManagerPersistsSessions(t *testing.T) {
	ctx := context.Background()
	store := storage.NewFileSessionStore(filepath.Join(t.TempDir(), "sessions.json"))

	manager, err := NewManagerWithStore(ctx, store)
	if err != nil {
		t.Fatalf("NewManagerWithStore returned error: %v", err)
	}
	if _, err := manager.Create(ctx, "default"); err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if _, err := manager.Start(ctx, "default"); err != nil {
		t.Fatalf("Start returned error: %v", err)
	}

	reloaded, err := NewManagerWithStore(ctx, store)
	if err != nil {
		t.Fatalf("reload returned error: %v", err)
	}
	session, err := reloaded.Get(ctx, "default")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if session.Status != domain.SessionWorking {
		t.Fatalf("status = %s, want %s", session.Status, domain.SessionWorking)
	}
}

func TestManagerReconnectsOnlyPersistedActiveSessions(t *testing.T) {
	ctx := context.Background()
	store := storage.NewFileSessionStore(filepath.Join(t.TempDir(), "sessions.json"))
	if err := store.Save(ctx, []domain.Session{
		{Name: "active", Status: domain.SessionWorking},
		{Name: "stopped", Status: domain.SessionStopped},
	}); err != nil {
		t.Fatal(err)
	}
	fake := engine.NewFake()
	manager, err := NewManagerWithStoreAndEngine(ctx, store, fake)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.ReconnectActive(ctx); err != nil {
		t.Fatal(err)
	}
	manager.WaitReconnections()
	if status, _ := fake.Status(ctx, domain.Session{Name: "active"}); status != domain.SessionWorking {
		t.Fatalf("active status = %s", status)
	}
	if status, _ := fake.Status(ctx, domain.Session{Name: "stopped"}); status != domain.SessionStopped {
		t.Fatalf("stopped status = %s", status)
	}
}

func TestManagerReconnectsActiveSessionsConcurrently(t *testing.T) {
	ctx := context.Background()
	store := storage.NewFileSessionStore(filepath.Join(t.TempDir(), "sessions.json"))
	if err := store.Save(ctx, []domain.Session{
		{Name: "first", Status: domain.SessionWorking},
		{Name: "second", Status: domain.SessionWorking},
	}); err != nil {
		t.Fatal(err)
	}
	eng := &parallelReconnectEngine{
		Fake:    engine.NewFake(),
		started: make(chan struct{}, 2),
		release: make(chan struct{}),
	}
	manager, err := NewManagerWithStoreAndEngine(ctx, store, eng)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- manager.ReconnectActive(ctx) }()

	for range 2 {
		select {
		case <-eng.started:
		case <-time.After(time.Second):
			close(eng.release)
			t.Fatal("active sessions were reconnected serially")
		}
	}
	close(eng.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	manager.WaitReconnections()
}

type slowEngine struct {
	*engine.Fake
	block            string
	entered, release chan struct{}
}

func (e *slowEngine) wait(name, operation string) {
	if name == "slow" && operation == e.block {
		if e.entered == nil {
			panic("engine panic")
		}
		close(e.entered)
		<-e.release
	}
}

func (e *slowEngine) Connect(ctx context.Context, s domain.Session) error {
	e.wait(s.Name, "connect")
	return e.Fake.Connect(ctx, s)
}

func (e *slowEngine) Status(ctx context.Context, s domain.Session) (domain.SessionStatus, error) {
	status, err := e.Fake.Status(ctx, s)
	e.wait(s.Name, "status")
	return status, err
}

func (e *slowEngine) Disconnect(ctx context.Context, s domain.Session) error {
	e.wait(s.Name, "disconnect")
	return e.Fake.Disconnect(ctx, s)
}

func TestManagerIsolatesSlowSession(t *testing.T) {
	for _, op := range []string{"connect", "status", "disconnect"} {
		t.Run(op, func(t *testing.T) {
			ctx := t.Context()
			eng := &slowEngine{Fake: engine.NewFake(), entered: make(chan struct{}), release: make(chan struct{})}
			m := NewManagerWithEngine(eng)
			for _, name := range []string{"slow", "other"} {
				if _, err := m.Create(ctx, name); err != nil {
					t.Fatal(err)
				}
			}
			run := m.Start
			if op != "connect" {
				if _, err := m.Start(ctx, "slow"); err != nil {
					t.Fatal(err)
				}
				run = m.Refresh
				if op == "disconnect" {
					run = m.Stop
				}
			}
			eng.block = op
			done := make(chan error, 1)
			go func() { _, err := run(ctx, "slow"); done <- err }()
			select {
			case <-eng.entered:
			case err := <-done:
				t.Fatalf("engine not called: %v", err)
			case <-time.After(time.Second):
				t.Fatal("engine not reached")
			}
			ready := make(chan struct{})
			go func() {
				defer close(ready)
				if list, err := m.List(ctx); err != nil || len(list) != 2 {
					t.Errorf("List = %v, %v", list, err)
				}
				if s, err := m.Get(ctx, "other"); err != nil || s.Status != domain.SessionStopped {
					t.Errorf("Get = %v, %v", s, err)
				}
				if s, err := m.Start(ctx, "other"); err != nil || s.Status != domain.SessionWorking {
					t.Errorf("Start = %v, %v", s, err)
				}
				if s, err := m.Refresh(ctx, "other"); err != nil || s.Status != domain.SessionWorking {
					t.Errorf("Refresh = %v, %v", s, err)
				}
			}()
			select {
			case <-ready:
			case <-time.After(time.Second):
				t.Error("slow session blocked another session for a second")
			}
			close(eng.release)
			<-ready
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestManagerRequestsDuringStart(t *testing.T) {
	for _, action := range []string{"stop", "logout"} {
		t.Run(action, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx := t.Context()
				eng := &slowEngine{Fake: engine.NewFake(), block: "connect", entered: make(chan struct{}), release: make(chan struct{})}
				m := NewManagerWithEngine(eng)
				if _, err := m.Create(ctx, "slow"); err != nil {
					t.Fatal(err)
				}
				started := make(chan error, 1)
				go func() { _, err := m.Start(ctx, "slow"); started <- err }()
				<-eng.entered
				if _, err := m.Start(ctx, "slow"); !errors.Is(err, domain.ErrConflict) {
					t.Errorf("second Start = %v", err)
				}
				if err := m.Delete(ctx, "slow", nil); !errors.Is(err, domain.ErrConflict) {
					t.Errorf("Delete = %v", err)
				}
				if s, err := m.Refresh(ctx, "slow"); err != nil || s.Status != domain.SessionStarting {
					t.Errorf("Refresh = %v, %v", s, err)
				}
				leave := m.Stop
				if action == "logout" {
					leave = m.Logout
				}
				done := make(chan error, 1)
				go func() { _, err := leave(ctx, "slow"); done <- err }()
				synctest.Wait()
				if len(done) != 0 {
					t.Error("operation overtook the pending start")
				}
				close(eng.release)
				if err := <-started; err != nil {
					t.Fatal(err)
				}
				if err := <-done; err != nil {
					t.Fatal(err)
				}
				if s, err := m.Get(ctx, "slow"); err != nil || s.Status != domain.SessionStopped {
					t.Fatalf("final session = %v, %v", s, err)
				}
			})
		})
	}
}

func TestManagerDiscardsLateStatus(t *testing.T) {
	for _, tc := range []struct {
		op     string
		report domain.SessionStatus
	}{
		{"start", domain.SessionFailed},
		{"refresh", domain.SessionFailed},
		{"start", domain.SessionStarting},
		{"refresh", domain.SessionWorking},
	} {
		t.Run(tc.op+"/"+string(tc.report), func(t *testing.T) {
			ctx := t.Context()
			eng := &slowEngine{Fake: engine.NewFake(), entered: make(chan struct{}), release: make(chan struct{})}
			m := NewManagerWithEngine(eng)
			if _, err := m.Create(ctx, "slow"); err != nil {
				t.Fatal(err)
			}
			run := m.Start
			if tc.op == "refresh" {
				if _, err := m.Start(ctx, "slow"); err != nil {
					t.Fatal(err)
				}
				if err := eng.Fake.Disconnect(ctx, domain.Session{Name: "slow"}); err != nil {
					t.Fatal(err)
				}
				run = m.Refresh
			}
			eng.block = "status"
			done := make(chan error, 1)
			go func() { _, err := run(ctx, "slow"); done <- err }()
			<-eng.entered
			if err := m.ApplyEngineStatus(ctx, "slow", tc.report); err != nil {
				t.Error(err)
			}
			close(eng.release)
			if err := <-done; (err != nil) != (tc.op == "start" && tc.report == domain.SessionFailed) {
				t.Errorf("%s error = %v", tc.op, err)
			}
			if s, err := m.Get(ctx, "slow"); err != nil || s.Status != tc.report {
				t.Fatalf("late answer replaced %s: %v, %v", tc.report, s, err)
			}
		})
	}
}

func TestManagerUnlocksAfterEnginePanic(t *testing.T) {
	for _, op := range []string{"connect", "status", "disconnect", "start-status"} {
		t.Run(op, func(t *testing.T) {
			ctx := t.Context()
			eng := &slowEngine{Fake: engine.NewFake(), block: op}
			m := NewManagerWithEngine(eng)
			if _, err := m.Create(ctx, "slow"); err != nil {
				t.Fatal(err)
			}
			call := m.Start
			switch op {
			case "status":
				call = m.Refresh
			case "disconnect":
				call = m.Stop
			case "start-status":
				eng.block = "status"
			}
			defer func() {
				if got := recover(); got != "engine panic" {
					t.Fatalf("unexpected panic: %v", got)
				}
				if _, err := m.Get(ctx, "slow"); err != nil || m.changing["slow"] != nil {
					t.Fatalf("session still locked: %v", err)
				}
			}()
			call(ctx, "slow")
		})
	}
}

type parallelReconnectEngine struct {
	*engine.Fake
	started chan struct{}
	release chan struct{}
}

func (e *parallelReconnectEngine) Connect(ctx context.Context, session domain.Session) error {
	e.started <- struct{}{}
	select {
	case <-e.release:
		return e.Fake.Connect(ctx, session)
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestManagerAppliesEngineStatus(t *testing.T) {
	manager := NewManager()
	if _, err := manager.Create(context.Background(), "default"); err != nil {
		t.Fatal(err)
	}
	if err := manager.ApplyEngineStatus(context.Background(), "default", domain.SessionFailed); err != nil {
		t.Fatal(err)
	}
	session, err := manager.Get(context.Background(), "default")
	if err != nil || session.Status != domain.SessionFailed {
		t.Fatalf("session = %#v, error = %v", session, err)
	}
}

func TestManagerRejectsConcurrentStarts(t *testing.T) {
	ctx := context.Background()
	manager := NewManager()
	if _, err := manager.Create(ctx, "default"); err != nil {
		t.Fatal(err)
	}

	var successes, conflicts int
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := manager.Start(ctx, "default")
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				successes++
			} else if errors.Is(err, domain.ErrConflict) {
				conflicts++
			} else {
				t.Errorf("Start returned error: %v", err)
			}
		}()
	}
	wg.Wait()

	if successes != 1 || conflicts != 19 {
		t.Fatalf("successes = %d, conflicts = %d", successes, conflicts)
	}
}

func TestManagerMarksFailedWhenEngineCannotConnect(t *testing.T) {
	manager := NewManagerWithEngine(failingEngine{})
	if _, err := manager.Create(context.Background(), "default"); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Start(context.Background(), "default"); err == nil {
		t.Fatal("Start succeeded")
	}

	session, err := manager.Get(context.Background(), "default")
	if err != nil || session.Status != domain.SessionFailed {
		t.Fatalf("session = %#v, err = %v", session, err)
	}
}

func TestManagerEmitsSessionStatus(t *testing.T) {
	manager := NewManager()
	events := make(chan domain.WebhookEvent, 3)
	manager.SetEventHandler(func(event domain.WebhookEvent) { events <- event })
	if _, err := manager.Create(context.Background(), "default"); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Start(context.Background(), "default"); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Stop(context.Background(), "default"); err != nil {
		t.Fatal(err)
	}

	for _, status := range []domain.SessionStatus{domain.SessionStarting, domain.SessionWorking, domain.SessionStopped} {
		event := <-events
		session, ok := event.Payload.(domain.Session)
		if !ok || event.Event != "session.status" || session.Status != status {
			t.Fatalf("event = %#v, want status %s", event, status)
		}
	}
}

type failingEngine struct{}

func (failingEngine) Logout(context.Context, domain.Session) error {
	return domain.ErrLogoutFailed
}

func (failingEngine) DeleteCredentials(string) error { return nil }

func (failingEngine) Connect(context.Context, domain.Session) error {
	return errors.New("connection failed")
}

func (failingEngine) Disconnect(context.Context, domain.Session) error {
	return nil
}

func (failingEngine) Linked(string) bool { return false }

func (failingEngine) Status(context.Context, domain.Session) (domain.SessionStatus, error) {
	return domain.SessionStopped, nil
}

func (failingEngine) QRCode(context.Context, domain.Session) (string, bool, error) {
	return "", false, nil
}

func (failingEngine) SendText(context.Context, domain.Session, domain.TextMessageRequest) (domain.MessageResult, error) {
	return domain.MessageResult{}, nil
}

func (failingEngine) SendAlbum(context.Context, domain.Session, string, []domain.MediaMessageRequest) (domain.AlbumResult, error) {
	return domain.AlbumResult{}, nil
}

func (failingEngine) SendMedia(context.Context, domain.Session, domain.MediaMessageRequest) (domain.MessageResult, error) {
	return domain.MessageResult{}, nil
}

func (failingEngine) ListGroups(context.Context, domain.Session) ([]domain.Group, error) {
	return nil, nil
}

func (failingEngine) GetGroup(context.Context, domain.Session, string) (domain.GroupDetails, error) {
	return domain.GroupDetails{}, domain.ErrGroupNotFound
}

func (failingEngine) GetGroupInviteLink(context.Context, domain.Session, string) (string, error) {
	return "", domain.ErrGroupNotFound
}

func (failingEngine) RevokeGroupInviteLink(context.Context, domain.Session, string) (string, error) {
	return "", domain.ErrGroupNotFound
}

func (failingEngine) ListGroupParticipants(context.Context, domain.Session, string) ([]domain.GroupParticipant, error) {
	return nil, domain.ErrGroupNotFound
}

func (failingEngine) SetGroupAdmin(context.Context, domain.Session, string, string, bool) error {
	return domain.ErrRemoteFailure
}

func (failingEngine) AddGroupParticipant(context.Context, domain.Session, string, string) (domain.GroupParticipantAddResult, error) {
	return domain.GroupParticipantAddResult{}, domain.ErrRemoteFailure
}

func (failingEngine) RemoveGroupParticipant(context.Context, domain.Session, string, string) error {
	return domain.ErrRemoteFailure
}

func (failingEngine) CreateGroup(context.Context, domain.Session, domain.CreateGroupRequest) (domain.CreatedGroup, error) {
	return domain.CreatedGroup{}, domain.ErrRemoteFailure
}

func (failingEngine) ListContacts(context.Context, domain.Session) ([]domain.Contact, error) {
	return nil, nil
}

func (failingEngine) ListChats(context.Context, domain.Session) ([]domain.Chat, error) {
	return nil, nil
}

func (failingEngine) ListStatuses(context.Context, domain.Session) ([]domain.StatusUpdate, error) {
	return nil, nil
}

func (failingEngine) GetStatusAudience(context.Context, domain.Session) (domain.StatusAudience, error) {
	return domain.StatusAudience{}, domain.ErrRemoteFailure
}

func (failingEngine) InteractWithStatus(context.Context, domain.Session, domain.StatusAction) error {
	return domain.ErrRemoteFailure
}

func (failingEngine) PollTally(context.Context, domain.Session, string, string, *int64) (domain.PollTally, error) {
	return domain.PollTally{}, domain.ErrHistoryDisabled
}

func (failingEngine) ListTextHistory(context.Context, domain.Session, string, domain.TextHistoryPeriod, *domain.TextHistoryPosition) ([]domain.ReceivedText, *domain.TextHistoryPosition, error) {
	return nil, nil, domain.ErrHistoryDisabled
}

func (failingEngine) CheckNumber(context.Context, domain.Session, string) (bool, error) {
	return false, nil
}

func (failingEngine) ChangeChat(context.Context, domain.Session, domain.ChatChange) error {
	return domain.ErrRemoteFailure
}

func (failingEngine) MarkRead(context.Context, domain.Session, string, string, string) error {
	return nil
}

func (failingEngine) SendChatPresence(context.Context, domain.Session, string, string) error {
	return nil
}

func (failingEngine) SetDisappearingTimer(context.Context, domain.Session, string, uint32) error {
	return nil
}

func (failingEngine) SetChatArchived(context.Context, domain.Session, string, bool) error {
	return nil
}

func (failingEngine) EditText(context.Context, domain.Session, string, string, string) error {
	return nil
}

func (failingEngine) RevokeMessage(context.Context, domain.Session, string, string) error {
	return nil
}

func (failingEngine) SendReaction(context.Context, domain.Session, domain.ReactionRequest) error {
	return nil
}

func (failingEngine) SendFormatted(context.Context, domain.Session, domain.FormattedMessageRequest) (domain.MessageResult, error) {
	return domain.MessageResult{}, nil
}
