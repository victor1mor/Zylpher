package engine

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// Explicit opt-in. Never include the raw call node, transport data or message contents.
type activity struct {
	ID        string    `json:"id"`
	From      string    `json:"from"`
	Chat      string    `json:"chat,omitempty"`
	State     string    `json:"state"`
	Timestamp time.Time `json:"timestamp"`
}

func (w *WhatsApp) reportActivity(kind, state string, from, chat types.JID, at time.Time, ids ...string) {
	if from.IsEmpty() || at.IsZero() || len(ids) == 0 {
		return
	}
	w.mu.Lock()
	handler, session := w.activity, w.session
	if handler == nil || w.loggingOut || session == "" || w.client.Store.GetJID().IsEmpty() {
		w.mu.Unlock()
		return
	}
	w.incoming.Add(1)
	w.mu.Unlock()
	go func() {
		defer w.incoming.Done()
		for _, id := range ids {
			if id == "" {
				continue
			}
			item := activity{ID: id, State: state, From: from.ToNonAD().String(), Timestamp: at.UTC()}
			if !chat.IsEmpty() {
				item.Chat = chat.ToNonAD().String()
			}
			key := sha256.Sum256([]byte(kind + "\x00" + item.Chat + "\x00" + item.From + "\x00" + id + "\x00" + state))
			handler(domain.WebhookEvent{ID: fmt.Sprintf("%x", key), Event: kind, Session: session, Timestamp: at.UnixMilli(), Payload: item})
		}
	}()
}

func (w *WhatsApp) handleReceipt(r *events.Receipt) {
	if r.IsFromMe || !validChatJID(r.Chat) {
		return
	}
	var state string
	switch r.Type {
	case types.ReceiptTypeDelivered:
		state = "delivered"
	case types.ReceiptTypeRead:
		state = "read"
	case types.ReceiptTypePlayed:
		state = "played"
	default:
		return
	}
	w.reportActivity("message.receipt", state, r.Sender, r.Chat, r.Timestamp, r.MessageIDs...)
}

func (w *WhatsApp) callState(c types.BasicCallMeta, state string) {
	w.reportActivity("call.status", state, c.From, c.GroupJID, c.Timestamp, c.CallID)
}

func (p *WhatsAppPool) RejectCall(ctx context.Context, session domain.Session, from, id string) error {
	jid, err := ParseIndividualChat(from)
	if err != nil || id == "" {
		return domain.ErrInvalidInput
	}
	w := p.existing(session.Name)
	if w == nil {
		return domain.ErrSessionNotWorking
	}
	w.mu.Lock()
	client := w.client
	working := !w.loggingOut && client.IsConnected() && client.IsLoggedIn()
	w.mu.Unlock()
	if !working {
		return domain.ErrSessionNotWorking
	}
	if err := client.RejectCall(ctx, jid, id); err != nil {
		return domain.ErrRemoteFailure
	}
	return nil
}
