package engine

import (
	"context"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow/types"
)

// These preferences belong to a pairing. They never produce a WhatsApp patch.
func (w *WhatsApp) changeLocalChat(ctx context.Context, device types.JID, c domain.ChatChange) error {
	switch c.Action {
	case "local_favorite", "local_alert", "local_list":
		query := "DELETE FROM zylpher_chat_local WHERE device_jid=? AND chat_jid=? AND action=? AND list_name=?"
		if *c.Enabled {
			query = "INSERT INTO zylpher_chat_local (device_jid,chat_jid,action,list_name) VALUES (?,?,?,?) ON CONFLICT DO NOTHING"
		}
		_, err := w.chatDB.ExecContext(ctx, query, device.String(), c.Chat, c.Action, c.List)
		return err
	case "local_pin_message", "local_unread":
		if !w.recordTextHistory {
			return domain.ErrHistoryDisabled
		}
	default:
		return domain.ErrInvalidInput
	}

	// Flag the actual rows so duplicate imports, retention and revocations
	// cannot leave behind a stale counter or a dangling message reference.
	target := " WHERE device_jid=? AND chat_jid=?" + w.visibleHistorySQL()
	args := []any{device.String(), c.Chat}
	var query string
	if c.Action == "local_pin_message" {
		query = "UPDATE zylpher_received_texts SET local_pinned=?" + target + " AND sender_jid=? AND message_id=?"
		args = []any{*c.Enabled, device.String(), c.Chat, c.Sender, c.ID}
	} else if *c.Enabled {
		query = "UPDATE zylpher_received_texts SET local_unread=1 WHERE rowid=(SELECT rowid FROM zylpher_received_texts" +
			target + " AND from_me=0 ORDER BY timestamp_ms DESC, sender_jid DESC, message_id DESC LIMIT 1)"
	} else {
		query = "UPDATE zylpher_received_texts SET local_unread=0" + target + " AND local_unread=1"
	}
	result, err := w.chatDB.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 && (c.Action == "local_pin_message" || *c.Enabled) {
		return domain.ErrNotFound
	}
	return err
}

func (w *WhatsApp) localChatSettings(ctx context.Context, device types.JID, settings map[string]domain.Chat) error {
	rows, err := w.chatDB.QueryContext(ctx, `SELECT chat_jid, action, list_name FROM zylpher_chat_local
		WHERE device_jid=? ORDER BY chat_jid, action, list_name`, device.String())
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var jid, action, list string
		if err := rows.Scan(&jid, &action, &list); err != nil {
			return err
		}
		c := settings[jid]
		switch action {
		case "local_favorite":
			c.LocalFavorite = true
		case "local_alert":
			c.LocalAlert = true
		case "local_list":
			if c.LocalLists == nil {
				c.LocalLists = new([]string)
			}
			*c.LocalLists = append(*c.LocalLists, list)
		}
		settings[jid] = c
	}
	if err := rows.Err(); err != nil || !w.recordTextHistory {
		return err
	}
	rows, err = w.chatDB.QueryContext(ctx, `SELECT chat_jid, COUNT(*) FROM zylpher_received_texts
		WHERE device_jid=? AND local_unread=1`+w.visibleHistorySQL()+" GROUP BY chat_jid", device.String())
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var jid string
		var count int64
		if err := rows.Scan(&jid, &count); err != nil {
			return err
		}
		c := settings[jid]
		c.LocalUnreadCount = &count
		settings[jid] = c
	}
	return rows.Err()
}
