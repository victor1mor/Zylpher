package engine

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync/atomic"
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
	if mode := os.Getenv("ZYL_TEST_EXIT"); mode == "before" || mode == "after" {
		w, err := NewWhatsApp(ctx, "session.db")
		if err != nil {
			t.Fatal(err)
		}
		saveTestDevice(t, w, owner)
		if mode == "after" {
			// Stop exactly between the catalog commit and the queue acknowledgement.
			if !w.pending.enqueue(owner.String(), chat.String(), when.UnixMilli()) {
				t.Fatal("enqueue")
			}
			rows, err := w.pending.batch(ctx, w.pending.pairing)
			if err != nil || len(rows) != 1 || w.savePendingChats(ctx, rows) != 1 || pendingCount(t, w) != 1 {
				t.Fatalf("expected one committed chat and an unacknowledged row: %v", err)
			}
			os.Exit(42)
		}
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

	for _, mode := range []string{"before", "after"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			cmd := exec.Command(os.Args[0], "-test.run=^TestSentChatSurvivesExit$")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "ZYL_TEST_EXIT="+mode)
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
		})
	}
}

func pendingCount(t *testing.T, w *WhatsApp) int {
	t.Helper()
	var n int
	if err := w.pending.db.QueryRow("SELECT count(*) FROM pending").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPendingChatBurst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w, err := NewWhatsApp(t.Context(), filepath.Join(t.TempDir(), "session.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		owner := types.NewJID("1001", types.DefaultUserServer)
		saveTestDevice(t, w, owner)
		send := func(i int) {
			w.recordSentChat(types.NewJID(fmt.Sprint(i), types.HiddenUserServer), time.Now())
		}
		// A full batch must not delay the remaining row.
		for i := 1; i <= 17; i++ {
			if !w.pending.enqueue(owner.String(), fmt.Sprintf("%d@lid", i), int64(i)) {
				t.Fatal("seed backlog")
			}
		}
		w.pending.wakeUp()
		synctest.Wait()
		if pendingCount(t, w) != 0 {
			t.Fatal("paused during backlog")
		}
		send(18)
		synctest.Wait()
		time.Sleep(31 * time.Millisecond)
		send(19)
		synctest.Wait()
		if pendingCount(t, w) != 2 {
			t.Fatal("expected two durable rows for the next batch")
		}
		time.Sleep(time.Millisecond)
		synctest.Wait()
		if pendingCount(t, w) != 0 {
			t.Fatal("a new send extended the wait")
		}
		send(20)
		synctest.Wait()
		if pendingCount(t, w) != 1 {
			t.Fatal("expected a pause after the two-row batch")
		}
		time.Sleep(time.Second)
		send(21)
		synctest.Wait()
		if chats, err := w.listChats(t.Context(), owner); err != nil || len(chats) != 21 || pendingCount(t, w) != 0 {
			t.Fatalf("idle send: chats=%d err=%v", len(chats), err)
		}
	})
}

func TestPendingChatBatch(t *testing.T) {
	ctx := t.Context()
	w := newFakeServer(t).newWhatsApp(t)
	q := &w.pending
	owner := w.client.Store.GetJID()
	// Seed a backlog before waking the worker.
	for i := 1; i <= 17; i++ {
		if !q.enqueue(owner.String(), fmt.Sprintf("%d@lid", i), int64(i)) {
			t.Fatal("seed pending chat")
		}
	}
	previous := q.pairing
	previous[0] ^= 1
	if !q.complete(ctx, previous, []pendingChat{{chat: "1@lid", at: 1}, {chat: "2@lid", at: 2}}) || pendingCount(t, w) != 17 {
		t.Fatal("completion from a previous pairing removed current activity")
	}
	countCommits := func(db *sql.DB) *atomic.Int32 {
		db.SetMaxOpenConns(1)
		conn, err := db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		var commits atomic.Int32
		if err := conn.Raw(func(raw any) error {
			raw.(sqlite.HookRegisterer).RegisterCommitHook(func() int32 {
				commits.Add(1)
				return 0
			})
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return &commits
	}
	queue, catalog := countCommits(q.db), countCommits(w.chatDB)
	q.wakeUp()
	waitUntil(t, "drained backlog", func() bool { return pendingCount(t, w) == 0 })
	chats, err := w.listChats(ctx, owner)
	if err != nil || len(chats) != 17 || queue.Load() != 2 || catalog.Load() != 2 {
		t.Fatalf("chats=%d queue=%d catalog=%d err=%v", len(chats), queue.Load(), catalog.Load(), err)
	}
	for i, chat := range chats {
		if chat.JID != fmt.Sprintf("%d@lid", 17-i) || chat.LastMessageAt.UnixMilli() != int64(17-i) {
			t.Fatal("wrong chat or timestamp")
		}
	}
}

func TestPendingChatBatchStopsAtFailure(t *testing.T) {
	t.Run("read", func(t *testing.T) {
		w := newFakeServer(t).newWhatsApp(t)
		testPendingChatFailure(t, w, w.pending.db,
			"UPDATE pending SET at_ms = 'invalid' WHERE chat = '3@lid'",
			"UPDATE pending SET at_ms = 3 WHERE chat = '3@lid'")
	})
	t.Run("write", func(t *testing.T) {
		w := newFakeServer(t).newWhatsApp(t)
		testPendingChatFailure(t, w, w.chatDB,
			`CREATE TRIGGER reject_chat BEFORE INSERT ON zylpher_chats
			 WHEN NEW.chat_jid = '3@lid' BEGIN SELECT RAISE(ABORT, 'blocked'); END`,
			"DROP TRIGGER reject_chat")
	})
}

func testPendingChatFailure(t *testing.T, w *WhatsApp, db *sql.DB, fail, repair string) {
	t.Helper()
	q := &w.pending
	owner := w.client.Store.GetJID()
	for i := 1; i <= 4; i++ {
		if !q.enqueue(owner.String(), fmt.Sprintf("%d@lid", i), int64(i)) {
			t.Fatal("seed pending chat")
		}
	}
	if _, err := db.Exec(fail); err != nil {
		t.Fatal(err)
	}
	q.wakeUp()
	waitUntil(t, "only saved rows removed", func() bool { return pendingCount(t, w) == 2 })
	var left int
	if err := q.db.QueryRow("SELECT count(*) FROM pending WHERE chat IN ('3@lid','4@lid')").Scan(&left); err != nil || left != 2 {
		t.Fatalf("lost unsaved rows: %d, %v", left, err)
	}
	var total, saved int
	if err := w.chatDB.QueryRow("SELECT count(*), sum(chat_jid IN ('1@lid','2@lid')) FROM zylpher_chats").Scan(&total, &saved); err != nil || total != 2 || saved != 2 {
		t.Fatalf("catalog before retry: total=%d prefix=%d err=%v", total, saved, err)
	}
	if _, err := db.Exec(repair); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "retry without another send", func() bool { return pendingCount(t, w) == 0 })
	if chats, err := w.listChats(t.Context(), owner); err != nil || len(chats) != 4 {
		t.Fatalf("recovered chats=%d err=%v", len(chats), err)
	}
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
	// The newer timestamp belongs to a different chat in this old batch.
	stale := []pendingChat{{chat: chat.String(), at: when.UnixMilli()}, {chat: other.String(), at: newer.UnixMilli()}}
	if !q.enqueue(owner.String(), chat.String(), newer.UnixMilli()) ||
		!q.enqueue(owner.String(), chat.String(), when.UnixMilli()) ||
		!q.complete(ctx, q.pairing, stale) || pendingCount(t, slow) != 1 {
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
