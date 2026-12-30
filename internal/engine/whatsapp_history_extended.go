package engine

import (
	"context"
	"log/slog"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// SetExtendedHistory applies to clients opened after this call. Text history
// must also be enabled. Call before opening the first session.
func (p *WhatsAppPool) SetExtendedHistory(enabled bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.extendedHistory = enabled
}

func protectedMessage(msg *waE2E.Message) bool {
	return msg == nil || isDisappearing(msg) || msg.GetViewOnceMessage() != nil || msg.GetViewOnceMessageV2() != nil ||
		msg.GetViewOnceMessageV2Extension() != nil || viewOnceMessage(&events.Message{Message: msg})
}

// Never persist media bytes, filenames, captions, poll choices or contact details.
func historyContent(msg *waE2E.Message) (text, kind string, ok bool) {
	if protectedMessage(msg) {
		return "", "", false
	}
	if part, found := mediaPart(msg); found {
		return "", string(part.info.Kind), true
	}
	switch {
	case msg.GetLocationMessage() != nil:
		return "", "location", true
	case msg.GetContactMessage() != nil || msg.GetContactsArrayMessage() != nil:
		return "", "contact", true
	case msg.GetAlbumMessage() != nil:
		return "", "album", true
	case msg.GetPtvMessage() != nil:
		return "", "video_note", true
	case msg.GetStickerPackMessage() != nil:
		return "", "sticker_pack", true
	case receivedPoll(msg) != nil:
		return "", "poll", true
	case msg.GetProtocolMessage() != nil || msg.GetReactionMessage() != nil || msg.GetPollUpdateMessage() != nil:
		return "", "", false
	}
	text = receivedTextBody(msg)
	return text, "", text != ""
}

func (w *WhatsApp) recordOwnHistory(chat types.JID, id string, at time.Time, msg *waE2E.Message) {
	if !w.extendedHistory {
		return
	}
	device := w.client.Store.GetJID()
	w.recordHistory(device, types.MessageInfo{MessageSource: types.MessageSource{Chat: chat, Sender: device.ToNonAD(), IsFromMe: true}, ID: id, Timestamp: at}, msg, false)
}

// Only link an attachment after a successful save. A late download cannot
// recreate an expired message or replace a previously linked attachment.
func (w *WhatsApp) recordHistoryMedia(device types.JID, info types.MessageInfo, media domain.ReceivedMedia) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := w.chatDB.ExecContext(ctx, `UPDATE zylpher_received_texts SET media_sha256=?
		WHERE device_jid=? AND chat_jid=? AND sender_jid=? AND message_id=? AND timestamp_ms=?
		AND from_me=0 AND kind=? AND media_sha256=''`,
		media.SHA256, device.String(), info.Chat.ToNonAD().String(), info.Sender.ToNonAD().String(), info.ID, info.Timestamp.UnixMilli(), media.Kind)
	if err != nil {
		slog.Warn("failed to link WhatsApp attachment to history")
	}
}

// A group administrator can revoke somebody else's message. Do not guess the
// author or redirect a marker to another chat based on the embedded key.
func historyRevoke(info types.MessageInfo, control *waE2E.ProtocolMessage) bool {
	if control == nil || control.Type == nil || control.GetType() != waE2E.ProtocolMessage_REVOKE || control.GetKey().GetID() == "" {
		return false
	}
	key := control.GetKey()
	if chat := key.GetRemoteJID(); chat != "" && info.Chat.Server == types.GroupServer && chat != info.Chat.ToNonAD().String() {
		return false
	}
	if author := key.GetParticipant(); author != "" && author != info.Sender.ToNonAD().String() {
		return false
	}
	return true
}

// Called with w.mu held. Reserve the order before the handler or another send
// can overtake the original. Only scalar fields are retained after return.
func (w *WhatsApp) recordHistory(device types.JID, info types.MessageInfo, msg *waE2E.Message, edit bool) {
	if device.IsEmpty() || info.Sender.IsEmpty() || !validChatJID(info.Chat) || info.Timestamp.IsZero() || msg == nil || isDisappearing(msg) {
		return
	}
	if !w.extendedHistory && (info.IsFromMe || edit || msg.GetEditedMessage() != nil) {
		return
	}
	if wrapped := msg.GetEditedMessage().GetMessage(); wrapped != nil {
		msg = wrapped
		edit = true
	}
	if info.IsFromMe {
		info.Sender = device.ToNonAD()
	}
	stmt := insertReceivedText
	var args []any
	if control := msg.GetProtocolMessage(); control != nil {
		id := control.GetKey().GetID()
		if id == "" || control.Type == nil {
			return
		}
		identity := []any{device.String(), info.Chat.ToNonAD().String(), info.Sender.ToNonAD().String(), id, info.IsFromMe}
		const target = " WHERE device_jid=? AND chat_jid=? AND sender_jid=? AND message_id=? AND from_me=?"
		switch control.GetType() {
		case waE2E.ProtocolMessage_REVOKE:
			if !historyRevoke(info, control) {
				return
			}
			// Without an original, retention starts at the first observed revocation.
			info.ID = id
			args = receivedTextArgs(device, info, "", "revoked", false)
		case waE2E.ProtocolMessage_MESSAGE_EDIT:
			body, kind, ok := historyContent(control.GetEditedMessage())
			if !w.extendedHistory || !ok || kind != "" {
				return
			}
			ms := control.GetTimestampMS()
			if ms <= 0 {
				ms = info.Timestamp.UnixMilli()
			}
			stmt = "UPDATE zylpher_received_texts SET body=?,edited_ms=?" + target + " AND kind='' AND edited_ms<?"
			args = append([]any{body, ms}, identity...)
			args = append(args, ms)
		default:
			return
		}
	} else {
		if edit || info.ID == "" || (w.historyTTL > 0 && info.Timestamp.Before(time.Now().Add(-w.historyTTL).Truncate(time.Millisecond))) {
			return
		}
		text, kind, ok := historyContent(msg)
		if !ok || (!w.extendedHistory && kind != "") {
			return
		}
		args = receivedTextArgs(device, info, text, kind, true)
	}
	prev := w.historyTail
	done := make(chan struct{})
	w.historyTail = done
	w.incoming.Go(func() {
		defer close(done)
		if prev != nil {
			<-prev
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if _, err := w.chatDB.ExecContext(ctx, stmt, args...); err != nil {
			slog.Warn("failed to write WhatsApp history")
		}
	})
}
