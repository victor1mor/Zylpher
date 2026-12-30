package engine

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

const HistoryRequestLimit = 50

type historyRequest struct {
	id              string
	pairing         context.Context
	device, chat    types.JID
	oldest, expires time.Time
}

func (p *WhatsAppPool) RequestHistory(ctx context.Context, session domain.Session, chat string) (string, error) {
	jid, err := ParseChatJID(chat)
	if err != nil {
		return "", err
	}
	w := p.existing(session.Name)
	if w == nil {
		return "", domain.ErrSessionNotWorking
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.requestHistoryLocked(ctx, jid, w.client.SendPeerMessage)
}

func (w *WhatsApp) requestHistoryLocked(ctx context.Context, jid types.JID, send func(context.Context, *waE2E.Message) (whatsmeow.SendResponse, error)) (string, error) {
	if !w.recordTextHistory || !w.syncTextHistory {
		return "", domain.ErrHistoryDisabled
	}
	device := w.client.Store.GetJID()
	if device.IsEmpty() || w.loggingOut || !w.client.IsConnected() || !w.client.IsLoggedIn() {
		return "", domain.ErrSessionNotWorking
	}
	if w.historyRequest.active(device) || !w.canRequestHistory(ctx, jid) {
		return "", domain.ErrConflict
	}
	info, err := w.historyAnchor(ctx, device, jid)
	if err != nil {
		return "", err
	}
	w.pending.mu.Lock()
	pairing := w.pending.active
	w.pending.mu.Unlock()
	if pairing.Err() != nil {
		return "", domain.ErrSessionNotWorking
	}
	response, err := send(ctx, w.client.BuildHistorySyncRequest(&info, HistoryRequestLimit))
	if err != nil {
		if cause := sendError(err); errors.Is(cause, domain.ErrSessionNotWorking) || errors.Is(cause, domain.ErrSendTimedOut) {
			return "", cause
		}
		return "", domain.ErrRemoteFailure
	}
	if response.ID == "" {
		return "", domain.ErrRemoteFailure
	}
	w.historyRequest = &historyRequest{id: response.ID, pairing: pairing, device: device, chat: jid, oldest: info.Timestamp, expires: time.Now().Add(2 * time.Minute)}
	return response.ID, nil
}

func (request *historyRequest) active(device types.JID) bool {
	return request != nil && request.device == device && request.pairing.Err() == nil && time.Now().Before(request.expires)
}

func (w *WhatsApp) canRequestHistory(ctx context.Context, jid types.JID) bool {
	seconds, _, err := w.chatTimer(ctx, jid)
	return errors.Is(err, sql.ErrNoRows) || err == nil && seconds != nil && *seconds == 0
}

func (w *WhatsApp) historyAnchor(ctx context.Context, device, jid types.JID) (types.MessageInfo, error) {
	info := types.MessageInfo{MessageSource: types.MessageSource{Chat: jid}}
	var millis int64
	err := w.chatDB.QueryRowContext(ctx, `
  SELECT message_id,from_me,timestamp_ms FROM zylpher_received_texts
  WHERE device_jid=? AND chat_jid=? AND kind<>'revoked' AND (? OR (from_me=0 AND kind=''))
  ORDER BY timestamp_ms,sender_jid,message_id LIMIT 1`, device.String(), jid.String(), w.extendedHistory).Scan(&info.ID, &info.IsFromMe, &millis)
	if errors.Is(err, sql.ErrNoRows) {
		return info, domain.ErrConflict
	}
	if err != nil {
		return info, err
	}
	info.Timestamp = time.UnixMilli(millis)
	if info.ID == "" || info.Timestamp.Unix() <= 0 || w.historyTTL > 0 && info.Timestamp.Before(time.Now().Add(-w.historyTTL)) {
		return info, domain.ErrConflict
	}
	return info, nil
}

func (w *WhatsApp) receiveRequestedHistory(event *events.HistorySync) {
	note := event.Notification
	chats := event.Data.GetConversations()
	if note.GetSyncType() != waE2E.HistorySyncType_ON_DEMAND || note.GetFullHistorySyncOnDemandRequestMetadata() != nil ||
		note.GetMessageAccessStatus() != nil && !note.GetMessageAccessStatus().GetCompleteAccessGranted() || len(chats) != 1 || len(chats[0].GetMessages()) > HistoryRequestLimit || chats[0].GetEphemeralExpiration() != 0 {
		return
	}
	w.mu.Lock()
	request := w.historyRequest
	if w.loggingOut || !w.syncTextHistory || !w.recordTextHistory || !request.active(w.client.Store.GetJID()) ||
		note.GetOriginalMessageID() != request.id || chats[0].GetID() != request.chat.String() || !w.canRequestHistory(request.pairing, request.chat) {
		w.mu.Unlock()
		return
	}
	for _, record := range chats[0].GetMessages() {
		msg := record.GetMessage()
		if msg.GetMessageTimestamp() >= uint64(request.oldest.Unix()) || msg.GetKey().GetRemoteJID() != "" && msg.GetKey().GetRemoteJID() != request.chat.String() {
			w.mu.Unlock()
			return
		}
	}
	w.historyRequest = nil
	w.incoming.Add(1)
	w.mu.Unlock()
	defer w.incoming.Done()
	if err := w.importTextHistory(request.pairing, request.device, event.Data); err != nil && request.pairing.Err() == nil {
		slog.Warn("failed to import requested WhatsApp history")
	}
}
