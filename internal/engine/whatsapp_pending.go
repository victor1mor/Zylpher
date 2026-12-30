package engine

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
)

const pendingSuffix = ".pending.db"
const pendingBatchSize = 16

// A writer on the credential database must not block the durable handoff.
type pendingChats struct {
	db      *sql.DB
	pairing [32]byte
	wake    chan struct{}
	worker  sync.WaitGroup
	mu      sync.Mutex // serialize enqueue with remote unlink, independently of WhatsApp.mu
	active  context.Context
	cancel  context.CancelFunc
	reset   bool // keep the old rows quarantined if unlink cleanup was blocked
}

func (w *WhatsApp) openPendingChats(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", sqliteURI(path, "journal_mode(WAL)", "synchronous(FULL)", "busy_timeout(50)"))
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	// Restrict the database before SQLite creates its WAL and shared memory.
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = db.Close()
		return err
	}
	q := &w.pending
	q.db = db
	q.wake = make(chan struct{}, 1)
	device := w.client.Store
	// A new pairing can reuse a device JID, but gets a new identity.
	q.pairing = sha256.Sum256(device.IdentityKey.Pub[:])
	if _, err = db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS pending (
			pairing BLOB NOT NULL, device TEXT NOT NULL,
			chat TEXT PRIMARY KEY, at_ms INTEGER NOT NULL
		)`); err == nil {
		_, err = db.ExecContext(ctx, "DELETE FROM pending WHERE pairing <> ? OR device <> ?", q.pairing[:], device.GetJID().String())
	}
	if err != nil {
		_ = db.Close()
		return err
	}
	q.active, q.cancel = context.WithCancel(context.Background())
	if device.ID != nil {
		q.wakeUp()
	}
	q.worker.Go(w.retryPendingChats)
	return nil
}

// A pool client can pair again after a remote logout. Old jobs keep the
// cancelled context, so they cannot write or acknowledge the new pairing.
func (w *WhatsApp) renewPendingChats() error {
	q := &w.pending
	q.mu.Lock()
	defer q.mu.Unlock()
	pairing := sha256.Sum256(w.client.Store.IdentityKey.Pub[:])
	if w.statusCtx.Err() != nil || (q.active.Err() == nil && pairing == q.pairing) {
		return nil
	}
	q.cancel()
	q.pairing = pairing
	q.active, q.cancel = context.WithCancel(context.Background())
	_, err := q.db.Exec("DELETE FROM pending")
	q.reset = err != nil
	return err
}

func (q *pendingChats) enqueue(device, chat string, at int64) bool {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	conn, err := q.db.Conn(ctx)
	cancel()
	if err != nil {
		slog.Warn("failed to acquire WhatsApp chat queue connection")
		return false
	}
	defer conn.Close()
	if q.reset {
		ctx, cancel := context.WithTimeout(context.Background(), 75*time.Millisecond)
		defer cancel()
		if _, err := conn.ExecContext(ctx, "DELETE FROM pending"); err != nil {
			slog.Warn("failed to clear previous WhatsApp chat pairing")
			return false
		}
		q.reset = false
	}
	// SQLite bounds writer contention at 50 ms. Do not interrupt a commit
	// during disk sync: a late success would trigger a second, blocking write.
	start := time.Now()
	_, err = conn.ExecContext(context.Background(), `
		INSERT INTO pending (pairing, device, chat, at_ms) VALUES (?, ?, ?, ?)
		ON CONFLICT(chat) DO UPDATE SET at_ms = excluded.at_ms
		WHERE excluded.at_ms > pending.at_ms`, q.pairing[:], device, chat, at)
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		slog.Warn("slow WhatsApp chat queue write", "duration", elapsed)
	}
	if err != nil {
		// An earlier observation of this chat may already cover this timestamp.
		check, stop := context.WithTimeout(context.Background(), 10*time.Millisecond)
		defer stop()
		var saved bool
		if err := conn.QueryRowContext(check, `
			SELECT EXISTS(SELECT 1 FROM pending
				WHERE pairing = ? AND device = ? AND chat = ? AND at_ms >= ?)
		`, q.pairing[:], device, chat, at).Scan(&saved); err == nil && saved {
			return true
		}
		// WhatsApp already accepted the message. Keep the normal catalog write.
		slog.Warn("failed to persist pending WhatsApp chat activity")
	}
	return err == nil
}

func (q *pendingChats) discard() error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.cancel()
	_, err := q.db.Exec("DELETE FROM pending")
	return err
}

type pendingChat struct {
	device, chat string
	at           int64
}

func (q *pendingChats) batch(ctx context.Context, pairing [32]byte) ([]pendingChat, error) {
	// Take only the existing backlog. Release the queue before writing the catalog.
	rows, err := q.db.QueryContext(ctx, "SELECT device, chat, at_ms FROM pending WHERE pairing = ? ORDER BY rowid LIMIT ?", pairing[:], pendingBatchSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var batch []pendingChat
	for rows.Next() {
		var p pendingChat
		if err := rows.Scan(&p.device, &p.chat, &p.at); err != nil {
			// Save the readable prefix and retry from the failing row.
			return batch, err
		}
		batch = append(batch, p)
	}
	return batch, rows.Err()
}

func (q *pendingChats) complete(ctx context.Context, pairing [32]byte, saved []pendingChat) bool {
	if len(saved) == 0 {
		return false
	}
	// Match the exact versions copied to the catalog, never a newer observation.
	args := make([]any, 1, 1+2*len(saved))
	args[0] = pairing[:]
	for _, p := range saved {
		args = append(args, p.chat, p.at)
	}
	_, err := q.db.ExecContext(ctx, "DELETE FROM pending WHERE pairing = ? AND (chat, at_ms) IN (VALUES (?,?)"+
		strings.Repeat(",(?,?)", len(saved)-1)+")", args...)
	return err == nil
}

func (q *pendingChats) wakeUp() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

func (w *WhatsApp) retryPendingChats() {
	q, ctx := &w.pending, w.statusCtx
	for {
		select {
		case <-ctx.Done():
			return
		case <-q.wake:
		}
		delay := time.Second
		for ctx.Err() == nil {
			q.mu.Lock()
			active, reset, pairing := q.active, q.reset, q.pairing
			q.mu.Unlock()
			if reset {
				break
			}
			batch, err := q.batch(active, pairing)
			if active.Err() != nil || (err == nil && len(batch) == 0) {
				break
			}
			saved := w.savePendingChats(active, batch)
			if q.complete(active, pairing, batch[:saved]) {
				delay = time.Second
				if err == nil && saved == len(batch) {
					// After a short batch, let the next burst accumulate without
					// holding the queue connection. Full batches drain immediately.
					if saved < pendingBatchSize {
						select {
						case <-ctx.Done():
							return
						case <-active.Done():
						case <-time.After(32 * time.Millisecond):
						}
					}
					continue
				}
			}
			if ctx.Err() == nil && delay == time.Second {
				slog.Warn("WhatsApp chat activity still pending, retry scheduled")
			}
			select {
			case <-ctx.Done():
				return
			case <-active.Done():
				continue
			case <-time.After(delay):
				delay = min(delay*2, time.Minute)
			}
		}
	}
}
