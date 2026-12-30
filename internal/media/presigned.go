package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/victor1mor/Zylpher/internal/config"
	"github.com/victor1mor/Zylpher/internal/domain"
)

// PresignedStore uses a fresh HTTPS URL from a trusted signer for each request.
type PresignedStore struct {
	URL       func(ctx context.Context, method, key string) (string, error)
	Transport http.RoundTripper
	catalog   *sql.DB
}

// UseCatalog enables restart recovery. Call before use with one caller-owned
// SQLite database per bucket. Only object metadata is stored locally.
// Serialize uploads, reconciliation and expiry of the same key at the caller.
func (s *PresignedStore) UseCatalog(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return domain.ErrInvalidInput
	}
	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS media_objects (
		session TEXT NOT NULL, id TEXT NOT NULL, stored_at INTEGER NOT NULL,
		object_key TEXT PRIMARY KEY, item BLOB NOT NULL, confirmed INTEGER NOT NULL DEFAULT 0
	);
	CREATE INDEX IF NOT EXISTS media_objects_lookup ON media_objects(session, id, stored_at);`)
	if err == nil {
		s.catalog = db
	}
	return err
}

// Versions returns confirmed uploads, newest first. A caller can use any
// recovered version for Get or Expire, even after the local copy is gone.
func (s PresignedStore) Versions(ctx context.Context, session, id string) ([]Item, error) {
	return s.versions(ctx, session, id, true)
}

// Reconcile explicitly verifies pending uploads. A missing or damaged object
// stays pending for a later check, and recovery never replays a PUT.
func (s PresignedStore) Reconcile(ctx context.Context, session, id string) error {
	pending, err := s.versions(ctx, session, id, false)
	if err != nil {
		return err
	}
	var failures []error
	for _, item := range pending {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if _, err = s.Get(ctx, session, item); err == nil {
			_, err = s.catalog.ExecContext(ctx, `UPDATE media_objects SET confirmed = 1
				WHERE object_key = ? AND confirmed = 0`, item.objectKey(session))
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (s PresignedStore) versions(ctx context.Context, session, id string, confirmed bool) ([]Item, error) {
	if s.catalog == nil || !validSession(session) || !ValidID(id) {
		return nil, domain.ErrInvalidInput
	}
	rows, err := s.catalog.QueryContext(ctx, `SELECT object_key, item FROM media_objects
		WHERE session = ? AND id = ? AND confirmed = ? ORDER BY stored_at DESC, rowid DESC`, session, id, confirmed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Item
	for rows.Next() {
		var key string
		var raw []byte
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, err
		}
		var item Item
		if json.Unmarshal(raw, &item) != nil || item.ID != id || item.objectKey(session) != key {
			return nil, domain.ErrInvalidInput
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

// A late expiry retry must not delete a replacement with the same message ID.
func (item Item) objectKey(session string) string {
	return session + "/" + item.ID + "/" + strconv.FormatInt(item.StoredAt.UnixNano(), 10) + "-" + item.SHA256
}

func (s PresignedStore) Put(ctx context.Context, session string, item Item, data []byte) error {
	if !item.matches(data) {
		return domain.ErrInvalidInput
	}
	_, err := s.request(ctx, http.MethodPut, session, item, data)
	return err
}

func (s PresignedStore) Get(ctx context.Context, session string, item Item) ([]byte, error) {
	return s.request(ctx, http.MethodGet, session, item, nil)
}

// Expire confirms deletion only after the object store acknowledges it.
func (s PresignedStore) Expire(ctx context.Context, session string, item Item, maxAge time.Duration, now time.Time) (bool, error) {
	if maxAge <= 0 || item.StoredAt.IsZero() {
		return false, domain.ErrInvalidInput
	}
	if now.Sub(item.StoredAt) < maxAge {
		return false, nil
	}
	_, err := s.request(ctx, http.MethodDelete, session, item, nil)
	return err == nil, err
}

func (s PresignedStore) request(ctx context.Context, method, session string, item Item, data []byte) ([]byte, error) {
	if s.URL == nil || !validSession(session) || !ValidID(item.ID) || item.StoredAt.IsZero() ||
		item.Size < 0 || item.Size > config.MaxMediaBytes || len(item.SHA256) != 2*sha256.Size {
		return nil, domain.ErrInvalidInput
	}
	if _, err := hex.DecodeString(item.SHA256); err != nil {
		return nil, domain.ErrInvalidInput
	}
	key := item.objectKey(session)
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	raw, err := s.URL(ctx, method, key)
	if err != nil {
		return nil, domain.ErrRemoteFailure
	}
	req, err := http.NewRequestWithContext(ctx, method, raw, bytes.NewReader(data))
	if err != nil || req.URL.Scheme != "https" || req.URL.Hostname() == "" || req.URL.User != nil || req.URL.RawQuery == "" {
		return nil, domain.ErrInvalidInput
	}
	var meta []byte
	if method == http.MethodPut && s.catalog != nil {
		// Record the key before sending. An interrupted PUT can be retried
		// without hiding an earlier successful upload of the same version.
		meta, err = json.Marshal(item)
		if err != nil {
			return nil, err
		}
		if _, err := s.catalog.ExecContext(ctx, `INSERT INTO media_objects
			(session, id, stored_at, object_key, item) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(object_key) DO NOTHING`, session, item.ID, item.StoredAt.UnixNano(), key, meta); err != nil {
			return nil, err
		}
	}
	// A single round trip never forwards signed credentials to a redirect.
	transport := s.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	req.Header.Set("Accept-Encoding", "identity")
	res, err := transport.RoundTrip(req)
	if err != nil {
		return nil, domain.ErrRemoteFailure
	}
	defer res.Body.Close()
	if method == http.MethodDelete {
		if res.StatusCode != http.StatusNoContent {
			return nil, domain.ErrRemoteFailure
		}
		if s.catalog != nil {
			_, err = s.catalog.ExecContext(ctx, "DELETE FROM media_objects WHERE object_key = ?", key)
		}
		return nil, err
	}
	if method == http.MethodGet && res.StatusCode == http.StatusNotFound {
		return nil, domain.ErrNotFound
	}
	if res.StatusCode != http.StatusOK {
		return nil, domain.ErrRemoteFailure
	}
	if method == http.MethodPut {
		if s.catalog != nil {
			var confirmed int
			err = s.catalog.QueryRowContext(ctx, `UPDATE media_objects SET confirmed = 1, item = ?
				WHERE object_key = ? RETURNING confirmed`, meta, key).Scan(&confirmed)
		}
		return nil, err
	}
	data = make([]byte, item.Size)
	if _, err := io.ReadFull(res.Body, data); err != nil {
		return nil, domain.ErrRemoteFailure
	}
	// The stream must end cleanly at the recorded size, even with chunked transfers.
	if _, err := io.ReadFull(res.Body, make([]byte, 1)); err != io.EOF || !item.matches(data) {
		return nil, domain.ErrRemoteFailure
	}
	return data, nil
}
