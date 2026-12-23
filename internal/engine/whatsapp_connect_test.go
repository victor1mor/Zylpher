package engine

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"github.com/victor1mor/Zylpher/internal/domain"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

// newOfflineWhatsApp never reaches the network: every socket goes through transport.
func newOfflineWhatsApp(t *testing.T, paired bool, transport roundTrip) *WhatsApp {
	t.Helper()
	w, err := NewWhatsApp(t.Context(), filepath.Join(t.TempDir(), "whatsapp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	w.client.SetWebsocketHTTPClient(&http.Client{Transport: transport})
	w.client.SetPreLoginHTTPClient(&http.Client{Transport: transport})
	if paired {
		w.client.Store.ID = &types.JID{User: "synthetic", Device: 1, Server: types.DefaultUserServer}
	}
	return w
}

func noNetwork(*http.Request) (*http.Response, error) {
	return nil, errors.New("network is unreachable")
}

func TestConnectReportsNetworkFailureAsTemporary(t *testing.T) {
	for _, paired := range []bool{true, false} {
		w := newOfflineWhatsApp(t, paired, noNetwork)
		for range 2 {
			if err := w.Connect(t.Context(), domain.Session{Name: "default"}); err == nil || errors.Is(err, ErrCannotReconnect) {
				t.Fatalf("paired = %t: Connect error = %v, want a temporary failure", paired, err)
			}
		}
	}
}

func TestConnectStopsWhenCanceled(t *testing.T) {
	for _, paired := range []bool{true, false} {
		dialing := make(chan struct{})
		w := newOfflineWhatsApp(t, paired, func(request *http.Request) (*http.Response, error) {
			close(dialing)
			<-request.Context().Done()
			return nil, request.Context().Err()
		})
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- w.Connect(ctx, domain.Session{Name: "default"}) }()
		<-dialing
		cancel()
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("paired = %t: Connect error = %v, want %v", paired, err, context.Canceled)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("paired = %t: Connect ignored the cancellation", paired)
		}
	}
}

func TestConnectReportsUnlinkedDeviceAsPermanent(t *testing.T) {
	w := newOfflineWhatsApp(t, true, noNetwork)
	w.client.Store.Deleted = true
	if err := w.Connect(t.Context(), domain.Session{Name: "default"}); !errors.Is(err, ErrCannotReconnect) {
		t.Fatalf("Connect error = %v, want %v", err, ErrCannotReconnect)
	}
}

func TestWaitForLoginReportsPermanentDisconnect(t *testing.T) {
	w := newOfflineWhatsApp(t, true, noNetwork)
	w.client.DangerousInternals().ExpectDisconnect()
	go w.handleEvent(&events.LoggedOut{})
	if err := w.waitForLogin(t.Context()); !errors.Is(err, ErrCannotReconnect) {
		t.Fatalf("waitForLogin error = %v, want %v", err, ErrCannotReconnect)
	}
}

func TestFailedPairingLeavesNoQRListener(t *testing.T) {
	w := newOfflineWhatsApp(t, false, noNetwork)
	if err := w.Connect(t.Context(), domain.Session{Name: "default"}); err == nil {
		t.Fatal("Connect succeeded without network")
	}
	// A leftover listener reacts to the next QR code by disconnecting the client.
	disconnected := make(chan bool, 1)
	go func() {
		start := time.Now()
		w.client.WaitForConnection(time.Second)
		disconnected <- time.Since(start) < time.Second
	}()
	w.client.DangerousInternals().DispatchEvent(&events.QR{Codes: []string{"first", "second"}})
	if <-disconnected {
		t.Fatal("the abandoned QR channel disconnected the client")
	}
}

func TestAutoReconnectDelayIsLimited(t *testing.T) {
	w := newOfflineWhatsApp(t, true, noNetwork)
	w.client.AutoReconnectErrors = 5000
	if !w.client.AutoReconnectHook(whatsmeow.ErrNotConnected) {
		t.Fatal("automatic reconnection gave up")
	}
	if delay := time.Duration(w.client.AutoReconnectErrors) * autoReconnectStep; delay != autoReconnectMaxDelay {
		t.Fatalf("next delay = %s, want %s", delay, autoReconnectMaxDelay)
	}
}

// The first attempt can open the socket, fail to log in and leave whatsmeow reconnecting.
// If that goes on during the next attempt, the good connection may be born in the old context
// and die with it, with nobody left to reconnect.
func TestConnectEndsPreviousReconnectionBeforeDialing(t *testing.T) {
	type socketKey struct{}
	oldDial := make(chan struct{})
	reconnection := make(chan struct{})
	var previous context.Context
	w := newOfflineWhatsApp(t, true, func(request *http.Request) (*http.Response, error) {
		if request.Context().Value(socketKey{}) != nil {
			close(oldDial)
			<-request.Context().Done()
			return nil, request.Context().Err()
		}
		if previous.Err() == nil {
			t.Error("a new attempt started while the previous reconnection was alive")
		}
		return noNetwork(request)
	})
	previous, cancel := context.WithCancel(context.WithValue(context.Background(), socketKey{}, true))
	t.Cleanup(cancel)
	w.cancelSocket = cancel
	go func() {
		defer close(reconnection)
		w.client.DangerousInternals().AutoReconnect(previous)
	}()
	<-oldDial

	done := make(chan error, 1)
	go func() { done <- w.Connect(t.Context(), domain.Session{Name: "default"}) }()
	for name, ended := range map[string]func() bool{
		"previous reconnection": func() bool { <-reconnection; return true },
		"new attempt":           func() bool { return <-done != nil },
	} {
		result := make(chan bool, 1)
		go func() { result <- ended() }()
		select {
		case ok := <-result:
			if !ok {
				t.Fatalf("%s succeeded without network", name)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s did not end", name)
		}
	}
}

func TestStatusKeepsDroppedSessionActive(t *testing.T) {
	status := func(w *WhatsApp) domain.SessionStatus {
		t.Helper()
		got, err := w.Status(t.Context(), domain.Session{})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for name, end := range map[string]func(*WhatsApp){
		"stop":                 func(w *WhatsApp) { _ = w.Disconnect(t.Context(), domain.Session{}) },
		"permanent disconnect": func(w *WhatsApp) { w.handleEvent(&events.LoggedOut{}) },
	} {
		w := newOfflineWhatsApp(t, true, noNetwork)
		w.handleEvent(&events.Disconnected{})
		if got := status(w); got != domain.SessionStarting {
			t.Fatalf("status during a drop = %s, want %s", got, domain.SessionStarting)
		}
		end(w)
		// After a permanent disconnect the manager keeps FAILED; the engine must not report STOPPED,
		// which would be saved over a session nobody stopped.
		want := domain.SessionStopped
		if name == "permanent disconnect" {
			want = domain.SessionStarting
		}
		if got := status(w); got != want {
			t.Fatalf("status after %s = %s, want %s", name, got, want)
		}
	}
	// Right after the scan there is no login yet, and the restart of the stream may fail.
	scanned := newOfflineWhatsApp(t, false, noNetwork)
	scanned.handleEvent(&events.PairSuccess{})
	if got := status(scanned); got != domain.SessionStarting {
		t.Fatalf("status after the scan = %s, want %s", got, domain.SessionStarting)
	}
	// An unpaired device is not reconnected, so the caller can ask for a new QR code.
	w := newOfflineWhatsApp(t, false, noNetwork)
	w.handleEvent(&events.Disconnected{})
	if got := status(w); got != domain.SessionStopped {
		t.Fatalf("unpaired status = %s, want %s", got, domain.SessionStopped)
	}
}

func TestConnectLimitsSilentDial(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newOfflineWhatsApp(t, true, func(request *http.Request) (*http.Response, error) {
			<-request.Context().Done()
			return nil, request.Context().Err()
		})
		start := time.Now()
		err := w.Connect(t.Context(), domain.Session{Name: "default"})
		if !errors.Is(err, errConnectionTimeout) || errors.Is(err, ErrCannotReconnect) {
			t.Fatalf("Connect error = %v, want %v", err, errConnectionTimeout)
		}
		if waited := time.Since(start); waited != connectionTimeout {
			t.Fatalf("Connect waited %s, want %s", waited, connectionTimeout)
		}
	})
}
