package engine

import (
	"bytes"
	"database/sql"
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"modernc.org/sqlite"
)

func TestSlowPendingChatWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, err := NewWhatsApp(t.Context(), filepath.Join(t.TempDir(), "session.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		q := &w.pending
		var syncMode int
		if err := q.db.QueryRow("PRAGMA synchronous").Scan(&syncMode); err != nil || syncMode != 2 {
			t.Fatalf("want synchronous=FULL, got %d, err=%v", syncMode, err)
		}

		// Delay the commit on the queue's only connection using virtual time.
		delay := 100 * time.Millisecond
		conn, err := q.db.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		err = conn.Raw(func(raw any) error {
			raw.(sqlite.HookRegisterer).RegisterCommitHook(func() int32 {
				time.Sleep(delay)
				return 0
			})
			return nil
		})
		conn.Close()
		if err != nil {
			t.Fatal(err)
		}

		var logs bytes.Buffer
		defer log.SetOutput(log.Writer())
		defer log.SetFlags(log.Flags())
		log.SetFlags(0)
		log.SetOutput(&logs)
		if !q.enqueue("device", "2001@lid", 1) || logs.Len() != 0 {
			t.Fatalf("write at 100 ms: %q", logs.String())
		}
		delay += time.Nanosecond
		if !q.enqueue("device", "2001@lid", 2) || logs.String() != "WARN slow WhatsApp chat queue write duration=100.000001ms\n" {
			t.Fatalf("slow write: %q", logs.String())
		}
	})
}

func TestSentChatSurvivesExit(t *testing.T) {
	ctx := t.Context()
	owner := types.NewJID("1001", types.DefaultUserServer)
	chat := types.NewJID("2001", types.HiddenUserServer)
	when := time.Unix(1798000000, 0).UTC()
	if os.Getenv("ZYL_TEST_EXIT") == "1" {
		w, err := NewWhatsApp(ctx, "session.db")
		if err != nil {
			t.Fatal(err)
		}
		saveTestDevice(t, w, owner)
		w.chatDB.SetMaxOpenConns(1)
		conn, err := w.chatDB.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		// A previous queue commit can hold the only connection past 75 ms.
		held, err := w.pending.db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		time.AfterFunc(200*time.Millisecond, func() { held.Close() })
		w.recordSentChat(chat, when)
		os.Exit(42) // No Close, no opportunity to flush the blocked catalog.
	}

	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestSentChatSurvivesExit$")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "ZYL_TEST_EXIT=1")
	out, err := cmd.CombinedOutput()
	if exit, ok := errors.AsType[*exec.ExitError](err); !ok || exit.ExitCode() != 42 {
		t.Fatalf("child: %v %s", err, out)
	}
	w, err := NewWhatsApp(ctx, filepath.Join(dir, "session.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	waitUntil(t, "replay after abrupt exit", func() bool {
		got, err := w.listChats(ctx, owner)
		return err == nil && len(got) == 1 && got[0].JID == chat.String() && got[0].LastMessageAt.Equal(when) && pendingCount(t, w) == 0
	})
}

func pendingCount(t *testing.T, w *WhatsApp) int {
	t.Helper()
	var n int
	if err := w.pending.db.QueryRow("SELECT count(*) FROM pending").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPendingChatsWhileBlocked(t *testing.T) {
	ctx := t.Context()
	p := NewWhatsAppPool(t.TempDir())
	defer p.Close()
	open := func(name string) *WhatsApp {
		w, err := p.client(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		saveTestDevice(t, w, types.NewJID("1001", types.DefaultUserServer))
		return w
	}
	slow, fast := open("slow"), open("fast")
	owner := slow.client.Store.GetJID()
	chat := types.NewJID("2001", types.HiddenUserServer)
	other := types.NewJID("2002", types.HiddenUserServer)
	when := time.Now().UTC().Truncate(time.Millisecond)
	newer := when.Add(time.Minute)
	slow.recordChat(ctx, owner, chat, when.Add(-time.Minute), false)
	slow.recordChat(ctx, owner, other, newer, false)
	conn, err := slow.chatDB.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		t.Fatal(err)
	}
	slow.recordSentChat(chat, when)
	if pendingCount(t, slow) != 1 {
		t.Fatal("lost blocked observation")
	}
	fast.recordSentChat(chat, when)
	waitUntil(t, "other session drained", func() bool { return pendingCount(t, fast) == 0 })
	if got, err := fast.listChats(ctx, owner); err != nil || len(got) != 1 || pendingCount(t, fast) != 0 {
		t.Fatalf("other session: %v %v", got, err)
	}
	q := &slow.pending
	if !q.enqueue(owner.String(), chat.String(), newer.UnixMilli()) ||
		!q.enqueue(owner.String(), chat.String(), when.UnixMilli()) ||
		!q.complete(ctx, chat.String(), when.UnixMilli()) || pendingCount(t, slow) != 1 {
		t.Fatal("stale completion removed newer activity")
	}
	slow.recordSentChat(other, when)
	want := []domain.Chat{{JID: chat.String(), LastMessageAt: newer}, {JID: other.String(), LastMessageAt: newer}}
	if got, err := slow.listChats(ctx, owner); err != nil || !slices.Equal(got, want) {
		t.Fatalf("merged list: %v %v", got, err)
	}
	if got, err := slow.listChats(ctx, types.NewJID("1002", types.DefaultUserServer)); err != nil || len(got) != 0 {
		t.Fatalf("other device: %v %v", got, err)
	}
	if _, err := conn.ExecContext(ctx, "ROLLBACK"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "drain without a new send", func() bool { return pendingCount(t, slow) == 0 })
	if got, err := slow.listChats(ctx, owner); err != nil || !slices.Equal(got, want) {
		t.Fatalf("replay: %v %v", got, err)
	}
}

func TestPendingChatAlreadyDurableAfterEnqueueError(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "session.db")
	w, err := NewWhatsApp(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	owner := types.NewJID("1001", types.DefaultUserServer)
	chat := types.NewJID("2001", types.HiddenUserServer)
	when := time.Now().UTC().Truncate(time.Millisecond)
	saveTestDevice(t, w, owner)
	// Reproduce the state after an ambiguous commit: the row is visible,
	// the queue worker is asleep, and the INSERT reports an error.
	if !w.pending.enqueue(owner.String(), chat.String(), when.UnixMilli()) {
		t.Fatal("seed pending row")
	}
	writer, err := sql.Open("sqlite", databaseURI(path+pendingSuffix))
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	writer.SetMaxOpenConns(1)
	if _, err := writer.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		t.Fatal(err)
	}
	w.chatDB.SetMaxOpenConns(1)
	held, err := w.chatDB.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	done := make(chan struct{})
	go func() { w.recordSentChat(chat, when); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Error("durable activity started a blocking fallback")
	}
	if _, err := writer.ExecContext(ctx, "ROLLBACK"); err != nil {
		t.Fatal(err)
	}
	held.Close()
	waitUntil(t, "worker acknowledged the durable row", func() bool { return pendingCount(t, w) == 0 })
	if got, err := w.listChats(ctx, owner); err != nil || len(got) != 1 || !got[0].LastMessageAt.Equal(when) {
		t.Fatalf("recovered activity: %v, %v", got, err)
	}
}

func TestPendingChatsUnlink(t *testing.T) {
	ctx := t.Context()
	for _, action := range []string{"logout", "remote", "new pairing"} {
		t.Run(action, func(t *testing.T) {
			p := NewWhatsAppPool(t.TempDir())
			path := p.database("default")
			w, err := NewWhatsApp(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			defer w.Close()
			if action == "logout" {
				server := newFakeServer(t)
				server.pair(t, w)
				if err := w.Connect(ctx, domain.Session{Name: "default"}); err != nil {
					t.Fatal(err)
				}
			} else {
				saveTestDevice(t, w, types.NewJID("1001", types.DefaultUserServer))
			}
			device := w.client.Store.GetJID()
			if !w.pending.enqueue(device.String(), "2001@lid", 1) {
				t.Fatal("enqueue")
			}
			switch action {
			case "logout":
				if err := w.Logout(ctx, domain.Session{Name: "default", Status: domain.SessionWorking}); err != nil {
					t.Fatal(err)
				}
			case "remote":
				w.handleEvent(&events.LoggedOut{})
				if pendingCount(t, w) != 0 {
					t.Fatal("old activity after remote logout")
				}
				if err := w.client.Store.Delete(ctx); err != nil {
					t.Fatal(err)
				}
				w.client.Store = w.container.NewDevice()
				saveTestDevice(t, w, device)
				w.handleEvent(&events.PairSuccess{})
				conn, err := w.chatDB.Conn(ctx)
				if err != nil {
					t.Fatal(err)
				}
				defer conn.Close()
				w.chatDB.SetMaxOpenConns(1)
				w.recordSentChat(types.NewJID("3001", types.HiddenUserServer), time.Now())
				if pendingCount(t, w) != 1 {
					t.Fatal("new pairing failed to persist activity")
				}
				conn.Close()
				waitUntil(t, "new pairing drained", func() bool { return pendingCount(t, w) == 0 })
				if got, err := w.listChats(ctx, device); err != nil || len(got) != 1 || got[0].JID != "3001@lid" {
					t.Fatalf("new pairing: %v %v", got, err)
				}
			case "new pairing":
				if err := w.client.Store.Delete(ctx); err != nil {
					t.Fatal(err)
				}
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
				w, err = NewWhatsApp(ctx, path)
				if err != nil {
					t.Fatal(err)
				}
				defer w.Close()
				saveTestDevice(t, w, device)
			}
			if pendingCount(t, w) != 0 {
				t.Fatal("old pairing left pending chats")
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			if err := p.DeleteCredentials("default"); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(path + pendingSuffix); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("queue after deletion: %v", err)
			}
		})
	}
}
