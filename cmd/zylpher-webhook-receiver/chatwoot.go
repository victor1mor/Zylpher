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
	"strconv"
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
	CREATE TABLE IF NOT EXISTS chatwoot_pending_receipts (
		source TEXT PRIMARY KEY REFERENCES chatwoot_deliveries(source),
		message_id INTEGER NOT NULL, inbox_id INTEGER NOT NULL
	);
	CREATE TABLE IF NOT EXISTS chatwoot_receipts (
		source TEXT PRIMARY KEY REFERENCES chatwoot_deliveries(source), message_id INTEGER NOT NULL
	)`); err != nil {
		return err
	}
	return nil
}

var errCheckReceipt = errors.New("Chatwoot receipt awaiting account verification")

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
		var state string
		err := db.QueryRowContext(ctx, `SELECT state FROM chatwoot_deliveries
			WHERE source = ? AND endpoint = ? AND digest = ?`, source, endpoint, digest[:]).Scan(&state)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
		if state == "checking" {
			return false, errCheckReceipt
		}
		if state != "sent" {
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

// Chatwoot CE omits account_id on individual messages. In that case verify
// the account, display ID and inbox with one conversation lookup per page.
// An explicit account mismatch (including zero or null) is never repaired.
type chatwootMessage struct {
	Inbox           int `json:"inbox_id"`
	ID              int
	SenderID        json.RawMessage `json:"sender_id"`
	AccountID       json.RawMessage `json:"account_id"`
	Conversation    int             `json:"conversation_id"`
	Kind            *int            `json:"message_type"`
	Created         int64           `json:"created_at"`
	Private         *bool
	Status, Content string
	Format          string          `json:"content_type"`
	SenderType      json.RawMessage `json:"sender_type"`
	Sender          *struct {
		ID   int
		Type string
	}
	Source      string `json:"source_id"`
	Echo        string `json:"echo_id"`
	Attachment  json.RawMessage
	Attachments []json.RawMessage
	Attributes  map[string]json.RawMessage `json:"content_attributes"`
	Additional  map[string]any             `json:"additional_attributes"`
}

// Legacy replies omit these fields. Never accept contradictory metadata.
func (m chatwootMessage) incomingReceipt() bool {
	return (m.Kind == nil || *m.Kind == 0) && (m.Private == nil || !*m.Private) &&
		(m.Status == "" || m.Status == "sent" || m.Status == "delivered" || m.Status == "read")
}

func (m chatwootMessage) fromAgent(id int) bool {
	nested := m.Sender != nil && m.Sender.ID == id && m.Sender.Type == "user"
	if m.SenderID == nil && m.SenderType == nil {
		return nested
	}
	return string(m.SenderID) == strconv.Itoa(id) && string(m.SenderType) == `"User"` && (m.Sender == nil || nested)
}

func (c integration) checkMessages(ctx context.Context, db *sql.DB, messages []chatwootMessage) error {
	var scope struct {
		ID      int
		Account int `json:"account_id"`
		Inbox   int `json:"inbox_id"`
	}
	var inbox int
	for _, m := range messages {
		if m.Inbox < 0 || m.Inbox != 0 && inbox != 0 && m.Inbox != inbox {
			return errors.New("mixed Chatwoot inboxes")
		}
		if m.Inbox != 0 {
			inbox = m.Inbox
		}
		if m.ID <= 0 || m.Conversation != c.conversation {
			return errors.New("invalid Chatwoot conversation")
		}
		if m.AccountID != nil {
			if string(m.AccountID) != strconv.Itoa(c.account) {
				return errors.New("invalid Chatwoot account")
			}
			continue
		}
		if scope.Inbox == 0 {
			if m.Inbox <= 0 {
				return errors.New("missing Chatwoot scope")
			}
			if err := c.readChatwoot(ctx, db, strings.TrimSuffix(c.endpoint(), "/messages"), &scope); err != nil {
				return err
			}
		}
		if scope.ID != c.conversation || scope.Account != c.account || scope.Inbox <= 0 || scope.Inbox != m.Inbox {
			return errors.New("invalid Chatwoot scope")
		}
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
	claimed, err := claimDelivery(ctx, db, source, endpoint, digest)
	if errors.Is(err, errCheckReceipt) {
		ack := chatwootMessage{Conversation: c.conversation}
		if err := db.QueryRowContext(ctx, `SELECT message_id, inbox_id FROM chatwoot_pending_receipts
			WHERE source = ?`, source).Scan(&ack.ID, &ack.Inbox); err != nil {
			return err
		}
		return c.confirmReceipt(ctx, db, source, ack)
	}
	if err != nil || !claimed {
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
	var ack chatwootMessage
	if readProviderJSON(ctx, db, res.Body, &ack) != nil || !ack.incomingReceipt() ||
		ack.Source != source || ack.ID <= 0 || ack.Conversation != c.conversation {
		return errors.New("invalid Chatwoot receipt")
	}
	if ack.AccountID == nil && ack.Inbox > 0 {
		// Save only the identifiers needed to retry the read. The receipt must
		// not authorize replies until the account and inbox have been verified.
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err := tx.QueryRowContext(ctx, `UPDATE chatwoot_deliveries SET state='checking'
			WHERE source = ? AND state = 'sending' AND digest = ? AND endpoint = ? RETURNING source`, source, digest[:], endpoint).Scan(&source); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO chatwoot_pending_receipts (source, message_id, inbox_id)
			VALUES (?, ?, ?)`, source, ack.ID, ack.Inbox); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return c.confirmReceipt(ctx, db, source, ack)
}

func (c integration) confirmReceipt(ctx context.Context, db *sql.DB, source string, ack chatwootMessage) error {
	if err := c.checkMessages(ctx, db, []chatwootMessage{ack}); err != nil {
		return err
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
	if ack.AccountID == nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM chatwoot_pending_receipts WHERE source = ?`, source); err != nil {
			return err
		}
	}
	if err := tx.QueryRowContext(ctx, `UPDATE chatwoot_deliveries SET state='sent'
		WHERE source = ? AND state IN ('sending', 'checking') RETURNING source`, source).Scan(&source); err != nil {
		return err
	}
	return tx.Commit()
}
