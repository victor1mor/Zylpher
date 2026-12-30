package engine

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/media"
)

type WhatsAppPool struct {
	extendedHistory bool
	activity        domain.EventHandler
	mu              sync.RWMutex
	dataDir         string
	clients         map[string]*WhatsApp
	opening         map[string]chan struct{}
	closed          bool
	events          domain.EventHandler
	statuses        StatusHandler
	media           *media.Store

	recordTextHistory bool
	historyTTL        time.Duration
	syncTextHistory   bool
}

// SetMediaStore enables attachments on every session, current and future.
func (p *WhatsAppPool) SetMediaStore(store *media.Store) {
	p.mu.Lock()
	p.media = store
	for _, client := range p.clients {
		client.SetMediaStore(store)
	}
	p.mu.Unlock()
}

func (p *WhatsAppPool) SetStatusHandler(handler StatusHandler) {
	p.mu.Lock()
	p.statuses = handler
	for _, client := range p.clients {
		client.SetStatusHandler(handler)
	}
	p.mu.Unlock()
}

func NewWhatsAppPool(dataDir string) *WhatsAppPool {
	return NewWhatsAppPoolWithTextHistory(dataDir, false, 0, false)
}

func NewWhatsAppPoolWithTextHistory(dataDir string, enabled bool, ttl time.Duration, syncInitial bool) *WhatsAppPool {
	return &WhatsAppPool{
		dataDir: dataDir, clients: make(map[string]*WhatsApp), opening: make(map[string]chan struct{}),
		recordTextHistory: enabled, historyTTL: ttl,
		syncTextHistory: syncInitial,
	}
}

func (p *WhatsAppPool) SetActivityHandler(handler domain.EventHandler) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.activity = handler
	for _, w := range p.clients {
		w.mu.Lock()
		w.activity = handler
		w.mu.Unlock()
	}
}

func (p *WhatsAppPool) SetEventHandler(handler domain.EventHandler) {
	p.mu.Lock()
	p.events = handler
	for _, client := range p.clients {
		client.SetEventHandler(handler)
	}
	p.mu.Unlock()
}

func (p *WhatsAppPool) Connect(ctx context.Context, session domain.Session) error {
	client, err := p.client(ctx, session.Name)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrCannotReconnect, err)
	}
	return client.Connect(ctx, session)
}

func (p *WhatsAppPool) Disconnect(ctx context.Context, session domain.Session) error {
	client := p.existing(session.Name)
	if client == nil {
		return nil
	}
	return client.Disconnect(ctx, session)
}

func (p *WhatsAppPool) Logout(ctx context.Context, session domain.Session) error {
	client := p.existing(session.Name)
	if client == nil {
		if _, err := os.Stat(p.database(session.Name)); errors.Is(err, os.ErrNotExist) {
			return nil
		}
		var err error
		client, err = p.client(ctx, session.Name)
		if err != nil {
			return err
		}
	}
	if err := client.Logout(ctx, session); err != nil {
		return err
	}
	// whatsmeow marks the old device as deleted. Start loads a fresh device.
	p.mu.Lock()
	delete(p.clients, session.Name)
	p.mu.Unlock()
	return client.Close()
}

// DeleteCredentials removes only the database of an already logged-out session.
func (p *WhatsAppPool) DeleteCredentials(name string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.clients[name] != nil || p.opening[name] != nil {
		return domain.ErrConflict
	}
	database := p.database(name)
	for _, path := range []string{database + pendingSuffix, database} {
		for _, suffix := range []string{"-wal", "-shm", "-journal", ""} {
			if err := os.Remove(path + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

func (p *WhatsAppPool) Status(ctx context.Context, session domain.Session) (domain.SessionStatus, error) {
	client := p.existing(session.Name)
	if client == nil {
		return domain.SessionStopped, nil
	}
	return client.Status(ctx, session)
}

func (p *WhatsAppPool) Linked(name string) bool {
	client := p.existing(name)
	return client != nil && client.Linked(name)
}

func (p *WhatsAppPool) QRCode(ctx context.Context, session domain.Session) (string, bool, error) {
	client := p.existing(session.Name)
	if client == nil {
		return "", false, nil
	}
	return client.QRCode(ctx, session)
}

func (p *WhatsAppPool) SendText(ctx context.Context, session domain.Session, request domain.TextMessageRequest) (domain.MessageResult, error) {
	client := p.existing(session.Name)
	if client == nil {
		return domain.MessageResult{}, domain.ErrSessionNotWorking
	}
	return client.SendText(ctx, session, request)
}

func (p *WhatsAppPool) SendFormatted(ctx context.Context, session domain.Session, request domain.FormattedMessageRequest) (domain.MessageResult, error) {
	client := p.existing(session.Name)
	if client == nil {
		return domain.MessageResult{}, domain.ErrSessionNotWorking
	}
	return client.SendFormatted(ctx, session, request)
}

func (p *WhatsAppPool) EditText(ctx context.Context, session domain.Session, chat, id, text string) error {
	client := p.existing(session.Name)
	if client == nil {
		return domain.ErrSessionNotWorking
	}
	return client.EditText(ctx, session, chat, id, text)
}

func (p *WhatsAppPool) RevokeMessage(ctx context.Context, session domain.Session, chat, id string) error {
	client := p.existing(session.Name)
	if client == nil {
		return domain.ErrSessionNotWorking
	}
	return client.RevokeMessage(ctx, session, chat, id)
}

func (p *WhatsAppPool) SendReaction(ctx context.Context, session domain.Session, request domain.ReactionRequest) error {
	client := p.existing(session.Name)
	if client == nil {
		return domain.ErrSessionNotWorking
	}
	return client.SendReaction(ctx, session, request)
}

func (p *WhatsAppPool) SendMedia(ctx context.Context, session domain.Session, request domain.MediaMessageRequest) (domain.MessageResult, error) {
	client := p.existing(session.Name)
	if client == nil {
		return domain.MessageResult{}, domain.ErrSessionNotWorking
	}
	return client.SendMedia(ctx, session, request)
}

func (p *WhatsAppPool) SendAlbum(ctx context.Context, session domain.Session, to string, items []domain.MediaMessageRequest) (domain.AlbumResult, error) {
	client := p.existing(session.Name)
	if client == nil {
		return domain.AlbumResult{}, domain.ErrSessionNotWorking
	}
	return client.SendAlbum(ctx, session, to, items)
}

func (p *WhatsAppPool) ListChats(ctx context.Context, session domain.Session) ([]domain.Chat, error) {
	client := p.existing(session.Name)
	if client == nil {
		return nil, domain.ErrSessionNotWorking
	}
	return client.ListChats(ctx, session)
}

func (p *WhatsAppPool) ListStatuses(ctx context.Context, session domain.Session) ([]domain.StatusUpdate, error) {
	client := p.existing(session.Name)
	if client == nil {
		return nil, domain.ErrSessionNotWorking
	}
	return client.ListStatuses(ctx, session)
}

func (p *WhatsAppPool) GetStatusAudience(ctx context.Context, session domain.Session) (domain.StatusAudience, error) {
	client := p.existing(session.Name)
	if client == nil {
		return domain.StatusAudience{}, domain.ErrSessionNotWorking
	}
	return client.GetStatusAudience(ctx, session)
}

func (p *WhatsAppPool) InteractWithStatus(ctx context.Context, session domain.Session, request domain.StatusAction) error {
	client := p.existing(session.Name)
	if client == nil {
		return domain.ErrSessionNotWorking
	}
	return client.InteractWithStatus(ctx, session, request)
}

func (p *WhatsAppPool) PollTally(ctx context.Context, session domain.Session, chat, id string, closeAtMS *int64) (domain.PollTally, error) {
	w := p.existing(session.Name)
	if w == nil {
		return domain.PollTally{}, domain.ErrSessionNotWorking
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	device := w.client.Store.ID
	if w.loggingOut || device == nil || !w.client.IsConnected() || !w.client.IsLoggedIn() {
		return domain.PollTally{}, domain.ErrSessionNotWorking
	}
	if !w.recordTextHistory {
		return domain.PollTally{}, domain.ErrHistoryDisabled
	}
	jid, err := ParseChatJID(chat)
	if err != nil {
		return domain.PollTally{}, err
	}
	return w.pollTally(ctx, *device, jid, id, closeAtMS)
}

func (p *WhatsAppPool) ListTextHistory(ctx context.Context, session domain.Session, chat string, period domain.TextHistoryPeriod, after *domain.TextHistoryPosition) ([]domain.ReceivedText, *domain.TextHistoryPosition, error) {
	client := p.existing(session.Name)
	if client == nil {
		return nil, nil, domain.ErrSessionNotWorking
	}
	return client.ListTextHistory(ctx, chat, period, after)
}

func (p *WhatsAppPool) CheckNumber(ctx context.Context, session domain.Session, phone string) (bool, error) {
	client := p.existing(session.Name)
	if client == nil {
		return false, domain.ErrSessionNotWorking
	}
	return client.CheckNumber(ctx, session, phone)
}

func (p *WhatsAppPool) MarkRead(ctx context.Context, session domain.Session, chat, id, sender string) error {
	client := p.existing(session.Name)
	if client == nil {
		return domain.ErrSessionNotWorking
	}
	return client.MarkRead(ctx, session, chat, id, sender)
}

func (p *WhatsAppPool) SendChatPresence(ctx context.Context, session domain.Session, chat, state string) error {
	client := p.existing(session.Name)
	if client == nil {
		return domain.ErrSessionNotWorking
	}
	return client.SendChatPresence(ctx, session, chat, state)
}

func (p *WhatsAppPool) SetChatArchived(ctx context.Context, session domain.Session, chat string, archived bool) error {
	client := p.existing(session.Name)
	if client == nil {
		return domain.ErrSessionNotWorking
	}
	return client.SetChatArchived(ctx, session, chat, archived)
}

func (p *WhatsAppPool) ListContacts(ctx context.Context, session domain.Session) ([]domain.Contact, error) {
	client := p.existing(session.Name)
	if client == nil {
		return nil, domain.ErrSessionNotWorking
	}
	return client.ListContacts(ctx, session)
}

func (p *WhatsAppPool) ListGroups(ctx context.Context, session domain.Session) ([]domain.Group, error) {
	client := p.existing(session.Name)
	if client == nil {
		return nil, domain.ErrSessionNotWorking
	}
	return client.ListGroups(ctx, session)
}

func (p *WhatsAppPool) GetGroup(ctx context.Context, session domain.Session, groupJID string) (domain.GroupDetails, error) {
	client := p.existing(session.Name)
	if client == nil {
		return domain.GroupDetails{}, domain.ErrSessionNotWorking
	}
	return client.GetGroup(ctx, session, groupJID)
}

func (p *WhatsAppPool) GetGroupInviteLink(ctx context.Context, session domain.Session, groupJID string) (string, error) {
	client := p.existing(session.Name)
	if client == nil {
		return "", domain.ErrSessionNotWorking
	}
	return client.GetGroupInviteLink(ctx, session, groupJID)
}

func (p *WhatsAppPool) RevokeGroupInviteLink(ctx context.Context, session domain.Session, groupJID string) (string, error) {
	client := p.existing(session.Name)
	if client == nil {
		return "", domain.ErrSessionNotWorking
	}
	return client.RevokeGroupInviteLink(ctx, session, groupJID)
}

func (p *WhatsAppPool) ListGroupParticipants(ctx context.Context, session domain.Session, groupJID string) ([]domain.GroupParticipant, error) {
	client := p.existing(session.Name)
	if client == nil {
		return nil, domain.ErrSessionNotWorking
	}
	return client.ListGroupParticipants(ctx, session, groupJID)
}

func (p *WhatsAppPool) SetGroupAdmin(ctx context.Context, session domain.Session, groupJID, participantJID string, isAdmin bool) error {
	client := p.existing(session.Name)
	if client == nil {
		return domain.ErrSessionNotWorking
	}
	return client.SetGroupAdmin(ctx, session, groupJID, participantJID, isAdmin)
}

func (p *WhatsAppPool) AddGroupParticipant(ctx context.Context, session domain.Session, groupJID, participantJID string) (domain.GroupParticipantAddResult, error) {
	client := p.existing(session.Name)
	if client == nil {
		return domain.GroupParticipantAddResult{}, domain.ErrSessionNotWorking
	}
	return client.AddGroupParticipant(ctx, session, groupJID, participantJID)
}

func (p *WhatsAppPool) RemoveGroupParticipant(ctx context.Context, session domain.Session, groupJID, participantJID string) error {
	client := p.existing(session.Name)
	if client == nil {
		return domain.ErrSessionNotWorking
	}
	return client.RemoveGroupParticipant(ctx, session, groupJID, participantJID)
}

func (p *WhatsAppPool) CreateGroup(ctx context.Context, session domain.Session, request domain.CreateGroupRequest) (domain.CreatedGroup, error) {
	client := p.existing(session.Name)
	if client == nil {
		return domain.CreatedGroup{}, domain.ErrSessionNotWorking
	}
	return client.CreateGroup(ctx, session, request)
}

func (p *WhatsAppPool) SweepTextHistory(ctx context.Context, now time.Time) (int64, error) {
	if !p.recordTextHistory || p.historyTTL <= 0 {
		return 0, nil
	}
	p.mu.RLock()
	clients := maps.Clone(p.clients)
	p.mu.RUnlock()

	cutoff := now.Add(-p.historyTTL)
	var removed int64
	var failures []error
	for name, client := range clients {
		if err := ctx.Err(); err != nil {
			return removed, errors.Join(append(failures, err)...)
		}
		count, err := client.sweepTextHistory(ctx, cutoff)
		removed += count
		if err != nil {
			failures = append(failures, fmt.Errorf("sweep text history for %q: %w", name, err))
		}
	}
	return removed, errors.Join(failures...)
}

func (p *WhatsAppPool) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	for _, done := range p.opening {
		p.mu.Unlock()
		<-done
		p.mu.Lock()
	}
	var failures []error
	for name, client := range p.clients {
		if err := client.Close(); err != nil {
			failures = append(failures, fmt.Errorf("close WhatsApp session %q: %w", name, err))
		}
	}
	return errors.Join(failures...)
}

func (p *WhatsAppPool) client(ctx context.Context, name string) (*WhatsApp, error) {
	if strings.TrimSpace(name) == "" || strings.TrimSpace(p.dataDir) == "" {
		return nil, domain.ErrInvalidInput
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for done := p.opening[name]; done != nil; done = p.opening[name] {
		p.mu.Unlock()
		select {
		case <-ctx.Done():
		case <-done:
		}
		p.mu.Lock()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	if p.closed {
		return nil, os.ErrClosed
	}
	if client := p.clients[name]; client != nil {
		return client, nil
	}
	// Only callers opening the same database wait for its migrations.
	done := make(chan struct{})
	p.opening[name] = done
	defer func() {
		delete(p.opening, name)
		close(done)
	}()
	client, err := p.openClient(ctx, name)
	if err != nil {
		return nil, err
	}
	client.SetEventHandler(p.events)
	client.mu.Lock()
	client.activity = p.activity
	client.extendedHistory = p.extendedHistory && p.recordTextHistory
	client.mu.Unlock()
	client.SetStatusHandler(p.statuses)
	client.SetMediaStore(p.media)
	p.clients[name] = client
	if p.closed {
		return nil, os.ErrClosed // Close waits for this opener and closes the client.
	}
	return client, nil
}

func (p *WhatsAppPool) openClient(ctx context.Context, name string) (*WhatsApp, error) {
	p.mu.Unlock()
	defer p.mu.Lock()
	return newWhatsApp(ctx, p.database(name), p.recordTextHistory, p.historyTTL, p.syncTextHistory)
}

func (p *WhatsAppPool) existing(name string) *WhatsApp {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.clients[name]
}

func (p *WhatsAppPool) database(name string) string {
	// ponytail: preserve the existing default credentials; hash only new session filenames.
	if name == "default" {
		return filepath.Join(p.dataDir, "whatsapp.db")
	}
	return filepath.Join(p.dataDir, fmt.Sprintf("whatsapp-%x.db", sha256.Sum256([]byte(name))))
}
