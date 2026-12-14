package engine

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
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

func (w *WhatsApp) recordSentChat(ctx context.Context, chat types.JID, at time.Time) {
	if device := w.client.Store.ID; device != nil && !at.IsZero() {
		w.recordChat(ctx, *device, chat, at)
	}
}

func (w *WhatsApp) recordChat(ctx context.Context, device, chat types.JID, at time.Time) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	_, err := w.chatDB.ExecContext(ctx, `
		INSERT INTO zylpher_chats (device_jid, chat_jid, last_message_ms) VALUES (?, ?, ?)
		ON CONFLICT (device_jid, chat_jid) DO UPDATE
		SET last_message_ms = excluded.last_message_ms
		WHERE excluded.last_message_ms > zylpher_chats.last_message_ms
	`, device.String(), chat.ToNonAD().String(), at.UnixMilli())
	if err != nil {
		// A failed observation must not turn an accepted message into a retry.
		slog.Warn("failed to record WhatsApp chat activity")
	}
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
