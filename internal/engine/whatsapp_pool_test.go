package engine

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
)

func TestPoolBusyDatabaseIsLocal(t *testing.T) {
	ctx := t.Context()
	p := NewWhatsAppPool(t.TempDir())
	defer p.Close()
	if _, err := p.client(ctx, "ready"); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", databaseURI(p.database("slow")))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("BEGIN EXCLUSIVE"); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("ROLLBACK")
	done := make(chan error, 1)
	go func() { _, err := p.client(ctx, "slow"); done <- err }()
	deadline := time.Now().Add(time.Second)
	for {
		p.mu.RLock()
		opening := p.opening["slow"] != nil
		p.mu.RUnlock()
		if opening {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("opening not observed")
		}
		time.Sleep(time.Millisecond)
	}
	start := time.Now()
	if _, err := p.Status(ctx, domain.Session{Name: "ready"}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.client(ctx, "new"); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d >= time.Second {
		t.Errorf("status took %s", d)
	}
	if err := p.DeleteCredentials("slow"); err != domain.ErrConflict {
		t.Fatalf("delete during open: %v", err)
	}
	if err := <-done; err == nil || !strings.Contains(err.Error(), "SQLITE_BUSY") {
		t.Fatalf("expected busy database, got %v", err)
	}
	if _, err := db.Exec("ROLLBACK"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.client(ctx, "slow"); err != nil {
		t.Fatalf("retry: %v", err)
	}
}

func TestWhatsAppPoolIsolatesSessions(t *testing.T) {
	pool := NewWhatsAppPool(t.TempDir())
	defer pool.Close()

	first, err := pool.client(context.Background(), "first")
	if err != nil {
		t.Fatal(err)
	}
	second, err := pool.client(context.Background(), "second")
	if err != nil {
		t.Fatal(err)
	}
	again, err := pool.client(context.Background(), "first")
	if err != nil {
		t.Fatal(err)
	}
	if first == second || first != again {
		t.Fatal("sessions did not receive stable isolated clients")
	}
}

func TestWhatsAppPoolConcurrentAccess(t *testing.T) {
	pool := NewWhatsAppPool(t.TempDir())
	defer pool.Close()

	clients := make(chan *WhatsApp, 10)
	var wait sync.WaitGroup
	for range 10 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			client, err := pool.client(context.Background(), "same")
			if err != nil {
				t.Error(err)
				return
			}
			clients <- client
		}()
	}
	wait.Wait()
	close(clients)

	var first *WhatsApp
	for client := range clients {
		if first == nil {
			first = client
		} else if client != first {
			t.Fatal("concurrent access created more than one client")
		}
	}
}

func TestWhatsAppPoolPreservesDefaultDatabase(t *testing.T) {
	dataDir := t.TempDir()
	pool := NewWhatsAppPool(dataDir)
	if got, want := pool.database("default"), filepath.Join(dataDir, "whatsapp.db"); got != want {
		t.Fatalf("database = %q, want %q", got, want)
	}
	if got := pool.database(`..\other`); filepath.Dir(got) != dataDir || got == filepath.Join(dataDir, "whatsapp.db") {
		t.Fatalf("isolated database = %q", got)
	}
}

func TestWhatsAppPoolClosesAllClients(t *testing.T) {
	ctx := context.Background()
	pool := NewWhatsAppPool(t.TempDir())
	first, err := pool.client(ctx, "first")
	if err != nil {
		t.Fatal(err)
	}
	second, err := pool.client(ctx, "second")
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Close(); err != nil {
		t.Fatal(err)
	}
	for _, client := range []*WhatsApp{first, second} {
		if _, err := client.container.GetFirstDevice(ctx); err == nil {
			t.Fatal("credential store remained open")
		}
	}
}
