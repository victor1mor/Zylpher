package engine

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types/events"

	"github.com/victor1mor/Zylpher/internal/domain"
)

// The send waits for the client to log in again and repeats the same message. The client only
// wakes it after the "connected" handlers return, so they must not wait for the send.
//
// go.mau.fi/util has a data race when two goroutines wait for the client at once: exsync.Event
// writes a field under its read lock. So the test dials in place of the automatic reconnection,
// and drops only after the privacy token the send asks for on the side has been answered.
func TestSendSurvivesDrop(t *testing.T) {
	for name, offline := range map[string]bool{"back at once": false, "first dial fails": true} {
		t.Run(name, func(t *testing.T) {
			server := newFakeServer(t)
			w := server.newWhatsApp(t)
			w.client.EnableAutoReconnect = false
			if err := w.Connect(t.Context(), domain.Session{Name: "default"}); err != nil {
				t.Fatal(err)
			}
			server.set(func(s *fakeServer) { s.unanswered = 1 })
			send := func() error {
				_, err := w.SendText(t.Context(), domain.Session{Name: "default"}, domain.TextMessageRequest{To: "300000000000@lid", Text: "oi"})
				return err
			}
			sent := make(chan error, 1)
			go func() { sent <- send() }()
			waitUntil(t, "the message and its privacy token reach the server", func() bool {
				server.mu.Lock()
				defer server.mu.Unlock()
				return len(server.received) == 1 && server.tokens == 1
			})
			start := time.Now()
			server.drop("")
			waitUntil(t, "the client notices the drop", func() bool { return !w.client.IsConnected() })
			// Dialing at once can replace the socket before the client reports that it dropped.
			time.Sleep(200 * time.Millisecond)
			if offline {
				server.SetRefuse(true)
				if err := w.client.Connect(); err == nil {
					t.Fatal("the dial did not fail")
				}
				time.Sleep(500 * time.Millisecond)
				server.SetRefuse(false)
			}
			if err := w.client.Connect(); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-sent:
				if err != nil || time.Since(start) >= 5*time.Second {
					t.Fatalf("SendText = %v after %s, want success in under 5s", err, time.Since(start))
				}
			case <-time.After(15 * time.Second):
				t.Fatal("SendText did not return")
			}
			if got := server.messages(); len(got) != 2 || got[0] != got[1] {
				t.Fatalf("messages at the server = %v, want the same one twice", got)
			}
			// A "disconnected" handler that waited for the send would run only now, after the login.
			time.Sleep(200 * time.Millisecond)
			if status, err := w.Status(t.Context(), domain.Session{}); err != nil || status != domain.SessionWorking {
				t.Fatalf("status after the send = %s, %v, want %s", status, err, domain.SessionWorking)
			}
			if err := send(); err != nil {
				t.Fatalf("next SendText: %v", err)
			}
		})
	}
}

// A login whose two questions are slow outlives the attempt. The next one waits for it.
func TestConnectWaitsForAnAcceptedLogin(t *testing.T) {
	// hold leaves every question unanswered until the returned function is called.
	hold := func(server *fakeServer) (answer func()) {
		answers := make(chan struct{})
		server.set(func(s *fakeServer) { s.answers = answers })
		return func() { close(answers) }
	}
	// attempt gives up after a second, with the login accepted and not yet announced.
	attempt := func(t *testing.T, w *WhatsApp) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if err := w.Connect(ctx, domain.Session{Name: "default"}); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Connect with unanswered questions = %v, want %v", err, context.DeadlineExceeded)
		}
	}
	next := func(t *testing.T, server *fakeServer, w *WhatsApp, answer func(), dials int) {
		t.Helper()
		time.AfterFunc(500*time.Millisecond, answer)
		if err := w.Connect(t.Context(), domain.Session{Name: "default"}); err != nil {
			t.Fatalf("next Connect: %v", err)
		}
		status, err := w.Status(t.Context(), domain.Session{})
		if err != nil || status != domain.SessionWorking || server.dialed() != dials {
			t.Fatalf("status = %s, %v, dials = %d, want %s and %d", status, err, server.dialed(), domain.SessionWorking, dials)
		}
	}
	t.Run("first login", func(t *testing.T) {
		server := newFakeServer(t)
		answer := hold(server)
		w := server.newWhatsApp(t)
		attempt(t, w)
		next(t, server, w, answer, 1)
	})
	t.Run("after a drop", func(t *testing.T) {
		server := newFakeServer(t)
		w := server.connect(t)
		answer := hold(server)
		server.drop("")
		waitUntil(t, "whatsmeow logs in again by itself", func() bool {
			return server.dialed() == 2 && !w.dropped.Load() && w.client.IsLoggedIn()
		})
		next(t, server, w, answer, 2)
	})
}

// What a previous attempt heard does not confirm the next login.
func TestConnectForgetsAnEarlierLogin(t *testing.T) {
	server := newFakeServer(t)
	server.SetMute(true)
	w := server.newWhatsApp(t)
	w.logged <- struct{}{}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := w.Connect(ctx, domain.Session{Name: "default"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Connect with an unanswered login = %v, want %v", err, context.DeadlineExceeded)
	}
}

// The login of a connection that is being replaced does not count for the dial that replaces it.
func TestReplacedLoginDoesNotCount(t *testing.T) {
	server := newFakeServer(t)
	w := server.connect(t)
	w.mu.Lock()
	cancel := w.cancelSocket
	w.cancelSocket = nil // a connection that belongs to no attempt is replaced
	w.mu.Unlock()
	defer cancel()
	server.SetSilent(true)
	ctx, stop := context.WithTimeout(t.Context(), 2*time.Second)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- w.Connect(ctx, domain.Session{Name: "default"}) }()
	waitUntil(t, "the new dial", func() bool { return server.dialed() == 2 })
	if status, err := w.Status(t.Context(), domain.Session{}); err != nil || status == domain.SessionWorking {
		t.Fatalf("status = %s, %v during the new dial", status, err)
	}
	stop()
	<-done
}

// The login can arrive before the new socket is kept, right after a stop.
func TestLoginRightAfterStopCounts(t *testing.T) {
	w := newFakeServer(t).connect(t)
	if err := w.Disconnect(t.Context(), domain.Session{}); err != nil {
		t.Fatal(err)
	}
	w.endSocket()
	cancel, err := w.openSocket(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()
	waitUntil(t, "the login counts", func() bool {
		status, _ := w.Status(t.Context(), domain.Session{})
		return status == domain.SessionWorking
	})
}

// "Connected" can be handled after a stop already gave the socket up.
func TestConnectedAfterStopIsNotWorking(t *testing.T) {
	w := newFakeServer(t).connect(t)
	reports := make(chan domain.SessionStatus, 10)
	// Connect can return while its first report is still queued. Keep it
	// from legitimately reporting WORKING between installing the listener
	// and releasing the socket. Queued reports must recheck the state.
	w.reporting.Lock()
	w.SetStatusHandler(func(_ context.Context, _ string, status domain.SessionStatus) { reports <- status })
	w.mu.Lock()
	cancel := w.releaseSocketLocked()
	w.mu.Unlock()
	w.reporting.Unlock()
	defer cancel()
	w.handleEvent(&events.Connected{})
	if status, err := w.Status(t.Context(), domain.Session{}); err != nil || status == domain.SessionWorking {
		t.Fatalf("status = %s, %v after the socket was given up", status, err)
	}
	w.handleEvent(&events.Disconnected{})
	select {
	case status := <-reports:
		t.Fatalf("reported %s after the socket was given up", status)
	case <-time.After(200 * time.Millisecond):
	}
}

// A report waiting its turn says the status of when it goes out, not of the event behind it.
func TestQueuedReportSaysTheStatusOfThatMoment(t *testing.T) {
	w := newFakeServer(t).connect(t)
	reports := make(chan domain.SessionStatus, 10)
	w.SetStatusHandler(func(_ context.Context, _ string, status domain.SessionStatus) { reports <- status })
	w.reporting.Lock()
	w.handleEvent(&events.Disconnected{})
	time.Sleep(100 * time.Millisecond) // the report is queued before the login is back
	w.handleEvent(&events.Connected{})
	w.reporting.Unlock()
	for range 2 {
		select {
		case status := <-reports:
			if status != domain.SessionWorking {
				t.Fatalf("reported %s, want %s", status, domain.SessionWorking)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("a report is missing")
		}
	}
}

// A refusal keeps the connection open for a while: a new start does not trust it, and a stop
// forgets the failure.
func TestRefusedConnectionIsNotReused(t *testing.T) {
	refused := func(t *testing.T) (*fakeServer, *WhatsApp) {
		server := newFakeServer(t)
		w := server.connect(t)
		server.Fail("402")
		waitUntil(t, "the refusal", func() bool {
			status, _ := w.Status(t.Context(), domain.Session{})
			return status == domain.SessionFailed
		})
		return server, w
	}
	t.Run("start", func(t *testing.T) {
		server, w := refused(t)
		w.handleEvent(&events.Connected{}) // handled late
		if err := w.Connect(t.Context(), domain.Session{Name: "default"}); err != nil {
			t.Fatal(err)
		}
		if got := server.dialed(); got != 2 {
			t.Fatalf("dials = %d, want 2: the refused connection was kept", got)
		}
	})
	t.Run("stop", func(t *testing.T) {
		_, w := refused(t)
		if err := w.Disconnect(t.Context(), domain.Session{}); err != nil {
			t.Fatal(err)
		}
		if status, err := w.Status(t.Context(), domain.Session{}); err != nil || status != domain.SessionStopped {
			t.Fatalf("status after stop = %s, %v, want %s", status, err, domain.SessionStopped)
		}
	})
}
