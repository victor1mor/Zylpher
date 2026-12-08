package engine

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"go.mau.fi/whatsmeow/types"
)

func createTextHistoryTable(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS zylpher_received_texts (
			device_jid TEXT NOT NULL REFERENCES whatsmeow_device(jid) ON DELETE CASCADE,
			chat_jid TEXT NOT NULL,
			sender_jid TEXT NOT NULL,
			message_id TEXT NOT NULL,
			timestamp_ms INTEGER NOT NULL,
			body TEXT NOT NULL,
			PRIMARY KEY (device_jid, chat_jid, sender_jid, message_id)
		)
	`)
	return err
}

func (w *WhatsApp) recordReceivedText(device types.JID, info types.MessageInfo, text string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := w.chatDB.ExecContext(ctx, `
		INSERT INTO zylpher_received_texts (device_jid, chat_jid, sender_jid, message_id, timestamp_ms, body)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (device_jid, chat_jid, sender_jid, message_id) DO NOTHING
	`, device.String(), info.Chat.ToNonAD().String(), info.Sender.ToNonAD().String(), string(info.ID), info.Timestamp.UnixMilli(), text)
	if err != nil {
		// ponytail: best-effort capture after webhook dispatch; durable retries need a separate queue.
		slog.Warn("failed to record received WhatsApp text")
	}
}
