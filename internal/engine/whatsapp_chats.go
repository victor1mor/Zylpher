package engine

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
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

// Each sender waits for the previous write before sending, never after the
// acknowledgement. Capture the device now and keep the HTTP request out of the job.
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
		w.sentChat.Go(func() {
			saved := w.recordChat(ctx, device, chat, at, true)
			if queued && (!saved || !q.complete(ctx, id, at.UnixMilli())) {
				q.wakeUp()
			}
		})
	}
}

func (w *WhatsApp) recordChat(ctx context.Context, device, chat types.JID, at time.Time, retry bool) bool {
	start := time.Now()
	var cause string
	for attempt := 1; ; attempt++ {
		err := w.writeChat(ctx, device.String(), chat.ToNonAD().String(), at.UnixMilli())
		if err == nil {
			if attempt > 1 {
				slog.Info("recovered WhatsApp chat activity", "duration", time.Since(start), "cause", cause)
			}
			return true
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
			return false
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
	rows, err := w.chatDB.QueryContext(ctx, `
		SELECT chat_jid, last_message_ms FROM zylpher_chats WHERE device_jid = ?
		ORDER BY last_message_ms DESC, chat_jid ASC
	`, device.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	chats := []domain.Chat{}
	for rows.Next() {
		var chat domain.Chat
		var at int64
		if err := rows.Scan(&chat.JID, &at); err != nil {
			return nil, err
		}
		chat.LastMessageAt = time.UnixMilli(at).UTC()
		chats = append(chats, chat)
	}
	return chats, rows.Err()
}
