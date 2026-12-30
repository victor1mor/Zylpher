package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/victor1mor/Zylpher/client"
	"github.com/victor1mor/Zylpher/internal/domain"
)

func (c integration) replyJob(ctx context.Context, db *sql.DB, digest [sha256.Size]byte, id int, key string) error {
	if id <= 0 || c.agent <= 0 || c.zylpherPort == 0 || strings.TrimSpace(c.apiKey) == "" {
		return errors.New("invalid local reply route")
	}
	source, original, err := c.selected(ctx, db, digest)
	if err != nil {
		return err
	}
	var confirmed int
	if err := db.QueryRowContext(ctx, `SELECT message_id FROM chatwoot_deliveries JOIN chatwoot_receipts USING(source)
		WHERE source = ? AND digest = ? AND endpoint = ? AND state = 'sent'`,
		source, digest[:], c.endpoint()).Scan(&confirmed); err != nil || confirmed <= 0 || confirmed >= id {
		return errors.New("Chatwoot original not confirmed")
	}
	text, err := c.agentText(ctx, db, source, confirmed, id, original.Timestamp)
	if err != nil {
		return err
	}
	fingerprint := sha256.Sum256(fmt.Appendf(nil, "%x:%s:%d:%s", digest, c.endpoint(), c.agent, text))
	return c.sendVerified(ctx, db, original, text, key, fingerprint)
}

func (c integration) agentKey(id int) string {
	return fmt.Sprintf("chatwoot:%x:%d", sha256.Sum256([]byte(c.endpoint())), id)
}

func (c integration) legacyAgentKey(id int) string {
	return fmt.Sprintf("chatwoot:%d:%d", c.account, id)
}

// Poll only after our first confirmed receipt. The cursor is an optimization,
// never authority to send. replyJob re-reads and checks both sides of the quote.
func (c integration) pollReplies(ctx context.Context, db *sql.DB) error {
	cursor, err := c.cursor(ctx, db)
	if err != nil {
		return err
	}
	var after int
	if cursor == "" {
		err = db.QueryRowContext(ctx, `SELECT coalesce(min(message_id),0) FROM chatwoot_receipts
			JOIN integration_jobs USING(source) WHERE route=? AND state!='skipped'`, c.route()).Scan(&after)
		if err != nil || after == 0 {
			return err
		}
	} else {
		after, err = strconv.Atoi(cursor)
		if err != nil || after <= 0 {
			return errors.New("invalid Chatwoot cursor")
		}
	}
	messages, err := c.readPage(ctx, db, "after="+strconv.Itoa(after))
	if err != nil || len(messages) == 0 {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, m := range messages {
		if m.ID <= after {
			return errors.New("invalid Chatwoot reply page")
		}
		var source string
		if m.fromAgent(c.agent) && m.Kind != nil && *m.Kind == 1 && m.Private != nil && !*m.Private && json.Unmarshal(m.Attributes["in_reply_to_external_id"], &source) == nil && source != "" && (m.Status == "sent" || m.Status == "pending") {
			// A persisted legacy job and its delivery claim keep the old key.
			// An equal numeric ID on another server does not own this route.
			var digest []byte
			var checking bool
			err := tx.QueryRowContext(ctx, `SELECT digest, p.source IS NOT NULL FROM integration_jobs
    LEFT JOIN chatwoot_receipts r USING(source)
    LEFT JOIN chatwoot_pending_receipts p USING(source)
    WHERE source=? AND route=? AND state!='skipped'
     AND (r.source IS NOT NULL OR p.source IS NOT NULL) AND NOT EXISTS(
					SELECT 1 FROM integration_jobs WHERE source IN (?,?) AND route=?)`,
				source, c.route(), c.agentKey(m.ID), c.legacyAgentKey(m.ID), c.route()).Scan(&digest, &checking)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if err == nil {
				// Keep the cursor before the quote until both sides are confirmed.
				if checking || m.Status == "pending" {
					break
				}
				if _, err := tx.ExecContext(ctx, `INSERT INTO integration_jobs(source,digest,route,state,agent_reply_id)
					VALUES(?,?,?,'ready',?)`, c.agentKey(m.ID), digest, c.route(), m.ID); err != nil {
					return err
				}
			}
		}
		after = m.ID
	}
	if err := c.saveCursor(ctx, tx, strconv.Itoa(after)); err != nil {
		return err
	}
	return tx.Commit()
}

func (c integration) sendVerified(ctx context.Context, db *sql.DB, original domain.ReceivedMessage, text, key string, fingerprint [sha256.Size]byte) error {
	target := fmt.Sprintf("http://127.0.0.1:%d", c.zylpherPort)
	sdk, err := client.New(target, c.apiKey, nil)
	if err != nil {
		return err
	}
	if claimed, err := claimDelivery(ctx, db, key, target, fingerprint); err != nil || !claimed {
		return err
	}
	to := conversationAddress(original.From)
	result, err := sdk.SendVerifiedText(ctx, original.Session, client.SendVerifiedTextRequest{
		Owner: original.To, To: to, Text: text,
	})
	var rejected *client.APIError
	if errors.As(err, &rejected) && rejected.StatusCode == http.StatusUnauthorized && rejected.Code == "unauthorized" {
		// RequireAPIKey rejects before reaching the engine. Other failures may have sent.
		if _, err := db.ExecContext(ctx, `UPDATE chatwoot_deliveries SET state = 'retry' WHERE source = ?`, key); err != nil {
			return err
		}
		return errors.New("Zylpher rejected API key")
	}
	if err != nil || result.Status != "sent" || result.ID == "" || result.Session != original.Session || result.To != to {
		return errors.New("unconfirmed Zylpher delivery")
	}
	_, err = db.ExecContext(ctx, `UPDATE chatwoot_deliveries SET state = 'sent' WHERE source = ?`, key)
	return err
}

func (c integration) readPage(ctx context.Context, db *sql.DB, cursor string) ([]chatwootMessage, error) {
	var page struct{ Payload []chatwootMessage }
	if err := c.readChatwoot(ctx, db, c.endpoint()+"?"+cursor, &page); err != nil {
		return nil, err
	}
	return page.Payload, c.checkMessages(ctx, db, page.Payload)
}

func (c integration) readChatwoot(ctx context.Context, db *sql.DB, endpoint string, page any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := chatwootHTTP.Do(req)
	if err != nil {
		return errors.New("Chatwoot read failed")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("Chatwoot returned HTTP %d", res.StatusCode)
	}
	return readProviderJSON(ctx, db, res.Body, page)
}

// ponytail: at most two targeted reads, never walk the whole conversation.
func (c integration) agentText(ctx context.Context, db *sql.DB, source string, confirmed, id int, since time.Time) (string, error) {
	var text string
	for _, through := range []int{id, confirmed} {
		messages, err := c.readPage(ctx, db, fmt.Sprintf("before=%d", uint64(through)+1))
		if err != nil {
			return "", err
		}
		var original bool
		for _, m := range messages {
			if m.ID > through {
				return "", errors.New("message outside requested Chatwoot page")
			}
			if m.Source == source || m.ID == confirmed {
				if original || m.Source != source || m.ID != confirmed ||
					m.Kind == nil || !m.incomingReceipt() {
					return "", errors.New("ambiguous Chatwoot original")
				}
				original = true
			}
			if m.ID != id {
				continue
			}
			if text != "" || !m.fromAgent(c.agent) ||
				m.Kind == nil || *m.Kind != 1 || m.Private == nil || *m.Private || m.Source != "" || m.Echo != "" ||
				m.Created < since.Unix() || m.Created > time.Now().Unix() || m.Status != "sent" ||
				m.Format != "text" || strings.TrimSpace(m.Content) == "" || len(m.Attachments) != 0 || m.Attachment != nil ||
				string(m.Attributes["in_reply_to"]) != strconv.Itoa(confirmed) ||
				string(m.Attributes["in_reply_to_external_id"]) != strconv.Quote(source) || len(m.Attributes) != 2 || len(m.Additional) != 0 {
				return "", errors.New("message outside selected Chatwoot reply")
			}
			text = m.Content
		}
		if text == "" {
			return "", errors.New("Chatwoot reply not found")
		}
		if original {
			return text, nil
		}
	}
	return "", errors.New("Chatwoot original not found")
}
