package engine

import (
	"context"
	"log/slog"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

const textHistorySyncBatchSize = 100

type historySyncText struct {
	kind string
	info types.MessageInfo
	text string
}

func (w *WhatsApp) handleHistorySync(event *events.HistorySync) {
	if event == nil || event.Data == nil || event.Data.SyncType == nil {
		return
	}
	if event.Data.GetSyncType() == waHistorySync.HistorySync_ON_DEMAND {
		w.receiveRequestedHistory(event)
		return
	}
	for _, conversation := range event.Data.GetConversations() {
		if conversation.GetEphemeralSettingTimestamp() > 0 && conversation.EphemeralExpiration != nil {
			if chat, err := types.ParseJID(conversation.GetID()); err == nil {
				w.observeTimer(chat, conversation.GetEphemeralExpiration(), conversation.GetEphemeralSettingTimestamp())
			}
		}
	}
	if !w.syncTextHistory {
		return
	}
	switch event.Data.GetSyncType() {
	case waHistorySync.HistorySync_INITIAL_BOOTSTRAP, waHistorySync.HistorySync_RECENT:
	default:
		return
	}
	w.mu.Lock()
	if w.loggingOut || w.client.Store.ID == nil {
		w.mu.Unlock()
		return
	}
	device := *w.client.Store.ID
	w.incoming.Add(1)
	w.mu.Unlock()
	defer w.incoming.Done()
	if err := w.syncChatList(w.statusCtx, device, event.Data); err != nil && w.statusCtx.Err() == nil {
		slog.Warn("failed to import WhatsApp chat list")
	}

	// whatsmeow dispatches these batches on its history loop. Keeping the
	// import synchronous there avoids starting a goroutine per event.
	if err := w.importTextHistory(w.statusCtx, device, event.Data); err != nil && w.statusCtx.Err() == nil {
		slog.Warn("failed to import WhatsApp text history")
	}
}

func (w *WhatsApp) importTextHistory(ctx context.Context, device types.JID, history *waHistorySync.HistorySync) error {
	var cutoff time.Time
	if w.historyTTL > 0 {
		cutoff = time.Now().Add(-w.historyTTL).Truncate(time.Millisecond)
	}
	batch := make([]historySyncText, 0, textHistorySyncBatchSize)
	for _, conversation := range history.GetConversations() {
		chat, err := types.ParseJID(conversation.GetID())
		if err != nil || !validChatJID(chat) {
			continue
		}
		for _, record := range conversation.GetMessages() {
			if conversation.GetEphemeralExpiration() > 0 && int64(record.GetMessage().GetMessageTimestamp()) >= conversation.GetEphemeralSettingTimestamp() {
				continue
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			item, ok := w.parseHistorySyncText(chat, record.GetMessage(), cutoff)
			if !ok {
				continue
			}
			batch = append(batch, item)
			if len(batch) == textHistorySyncBatchSize {
				if err := w.insertHistorySyncBatch(ctx, device, batch); err != nil {
					return err
				}
				batch = batch[:0]
			}
		}
	}
	return w.insertHistorySyncBatch(ctx, device, batch)
}

func (w *WhatsApp) parseHistorySyncText(chat types.JID, webMessage *waWeb.WebMessageInfo, cutoff time.Time) (historySyncText, bool) {
	key := webMessage.GetKey()
	raw := webMessage.GetMessage()
	if (key.GetFromMe() && !w.extendedHistory) || key.GetID() == "" ||
		raw.GetReactionMessage() != nil || isDisappearing(raw) ||
		webMessage.GetEphemeralDuration() != 0 || webMessage.GetEphemeralStartTimestamp() != 0 ||
		webMessage.GetEphemeralExpirationTimestamp() != 0 || webMessage.GetEphemeralOutOfSync() {
		return historySyncText{}, false
	}

	control := raw.GetProtocolMessage()
	if control != nil && (!w.extendedHistory || key.FromMe == nil || control.Type == nil || control.GetType() != waE2E.ProtocolMessage_REVOKE) {
		return historySyncText{}, false
	}
	message, err := w.client.ParseWebMessage(chat, webMessage)
	if err != nil || message.Info.Sender.IsEmpty() || message.IsEdit || message.IsEphemeral || viewOnceMessage(message) {
		return historySyncText{}, false
	}
	at := message.Info.Timestamp
	if at.Unix() <= 0 || at.Year() > 9999 || at.Before(cutoff) {
		return historySyncText{}, false
	}
	if control != nil {
		if !historyRevoke(message.Info, control) || key.GetRemoteJID() != "" && key.GetRemoteJID() != chat.String() {
			return historySyncText{}, false
		}
		message.Info.ID = control.GetKey().GetID()
		return historySyncText{info: message.Info, kind: "revoked"}, true
	}
	text, kind, ok := historyContent(message.Message)
	if !ok || (!w.extendedHistory && kind != "") {
		return historySyncText{}, false
	}
	return historySyncText{info: message.Info, text: text, kind: kind}, true
}

func (w *WhatsApp) insertHistorySyncBatch(ctx context.Context, device types.JID, batch []historySyncText) error {
	if len(batch) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	tx, err := w.chatDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, item := range batch {
		if _, err := tx.ExecContext(ctx, insertReceivedText, receivedTextArgs(device, item.info, item.text, item.kind)...); err != nil {
			return err
		}
	}
	return tx.Commit()
}
