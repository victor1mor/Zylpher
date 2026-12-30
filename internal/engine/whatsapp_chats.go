package engine

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// Using the device database gives the catalog the same lifetime as the pairing.
func createChatTable(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS zylpher_timers (
			device_jid TEXT NOT NULL REFERENCES whatsmeow_device(jid) ON DELETE CASCADE,
			chat_jid TEXT NOT NULL,
			seconds INTEGER,
			changed_at INTEGER NOT NULL,
			PRIMARY KEY (device_jid, chat_jid)
		);
        CREATE TABLE IF NOT EXISTS zylpher_chat_sync (
            device_jid TEXT NOT NULL REFERENCES whatsmeow_device(jid) ON DELETE CASCADE,
            chat_jid TEXT NOT NULL,
            at_ms INTEGER NOT NULL, unread INTEGER, marked BOOLEAN NOT NULL,
            archived BOOLEAN NOT NULL, pinned BOOLEAN NOT NULL, mute_until INTEGER NOT NULL,
            PRIMARY KEY (device_jid,chat_jid)
        );
		CREATE TABLE IF NOT EXISTS zylpher_chat_local (
			device_jid TEXT NOT NULL REFERENCES whatsmeow_device(jid) ON DELETE CASCADE,
			chat_jid TEXT NOT NULL,
			action TEXT NOT NULL,
			list_name TEXT NOT NULL,
			PRIMARY KEY (device_jid, chat_jid, action, list_name)
		);
		CREATE TABLE IF NOT EXISTS zylpher_chats (
			device_jid TEXT NOT NULL REFERENCES whatsmeow_device(jid) ON DELETE CASCADE,
			chat_jid TEXT NOT NULL,
			last_message_ms INTEGER NOT NULL,
			PRIMARY KEY (device_jid, chat_jid)
		)
	`)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// A blocked writer, its queued retry and the list reader can run concurrently.
// Open these connections before traffic, without increasing the busy timeout.
func prepareChatReaders(ctx context.Context, db *sql.DB) error {
	count := 3
	if limit := db.Stats().MaxOpenConnections; limit > 0 {
		count = min(count, limit)
	}
	db.SetMaxIdleConns(count)
	for range count {
		conn, err := db.Conn(ctx)
		if err != nil {
			return err
		}
		defer conn.Close()
		var exists bool
		if err := conn.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM zylpher_chats)").Scan(&exists); err != nil {
			return err
		}
	}
	return nil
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

// The caller holds w.mu until the queue or the direct write finishes.
func (w *WhatsApp) recordSentChat(chat types.JID, at time.Time) {
	if device := w.client.Store.GetJID(); !device.IsEmpty() && !at.IsZero() {
		id := chat.ToNonAD().String()
		q := &w.pending
		q.mu.Lock()
		ctx := q.active
		if ctx.Err() != nil {
			q.mu.Unlock()
			return
		}
		queued := q.enqueue(device.String(), id, at.UnixMilli())
		// A timeout can be reported after commit, even if the read-back fails.
		q.wakeUp()
		q.mu.Unlock()
		if !queued {
			w.recordChat(ctx, device, chat, at, true)
		}
	}
}

func (w *WhatsApp) recordChat(ctx context.Context, device, chat types.JID, at time.Time, retry bool) {
	start := time.Now()
	p := pendingChat{device: device.String(), chat: chat.ToNonAD().String(), at: at.UnixMilli()}
	var cause string
	for attempt := 1; ; attempt++ {
		err := w.writeChats(ctx, p)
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

func (w *WhatsApp) writeChats(ctx context.Context, chats ...pendingChat) error {
	if len(chats) == 0 {
		return nil
	}
	args := make([]any, 0, 3*len(chats))
	for _, p := range chats {
		args = append(args, p.device, p.chat, p.at)
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_, err := w.chatDB.ExecContext(ctx, `
		INSERT INTO zylpher_chats (device_jid, chat_jid, last_message_ms) VALUES (?, ?, ?)`+strings.Repeat(",(?, ?, ?)", len(chats)-1)+`
		ON CONFLICT (device_jid, chat_jid) DO UPDATE
		SET last_message_ms = excluded.last_message_ms
		WHERE excluded.last_message_ms > zylpher_chats.last_message_ms
	`, args...)
	return err
}

func (w *WhatsApp) savePendingChats(ctx context.Context, batch []pendingChat) int {
	err := w.writeChats(ctx, batch...)
	if err == nil {
		// A newer timestamp already in the catalog also covers the queued row.
		return len(batch)
	}
	dbErr, ok := errors.AsType[*sqlite.Error](err)
	if len(batch) == 1 || ctx.Err() != nil || !ok || dbErr.Code()&0xff != sqlite3.SQLITE_CONSTRAINT {
		return 0
	}
	// A rejected row can roll back the whole statement. Recover the valid prefix.
	for i, p := range batch {
		if w.writeChats(ctx, p) != nil {
			return i
		}
	}
	return len(batch)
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
	settings, err := w.chatSettings(ctx, device, latest)
	if err != nil {
		return nil, err
	}
	chats := make([]domain.Chat, 0, len(latest))
	for jid, at := range latest {
		item := settings[jid]
		if w.recordTextHistory && item.LocalUnreadCount == nil {
			item.LocalUnreadCount = new(int64)
		}
		item.JID = jid
		item.LastMessageAt = time.UnixMilli(at).UTC()
		chats = append(chats, item)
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
