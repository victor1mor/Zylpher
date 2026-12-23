package engine

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"testing"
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
