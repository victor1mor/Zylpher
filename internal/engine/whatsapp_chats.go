package engine

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// Using the device database gives the catalog the same lifetime as the pairing.
func createChatTable(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS zylpher_timers (
			device_jid TEXT NOT NULL REFERENCES whatsmeow_device(jid) ON DELETE CASCADE,
			chat_jid TEXT NOT NULL,
			seconds INTEGER,
			changed_at INTEGER NOT NULL,
			PRIMARY KEY (device_jid, chat_jid)
		);
		CREATE TABLE IF NOT EXISTS zylpher_chats (
			device_jid TEXT NOT NULL REFERENCES whatsmeow_device(jid) ON DELETE CASCADE,
			chat_jid TEXT NOT NULL,
			last_message_ms INTEGER NOT NULL,
			PRIMARY KEY (device_jid, chat_jid)
		)
	`)
	return err
}

func liveChatMessage(message *events.Message) bool {
	return message.Message != nil && message.SourceWebMsg == nil && !message.IsEdit &&
		message.Message.GetProtocolMessage() == nil &&
		validChatJID(message.Info.Chat) && !message.Info.Timestamp.IsZero()
}

func validChatJID(jid types.JID) bool {
	return jid.User != "" && (jid.Server == types.DefaultUserServer ||
		jid.Server == types.HiddenUserServer || jid.Server == types.GroupServer)
}

// The session worker owns all durable writes, including the first attempt.
func (w *WhatsApp) recordSentChat(chat types.JID, at time.Time) {
	if device := w.client.Store.GetJID(); !device.IsEmpty() && !at.IsZero() {
		id := chat.ToNonAD().String()
		q := &w.pending
		q.mu.Lock()
		defer q.mu.Unlock()
		ctx := q.active
		if ctx.Err() != nil {
			return
		}
		queued := q.enqueue(device.String(), id, at.UnixMilli())
		// A timeout can be reported after commit, even if the read-back fails.
		q.wakeUp()
		if queued {
			return
		}
		w.sentChat.Go(func() { w.recordChat(ctx, device, chat, at, true) })
	}
}

func (w *WhatsApp) recordChat(ctx context.Context, device, chat types.JID, at time.Time, retry bool) {
	start := time.Now()
	var cause string
	for attempt := 1; ; attempt++ {
		err := w.writeChat(ctx, device.String(), chat.ToNonAD().String(), at.UnixMilli())
		if err == nil {
			if attempt > 1 {
				slog.Info("recovered WhatsApp chat activity", "duration", time.Since(start), "cause", cause)
			}
			return
		}
		// Never log the raw error, which may include identifiers or a file path.
		cause = "database"
		temporary := errors.Is(err, context.DeadlineExceeded)
		if temporary {
			cause = "timeout"
		} else if sqliteErr, ok := errors.AsType[*sqlite.Error](err); ok {
			cause = fmt.Sprintf("sqlite_%d", sqliteErr.Code())
			temporary = sqliteErr.Code()&0xff == sqlite3.SQLITE_BUSY
		}
		if !retry || !temporary || attempt == 2 {
			slog.Warn("failed to record WhatsApp chat activity", "attempts", attempt, "duration", time.Since(start), "cause", cause)
			return
		}
		// Stay in the same outgoing job. Only the catalog write is repeated.
		time.Sleep(250 * time.Millisecond)
	}
}

func (w *WhatsApp) writeChat(ctx context.Context, device, chat string, at int64) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_, err := w.chatDB.ExecContext(ctx, `
		INSERT INTO zylpher_chats (device_jid, chat_jid, last_message_ms) VALUES (?, ?, ?)
		ON CONFLICT (device_jid, chat_jid) DO UPDATE
		SET last_message_ms = excluded.last_message_ms
		WHERE excluded.last_message_ms > zylpher_chats.last_message_ms
	`, device, chat, at)
	return err
}

func (w *WhatsApp) ListChats(ctx context.Context, _ domain.Session) ([]domain.Chat, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	device := w.client.Store.ID
	if w.loggingOut || device == nil || !w.client.IsConnected() || !w.client.IsLoggedIn() {
		return nil, domain.ErrSessionNotWorking
	}
	return w.listChats(ctx, *device)
}

func (w *WhatsApp) listChats(ctx context.Context, device types.JID) ([]domain.Chat, error) {
	w.sentChat.Wait()
	q := &w.pending
	q.mu.Lock()
	active, pairing, reset := q.active, q.pairing, q.reset
	q.mu.Unlock()
	latest := make(map[string]int64)
	read := func(db *sql.DB, query string, args ...any) error {
		rows, err := db.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var jid string
			var at int64
			if err := rows.Scan(&jid, &at); err != nil {
				return err
			}
			if prev, ok := latest[jid]; !ok || at > prev {
				latest[jid] = at
			}
		}
		return rows.Err()
	}
	// Read pending first: a concurrent drain commits to the catalog before
	// removing the row. Reading in reverse order could miss both copies.
	if !reset {
		if err := read(q.db, "SELECT chat, at_ms FROM pending WHERE pairing = ? AND device = ?", pairing[:], device.String()); err != nil {
			return nil, err
		}
	}
	if err := read(w.chatDB, "SELECT chat_jid, last_message_ms FROM zylpher_chats WHERE device_jid = ?", device.String()); err != nil {
		return nil, err
	}
	chats := make([]domain.Chat, 0, len(latest))
	for jid, at := range latest {
		chats = append(chats, domain.Chat{JID: jid, LastMessageAt: time.UnixMilli(at).UTC()})
	}
	slices.SortFunc(chats, func(a, b domain.Chat) int {
		if order := b.LastMessageAt.Compare(a.LastMessageAt); order != 0 {
			return order
		}
		return cmp.Compare(a.JID, b.JID)
	})
	if active.Err() != nil {
		return nil, domain.ErrSessionNotWorking
	}
	return chats, nil
}
