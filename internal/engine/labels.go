package engine

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/proto/waSyncAction"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"github.com/victor1mor/Zylpher/internal/domain"
)

type observedLabel struct {
	domain.BusinessLabel
	at int64
}

// ponytail: observe edits in memory, without forcing a full app state resync.
// The queue's pairing context is cancelled on logout, even when the JID is reused.
type labelCatalog struct {
	pairing context.Context
	owner   types.JID
	rows    map[string]observedLabel
}

// Caller holds w.mu.
func (w *WhatsApp) currentLabels() map[string]observedLabel {
	w.pending.mu.Lock()
	pairing := w.pending.active
	w.pending.mu.Unlock()
	owner := w.client.Store.GetJID()
	if w.loggingOut || pairing == nil || pairing.Err() != nil || owner.IsEmpty() {
		w.labels = labelCatalog{}
		return nil
	}
	if w.labels.owner != owner || w.labels.pairing != pairing {
		w.labels = labelCatalog{pairing: pairing, owner: owner, rows: make(map[string]observedLabel)}
	}
	return w.labels.rows
}

func ValidLabelID(id string) bool {
	return len(id) > 0 && len(id) <= 64 && strings.IndexFunc(id, func(r rune) bool {
		return !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '-' || r == '_')
	}) < 0
}

func (w *WhatsApp) observeLabel(event *events.LabelEdit) {
	if event == nil || !ValidLabelID(event.LabelID) || event.Timestamp.IsZero() {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	rows := w.currentLabels()
	if rows == nil {
		return
	}
	id, a, at := event.LabelID, event.Action, event.Timestamp.UnixMilli()
	old, exists := rows[id]
	if exists && old.at > at {
		return
	}
	entry := observedLabel{at: at}
	// List filters (including favorites) use the same event. Accept only ordinary labels.
	if a != nil && a.GetType() == waSyncAction.LabelEditAction_NONE && a.PredefinedID == nil &&
		!a.GetIsImmutable() && !a.GetDeleted() && (a.IsActive == nil || a.GetIsActive()) &&
		strings.TrimSpace(a.GetName()) != "" && a.Color != nil && a.GetColor() >= 0 {
		if exists && old.at == at {
			if old.Name == a.GetName() && old.Color == a.GetColor() {
				return
			}
			// A deletion or conflicting version at the same instant wins.
		} else {
			entry.BusinessLabel = domain.BusinessLabel{ID: id, Name: a.GetName(), Color: a.GetColor(), Revision: rand.Text()}
		}
	}
	rows[id] = entry
}

func labelPatch(known domain.BusinessLabel, c domain.LabelChange) (appstate.PatchInfo, error) {
	if known.ID == "" || known.ID != c.ID || c.Revision == "" || c.Revision != known.Revision {
		return appstate.PatchInfo{}, domain.ErrConflict
	}
	if c.Chat == "" {
		name := strings.TrimSpace(c.Name)
		if name == "" || utf8.RuneCountInString(name) > 64 || strings.ContainsFunc(c.Name, unicode.IsControl) || c.MessageID != "" || c.Labeled != nil {
			return appstate.PatchInfo{}, domain.ErrInvalidInput
		}
		return appstate.BuildLabelEdit(c.ID, name, known.Color, false), nil
	}
	jid, err := ParseChatJID(c.Chat)
	if err != nil || c.Labeled == nil || c.Name != "" {
		return appstate.PatchInfo{}, domain.ErrInvalidInput
	}
	if c.MessageID != "" {
		// BuildLabelMessage has no author field. Limit it to incoming direct messages.
		if jid.Server == types.GroupServer || len(c.MessageID) > 256 || strings.ContainsFunc(c.MessageID, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
			return appstate.PatchInfo{}, domain.ErrInvalidInput
		}
		return appstate.BuildLabelMessage(jid, c.ID, c.MessageID, *c.Labeled), nil
	}
	return appstate.BuildLabelChat(jid, c.ID, *c.Labeled), nil
}

func (p *WhatsAppPool) BusinessLabels(ctx context.Context, session domain.Session, change *domain.LabelChange) ([]domain.BusinessLabel, error) {
	w := p.existing(session.Name)
	if w == nil {
		return nil, domain.ErrSessionNotWorking
	}
	return w.BusinessLabels(ctx, session, change)
}

func (w *WhatsApp) BusinessLabels(ctx context.Context, session domain.Session, change *domain.LabelChange) ([]domain.BusinessLabel, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	rows := w.currentLabels()
	if rows == nil || w.session != session.Name || !w.client.IsConnected() || !w.client.IsLoggedIn() {
		return nil, domain.ErrSessionNotWorking
	}
	if change == nil {
		result := make([]domain.BusinessLabel, 0, len(rows))
		for _, row := range rows {
			if row.ID != "" {
				result = append(result, row.BusinessLabel)
			}
		}
		slices.SortFunc(result, func(a, b domain.BusinessLabel) int { return cmp.Compare(a.ID, b.ID) })
		return result, nil
	}
	row := rows[change.ID]
	patch, err := labelPatch(row.BusinessLabel, *change)
	if err != nil {
		return nil, err
	}
	if change.Chat == "" {
		// A timed-out rename might already have been applied. Wait for the next observation.
		rows[change.ID] = observedLabel{at: row.at}
	}
	err = w.client.SendAppState(ctx, patch)
	if errors.Is(err, whatsmeow.ErrNotConnected) || errors.Is(err, whatsmeow.ErrNotLoggedIn) {
		return nil, domain.ErrSessionNotWorking
	}
	if err != nil {
		return nil, domain.ErrRemoteFailure
	}
	return nil, nil
}
