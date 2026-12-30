package engine

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	waBinary "go.mau.fi/whatsmeow/binary"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waWa6"
	"go.mau.fi/whatsmeow/socket"
	waStore "go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
	"modernc.org/sqlite"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/media"
)

type WhatsApp struct {
	historyRequest  *historyRequest
	labels          labelCatalog
	extendedHistory bool
	historyTail     chan struct{}
	activity        domain.EventHandler
	mu              sync.Mutex
	client          *whatsmeow.Client
	container       *sqlstore.Container
	chatDB          *sql.DB
	pending         pendingChats
	session         string
	events          domain.EventHandler
	statuses        StatusHandler
	qrCode          string
	pairCancel      context.CancelFunc
	media           *media.Store
	loggingOut      bool
	incoming        sync.WaitGroup

	// cancelSocket ends the last opened socket and whatsmeow's automatic reconnection of it.
	cancelSocket context.CancelFunc
	// The event handlers set these marks without w.mu, so each one holds true on its own.
	released atomic.Bool // the socket was given up and its context is about to end
	online   atomic.Bool // WhatsApp confirmed the login of this connection and it has not dropped
	failed   atomic.Bool // whatsmeow gave the last connection up for good
	linked   atomic.Bool // the socket belongs to a paired device
	dropped  atomic.Bool // a drop was reported and no new connection has started since
	ended    chan struct{}
	logged   chan struct{}

	statusCtx    context.Context
	cancelStatus context.CancelFunc
	reporting    sync.Mutex // one status report at a time

	statusUpdates []domain.StatusUpdate
	statusExpiry  *time.Timer
	timerWarning  sync.Once

	recordTextHistory bool
	pollMu            sync.Mutex
	publicPolls       map[[32]byte]bool
	pendingPollVotes  map[pollVoteKey]*pendingPollVote
	historyTTL        time.Duration
	syncTextHistory   bool
}

const (
	connectionTimeout = 30 * time.Second
	// whatsmeow waits this much longer after each failed reconnection, with no limit of its own.
	autoReconnectStep     = 2 * time.Second
	autoReconnectMaxDelay = time.Minute
)

var errConnectionTimeout = errors.New("WhatsApp connection timeout")

var configureWhatsApp sync.Once

func NewWhatsApp(ctx context.Context, database string) (*WhatsApp, error) {
	return newWhatsApp(ctx, database, false, 0, false)
}

func newWhatsApp(ctx context.Context, database string, recordTextHistory bool, historyTTL time.Duration, syncInitial bool) (*WhatsApp, error) {
	configureWhatsApp.Do(func() { waStore.SetOSInfo("Zylpher", [3]uint32{0, 1, 0}) })
	if strings.TrimSpace(database) == "" {
		return nil, domain.ErrInvalidInput
	}
	if err := os.MkdirAll(filepath.Dir(database), 0o700); err != nil {
		return nil, fmt.Errorf("create credential directory: %w", err)
	}
	if err := os.Chmod(filepath.Dir(database), 0o700); err != nil {
		return nil, fmt.Errorf("restrict credential directory: %w", err)
	}

	db, err := sql.Open("sqlite", databaseURI(database))
	if err != nil {
		return nil, fmt.Errorf("open credential store: %w", err)
	}
	container := sqlstore.NewWithDB(db, "sqlite", nil)
	if err := container.Upgrade(ctx); err != nil {
		_ = container.Close()
		return nil, fmt.Errorf("upgrade credential store: %w", err)
	}
	if err := os.Chmod(database, 0o600); err != nil {
		_ = container.Close()
		return nil, fmt.Errorf("restrict credential database: %w", err)
	}
	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		_ = container.Close()
		return nil, fmt.Errorf("load device: %w", err)
	}
	if err := createChatTable(ctx, db); err != nil {
		_ = container.Close()
		return nil, fmt.Errorf("create observed chat table: %w", err)
	}
	historyRetentionEnabled := recordTextHistory && historyTTL > 0
	if recordTextHistory {
		if err := createTextHistoryTable(ctx, db, historyRetentionEnabled); err != nil {
			_ = container.Close()
			return nil, fmt.Errorf("initialize text history: %w", err)
		}
		if err := createPollTables(ctx, db); err != nil {
			_ = container.Close()
			return nil, fmt.Errorf("initialize poll history: %w", err)
		}
	}
	statusCtx, cancelStatus := context.WithCancel(context.Background())
	whatsapp := &WhatsApp{
		client: whatsmeow.NewClient(device, nil), container: container, chatDB: db,
		statusCtx: statusCtx, cancelStatus: cancelStatus, recordTextHistory: recordTextHistory,
		historyTTL: historyTTL, syncTextHistory: recordTextHistory && syncInitial,
		ended: make(chan struct{}, 1), logged: make(chan struct{}, 1),
	}
	if err := whatsapp.openPendingChats(ctx, database+pendingSuffix); err != nil {
		cancelStatus()
		_ = container.Close()
		return nil, fmt.Errorf("open pending chat catalog: %w", err)
	}
	// InitialAutoReconnect stays off: Connect would report success while offline, and the
	// session manager already retries the first connection.
	whatsapp.client.AutoReconnectHook = func(error) bool {
		whatsapp.client.AutoReconnectErrors = min(whatsapp.client.AutoReconnectErrors, int(autoReconnectMaxDelay/autoReconnectStep))
		return true
	}
	// The client keeps its logged-in flag after a drop, so the next connection would look logged in
	// before WhatsApp answers. Only a stream error clears it, so one is handled as each connection
	// starts: for code 503 the client only logs it.
	whatsapp.client.GetClientPayload = func() *waWa6.ClientPayload {
		whatsapp.client.DangerousInternals().HandleStreamError(context.Background(), &waBinary.Node{
			Tag: "stream:error", Attrs: waBinary.Attrs{"code": "503"},
		})
		whatsapp.dropped.Store(false)
		return whatsapp.client.Store.GetClientPayload()
	}
	if historyRetentionEnabled {
		if _, err := whatsapp.sweepTextHistory(ctx, time.Now().Add(-historyTTL)); err != nil {
			slog.Warn("failed to sweep WhatsApp text history on open")
		}
	}
	whatsapp.client.SetMediaHTTPClient(&http.Client{Transport: mediaDownloadTransport{http.DefaultTransport}})
	whatsapp.client.AddEventHandler(whatsapp.handleEvent)
	return whatsapp, nil
}

func (w *WhatsApp) NeedsPairing() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.client.Store.ID == nil
}

func (w *WhatsApp) Connect(ctx context.Context, session domain.Session) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	w.mu.Lock()
	if w.session == "" {
		if err := prepareChatReaders(ctx, w.chatDB); err != nil {
			w.mu.Unlock()
			return fmt.Errorf("prepare chat readers: %w", err)
		}
	}
	w.session = session.Name
	if w.client.Store.ID == nil {
		w.clearStatusesLocked()
		err := w.startPairingLocked(ctx)
		w.mu.Unlock()
		if err != nil {
			// An abandoned QR channel keeps listening and would disconnect the next attempt.
			// Event dispatch can hold the handler list while waiting for w.mu, so reset it unlocked.
			w.client.RemoveEventHandlers()
			w.client.AddEventHandler(w.handleEvent)
		}
		return err
	}
	// Between attempts whatsmeow may have logged in by itself, even if the event that says so is
	// still to come: closing that connection would start over. After a drop the client keeps its
	// flag until the next connection, and asking about the socket would wait for a pending dial.
	open := w.cancelSocket != nil && !w.released.Load() && !w.failed.Load() && !w.dropped.Load() &&
		w.client.IsLoggedIn()
	w.mu.Unlock()
	if open && w.client.IsConnected() {
		w.forgetEarlierEvents()
		if w.loggedIn() {
			return nil
		}
		return w.waitForLogin(ctx)
	}
	w.endSocket()
	w.forgetEarlierEvents()
	cancelSocket, err := w.openSocket(ctx)
	if err != nil {
		return fmt.Errorf("connect WhatsApp: %w", err)
	}
	w.mu.Lock()
	w.keepSocketLocked(cancelSocket)
	w.linked.Store(true)
	w.mu.Unlock()
	return w.waitForLogin(ctx)
}

// forgetEarlierEvents drops what an earlier attempt heard and did not read.
func (w *WhatsApp) forgetEarlierEvents() {
	for _, earlier := range []chan struct{}{w.ended, w.logged} {
		select {
		case <-earlier:
		default:
		}
	}
}

// openSocket connects to WhatsApp. Canceling ctx or taking too long aborts the attempt.
// Once open, the socket and whatsmeow's own reconnections last until the returned cancel.
func (w *WhatsApp) openSocket(ctx context.Context) (context.CancelFunc, error) {
	socketCtx, cancel := context.WithCancel(context.Background())
	detach := context.AfterFunc(ctx, cancel)
	timeout := time.AfterFunc(connectionTimeout, cancel)
	err := w.client.ConnectContext(socketCtx)
	timedOut, canceled := !timeout.Stop(), !detach()
	if err == nil && !timedOut && !canceled {
		return cancel, nil
	}
	cancel()
	if err == nil {
		w.client.Disconnect()
	}
	switch {
	case canceled:
		return nil, ctx.Err()
	case timedOut:
		return nil, errConnectionTimeout
	case errors.Is(err, waStore.ErrDeviceDeleted):
		return nil, fmt.Errorf("%w: %w", ErrCannotReconnect, err)
	}
	return nil, err
}

// endSocket ends the previous socket and its automatic reconnection before a new attempt.
// Otherwise whatsmeow and the new attempt would both dial, and the surviving connection
// could belong to a context nobody keeps alive.
func (w *WhatsApp) endSocket() {
	w.mu.Lock()
	cancel := w.cancelSocket
	w.cancelSocket = nil
	// online goes first: clearing released must not bring back the login of the old socket.
	w.online.Store(false)
	w.released.Store(false)
	w.failed.Store(false)
	w.linked.Store(false)
	w.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	w.client.Disconnect()
}

func (w *WhatsApp) keepSocketLocked(cancel context.CancelFunc) {
	if w.cancelSocket != nil {
		w.cancelSocket()
	}
	w.cancelSocket = cancel
	w.released.Store(false)
}

// waitForLogin waits for WhatsApp to confirm the login. The client's WaitForConnection does not
// do: it trusts a logged-in flag that survives a drop.
func (w *WhatsApp) waitForLogin(ctx context.Context) error {
	select {
	case <-w.logged:
		return nil
	case <-w.ended:
		return ErrCannotReconnect
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(connectionTimeout):
		return errConnectionTimeout
	}
}

func (w *WhatsApp) SetEventHandler(handler domain.EventHandler) {
	w.mu.Lock()
	w.events = handler
	w.mu.Unlock()
}

func (w *WhatsApp) SetStatusHandler(handler StatusHandler) {
	w.mu.Lock()
	w.statuses = handler
	w.mu.Unlock()
}

func (w *WhatsApp) Disconnect(ctx context.Context, _ domain.Session) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	w.mu.Lock()
	w.releaseSocketLocked()
	if w.pairCancel != nil {
		w.pairCancel()
		w.pairCancel = nil
	}
	w.qrCode = ""
	w.client.Disconnect()
	w.mu.Unlock()
	return nil
}

// loggedIn needs the event and the client's flag. The client keeps its own after a drop or a
// refused login, but clears it on a stream error, such as the one before a restart that reports
// no drop.
func (w *WhatsApp) loggedIn() bool {
	return w.online.Load() && !w.released.Load() && !w.failed.Load() && w.client.IsLoggedIn()
}

// releaseSocketLocked ends whatsmeow's reconnections and must precede a disconnect. Without a
// confirmed login, a pending dial may hold the client's socket lock, so it is aborted right away.
// On a live connection, received messages may still be in progress: they get some time, unless
// a new Connect or the returned cancel comes first.
func (w *WhatsApp) releaseSocketLocked() context.CancelFunc {
	abort := !w.loggedIn()
	w.released.Store(true) // first, so clearing failed cannot make a refused socket look logged in
	w.failed.Store(false)
	cancel := w.cancelSocket
	if cancel == nil {
		return func() {}
	}
	// linked, not the device ID: whatsmeow may be deleting a removed device right now.
	if abort && w.pairCancel == nil && w.linked.Load() {
		cancel()
	} else {
		time.AfterFunc(connectionTimeout, cancel)
	}
	return cancel
}

func (w *WhatsApp) Logout(ctx context.Context, session domain.Session) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), connectionTimeout)
	defer cancel()

	w.mu.Lock()
	w.loggingOut = true
	pairing := w.pairCancel != nil
	if pairing {
		w.pairCancel()
		w.pairCancel = nil
	}
	w.qrCode = ""
	w.mu.Unlock()
	defer func() {
		if err == nil {
			err = w.pending.discard()
		}
		if err != nil {
			w.mu.Lock()
			w.loggingOut = false
			w.mu.Unlock()
		}
	}()
	if pairing {
		// Drain the pairing connection before checking whether a scan just linked it.
		w.client.Disconnect()
	}
	client := w.client
	if client.Store.ID == nil {
		return nil
	}
	if !client.IsConnected() && client.IsLoggedIn() {
		// whatsmeow can keep its authenticated flag after /stop.
		device, err := w.container.GetFirstDevice(ctx)
		if err != nil {
			return fmt.Errorf("reload device for logout: %w", err)
		}
		if device.ID == nil {
			return nil
		}
		client = whatsmeow.NewClient(device, nil)
	}
	if !client.IsConnected() || !client.IsLoggedIn() {
		if session.Status == domain.SessionStopped || client != w.client {
			defer client.Disconnect()
		}
		if !client.IsConnected() {
			if err := client.ConnectContext(ctx); err != nil && !errors.Is(err, whatsmeow.ErrAlreadyConnected) {
				return domain.ErrLogoutFailed
			}
		}
		deadline, _ := ctx.Deadline()
		if !client.WaitForConnection(time.Until(deadline)) {
			return domain.ErrLogoutFailed
		}
	}
	if err := client.Logout(ctx); err != nil {
		if _, storeErr := errors.AsType[*sqlite.Error](err); !storeErr {
			disconnect, ok := errors.AsType[*whatsmeow.DisconnectedError](err)
			if !ok || disconnect.Node == nil || disconnect.Node.Tag != "stream:error" || disconnect.Node.Attrs["code"] != "401" {
				return domain.ErrLogoutFailed
			}
			conflict, ok := disconnect.Node.GetOptionalChildByTag("conflict")
			if !ok || conflict.Attrs["type"] != "device_removed" {
				return domain.ErrLogoutFailed
			}
		}
		// A SQLite error follows the remote acknowledgement. WhatsApp can also
		// confirm removal by closing the stream with device_removed.
		client.Disconnect()
		if err := client.Store.Delete(ctx); err != nil {
			return fmt.Errorf("persist device removal: %w", err)
		}
	}
	return nil
}

func (w *WhatsApp) Status(ctx context.Context, session domain.Session) (domain.SessionStatus, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// A linked session only needs the atomic connection flags. A send may
	// hold mu until its acknowledgement arrives.
	active := w.Linked(session.Name)
	if !active {
		w.mu.Lock()
		defer w.mu.Unlock()
		active = w.Linked(session.Name)
	}
	// The events decide: the client keeps its logged-in flag after a drop or a refused login.
	if w.failed.Load() {
		return domain.SessionFailed, nil
	}
	if w.loggedIn() {
		return domain.SessionWorking, nil
	}
	// Only inspect pairing state under mu. A socket query can wait for a pending dial.
	if active {
		return domain.SessionStarting, nil
	}
	if w.qrCode != "" || w.pairCancel != nil || w.client.IsConnected() {
		return domain.SessionStarting, nil
	}
	return domain.SessionStopped, nil
}

// Linked is false while pairing, so nothing done for a linked session can start a new QR code.
func (w *WhatsApp) Linked(string) bool {
	return w.linked.Load() && !w.released.Load()
}

func (w *WhatsApp) QRCode(ctx context.Context, session domain.Session) (string, bool, error) {
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	if w.Linked(session.Name) {
		return "", false, nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.qrCode, w.qrCode != "", nil
}

func (w *WhatsApp) SendText(ctx context.Context, session domain.Session, request domain.TextMessageRequest) (domain.MessageResult, error) {
	return w.sendPayload(ctx, session, request.To, func(recipient types.JID) (*waE2E.Message, error) {
		// sendPayload holds w.mu through the send. Preserve the device part of the JID.
		if request.Owner != "" {
			owner := w.client.Store.GetJID()
			if owner.IsEmpty() || owner.String() != request.Owner {
				return nil, domain.ErrConflict
			}
		}
		return buildTextMessage(request, recipient), nil
	})
}

func (w *WhatsApp) sendPayload(ctx context.Context, session domain.Session, destination string, build func(types.JID) (*waE2E.Message, error)) (domain.MessageResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.MessageResult{}, err
	}
	recipient, to, err := ParseDestination(destination)
	if err != nil {
		return domain.MessageResult{}, err
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	if w.loggingOut {
		return domain.MessageResult{}, domain.ErrSessionNotWorking
	}

	payload, err := build(recipient)
	if err != nil {
		return domain.MessageResult{}, err
	}
	if err := w.applyDisappearing(ctx, recipient, payload); err != nil {
		return domain.MessageResult{}, err
	}
	response, err := w.client.SendMessage(ctx, recipient, payload)
	if err != nil {
		return domain.MessageResult{}, sendError(err)
	}
	w.recordSentChat(recipient, response.Timestamp)
	w.recordOwnHistory(recipient, response.ID, response.Timestamp, payload)
	return domain.MessageResult{
		ID:        string(response.ID),
		Session:   session.Name,
		To:        to,
		Status:    "sent",
		Timestamp: response.Timestamp.UTC(),
	}, nil
}

func (w *WhatsApp) EditText(ctx context.Context, _ domain.Session, chat, id, text string) error {
	return w.sendMessageUpdate(ctx, chat, func(client *whatsmeow.Client, jid types.JID) *waE2E.Message {
		return client.BuildEdit(jid, id, textMessage(text))
	})
}

func (w *WhatsApp) RevokeMessage(ctx context.Context, _ domain.Session, chat, id string) error {
	return w.sendMessageUpdate(ctx, chat, func(client *whatsmeow.Client, jid types.JID) *waE2E.Message {
		return client.BuildRevoke(jid, types.EmptyJID, id)
	})
}

func (w *WhatsApp) SendReaction(ctx context.Context, _ domain.Session, request domain.ReactionRequest) error {
	chat, sender, err := ParseReactionTarget(request.Chat, request.Sender)
	if err != nil {
		return err
	}
	return w.sendMessageUpdateTo(ctx, chat, func(client *whatsmeow.Client, jid types.JID) *waE2E.Message {
		return buildReaction(client, jid, sender, request)
	})
}

func buildReaction(client *whatsmeow.Client, chat, sender types.JID, request domain.ReactionRequest) *waE2E.Message {
	if chat.Server != types.GroupServer {
		sender = chat
	}
	return client.BuildReaction(chat, sender, request.ID, request.Emoji)
}

func (w *WhatsApp) sendMessageUpdate(ctx context.Context, chat string, build func(*whatsmeow.Client, types.JID) *waE2E.Message) error {
	jid, err := ParseChatJID(chat)
	if err != nil {
		return err
	}
	return w.sendMessageUpdateTo(ctx, jid, build)
}

func (w *WhatsApp) sendMessageUpdateTo(ctx context.Context, jid types.JID, build func(*whatsmeow.Client, types.JID) *waE2E.Message) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	client := w.client
	if w.loggingOut || !client.IsConnected() || !client.IsLoggedIn() {
		return domain.ErrSessionNotWorking
	}
	original := jid
	// The embedded message key must use the same LID as the original send.
	if jid.Server == types.DefaultUserServer {
		lid, err := client.Store.LIDs.GetLIDForPN(ctx, jid)
		if err != nil {
			return sendError(err)
		}
		if lid.IsEmpty() {
			info, err := client.GetUserInfo(ctx, []types.JID{jid})
			if err != nil {
				return sendError(err)
			}
			lid = info[jid].LID
			if lid.IsEmpty() {
				return domain.ErrRemoteFailure
			}
		}
		jid = lid
	}
	payload := build(client, jid)
	sent, err := client.SendMessage(ctx, jid, payload)
	if err != nil {
		return sendError(err)
	}
	w.recordOwnHistory(original, sent.ID, sent.Timestamp, payload)
	if original != jid {
		w.recordOwnHistory(jid, sent.ID, sent.Timestamp, payload)
	}
	return nil
}

// CheckNumber queries WhatsApp for one normalized international phone number.
func (w *WhatsApp) CheckNumber(ctx context.Context, _ domain.Session, phone string) (bool, error) {
	w.mu.Lock()
	client := w.client
	working := !w.loggingOut && client.IsConnected() && client.IsLoggedIn()
	w.mu.Unlock()
	if !working {
		return false, domain.ErrSessionNotWorking
	}
	results, err := client.IsOnWhatsApp(ctx, []string{"+" + phone})
	if errors.Is(err, whatsmeow.ErrNotConnected) || errors.Is(err, whatsmeow.ErrNotLoggedIn) {
		return false, domain.ErrSessionNotWorking
	}
	if err != nil || len(results) != 1 {
		return false, domain.ErrRemoteFailure
	}
	query := results[0].Query
	if query != "" && strings.TrimPrefix(query, "+") != phone {
		return false, domain.ErrRemoteFailure
	}
	return results[0].IsIn, nil
}

// MarkRead needs the original author in a group.
func (w *WhatsApp) MarkRead(ctx context.Context, _ domain.Session, chat, id, sender string) error {
	jid, author, err := ParseReactionTarget(chat, sender)
	if err != nil {
		return err
	}
	w.mu.Lock()
	client := w.client
	working := !w.loggingOut && client.IsConnected() && client.IsLoggedIn()
	w.mu.Unlock()
	if !working {
		return domain.ErrSessionNotWorking
	}
	err = client.MarkRead(ctx, []types.MessageID{id}, time.Now(), jid, author)
	if errors.Is(err, whatsmeow.ErrNotConnected) || errors.Is(err, whatsmeow.ErrNotLoggedIn) {
		return domain.ErrSessionNotWorking
	}
	if err != nil {
		return domain.ErrRemoteFailure
	}
	return nil
}

func (w *WhatsApp) SendChatPresence(ctx context.Context, _ domain.Session, chat, state string) error {
	jid, err := ParseChatJID(chat)
	if err != nil {
		return err
	}
	w.mu.Lock()
	client := w.client
	working := !w.loggingOut && client.IsConnected() && client.IsLoggedIn()
	w.mu.Unlock()
	if !working {
		return domain.ErrSessionNotWorking
	}
	media := types.ChatPresenceMediaText
	if state == "recording" {
		state = "composing"
		media = types.ChatPresenceMediaAudio
	}
	err = client.SendChatPresence(ctx, jid, types.ChatPresence(state), media)
	if errors.Is(err, whatsmeow.ErrNotConnected) || errors.Is(err, whatsmeow.ErrNotLoggedIn) {
		return domain.ErrSessionNotWorking
	}
	if err != nil {
		return domain.ErrRemoteFailure
	}
	return nil
}

func (w *WhatsApp) SetChatArchived(ctx context.Context, _ domain.Session, chat string, archived bool) error {
	jid, err := ParseChatJID(chat)
	if err != nil {
		return err
	}
	w.mu.Lock()
	client := w.client
	working := !w.loggingOut && client.IsConnected() && client.IsLoggedIn()
	w.mu.Unlock()
	if !working {
		return domain.ErrSessionNotWorking
	}
	err = client.SendAppState(ctx, appstate.BuildArchive(jid, archived, time.Time{}, nil))
	if errors.Is(err, whatsmeow.ErrNotConnected) || errors.Is(err, whatsmeow.ErrNotLoggedIn) {
		return domain.ErrSessionNotWorking
	}
	if err != nil {
		return domain.ErrRemoteFailure
	}
	return nil
}

// ListContacts reads the linked device's local cache while the session is connected.
func (w *WhatsApp) ListContacts(ctx context.Context, _ domain.Session) ([]domain.Contact, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	w.mu.Lock()
	if w.loggingOut || !w.client.IsConnected() || !w.client.IsLoggedIn() {
		w.mu.Unlock()
		return nil, domain.ErrSessionNotWorking
	}
	infos, err := w.client.Store.Contacts.GetAllContacts(ctx)
	w.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return knownContacts(infos), nil
}

func knownContacts(infos map[types.JID]types.ContactInfo) []domain.Contact {
	contacts := make([]domain.Contact, 0, len(infos))
	for jid, info := range infos {
		if jid.User == "" || (jid.Server != types.DefaultUserServer && jid.Server != types.HiddenUserServer) {
			continue
		}
		name := cmp.Or(strings.TrimSpace(info.FullName), strings.TrimSpace(info.FirstName),
			strings.TrimSpace(info.BusinessName), strings.TrimSpace(info.PushName))
		contacts = append(contacts, domain.Contact{JID: jid.String(), Name: name})
	}
	slices.SortFunc(contacts, func(a, b domain.Contact) int { return strings.Compare(a.JID, b.JID) })
	return contacts
}

// ListGroups returns the groups the session participates in, sorted by name.
func (w *WhatsApp) ListGroups(ctx context.Context, _ domain.Session) ([]domain.Group, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	w.mu.Lock()
	loggingOut := w.loggingOut
	client := w.client
	w.mu.Unlock()
	if loggingOut {
		return nil, domain.ErrSessionNotWorking
	}
	// ponytail: read-only query; the lock is not held so incoming events keep flowing.
	infos, err := client.GetJoinedGroups(ctx)
	if err != nil {
		return nil, groupQueryError(err)
	}
	return joinedGroups(infos), nil
}

func (w *WhatsApp) GetGroup(ctx context.Context, _ domain.Session, groupJID string) (domain.GroupDetails, error) {
	info, err := w.groupInfo(ctx, groupJID)
	if err != nil {
		return domain.GroupDetails{}, err
	}
	return domain.GroupDetails{
		Group:               domain.Group{JID: info.JID.String(), Name: info.Name},
		Description:         info.Topic,
		ParticipantCount:    max(0, info.ParticipantCount),
		OnlyAdminsCanSend:   info.IsAnnounce,
		DisappearingSeconds: info.DisappearingTimer,
	}, nil
}

func (w *WhatsApp) GetGroupInviteLink(ctx context.Context, _ domain.Session, groupJID string) (string, error) {
	return w.groupInviteLink(ctx, groupJID, false)
}

func (w *WhatsApp) RevokeGroupInviteLink(ctx context.Context, _ domain.Session, groupJID string) (string, error) {
	return w.groupInviteLink(ctx, groupJID, true)
}

func (w *WhatsApp) groupInviteLink(ctx context.Context, groupJID string, reset bool) (string, error) {
	group, err := ParseGroupJID(groupJID)
	if err != nil {
		return "", err
	}
	w.mu.Lock()
	if w.loggingOut {
		w.mu.Unlock()
		return "", domain.ErrSessionNotWorking
	}
	client := w.client
	if reset {
		defer w.mu.Unlock()
	} else {
		w.mu.Unlock()
	}
	link, err := client.GetGroupInviteLink(ctx, group, reset)
	if errors.Is(err, whatsmeow.ErrGroupInviteLinkUnauthorized) {
		return "", domain.ErrGroupInviteForbidden
	}
	if err != nil {
		return "", groupQueryError(err)
	}
	if link == whatsmeow.InviteLinkPrefix {
		return "", domain.ErrRemoteFailure
	}
	return link, nil
}

func (w *WhatsApp) ListGroupParticipants(ctx context.Context, _ domain.Session, groupJID string) ([]domain.GroupParticipant, error) {
	info, err := w.groupInfo(ctx, groupJID)
	if err != nil {
		return nil, err
	}
	participants := make([]domain.GroupParticipant, 0, len(info.Participants))
	for _, participant := range info.Participants {
		participants = append(participants, domain.GroupParticipant{
			JID: participant.JID.String(), IsAdmin: participant.IsAdmin, IsSuperAdmin: participant.IsSuperAdmin,
		})
	}
	return participants, nil
}

func (w *WhatsApp) SetGroupAdmin(ctx context.Context, _ domain.Session, groupJID, participantJID string, isAdmin bool) error {
	action := whatsmeow.ParticipantChangeDemote
	if isAdmin {
		action = whatsmeow.ParticipantChangePromote
	}
	_, err := w.changeGroupParticipant(ctx, groupJID, participantJID, action)
	return err
}

func (w *WhatsApp) AddGroupParticipant(ctx context.Context, _ domain.Session, groupJID, participantJID string) (domain.GroupParticipantAddResult, error) {
	inviteRequired, err := w.changeGroupParticipant(ctx, groupJID, participantJID, whatsmeow.ParticipantChangeAdd)
	if err != nil {
		return domain.GroupParticipantAddResult{}, err
	}
	if inviteRequired {
		return domain.GroupParticipantAddResult{Status: domain.GroupParticipantInviteRequired}, nil
	}
	return domain.GroupParticipantAddResult{Status: domain.GroupParticipantAdded}, nil
}

func (w *WhatsApp) RemoveGroupParticipant(ctx context.Context, _ domain.Session, groupJID, participantJID string) error {
	_, err := w.changeGroupParticipant(ctx, groupJID, participantJID, whatsmeow.ParticipantChangeRemove)
	return err
}

func (w *WhatsApp) changeGroupParticipant(ctx context.Context, groupJID, participantJID string, action whatsmeow.ParticipantChange) (bool, error) {
	group, err := ParseGroupJID(groupJID)
	if err != nil {
		return false, err
	}
	participant, err := ParseIndividualChat(participantJID)
	if err != nil {
		return false, err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.loggingOut {
		return false, domain.ErrSessionNotWorking
	}
	result, err := w.client.UpdateGroupParticipants(ctx, group, []types.JID{participant}, action)
	return groupParticipantChangeResult(participant, action, result, err)
}

func groupParticipantChangeResult(participant types.JID, action whatsmeow.ParticipantChange, result []types.GroupParticipant, err error) (inviteRequired bool, changeErr error) {
	if err != nil {
		var iq *whatsmeow.IQError
		if errors.As(err, &iq) {
			switch iq.Code {
			case 401, 403:
				return false, domain.ErrGroupAdminForbidden
			case 404:
				return false, domain.ErrGroupNotFound
			case 409:
				if action == whatsmeow.ParticipantChangeAdd {
					return false, domain.ErrConflict
				}
			}
		}
		return false, groupQueryError(err)
	}
	if len(result) != 1 {
		return false, domain.ErrRemoteFailure
	}
	member := result[0]
	if participant != member.JID && participant != member.PhoneNumber && participant != member.LID {
		return false, domain.ErrRemoteFailure
	}
	if action == whatsmeow.ParticipantChangeAdd && member.Error != 0 && member.AddRequest != nil {
		return true, nil
	}
	switch member.Error {
	case 0:
		return false, nil
	case 401, 403:
		return false, domain.ErrGroupAdminForbidden
	case 404:
		return false, domain.ErrGroupParticipantNotFound
	case 409:
		if action == whatsmeow.ParticipantChangeAdd {
			return false, domain.ErrConflict
		}
	}
	return false, domain.ErrRemoteFailure
}

func (w *WhatsApp) groupInfo(ctx context.Context, groupJID string) (*types.GroupInfo, error) {
	jid, err := ParseGroupJID(groupJID)
	if err != nil {
		return nil, err
	}
	w.mu.Lock()
	loggingOut := w.loggingOut
	client := w.client
	w.mu.Unlock()
	if loggingOut {
		return nil, domain.ErrSessionNotWorking
	}
	// A control event concurrent with the query must win over the snapshot.
	before := time.Now().Unix() - 1
	info, err := fetchGroupInfo(ctx, client, jid)
	if err == nil {
		w.observeTimer(jid, info.DisappearingTimer, before)
	}
	return info, err
}

func fetchGroupInfo(ctx context.Context, client *whatsmeow.Client, jid types.JID) (*types.GroupInfo, error) {
	// GetGroupInfo discards child attribute errors and truncates expiration to
	// uint32. Validate the same reply before parsing or caching the group.
	raw := client.DangerousInternals()
	reply, err := raw.SendGroupIQ(ctx, "get", jid, waBinary.Node{
		Tag: "query", Attrs: waBinary.Attrs{"request": "interactive"},
	})
	if errors.Is(err, whatsmeow.ErrIQNotFound) || errors.Is(err, whatsmeow.ErrIQForbidden) {
		return nil, domain.ErrGroupNotFound
	}
	if err != nil {
		return nil, groupQueryError(err)
	}
	if reply == nil {
		return nil, fmt.Errorf("%w: empty group response", domain.ErrRemoteFailure)
	}
	groups := reply.GetChildrenByTag("group")
	if len(groups) != 1 {
		return nil, fmt.Errorf("%w: expected one group in response", domain.ErrRemoteFailure)
	}
	group := &groups[0]
	if _, ok := group.Content.([]waBinary.Node); !ok && group.Content != nil {
		return nil, fmt.Errorf("%w: invalid group content", domain.ErrRemoteFailure)
	}
	timers := group.GetChildrenByTag("ephemeral")
	if len(timers) > 1 {
		return nil, fmt.Errorf("%w: multiple group timers", domain.ErrRemoteFailure)
	}
	if len(timers) == 1 {
		value, present := timers[0].Attrs["expiration"]
		if !present {
			return nil, fmt.Errorf("%w: missing group expiration", domain.ErrRemoteFailure)
		}
		text, _ := value.(string)
		if _, err := strconv.ParseUint(text, 10, 32); err != nil {
			return nil, fmt.Errorf("%w: invalid group expiration", domain.ErrRemoteFailure)
		}
	}
	info, err := raw.ParseGroupNode(group)
	if err != nil || info == nil || info.JID != jid {
		return nil, fmt.Errorf("%w: invalid or mismatched group response", domain.ErrRemoteFailure)
	}
	// Preserve the participant cache and contact updates of GetGroupInfo.
	lids, phones := raw.CacheGroupInfo(info, true)
	if err := client.Store.LIDs.PutManyLIDMappings(ctx, lids); err != nil {
		slog.Warn("could not save group member mappings")
	}
	if err := client.Store.Contacts.PutManyRedactedPhones(ctx, phones); err != nil {
		slog.Warn("could not save group member contacts")
	}
	return info, nil
}

func (w *WhatsApp) CreateGroup(ctx context.Context, _ domain.Session, request domain.CreateGroupRequest) (domain.CreatedGroup, error) {
	participant, err := ParseIndividualChat(request.Participant)
	if err != nil {
		return domain.CreatedGroup{}, err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.loggingOut {
		return domain.CreatedGroup{}, domain.ErrSessionNotWorking
	}
	if participant == w.client.Store.GetJID().ToNonAD() || participant == w.client.Store.GetLID().ToNonAD() {
		return domain.CreatedGroup{}, domain.ErrInvalidInput
	}
	if ctx.Err() != nil {
		return domain.CreatedGroup{}, domain.ErrRemoteFailure
	}
	info, err := w.client.CreateGroup(ctx, whatsmeow.ReqCreateGroup{
		Name:                        request.Name,
		MemberShareGroupHistoryMode: types.GroupMemberShareGroupHistoryMode(request.HistorySharing),
		Participants:                []types.JID{participant},
	})
	// A valid JID confirms creation even if parsing the rest of the response failed.
	if info != nil && info.JID.Server == types.GroupServer && validGroupID(info.JID.User) {
		return createdGroup(info, request.Name, participant), nil
	}
	switch {
	case errors.Is(err, whatsmeow.ErrNotConnected), errors.Is(err, whatsmeow.ErrNotLoggedIn):
		return domain.CreatedGroup{}, domain.ErrSessionNotWorking
	default:
		return domain.CreatedGroup{}, domain.ErrRemoteFailure
	}
}

func createdGroup(info *types.GroupInfo, requestedName string, participant types.JID) domain.CreatedGroup {
	result := domain.CreatedGroup{Group: domain.Group{JID: info.JID.String(), Name: cmp.Or(info.Name, requestedName)}}
	for _, member := range info.Participants {
		if participant == member.JID || participant == member.PhoneNumber || participant == member.LID {
			added := member.Error == 0
			result.ParticipantAdded = &added
			break
		}
	}
	return result
}

func joinedGroups(infos []*types.GroupInfo) []domain.Group {
	groups := make([]domain.Group, 0, len(infos))
	for _, info := range infos {
		if info == nil || info.JID.Server != types.GroupServer {
			continue
		}
		groups = append(groups, domain.Group{JID: info.JID.String(), Name: info.Name})
	}
	slices.SortFunc(groups, func(a, b domain.Group) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.JID, b.JID))
	})
	return groups
}

func groupQueryError(err error) error {
	switch {
	case errors.Is(err, whatsmeow.ErrNotInGroup), errors.Is(err, whatsmeow.ErrGroupNotFound):
		return domain.ErrGroupNotFound
	case errors.Is(err, whatsmeow.ErrNotConnected), errors.Is(err, whatsmeow.ErrNotLoggedIn):
		return domain.ErrSessionNotWorking
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, whatsmeow.ErrIQTimedOut):
		return fmt.Errorf("%w: WhatsApp group query timed out", domain.ErrRemoteFailure)
	default:
		return fmt.Errorf("%w: WhatsApp group query failed", domain.ErrRemoteFailure)
	}
}

// ParseGroupJID accepts only explicit group JIDs.
func ParseGroupJID(input string) (types.JID, error) {
	jid, _, err := ParseDestination(input)
	if err != nil || jid.Server != types.GroupServer {
		return types.EmptyJID, domain.ErrInvalidInput
	}
	return jid, nil
}

// ParseChatJID accepts explicit individual and group JIDs.
func ParseChatJID(input string) (types.JID, error) {
	jid, canonical, err := ParseDestination(input)
	if err != nil || !strings.Contains(canonical, "@") {
		return types.EmptyJID, domain.ErrInvalidInput
	}
	return jid, nil
}

// ParseIndividualChat accepts only explicit individual JIDs.
func ParseIndividualChat(input string) (types.JID, error) {
	jid, err := ParseChatJID(input)
	if err != nil || jid.Server == types.GroupServer {
		return types.EmptyJID, domain.ErrInvalidInput
	}
	return jid, nil
}

// ParseReactionTarget uses the peer in private chats and the original sender in groups.
func ParseReactionTarget(chat, sender string) (types.JID, types.JID, error) {
	jid, err := ParseChatJID(chat)
	if err != nil {
		return types.EmptyJID, types.EmptyJID, err
	}
	if jid.Server != types.GroupServer {
		return jid, types.EmptyJID, nil
	}
	author, err := ParseIndividualChat(sender)
	return jid, author, err
}

// ParseDestination returns an individual or group WhatsApp address and its canonical API representation.
// Bare phone numbers retain their existing digits-only representation.
func ParseDestination(input string) (types.JID, string, error) {
	input = strings.TrimSpace(input)
	user, server, qualified := strings.Cut(input, "@")
	if server == types.GroupServer {
		if !validGroupID(user) {
			return types.EmptyJID, "", domain.ErrInvalidInput
		}
		jid := types.NewJID(user, types.GroupServer)
		return jid, jid.String(), nil
	}
	if !qualified {
		user = strings.TrimPrefix(user, "+")
		server = types.DefaultUserServer
	}
	if server != types.DefaultUserServer && server != types.HiddenUserServer {
		return types.EmptyJID, "", domain.ErrInvalidInput
	}
	jid := types.NewJID(user, server)
	if qualified {
		parsed, err := types.ParseJID(input)
		// ParseJID can truncate out-of-range device and agent numbers.
		if err != nil || parsed.String() != input {
			return types.EmptyJID, "", domain.ErrInvalidInput
		}
		jid = parsed.ToNonAD()
	}
	id, err := strconv.ParseUint(jid.User, 10, 64)
	if err != nil || id == 0 {
		return types.EmptyJID, "", domain.ErrInvalidInput
	}
	if server == types.DefaultUserServer && (len(jid.User) < 8 || len(jid.User) > 15 || jid.User[0] == '0') {
		return types.EmptyJID, "", domain.ErrInvalidInput
	}
	if qualified {
		return jid, jid.String(), nil
	}
	return jid, user, nil
}

// validGroupID accepts current numeric group IDs and the legacy creator-timestamp form.
func validGroupID(user string) bool {
	parts := strings.Split(user, "-")
	if len(parts) > 2 {
		return false
	}
	for _, part := range parts {
		id, err := strconv.ParseUint(part, 10, 64)
		if err != nil || id == 0 {
			return false
		}
	}
	return true
}

func textMessage(text string) *waE2E.Message {
	return &waE2E.Message{Conversation: proto.String(text)}
}

func receivedMessage(session string, recipient types.JID, message *events.Message) (domain.ReceivedMessage, bool) {
	text := receivedTextBody(message.Message)
	if text == "" {
		return domain.ReceivedMessage{}, false
	}
	received := newReceivedMessage(session, recipient, message.Info, text)
	received.Context = receivedTextContext(message.Message.GetExtendedTextMessage(), text)
	return received, true
}

func receivedTextBody(message *waE2E.Message) string {
	if text := message.GetConversation(); text != "" {
		return text
	}
	return message.GetExtendedTextMessage().GetText()
}

func newReceivedMessage(session string, recipient types.JID, info types.MessageInfo, text string) domain.ReceivedMessage {
	received := domain.ReceivedMessage{
		ID:        string(info.ID),
		Session:   session,
		From:      info.Sender.String(),
		To:        recipient.String(),
		Text:      text,
		Timestamp: info.Timestamp.UTC(),
	}
	if info.Chat.Server == types.GroupServer && validGroupID(info.Chat.User) {
		received.GroupJID = info.Chat.String()
	}
	return received
}

func (w *WhatsApp) handleEvent(event any) {
	switch value := event.(type) {
	case *events.LabelEdit:
		w.observeLabel(value)
	case *events.Receipt:
		w.handleReceipt(value)
	case *events.CallOffer:
		w.callState(value.BasicCallMeta, "offered")
	case *events.CallOfferNotice:
		w.callState(value.BasicCallMeta, "notice")
	case *events.CallAccept:
		w.callState(value.BasicCallMeta, "accepted")
	case *events.CallReject:
		w.callState(value.BasicCallMeta, "rejected")
	case *events.CallTerminate:
		w.callState(value.BasicCallMeta, "ended")
	case *events.Message:
		w.handleMessage(value)
	case *events.UndecryptableMessage:
		if value.IsUnavailable && value.UnavailableType == events.UnavailableTypeViewOnce {
			w.handleViewOnceUnavailable(value.Info)
		}
	case *events.HistorySync:
		w.handleHistorySync(value)
	case *events.GroupInfo:
		if value.Ephemeral != nil {
			w.observeTimer(value.JID, value.Ephemeral.DisappearingTimer, value.Timestamp.Unix())
		}
	case *events.PairSuccess:
		if err := w.renewPendingChats(); err != nil {
			slog.Warn("failed to reset WhatsApp chat queue after pairing")
		}
		// whatsmeow restarts the stream now; the device stays active even if that dial fails.
		w.linked.Store(true)
	case *events.Connected:
		// whatsmeow can report this after the connection is gone. Asking waits for a pending dial.
		if !w.client.IsConnected() || !w.client.IsLoggedIn() {
			return
		}
		w.online.Store(true)
		select {
		case w.logged <- struct{}{}:
		default:
		}
		w.report()
	case *events.Disconnected:
		w.online.Store(false)
		w.dropped.Store(true)
		w.report()
	case events.PermanentDisconnect:
		if _, removed := value.(*events.LoggedOut); removed {
			if err := w.pending.discard(); err != nil {
				slog.Warn("failed to clear unlinked WhatsApp chat queue")
			}
		}
		w.failed.Store(true)
		select {
		case w.ended <- struct{}{}:
		default:
		}
		w.report()
	}
}

func (w *WhatsApp) handleViewOnceUnavailable(info types.MessageInfo) {
	if info.IsFromMe || info.ID == "" || info.Timestamp.IsZero() || info.Sender.IsEmpty() || !validChatJID(info.Chat) {
		return
	}
	w.mu.Lock()
	handler, session := w.events, w.session
	device := w.client.Store.GetJID()
	if w.loggingOut || handler == nil || session == "" || device.IsEmpty() {
		w.mu.Unlock()
		return
	}
	w.incoming.Add(1)
	w.mu.Unlock()

	go func() {
		defer w.incoming.Done()
		handler(domain.MessageReceivedEvent(receivedViewOnce(session, device, info)))
	}()
}

func receivedViewOnce(session string, device types.JID, info types.MessageInfo) domain.ReceivedMessage {
	received := newReceivedMessage(session, device, info, "")
	received.ViewOnce = true
	return received
}

func (w *WhatsApp) handleMessage(message *events.Message) {
	if control := message.Message.GetProtocolMessage(); control.GetType() == waE2E.ProtocolMessage_EPHEMERAL_SETTING && control.EphemeralExpiration != nil && message.Info.Chat.Server != types.GroupServer {
		changed := control.GetEphemeralSettingTimestamp()
		if changed <= 0 {
			changed = message.Info.Timestamp.Unix()
		}
		w.observeTimer(message.Info.Chat, control.GetEphemeralExpiration(), changed)
		return
	}
	if message.Info.Chat == types.StatusBroadcastJID {
		w.handleStatusUpdate(message)
		return
	}
	w.mu.Lock()
	if w.loggingOut {
		w.mu.Unlock()
		return
	}
	handler := w.events
	session := w.session
	store := w.media
	var recipient types.JID
	if device := w.client.Store.ID; device != nil {
		recipient = *device
	}
	live := liveChatMessage(message)
	temporary, expires := w.disappearingMetadata(message, live)
	if temporary && live && message.Info.Chat.Server != types.GroupServer && !recipient.IsEmpty() && (message.IsEphemeral || isDisappearing(message.Message)) {
		// A previously paired private chat may not have sent a settings sync.
		// Learn only positive evidence, never turn a missing expiration into "off".
		info := contentContext(message.Message, false)
		at := info.GetEphemeralSettingTimestamp()
		if at <= 0 || at > message.Info.Timestamp.Unix() {
			at = message.Info.Timestamp.Unix()
		}
		var duration *uint32
		if info.GetExpiration() > 0 {
			duration = info.Expiration
		}
		if err := w.storeTimer(message.Info.Chat, duration, at); err != nil {
			slog.Warn("could not save WhatsApp disappearing timer")
		}
	}
	if w.extendedHistory && !temporary && session != "" && !recipient.IsEmpty() && message.SourceWebMsg == nil && !viewOnceMessage(message) {
		w.recordExpanded(recipient, message.Info, message.Message, message.IsEdit)
	}
	observed := live && message.Message.GetReactionMessage() == nil
	if (handler == nil && !observed) || session == "" || recipient.IsEmpty() {
		w.mu.Unlock()
		return
	}
	w.incoming.Add(1)
	w.mu.Unlock()

	handle := func() {
		defer w.incoming.Done()
		if observed {
			w.recordChat(context.Background(), recipient, message.Info.Chat, message.Info.Timestamp, false)
		}
		if temporary {
			if handler != nil && live && !message.Info.IsFromMe && (expires == nil || expires.After(time.Now())) {
				meta := newReceivedMessage(session, recipient, message.Info, "")
				meta.Disappearing, meta.ExpiresAt = true, expires
				meta.ViewOnce = viewOnceMessage(message)
				handler(domain.MessageReceivedEvent(meta))
			}
			return
		}
		if live && !viewOnceMessage(message) && w.handlePoll(session, recipient, message, handler) {
			return
		}
		recordText := w.recordTextHistory && !w.extendedHistory && observed && !message.Info.IsFromMe &&
			message.Info.ID != "" && !message.Info.Sender.IsEmpty()
		if handler == nil && !recordText {
			return
		}
		if viewOnceMessage(message) {
			if handler != nil && live && !message.Info.IsFromMe {
				handler(domain.MessageReceivedEvent(receivedViewOnce(session, recipient, message.Info)))
			}
			return
		}
		if incoming, ok := mediaPart(message.Message); ok {
			if handler != nil {
				ctx, cancel := context.WithTimeout(context.Background(), downloadTimeout)
				defer cancel()
				handler(domain.MessageReceivedEvent(receivedMedia(ctx, store, w.client.Download, session, recipient, message, incoming)))
			}
		} else if received, ok := receivedMessage(session, recipient, message); ok {
			if handler != nil {
				handler(domain.MessageReceivedEvent(received))
			}
			if recordText {
				w.recordReceivedText(recipient, message.Info, received.Text)
			}
		} else if handler != nil && live && !message.Info.IsFromMe {
			if album := receivedAlbum(message.Message, message.Info.ID); album != nil {
				received := newReceivedMessage(session, recipient, message.Info, "")
				received.Album = album
				handler(domain.MessageReceivedEvent(received))
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), downloadTimeout)
			defer cancel()
			if received, ok := w.receivedFormatted(ctx, session, recipient, message); ok {
				handler(domain.MessageReceivedEvent(received))
			}
		}
	}
	// Resolve poll edits before a subsequent vote can use stale visibility.
	if message.Message.GetSecretEncryptedMessage().GetSecretEncType() == waE2E.SecretEncryptedMessage_POLL_EDIT {
		handle()
	} else {
		go handle()
	}
}

// report tells the manager the status in its own goroutine, one report at a time. The status is
// read only then, so the last report holds even when events arrive out of order. The event
// handlers must not wait for w.mu: a send holds it while it waits, after a drop, for the client,
// which wakes it only once the "connected" handlers return.
func (w *WhatsApp) report() {
	go func() {
		w.reporting.Lock()
		defer w.reporting.Unlock()
		w.mu.Lock()
		status := domain.SessionStarting
		switch {
		case w.failed.Load():
			status = domain.SessionFailed
			w.clearStatusesLocked()
		case w.loggedIn():
			status = domain.SessionWorking
		}
		// A stopped or closed session is not reported: the manager already saved what it is.
		silent := w.statusCtx.Err() != nil || status == domain.SessionStarting && w.released.Load()
		handler, session := w.statuses, w.session
		w.mu.Unlock()
		if !silent && handler != nil && session != "" {
			// ponytail: status persistence runs outside the whatsmeow event loop.
			handler(w.statusCtx, session, status)
		}
	}()
}

func sendError(err error) error {
	switch {
	case errors.Is(err, whatsmeow.ErrNotConnected), errors.Is(err, whatsmeow.ErrNotLoggedIn),
		// The socket closed before the message was written, so it did not leave. The same error
		// from the repeat after a drop comes without this prefix: that message may have arrived.
		errors.Is(err, socket.ErrSocketClosed) && strings.HasPrefix(err.Error(), "failed to send message node: "):
		return domain.ErrSessionNotWorking
	case errors.Is(err, whatsmeow.ErrRecipientADJID), errors.Is(err, whatsmeow.ErrUnknownServer):
		return domain.ErrInvalidInput
	case errors.Is(err, whatsmeow.ErrNotInGroup), errors.Is(err, whatsmeow.ErrGroupNotFound):
		return domain.ErrGroupNotFound
	case errors.Is(err, whatsmeow.ErrMessageTimedOut), errors.Is(err, context.DeadlineExceeded):
		return domain.ErrSendTimedOut
	case errors.Is(err, whatsmeow.ErrRecipientNotOnWhatsApp):
		// WhatsApp has no account for this exact number, e.g. a Brazilian mobile
		// registered before the ninth digit and dialed with it.
		return domain.ErrRecipientNotOnWhatsApp
	case errors.Is(err, whatsmeow.ErrServerReturnedError):
		return fmt.Errorf("%w: WhatsApp rejected the message", domain.ErrRemoteFailure)
	default:
		return fmt.Errorf("send WhatsApp text: %w", err)
	}
}

func (w *WhatsApp) Pair(ctx context.Context, render func(string)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.client.Store.ID != nil {
		return domain.ErrConflict
	}
	qrChannel, err := w.client.GetQRChannel(ctx)
	if err != nil {
		return fmt.Errorf("create QR channel: %w", err)
	}
	if err := w.client.Connect(); err != nil {
		return fmt.Errorf("connect for pairing: %w", err)
	}
	for item := range qrChannel {
		switch item.Event {
		case whatsmeow.QRChannelEventCode:
			render(item.Code)
		case whatsmeow.QRChannelSuccess.Event:
			return nil
		case whatsmeow.QRChannelEventError:
			if item.Error != nil {
				return fmt.Errorf("pairing: %w", item.Error)
			}
			return errors.New("pairing failed")
		default:
			return fmt.Errorf("pairing: %s", item.Event)
		}
	}
	return errors.New("QR channel closed before pairing")
}

func (w *WhatsApp) Close() error {
	w.cancelStatus()
	w.mu.Lock()
	w.loggingOut = true
	w.clearStatusesLocked()
	cancelSocket := w.releaseSocketLocked()
	if w.pairCancel != nil {
		w.pairCancel()
	}
	w.qrCode = ""
	w.mu.Unlock()
	w.client.Disconnect()
	w.incoming.Wait()
	cancelSocket()
	w.pollMu.Lock()
	for _, vote := range w.pendingPollVotes {
		vote.timer.Stop()
	}
	w.pendingPollVotes, w.publicPolls = nil, nil
	w.pollMu.Unlock()
	w.pending.mu.Lock()
	w.pending.cancel()
	w.pending.mu.Unlock()
	w.pending.worker.Wait()
	return errors.Join(w.pending.db.Close(), w.container.Close())
}

func (w *WhatsApp) startPairingLocked(ctx context.Context) error {
	if w.pairCancel != nil {
		return nil
	}
	// What the previous socket reported does not describe this one.
	w.online.Store(false)
	w.failed.Store(false)
	w.linked.Store(false)
	pairCtx, cancel := context.WithCancel(context.Background())
	qrChannel, err := w.client.GetQRChannel(pairCtx)
	if err != nil {
		cancel()
		return fmt.Errorf("create QR channel: %w", err)
	}
	cancelSocket, err := w.openSocket(ctx)
	if err != nil {
		cancel()
		return fmt.Errorf("connect for pairing: %w", err)
	}
	w.keepSocketLocked(cancelSocket)
	w.pairCancel = cancel
	go w.cacheQRCodes(pairCtx, qrChannel)
	return nil
}

func (w *WhatsApp) cacheQRCodes(ctx context.Context, qrChannel <-chan whatsmeow.QRChannelItem) {
	for {
		var item whatsmeow.QRChannelItem
		select {
		case <-ctx.Done():
			return
		case item = <-qrChannel:
		}
		w.mu.Lock()
		if ctx.Err() != nil {
			w.mu.Unlock()
			return
		}
		switch item.Event {
		case whatsmeow.QRChannelEventCode:
			w.qrCode = item.Code
		default:
			w.qrCode = ""
			if w.pairCancel != nil {
				w.pairCancel()
				w.pairCancel = nil
			}
		}
		w.mu.Unlock()
	}
}

func hashHex(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:16])
}

func databaseURI(database string) string {
	return sqliteURI(database, "foreign_keys(1)", "busy_timeout(2000)")
}

func sqliteURI(database string, settings ...string) string {
	path := filepath.ToSlash(database)
	absolute := filepath.IsAbs(database)
	if absolute && !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	prefix := "file:"
	if absolute {
		prefix = "file://"
	}
	pragmas := url.Values{"_pragma": settings}
	return prefix + (&url.URL{Path: path}).EscapedPath() + "?" + pragmas.Encode()
}
