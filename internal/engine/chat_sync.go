package engine

import (
	"context"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/types"
)

// Keep the sync snapshot separate from observed messages. Disabling sync
// removes it from the listing without changing the locally observed catalog.
func (w *WhatsApp) syncChatList(ctx context.Context, device types.JID, history *waHistorySync.HistorySync) error {
	if !w.syncTextHistory || device.IsEmpty() {
		return nil
	}
	conversations := history.GetConversations()
	for len(conversations) > 0 {
		end := min(textHistorySyncBatchSize, len(conversations))
		if err := w.storeChatSnapshot(ctx, device, conversations[:end]); err != nil {
			return err
		}
		conversations = conversations[end:]
	}
	return nil
}

func (w *WhatsApp) storeChatSnapshot(ctx context.Context, device types.JID, conversations []*waHistorySync.Conversation) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	tx, err := w.chatDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO zylpher_chat_sync(device_jid,chat_jid,at_ms,unread,marked,archived,pinned,mute_until)
 VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(device_jid,chat_jid) DO UPDATE SET at_ms=excluded.at_ms,
 unread=excluded.unread,marked=excluded.marked,archived=excluded.archived,pinned=excluded.pinned,mute_until=excluded.mute_until
 WHERE excluded.at_ms>=zylpher_chat_sync.at_ms`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, c := range conversations {
		at := c.GetLastMsgTimestamp()
		if at == 0 {
			at = c.GetConversationTimestamp()
		}
		jid, err := ParseChatJID(c.GetID())
		if err != nil || at == 0 || at > 253402300799 {
			continue
		}
		if _, err := stmt.ExecContext(ctx, device.String(), jid.String(), int64(at)*1000, c.UnreadCount, c.GetMarkedAsUnread(), c.GetArchived(), c.GetPinned() > 0, min(c.GetMuteEndTime(), 253402300799)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (w *WhatsApp) chatSettings(ctx context.Context, device types.JID, latest map[string]int64) (map[string]domain.Chat, error) {
	result := make(map[string]domain.Chat)
	now := time.Now().Unix()
	if w.syncTextHistory {
		rows, err := w.chatDB.QueryContext(ctx, `SELECT chat_jid,at_ms,unread,marked,archived,pinned,mute_until FROM zylpher_chat_sync WHERE device_jid=?`, device.String())
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var c domain.Chat
			var at, mute int64
			if err := rows.Scan(&c.JID, &at, &c.UnreadAtSync, &c.MarkedUnreadAtSync, &c.Archived, &c.Pinned, &mute); err != nil {
				return nil, err
			}
			c.Muted = mute > now
			result[c.JID] = c
			latest[c.JID] = max(at, latest[c.JID])
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	if len(latest) == 0 {
		return result, nil
	}
	// Bulk read the linked-device cache once. One lookup per chat would block sends.
	rows, err := w.chatDB.QueryContext(ctx, `SELECT chat_jid,archived,pinned,muted_until FROM whatsmeow_chat_settings WHERE our_jid=?`, device.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var jid string
		var archived, pinned bool
		var mute int64
		if err := rows.Scan(&jid, &archived, &pinned, &mute); err != nil {
			return nil, err
		}
		c := result[jid]
		c.Archived, c.Pinned, c.Muted = archived, pinned, mute < 0 || mute > now
		result[jid] = c
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, w.localChatSettings(ctx, device, result)
}
