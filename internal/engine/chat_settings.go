package engine

import (
	"context"
	"errors"
	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"time"
)

func (p *WhatsAppPool) ChangeChat(ctx context.Context, session domain.Session, change domain.ChatChange) error {
	w := p.existing(session.Name)
	if w == nil {
		return domain.ErrSessionNotWorking
	}
	return w.ChangeChat(ctx, session, change)
}

func (w *WhatsApp) ChangeChat(ctx context.Context, _ domain.Session, change domain.ChatChange) error {
	jid, err := ParseChatJID(change.Chat)
	if err != nil || change.Enabled == nil {
		return domain.ErrInvalidInput
	}
	w.mu.Lock()
	client := w.client
	working := !w.loggingOut && client.IsConnected() && client.IsLoggedIn()
	w.mu.Unlock()
	if !working {
		return domain.ErrSessionNotWorking
	}
	if change.Action == "block" {
		if jid.Server == types.GroupServer || jid == client.Store.GetJID().ToNonAD() || jid == client.Store.GetLID().ToNonAD() {
			return domain.ErrInvalidInput
		}
		action := events.BlocklistChangeActionUnblock
		if *change.Enabled {
			action = events.BlocklistChangeActionBlock
		}
		_, err = client.UpdateBlocklist(ctx, jid, action, "")
	} else {
		patch, e := chatPatch(jid, change)
		if e != nil {
			return e
		}
		err = client.SendAppState(ctx, patch)
	}
	if errors.Is(err, whatsmeow.ErrNotConnected) || errors.Is(err, whatsmeow.ErrNotLoggedIn) {
		return domain.ErrSessionNotWorking
	}
	if err != nil {
		return domain.ErrRemoteFailure
	}
	return nil
}

func chatPatch(jid types.JID, c domain.ChatChange) (appstate.PatchInfo, error) {
	switch c.Action {
	case "pin":
		return appstate.BuildPin(jid, *c.Enabled), nil
	case "mute":
		return appstate.BuildMute(jid, *c.Enabled, 0), nil
	case "unread":
		return appstate.BuildMarkChatAsRead(jid, !*c.Enabled, time.Time{}, nil), nil
	case "star":
		_, author, err := ParseReactionTarget(c.Chat, c.Sender)
		if err != nil || c.ID == "" {
			return appstate.PatchInfo{}, domain.ErrInvalidInput
		}
		if author.IsEmpty() {
			author = jid
		}
		return appstate.BuildStar(jid, author, c.ID, false, *c.Enabled), nil
	}
	return appstate.PatchInfo{}, domain.ErrInvalidInput
}
