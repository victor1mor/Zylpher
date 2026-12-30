package webhook

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	_ "modernc.org/sqlite"
)

const maxRetryDelay = 5 * time.Minute

type outboxFile struct {
	path       string
	deliveryMu sync.RWMutex
	consumers  sync.Map // destination hash -> *outbox
}

type outbox struct {
	db               *sql.DB
	destination      [sha256.Size]byte
	attempt          func(context.Context, []byte) error
	closeTransport   func()
	wake             chan struct{}
	deliveryFailures atomic.Uint64
	retries          atomic.Uint64
}

func validEndpoint(endpoint string) bool {
	target, err := url.Parse(endpoint)
	return err == nil && target.Hostname() != "" && (target.Scheme == "http" || target.Scheme == "https")
}

// OpenPersistentDispatcher makes Dispatch persist events. Run delivers them independently.
func OpenPersistentDispatcher(ctx context.Context, path, endpoint, secret string, client *http.Client) (*Dispatcher, error) {
	if !validEndpoint(endpoint) {
		return nil, errors.New("webhook URL must be absolute HTTP or HTTPS")
	}
	if secret == "" {
		return nil, errors.New("webhook secret is required")
	}
	d := NewDispatcher(endpoint, secret, client)
	// Pending message content belongs to the configured receiver.
	httpClient := *d.client
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	d.client = &httpClient
	// Keep the original HTTP destination key so existing queues resume unchanged.
	return NewInactiveDispatcher(path).openPersistentDispatcher(ctx, endpoint, d.send)
}

// OpenPersistentSocketIODispatcher shares deletion coordination with d.
// Use one persistent or inactive HTTP dispatcher per file in a single process.
// Each destination can be opened only once until its dispatcher is closed.
// The adapter must honor the context and return nil only after acknowledgement.
func (d *Dispatcher) OpenPersistentSocketIODispatcher(ctx context.Context, endpoint string, send func(context.Context, string, []byte) error) (*Dispatcher, error) {
	if !validEndpoint(endpoint) {
		return nil, errors.New("Socket.IO URL must be absolute HTTP or HTTPS")
	}
	if send == nil {
		return nil, errors.New("Socket.IO delivery function is required")
	}
	return d.openPersistentDispatcher(ctx, "socket.io\x00"+endpoint, func(ctx context.Context, body []byte) error {
		return send(ctx, endpoint, body)
	})
}

func (d *Dispatcher) openPersistentDispatcher(ctx context.Context, key string, attempt func(context.Context, []byte) error) (*Dispatcher, error) {
	if d == nil || d.file == nil || d.file.path == "" {
		return nil, errors.New("persistent queue path is required")
	}
	q := &outbox{destination: sha256.Sum256([]byte(key)), attempt: attempt, wake: make(chan struct{}, 1)}
	if _, loaded := d.file.consumers.LoadOrStore(q.destination, q); loaded {
		return nil, errors.New("queue destination already open")
	}
	db, err := openOutbox(ctx, d.file.path, true)
	if err != nil {
		d.file.consumers.Delete(q.destination)
		return nil, err
	}
	q.db = db
	return &Dispatcher{outbox: q, file: d.file}, nil
}

func openOutbox(ctx context.Context, path string, create bool) (*sql.DB, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(absolute)
	flags := os.O_RDWR
	if create {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			return nil, err
		}
		flags |= os.O_CREATE
	}
	file, err := os.OpenFile(absolute, flags, 0o600)
	if err != nil {
		return nil, err
	}
	if err := errors.Join(file.Chmod(0o600), file.Close()); err != nil {
		return nil, err
	}

	filePath := filepath.ToSlash(absolute)
	if !strings.HasPrefix(filePath, "/") {
		filePath = "/" + filePath
	}
	pragmas := url.Values{"_pragma": {"busy_timeout(2000)", "synchronous(FULL)"}}
	dsn := (&url.URL{Scheme: "file", Path: filePath, RawQuery: pragmas.Encode()}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := migrateOutbox(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}

	return db, nil
}

func migrateOutbox(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version == 0 {
		if _, err := tx.ExecContext(ctx, `
			CREATE TABLE IF NOT EXISTS webhook_outbox (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				destination BLOB NOT NULL,
				body BLOB NOT NULL,
				next_attempt INTEGER NOT NULL,
				attempts INTEGER NOT NULL DEFAULT 0
			);
			CREATE INDEX IF NOT EXISTS webhook_outbox_due
				ON webhook_outbox (destination, next_attempt, id);
			ALTER TABLE webhook_outbox ADD COLUMN enqueued_at INTEGER;
			PRAGMA user_version = 1;
		`); err != nil {
			return err
		}
	}
	if version < 2 {
		if _, err := tx.ExecContext(ctx, `
			CREATE TABLE webhook_receipts (digest BLOB PRIMARY KEY CHECK(length(digest) = 32)) WITHOUT ROWID;
			PRAGMA user_version = 2;
		`); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (d *Dispatcher) queues() []*outbox {
	queues := make([]*outbox, 0, len(d.targets)+1)
	if d.outbox != nil {
		queues = append(queues, d.outbox)
	}
	for _, target := range d.targets {
		queues = append(queues, target.outbox)
	}
	return queues
}

// HasReceipt avoids unnecessary media work. DispatchOnce rechecks atomically.
func (d *Dispatcher) HasReceipt(ctx context.Context, key [sha256.Size]byte) (bool, error) {
	if !d.Enabled() || d.file == nil {
		return false, nil
	}
	var seen bool
	err := d.queues()[0].db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM webhook_receipts WHERE digest = ?)`, key[:]).Scan(&seen)
	return seen, err
}

// DispatchOnce commits a durable receipt with all destinations. Direct HTTP
// dispatchers have no database and retain their original delivery semantics.
func (d *Dispatcher) DispatchOnce(ctx context.Context, key [sha256.Size]byte, event domain.WebhookEvent) error {
	if !d.Enabled() {
		return errors.New("no event destination")
	}
	if d.file == nil {
		return d.Dispatch(ctx, event)
	}
	body, err := json.Marshal(event)
	if err != nil {
		return err
	}
	return d.enqueueWithReceipt(ctx, body, key[:])
}

func (d *Dispatcher) enqueue(ctx context.Context, body []byte) error {
	return d.enqueueWithReceipt(ctx, body, nil)
}

func (d *Dispatcher) enqueueWithReceipt(ctx context.Context, body, receipt []byte) error {
	queues := d.queues()
	db := queues[0].db
	exec := db.ExecContext
	var tx *sql.Tx
	if receipt != nil {
		var err error
		tx, err = db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		result, err := tx.ExecContext(ctx, `INSERT INTO webhook_receipts (digest) VALUES (?) ON CONFLICT(digest) DO NOTHING`, receipt)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n == 0 {
			return err
		}
		exec = tx.ExecContext
	}
	// All destinations share the same SQLite file. One INSERT commits all copies or none.
	now := time.Now().UnixMilli()
	args := make([]any, 0, 4*len(queues))
	for _, q := range queues {
		args = append(args, q.destination[:], body, now, now)
	}
	result, err := exec(ctx, `
		INSERT INTO webhook_outbox (destination, body, next_attempt, enqueued_at) VALUES (?, ?, ?, ?)
	`+strings.Repeat(", (?, ?, ?, ?)", len(queues)-1), args...)
	if err != nil {
		return err
	}
	if tx != nil {
		if n, err := result.RowsAffected(); err != nil {
			return err
		} else if n != int64(len(queues)) {
			return errors.New("incomplete webhook fanout")
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	for _, q := range queues {
		select {
		case q.wake <- struct{}{}:
		default:
		}
	}
	return nil
}

func (d *Dispatcher) DeleteSession(ctx context.Context, name string) error {
	if d == nil || d.file == nil || d.file.path == "" {
		return nil
	}
	// Wait for delivery and its acknowledgement or retry update on every destination.
	d.file.deliveryMu.Lock()
	defer d.file.deliveryMu.Unlock()
	var db *sql.DB
	if d.outbox != nil {
		db = d.outbox.db
	} else {
		var err error
		db, err = openOutbox(ctx, d.file.path, false)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		defer db.Close()
	}
	// ponytail: scan pending events across receivers; add a session column and index if queues grow.
	_, err := db.ExecContext(ctx, `
		DELETE FROM webhook_outbox
		WHERE CASE WHEN json_valid(CAST(body AS TEXT))
			THEN json_extract(CAST(body AS TEXT), '$.session') END = ?
	`, name)
	return err
}

// Close releases this dispatcher and its configured destinations after Run returns.
func (d *Dispatcher) Close() error {
	if d == nil {
		return nil
	}
	var err error
	for _, target := range d.targets {
		err = errors.Join(err, target.Close())
	}
	if d.outbox == nil {
		return err
	}
	if d.outbox.closeTransport != nil {
		d.outbox.closeTransport()
	}
	err = errors.Join(err, d.outbox.db.Close())
	// A repeated Close must not release a newer owner of the same destination.
	d.file.consumers.CompareAndDelete(d.outbox.destination, d.outbox)
	return err
}

// Run delivers pending events until ctx is canceled. Call it once per persistent dispatcher.
func (d *Dispatcher) Run(ctx context.Context, log *slog.Logger) {
	var workers sync.WaitGroup
	for name, target := range d.targets {
		workers.Go(func() { target.run(ctx, log.With("destination", name)) })
	}
	if d.outbox != nil {
		d.run(ctx, log)
	}
	workers.Wait()
}

func (d *Dispatcher) run(ctx context.Context, log *slog.Logger) {
	// ponytail: one delivery at a time. Use a bounded worker pool with claims if throughput requires it.
	for ctx.Err() == nil {
		delay, err := d.deliverNext(ctx, log)
		if err != nil && ctx.Err() == nil {
			log.Warn("webhook outbox operation failed", "error", err)
			delay = time.Second
		}
		if delay <= 0 {
			continue
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
		case <-d.outbox.wake:
		case <-timer.C:
		}
		timer.Stop()
	}
}

func (d *Dispatcher) deliverNext(ctx context.Context, log *slog.Logger) (time.Duration, error) {
	q := d.outbox
	d.file.deliveryMu.RLock()
	defer d.file.deliveryMu.RUnlock()
	var id, nextAttempt int64
	var attempts int
	var body []byte
	err := q.db.QueryRowContext(ctx, `
		SELECT id, body, next_attempt, attempts FROM webhook_outbox
		WHERE destination = ? ORDER BY next_attempt, id LIMIT 1
	`, q.destination[:]).Scan(&id, &body, &nextAttempt, &attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Minute, nil
	}
	if err != nil {
		return 0, err
	}
	if delay := time.Until(time.UnixMilli(nextAttempt)); delay > 0 {
		return delay, nil
	}

	attemptCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	if attempts > 0 {
		q.retries.Add(1)
	}
	err = q.attempt(attemptCtx, body)
	cancel()
	if err == nil {
		// An acknowledged delivery must survive graceful shutdown. The worker
		// still owns this row and Close waits for Run to finish.
		ackCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer stop()
		_, err = q.db.ExecContext(ackCtx, "DELETE FROM webhook_outbox WHERE id = ?", id)
		return 0, err
	}
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	q.deliveryFailures.Add(1)

	delay := min(time.Second<<min(attempts, 9), maxRetryDelay)
	_, err = q.db.ExecContext(ctx, `
		UPDATE webhook_outbox SET attempts = attempts + 1, next_attempt = ? WHERE id = ?
	`, time.Now().Add(delay).UnixMilli(), id)
	if err == nil {
		log.Warn("webhook delivery failed; retry scheduled", "outbox_id", id, "attempt", attempts+1, "delay", delay)
	}
	return 0, err
}

type QueueMetrics struct {
	Pending          int64
	DeliveryFailures uint64
	Retries          uint64
	OldestAgeSeconds float64
}

// DestinationMetrics excludes HTTP, whose existing metrics remain separate.
func (d *Dispatcher) DestinationMetrics(ctx context.Context) (map[string]QueueMetrics, error) {
	if d == nil || len(d.targets) == 0 {
		return nil, nil
	}
	result := make(map[string]QueueMetrics, len(d.targets))
	for name, target := range d.targets {
		m, err := target.Metrics(ctx)
		if err != nil {
			return nil, err
		}
		result[name] = m
	}
	return result, nil
}

// Metrics reads pending rows for the configured receiver and this process's counters.
func (d *Dispatcher) Metrics(ctx context.Context) (QueueMetrics, error) {
	var metrics QueueMetrics
	if d == nil || d.outbox == nil {
		return metrics, nil
	}
	q := d.outbox
	var oldest int64
	// ponytail: scan the receiver's index on scrape; maintain a count if very large queues need it.
	// Legacy rows use the original event timestamp without rewriting the backlog.
	err := q.db.QueryRowContext(ctx, `
		WITH pending AS (
			SELECT COUNT(*) AS total, MIN(id) AS oldest_id
			FROM webhook_outbox WHERE destination = ?
		)
		SELECT pending.total, COALESCE(w.enqueued_at,
			CASE WHEN json_valid(CAST(w.body AS TEXT))
				THEN CAST(json_extract(CAST(w.body AS TEXT), '$.timestamp') AS INTEGER) END, 0)
		FROM pending LEFT JOIN webhook_outbox w ON w.id = pending.oldest_id
	`, q.destination[:]).Scan(&metrics.Pending, &oldest)
	if err != nil {
		return QueueMetrics{}, err
	}
	if oldest > 0 {
		metrics.OldestAgeSeconds = max(0, time.Since(time.UnixMilli(oldest)).Seconds())
	}
	metrics.DeliveryFailures = q.deliveryFailures.Load()
	metrics.Retries = q.retries.Load()
	return metrics, nil
}
