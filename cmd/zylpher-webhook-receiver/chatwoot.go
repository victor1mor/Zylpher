package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

func (c integration) endpoint() string {
	return fmt.Sprintf("%s/api/v1/accounts/%d/conversations/%d/messages", c.base, c.account, c.conversation)
}

// Call only after independently checking the destination for this source_id.
func (c integration) confirmNotReceived(ctx context.Context, db *sql.DB, digest [sha256.Size]byte, source string) error {
	var confirmed string
	return db.QueryRowContext(ctx, `UPDATE chatwoot_deliveries SET state = 'retry'
		WHERE state = 'unconfirmed' AND source = ? AND digest = ? AND endpoint = ?
		RETURNING source`, source, digest[:], c.endpoint()).Scan(&confirmed)
}

func ensureDeliveries(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS chatwoot_deliveries (
		source TEXT PRIMARY KEY, digest BLOB NOT NULL, endpoint TEXT NOT NULL, state TEXT NOT NULL
	);
	CREATE TABLE IF NOT EXISTS chatwoot_receipts (
		source TEXT PRIMARY KEY REFERENCES chatwoot_deliveries(source), message_id INTEGER NOT NULL
	)`); err != nil {
		return err
	}
	return nil
}

func claimDelivery(ctx context.Context, db *sql.DB, source, endpoint string, digest [sha256.Size]byte) (bool, error) {
	if err := ensureDeliveries(ctx, db); err != nil {
		return false, err
	}
	// Claim before HTTP. A crash or uncertain response requires reconciliation:
	// source_id correlates messages but is not an idempotency guarantee.
	result, err := db.ExecContext(ctx, `INSERT INTO chatwoot_deliveries VALUES (?, ?, ?, 'sending')
		ON CONFLICT(source) DO UPDATE SET state = 'sending'
		WHERE state = 'retry' AND digest = excluded.digest AND endpoint = excluded.endpoint`, source, digest[:], endpoint)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if n == 0 {
		var sent bool
		if err := db.QueryRowContext(ctx, `SELECT state = 'sent' AND endpoint = ? AND digest = ?
			FROM chatwoot_deliveries WHERE source = ?`, endpoint, digest[:], source).Scan(&sent); err != nil {
			return false, err
		}
		if !sent {
			return false, errors.New("delivery requires reconciliation")
		}
		return false, nil
	}
	return true, nil
}

var chatwootHTTP = http.Client{
	Timeout:       5 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func readProviderJSON(ctx context.Context, db *sql.DB, r io.Reader, dest any) error {
	body, err := io.ReadAll(io.LimitReader(r, maxEventBytes+1))
	if err != nil || len(body) > maxEventBytes || !utf8.Valid(body) || json.Unmarshal(body, dest) != nil {
		return errors.New("invalid provider response")
	}
	// encoding/json merges repeated keys, including a later id or private=false.
	var duplicate bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM json_tree(?)
		GROUP BY parent, lower(key) HAVING count(*) > 1)`, string(body)).Scan(&duplicate); err != nil || duplicate {
		return errors.New("ambiguous provider response")
	}
	return nil
}

func (c integration) forward(ctx context.Context, db *sql.DB, digest [sha256.Size]byte) error {
	if c.account <= 0 || c.conversation <= 0 || strings.TrimSpace(c.token) == "" || c.base == "" {
		return errors.New("invalid Chatwoot route")
	}
	source, text, err := c.selected(ctx, db, digest)
	if err != nil {
		return err
	}
	endpoint := c.endpoint()
	if claimed, err := claimDelivery(ctx, db, source, endpoint, digest); err != nil || !claimed {
		return err
	}
	payload, _ := json.Marshal(map[string]any{
		"message_type": "incoming", "content_type": "text", "private": false,
		"content": text.Text, "source_id": source,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := chatwootHTTP.Do(req)
	if err != nil {
		return errors.New("unconfirmed Chatwoot delivery")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		state := "unconfirmed"
		if rejectedBeforeSend(res.StatusCode) {
			state = "retry"
		}
		if _, err := db.ExecContext(ctx, `UPDATE chatwoot_deliveries SET state = ? WHERE source = ?`, state, source); err != nil {
			return err
		}
		return fmt.Errorf("Chatwoot returned HTTP %d", res.StatusCode)
	}
	var ack struct {
		ID           int
		Status       string
		Account      int    `json:"account_id"`
		Conversation int    `json:"conversation_id"`
		Source       string `json:"source_id"`
	}
	if readProviderJSON(ctx, db, res.Body, &ack) != nil || ack.ID <= 0 || ack.Status == "failed" ||
		ack.Account != c.account || ack.Conversation != c.conversation || ack.Source != source {
		return errors.New("invalid Chatwoot receipt")
	}
	// Older deliveries retain their state but cannot authorize replies without a receipt.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO chatwoot_receipts (source, message_id) VALUES (?, ?)`, source, ack.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE chatwoot_deliveries SET state = 'sent' WHERE source = ?`, source); err != nil {
		return err
	}
	return tx.Commit()
}
