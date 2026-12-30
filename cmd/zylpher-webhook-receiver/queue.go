package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
)

func initQueue(ctx context.Context, db *sql.DB) error {
	if err := ensureDeliveries(ctx, db); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS integration_jobs (
		source TEXT PRIMARY KEY, digest BLOB NOT NULL, route TEXT NOT NULL,
		state TEXT NOT NULL, answer TEXT NOT NULL DEFAULT '', agent_reply_id INTEGER NOT NULL DEFAULT 0
	);
	CREATE INDEX IF NOT EXISTS integration_pending ON integration_jobs(route) WHERE state NOT IN ('done','skipped');
	CREATE TABLE IF NOT EXISTS integration_cursor (route TEXT PRIMARY KEY, cursor TEXT NOT NULL)`)
	return err
}

// No retroactive exports when an operator enables a route or changes providers.
// Persist the event and its work together before acknowledging the webhook.
func (c *integration) record(ctx context.Context, db *sql.DB, digest [32]byte, body []byte) error {
	const insert = `INSERT INTO events (digest, body) VALUES (?, ?) ON CONFLICT(digest) DO NOTHING`
	var source string
	if c != nil {
		source, _ = c.match(body)
	}
	if source == "" {
		_, err := db.ExecContext(ctx, insert, digest[:], body)
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, insert, digest[:], body)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 1 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO integration_jobs(source,digest,route,state)
			VALUES(?,?,?,'ready') ON CONFLICT(source) DO NOTHING`, source, digest[:], c.route()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (c integration) run(ctx context.Context, db *sql.DB) {
	var poll time.Time
	for ctx.Err() == nil {
		if c.provider == "chatwoot" && c.autoReply && !time.Now().Before(poll) {
			if err := c.pollReplies(ctx, db); err != nil {
				log.Print("Chatwoot reply poll failed")
			}
			poll = time.Now().Add(10 * time.Second)
		}
		worked, err := c.next(ctx, db)
		if err == nil && worked {
			continue
		}
		delay := time.Second
		if err != nil {
			// Never log provider payloads, URLs, credentials or conversation identifiers.
			log.Print("integration delivery pending; inspect -pending before retrying")
			delay = 30 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func rejectedBeforeSend(status int) bool {
	return status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusTooManyRequests
}

// ponytail: one ordered worker. A missing acknowledgement blocks later
// turns until reconciliation instead of repeating a possibly paid request.
func (c integration) next(ctx context.Context, db *sql.DB) (bool, error) {
	var source, state, answer string
	var raw []byte
	var id int
	err := db.QueryRowContext(ctx, `SELECT source,digest,state,answer,agent_reply_id FROM integration_jobs
		WHERE route=? AND state NOT IN ('done','skipped') ORDER BY rowid LIMIT 1`, c.route()).Scan(&source, &raw, &state, &answer, &id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if len(raw) != sha256.Size {
		return false, errors.New("invalid queued digest")
	}
	digest := [sha256.Size]byte(raw)
	if state == "sending" {
		return false, errors.New("provider requires reconciliation")
	}
	if c.provider == "chatwoot" {
		if id != 0 {
			if !c.autoReply || source != c.agentKey(id) && source != c.legacyAgentKey(id) {
				return false, errConfig
			}
			err = c.replyJob(ctx, db, digest, id, source)
		} else {
			err = c.forward(ctx, db, digest)
		}
	} else {
		key, original, e := c.selected(ctx, db, digest)
		if e != nil || key != source {
			return false, errors.New("queued event mismatch")
		}
		switch state {
		case "ready":
			return true, c.callBot(ctx, db, source, original)
		case "reply":
			if !c.autoReply || answer == "" {
				return false, errConfig
			}
			fingerprint := sha256.Sum256(fmt.Appendf(nil, "%x:%s:%s", digest, c.route(), answer))
			err = c.sendVerified(ctx, db, original, answer, source, fingerprint)
		default:
			return false, errors.New("invalid queue state")
		}
	}
	if err != nil {
		return false, err
	}
	_, err = db.ExecContext(ctx, `UPDATE integration_jobs SET state='done',answer='' WHERE source=?`, source)
	return true, err
}

func (c integration) cursor(ctx context.Context, db *sql.DB) (string, error) {
	var cursor string
	err := db.QueryRowContext(ctx, `SELECT cursor FROM integration_cursor WHERE route=?`, c.route()).Scan(&cursor)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return cursor, err
}

func (c integration) saveCursor(ctx context.Context, tx *sql.Tx, cursor string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO integration_cursor(route,cursor) VALUES (?,?)
		ON CONFLICT(route) DO UPDATE SET cursor=excluded.cursor`, c.route(), cursor)
	return err
}

func (c integration) resolve(ctx context.Context, db *sql.DB, retry, skip string, out io.Writer) error {
	if retry == "" && skip == "" {
		rows, err := db.QueryContext(ctx, `SELECT source,j.state,coalesce(d.state,'-') FROM integration_jobs j
			LEFT JOIN chatwoot_deliveries d USING(source)
			WHERE j.route=? AND j.state NOT IN ('done','skipped') ORDER BY j.rowid`, c.route())
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var key, stage, claim string
			if err := rows.Scan(&key, &stage, &claim); err != nil {
				return err
			}
			if _, err := fmt.Fprintln(out, key, stage, claim); err != nil {
				return err
			}
		}
		return rows.Err()
	}
	var key string
	if skip != "" {
		return db.QueryRowContext(ctx, `UPDATE integration_jobs SET state='skipped',answer=''
			WHERE source=? AND route=? AND state NOT IN ('done','skipped') RETURNING source`, skip, c.route()).Scan(&key)
	}
	err := db.QueryRowContext(ctx, `UPDATE integration_jobs SET state='ready'
		WHERE source=? AND route=? AND state='sending' RETURNING source`, retry, c.route()).Scan(&key)
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return db.QueryRowContext(ctx, `UPDATE chatwoot_deliveries SET state='retry'
		WHERE source=? AND state IN ('unconfirmed','sending') AND EXISTS (
		SELECT 1 FROM integration_jobs WHERE route=? AND source=? AND state IN ('ready','reply')) RETURNING source`, retry, c.route(), retry).Scan(&key)
}
