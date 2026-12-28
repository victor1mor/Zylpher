package engine

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

func (p *WhatsAppPool) SetDisappearingTimer(ctx context.Context, session domain.Session, chat string, seconds uint32) error {
	w := p.existing(session.Name)
	if w == nil {
		return domain.ErrSessionNotWorking
	}
	jid, err := ParseChatJID(chat)
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.loggingOut || !w.client.IsConnected() || !w.client.IsLoggedIn() {
		return domain.ErrSessionNotWorking
	}
	now := time.Now()
	if err := w.client.SetDisappearingTimer(ctx, jid, time.Duration(seconds)*time.Second, now); err != nil {
		return sendError(err)
	}
	return w.storeTimer(jid, &seconds, now.Unix())
}

// Remember zero too, so a late event cannot reactivate an older setting.
// NULL means a protected message arrived without a duration.
func (w *WhatsApp) storeTimer(chat types.JID, seconds *uint32, at int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := w.chatDB.ExecContext(ctx, `
		INSERT INTO zylpher_timers (device_jid, chat_jid, seconds, changed_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (device_jid, chat_jid) DO UPDATE SET seconds=excluded.seconds, changed_at=excluded.changed_at
		WHERE excluded.changed_at >= zylpher_timers.changed_at
			AND (excluded.seconds IS NOT NULL OR COALESCE(zylpher_timers.seconds, 0)=0)`,
		w.client.Store.GetJID().String(), chat.ToNonAD().String(), seconds, at)
	return err
}

func (w *WhatsApp) observeTimer(chat types.JID, seconds uint32, at int64) {
	if !validChatJID(chat) || at <= 0 {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.loggingOut && w.client.Store.ID != nil {
		if err := w.storeTimer(chat, &seconds, at); err != nil {
			slog.Warn("could not save WhatsApp disappearing timer")
		}
	}
}

func (w *WhatsApp) chatTimer(ctx context.Context, chat types.JID) (*uint32, int64, error) {
	device := w.client.Store
	var other types.JID
	if device.LIDs != nil {
		var err error
		other, err = device.GetAltJID(ctx, chat)
		if err != nil {
			return nil, 0, err
		}
	}
	var seconds *uint32
	var changed int64
	err := w.chatDB.QueryRowContext(ctx, `
		SELECT seconds, changed_at FROM zylpher_timers
		WHERE device_jid=? AND chat_jid IN (?, ?) ORDER BY changed_at DESC, rowid DESC LIMIT 1`,
		device.GetJID().String(), chat.ToNonAD().String(), other.ToNonAD().String()).Scan(&seconds, &changed)
	return seconds, changed, err
}

// SetDisappearingTimer sends a control message. whatsmeow does not add the
// expiration to subsequent messages. The caller holds w.mu during the send.
func (w *WhatsApp) applyDisappearing(ctx context.Context, chat types.JID, msg *waE2E.Message) error {
	if msg.GetPollUpdateMessage() != nil || viewOnceMessage(&events.Message{Message: msg}) ||
		msg.GetViewOnceMessageV2() != nil || msg.GetViewOnceMessageV2Extension() != nil {
		return nil
	}
	seconds, changed, err := w.chatTimer(ctx, chat)
	if sqliteErr, ok := errors.AsType[*sqlite.Error](err); ok && sqliteErr.Code()&0xff == sqlite3.SQLITE_BUSY {
		retryCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		seconds, changed, err = w.chatTimer(retryCtx, chat)
		cancel()
	}
	if errors.Is(err, sql.ErrNoRows) && chat.Server == types.GroupServer {
		// Devices paired before timer tracking may never see an initial sync.
		// Keep the send locked and fail closed if the group cannot be checked.
		changed = time.Now().Unix() - 1
		group, lookupErr := fetchGroupInfo(ctx, w.client, chat)
		if lookupErr != nil {
			return lookupErr
		}
		seconds = &group.DisappearingTimer
		err = w.storeTimer(chat, seconds, changed)
	}
	if errors.Is(err, sql.ErrNoRows) {
		w.timerWarning.Do(func() {
			slog.Warn("no private timer observed, sending normally. Set a timer before sending if expiration is required")
		})
		return nil
	}
	if err != nil {
		return err
	}
	if seconds == nil {
		return fmt.Errorf("%w: unknown disappearing duration, configure the chat timer before sending", domain.ErrConflict)
	}
	if *seconds == 0 {
		return nil
	}
	if msg.Conversation != nil {
		msg.ExtendedTextMessage = &waE2E.ExtendedTextMessage{Text: msg.Conversation}
		msg.Conversation = nil
	}
	info := contentContext(msg, true)
	if info == nil {
		return domain.ErrInvalidInput
	}
	info.Expiration, info.EphemeralSettingTimestamp = seconds, proto.Int64(changed)
	return nil
}

// All supported content types carry the same protobuf context, but WhatsApp
// assigns it a different field number on each type. Never descend into quotes.
func contentContext(msg *waE2E.Message, create bool) (info *waE2E.ContextInfo) {
	if msg == nil {
		return nil
	}
	msg.ProtoReflect().Range(func(field protoreflect.FieldDescriptor, value protoreflect.Value) bool {
		if field.Message() == nil || field.IsList() || field.IsMap() {
			return true
		}
		part := value.Message()
		contextField := part.Descriptor().Fields().ByName("contextInfo")
		if contextField == nil || (!create && !part.Has(contextField)) {
			return true
		}
		if create {
			info, _ = part.Mutable(contextField).Message().Interface().(*waE2E.ContextInfo)
		} else {
			info, _ = part.Get(contextField).Message().Interface().(*waE2E.ContextInfo)
		}
		return info == nil || (!create && info.GetExpiration() == 0)
	})
	return info
}

func isDisappearing(msg *waE2E.Message) bool {
	return msg.GetEphemeralMessage() != nil || contentContext(msg, false).GetExpiration() != 0
}

func (w *WhatsApp) disappearingMetadata(event *events.Message, live bool) (bool, *time.Time) {
	seconds := contentContext(event.Message, false).GetExpiration()
	if seconds == 0 {
		seconds = event.SourceWebMsg.GetEphemeralDuration()
	}
	if seconds == 0 {
		if event.IsEphemeral || event.Message.GetEphemeralMessage() != nil ||
			event.RawMessage.GetEphemeralMessage() != nil || event.SourceWebMsg.GetEphemeralStartTimestamp() != 0 {
			return true, nil
		}
		if !live || viewOnceMessage(event) || w.chatDB == nil || w.client.Store.ID == nil {
			return false, nil
		}
		// During propagation a peer can still send unmarked messages.
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		duration, _, err := w.chatTimer(ctx, event.Info.Chat)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil || duration == nil {
			return true, nil
		}
		seconds = *duration
		if seconds == 0 {
			return false, nil
		}
	}
	until := event.Info.Timestamp.UTC().Add(time.Duration(seconds) * time.Second)
	if until.Year() > 9999 {
		return true, nil
	}
	return true, &until
}
