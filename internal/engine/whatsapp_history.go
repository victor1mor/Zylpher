package engine

import (
	"context"
	"database/sql"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow/types"
)

const textHistoryPageSize = 50

const insertReceivedText = `
	INSERT INTO zylpher_received_texts (device_jid, chat_jid, sender_jid, message_id, timestamp_ms, body, from_me, kind, local_unread)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT (device_jid, chat_jid, sender_jid, message_id) DO UPDATE
    SET body='',kind='revoked',edited_ms=0,local_unread=0,local_pinned=0,media_sha256=''
    WHERE excluded.kind='revoked' AND zylpher_received_texts.kind<>'revoked'
        AND zylpher_received_texts.from_me=excluded.from_me
`

func createTextHistoryTable(ctx context.Context, db *sql.DB, retentionEnabled bool) error {
	_, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS zylpher_received_texts (
			device_jid TEXT NOT NULL REFERENCES whatsmeow_device(jid) ON DELETE CASCADE,
			chat_jid TEXT NOT NULL,
			sender_jid TEXT NOT NULL,
			message_id TEXT NOT NULL,
			timestamp_ms INTEGER NOT NULL,
			body TEXT NOT NULL,
			PRIMARY KEY (device_jid, chat_jid, sender_jid, message_id)
		);
		CREATE INDEX IF NOT EXISTS zylpher_received_texts_by_chat
		ON zylpher_received_texts (device_jid, chat_jid, timestamp_ms DESC, sender_jid DESC, message_id DESC);
	`)
	if err != nil {
		return err
	}
	// Older databases have only received text. Existing bodies remain unchanged.
	for _, column := range []struct{ name, definition string }{
		{"from_me", "INTEGER NOT NULL DEFAULT 0"}, {"kind", "TEXT NOT NULL DEFAULT ''"}, {"edited_ms", "INTEGER NOT NULL DEFAULT 0"},
		{"local_unread", "INTEGER NOT NULL DEFAULT 0"}, {"local_pinned", "INTEGER NOT NULL DEFAULT 0"}, {"media_sha256", "TEXT NOT NULL DEFAULT ''"},
	} {
		var exists bool
		if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM pragma_table_info('zylpher_received_texts') WHERE name=?)", column.name).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			if _, err := db.ExecContext(ctx, "ALTER TABLE zylpher_received_texts ADD COLUMN "+column.name+" "+column.definition); err != nil {
				return err
			}
		}
	}
	_, err = db.ExecContext(ctx, `
		CREATE INDEX IF NOT EXISTS zylpher_received_texts_unread
		ON zylpher_received_texts (device_jid, chat_jid) WHERE local_unread=1
	`)
	if err != nil || !retentionEnabled {
		return err
	}
	_, err = db.ExecContext(ctx, `
		CREATE INDEX IF NOT EXISTS zylpher_received_texts_by_age
		ON zylpher_received_texts (device_jid, timestamp_ms)
	`)
	return err
}

func (w *WhatsApp) sweepTextHistory(ctx context.Context, cutoff time.Time) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.loggingOut || w.pairCancel != nil || !w.recordTextHistory {
		return 0, nil
	}
	device := w.client.Store.ID
	if device == nil {
		return 0, nil
	}
	if _, err := w.chatDB.ExecContext(ctx, `
		DELETE FROM zylpher_polls WHERE device_jid = ? AND created_ms < ?
	`, device.String(), cutoff.UnixMilli()); err != nil {
		return 0, err
	}
	// ponytail: indexed deletes per open session; consider batches if large backlogs exceed the timeout.
	result, err := w.chatDB.ExecContext(ctx, `
		DELETE FROM zylpher_received_texts WHERE device_jid = ? AND timestamp_ms < ?
	`, device.String(), cutoff.UnixMilli())
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (w *WhatsApp) ListTextHistory(ctx context.Context, chat string, period domain.TextHistoryPeriod, after *domain.TextHistoryPosition) ([]domain.ReceivedText, *domain.TextHistoryPosition, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	device := w.client.Store.ID
	if w.loggingOut || device == nil || !w.client.IsConnected() || !w.client.IsLoggedIn() {
		return nil, nil, domain.ErrSessionNotWorking
	}
	if !w.recordTextHistory {
		return nil, nil, domain.ErrHistoryDisabled
	}
	return w.listTextHistory(ctx, *device, chat, period, after)
}

func (w *WhatsApp) visibleHistorySQL() string {
	if w.extendedHistory {
		return " AND kind<>'revoked'"
	}
	return " AND from_me=0 AND kind=''"
}

func (w *WhatsApp) listTextHistory(ctx context.Context, device types.JID, chat string, period domain.TextHistoryPeriod, after *domain.TextHistoryPosition) ([]domain.ReceivedText, *domain.TextHistoryPosition, error) {
	query := `
		SELECT timestamp_ms, sender_jid, message_id, body, from_me, kind, edited_ms>0, local_pinned, media_sha256
		FROM zylpher_received_texts
		WHERE device_jid = ? AND chat_jid = ?
	` + w.visibleHistorySQL()
	args := []any{device.String(), chat}
	if period.LocalPinned {
		query += " AND local_pinned=1"
	}
	if period.Search != "" {
		query += " AND instr(body, ?) > 0"
		args = append(args, period.Search)
	}
	if period.FromMS != nil {
		query += " AND timestamp_ms >= ?"
		args = append(args, *period.FromMS)
	}
	if period.ToMS != nil {
		query += " AND timestamp_ms < ?"
		args = append(args, *period.ToMS)
	}
	if after != nil {
		query += " AND (timestamp_ms, sender_jid, message_id) < (?, ?, ?)"
		args = append(args, after.Timestamp.UnixMilli(), after.From, after.ID)
	}
	query += " ORDER BY timestamp_ms DESC, sender_jid DESC, message_id DESC LIMIT ?"
	rows, err := w.chatDB.QueryContext(ctx, query, append(args, textHistoryPageSize+1)...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	items := make([]domain.ReceivedText, 0, textHistoryPageSize)
	for rows.Next() {
		if len(items) == textHistoryPageSize {
			next := items[len(items)-1].TextHistoryPosition
			return items, &next, nil
		}
		var item domain.ReceivedText
		var timestampMS int64
		if err := rows.Scan(&timestampMS, &item.From, &item.ID, &item.Text, &item.FromMe, &item.Kind, &item.Edited, &item.LocalPinned, &item.MediaSHA256); err != nil {
			return nil, nil, err
		}
		if item.MediaSHA256 != "" {
			item.MediaID = mediaID(item.ID)
		}
		item.Timestamp = time.UnixMilli(timestampMS).UTC()
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return items, nil, nil
}

func receivedTextArgs(device types.JID, info types.MessageInfo, text, kind string, live bool) []any {
	if info.IsFromMe {
		info.Sender = device.ToNonAD()
	}
	return []any{device.String(), info.Chat.ToNonAD().String(), info.Sender.ToNonAD().String(), string(info.ID), info.Timestamp.UnixMilli(), text, info.IsFromMe, kind, live && !info.IsFromMe && kind != "revoked"}
}
