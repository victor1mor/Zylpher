package engine

import (
	"context"
	"slices"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

// ponytail: keep only the latest 256 observations in RAM per linked session.
// A paginated feed would need a different retention policy.
const maxStatusUpdates = 256

func (w *WhatsApp) handleStatusUpdate(event *events.Message) {
	info, msg := event.Info, event.Message
	if msg == nil || info.IsFromMe || event.IsEdit || event.SourceWebMsg != nil ||
		info.ID == "" || info.Timestamp.IsZero() || viewOnceMessage(event) {
		return
	}
	from := info.Sender.ToNonAD().String()
	if _, err := ParseIndividualChat(from); err != nil {
		return
	}
	update := domain.StatusUpdate{ID: info.ID, From: from, Timestamp: info.Timestamp.UTC()}
	var contextInfo *waE2E.ContextInfo
	switch {
	case msg.GetProtocolMessage() != nil:
		change := msg.GetProtocolMessage()
		if change.Type == nil || change.GetType() != waE2E.ProtocolMessage_REVOKE || change.GetKey().GetID() == "" {
			return
		}
		// An empty kind acts as a tombstone so replay cannot restore a revoked Status.
		update.ID = change.GetKey().GetID()
	case msg.GetImageMessage() != nil:
		image := msg.GetImageMessage()
		update.Kind, update.Text, contextInfo = "image", image.GetCaption(), image.GetContextInfo()
	case msg.GetVideoMessage() != nil:
		video := msg.GetVideoMessage()
		update.Kind, update.Text, contextInfo = "video", video.GetCaption(), video.GetContextInfo()
	case msg.GetAudioMessage() != nil:
		update.Kind, contextInfo = "audio", msg.GetAudioMessage().GetContextInfo()
	case receivedTextBody(msg) != "":
		update.Kind, update.Text, contextInfo = "text", receivedTextBody(msg), msg.GetExtendedTextMessage().GetContextInfo()
	default:
		return
	}
	update.ExpiresAt = update.Timestamp.Add(24 * time.Hour)
	if ttl := contextInfo.GetExpiration(); ttl > 0 && ttl < 86400 {
		update.ExpiresAt = update.Timestamp.Add(time.Duration(ttl) * time.Second)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	now := time.Now()
	if w.loggingOut || w.session == "" || w.client.Store.GetJID().IsEmpty() ||
		!now.Before(update.ExpiresAt) || update.Timestamp.After(now.Add(time.Minute)) || len(update.Text) > 65536 {
		return
	}
	for i, cached := range w.statusUpdates {
		if cached.ID == update.ID && cached.From == from {
			if update.Kind != "" {
				return
			}
			w.statusUpdates = slices.Delete(w.statusUpdates, i, i+1)
			break
		}
	}
	w.statusUpdates = slices.Insert(w.statusUpdates, 0, update)
	if len(w.statusUpdates) > maxStatusUpdates {
		w.statusUpdates = slices.Delete(w.statusUpdates, maxStatusUpdates, len(w.statusUpdates))
	}
	w.expireStatusesLocked(now)
	if handler := w.events; handler != nil && update.Kind != "" {
		// The outbox and receiver persist events. Never enqueue the text or caption.
		update.Text = ""
		event := domain.WebhookEvent{ID: update.ID, Session: w.session, Event: "status.received", Timestamp: update.Timestamp.UnixMilli(), Payload: update}
		w.incoming.Add(1)
		go func() {
			defer w.incoming.Done()
			handler(event)
		}()
	}
}

func (w *WhatsApp) clearStatusesLocked() {
	w.statusUpdates = nil
	if w.statusExpiry != nil {
		w.statusExpiry.Stop()
		w.statusExpiry = nil
	}
}

func (w *WhatsApp) expireStatusesLocked(now time.Time) {
	if w.statusExpiry != nil {
		w.statusExpiry.Stop()
	}
	var next time.Time
	w.statusUpdates = slices.DeleteFunc(w.statusUpdates, func(update domain.StatusUpdate) bool {
		if !now.Before(update.ExpiresAt) {
			return true
		}
		if next.IsZero() || update.ExpiresAt.Before(next) {
			next = update.ExpiresAt
		}
		return false
	})
	if !next.IsZero() {
		w.statusExpiry = time.AfterFunc(time.Until(next), func() {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.expireStatusesLocked(time.Now())
		})
	}
}

func (w *WhatsApp) ListStatuses(ctx context.Context, session domain.Session) ([]domain.StatusUpdate, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.loggingOut || w.session != session.Name || w.client.Store.GetJID().IsEmpty() {
		return nil, domain.ErrSessionNotWorking
	}
	now := time.Now()
	updates := []domain.StatusUpdate{}
	for _, update := range w.statusUpdates {
		if update.Kind != "" && now.Before(update.ExpiresAt) {
			updates = append(updates, update)
		}
	}
	return updates, ctx.Err()
}

func (w *WhatsApp) GetStatusAudience(ctx context.Context, session domain.Session) (domain.StatusAudience, error) {
	w.mu.Lock()
	working := !w.loggingOut && w.session == session.Name && w.client.IsConnected() && w.client.IsLoggedIn()
	w.mu.Unlock()
	if !working {
		return domain.StatusAudience{}, domain.ErrSessionNotWorking
	}
	privacy, err := w.client.GetStatusPrivacy(ctx)
	if err != nil || len(privacy) == 0 {
		return domain.StatusAudience{}, domain.ErrRemoteFailure
	}
	// SendMessage resolves its own audience again. This snapshot is never a send authorization.
	return domain.StatusAudience{Mode: string(privacy[0].Type), ListedCount: len(privacy[0].List)}, nil
}

func (w *WhatsApp) InteractWithStatus(ctx context.Context, session domain.Session, request domain.StatusAction) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if request.Action == "reply" {
		w.sentChat.Wait()
	}
	if w.loggingOut || w.session != session.Name || w.client.Store.GetJID().IsEmpty() {
		return domain.ErrSessionNotWorking
	}
	now := time.Now()
	for _, update := range w.statusUpdates {
		if update.Kind == "" || update.ID != request.ID || update.From != request.From || !now.Before(update.ExpiresAt) {
			continue
		}
		author, err := ParseIndividualChat(update.From)
		if err != nil {
			return domain.ErrInvalidInput
		}
		if !w.client.IsConnected() || !w.client.IsLoggedIn() {
			return domain.ErrSessionNotWorking
		}
		ctx, cancel := context.WithDeadline(ctx, update.ExpiresAt)
		defer cancel()
		if request.Action == "view" {
			err = w.client.MarkRead(ctx, []types.MessageID{update.ID}, now, types.StatusBroadcastJID, author)
		} else {
			payload := statusResponse(w.client, author, request)
			if payload == nil {
				return domain.ErrInvalidInput
			}
			if request.Action == "reply" {
				if err := w.applyDisappearing(ctx, author, payload); err != nil {
					return err
				}
			}
			// Only the reference targets the broadcast. Deliver privately to its author.
			var sent whatsmeow.SendResponse
			sent, err = w.client.SendMessage(ctx, author, payload)
			if err == nil && request.Action == "reply" {
				w.recordSentChat(author, sent.Timestamp)
			}
		}
		if err != nil {
			return sendError(err)
		}
		return nil
	}
	return domain.ErrNotFound
}

func statusResponse(client *whatsmeow.Client, author types.JID, request domain.StatusAction) *waE2E.Message {
	switch request.Action {
	case "reaction":
		return client.BuildReaction(types.StatusBroadcastJID, author, request.ID, request.Emoji)
	case "reply":
		return &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text: proto.String(request.Text),
			ContextInfo: &waE2E.ContextInfo{
				StanzaID: proto.String(request.ID), Participant: proto.String(author.String()),
				RemoteJID: proto.String(types.StatusBroadcastJID.String()), QuotedMessage: &waE2E.Message{},
			},
		}}
	}
	return nil
}
