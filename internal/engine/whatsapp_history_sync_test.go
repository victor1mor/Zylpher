package engine

import (
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestInitialTextHistorySync(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	owner := types.NewJID("1001", types.DefaultUserServer)
	direct := types.NewJID("2001", types.HiddenUserServer)
	group := types.NewJID("2002", types.GroupServer)
	sender := types.NewJID("3001", types.HiddenUserServer)
	many := types.NewJID("4001", types.HiddenUserServer)
	now := time.Now().UTC().Truncate(time.Second)
	recent := now.Add(-time.Minute)
	const ttl = time.Hour

	open := func(pool *WhatsAppPool, name string) *WhatsApp {
		t.Helper()
		w, err := pool.client(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		w.session = name
		t.Cleanup(func() { _ = w.Close() })
		return w
	}
	record := func(id string, timestamp time.Time, body *waE2E.Message) *waHistorySync.HistorySyncMsg {
		return &waHistorySync.HistorySyncMsg{Message: &waWeb.WebMessageInfo{
			Key: &waCommon.MessageKey{
				ID: proto.String(id), FromMe: proto.Bool(false), Participant: proto.String(sender.String()),
			},
			MessageTimestamp: proto.Uint64(uint64(timestamp.Unix())),
			Message:          body,
		}}
	}
	chat := func(jid string, records ...*waHistorySync.HistorySyncMsg) *waHistorySync.Conversation {
		return &waHistorySync.Conversation{ID: proto.String(jid), Messages: records}
	}
	event := func(kind waHistorySync.HistorySync_HistorySyncType, chats ...*waHistorySync.Conversation) *events.HistorySync {
		return &events.HistorySync{Data: &waHistorySync.HistorySync{SyncType: kind.Enum(), Conversations: chats}}
	}
	own := record("own", recent, textMessage("authored by the paired account"))
	own.Message.Key.FromMe = proto.Bool(true)
	missingDate := record("missing-date", recent, textMessage("invalid timestamp"))
	missingDate.Message.MessageTimestamp = nil
	edit := record("live-id", recent, &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{
		Type: waE2E.ProtocolMessage_MESSAGE_EDIT.Enum(), EditedMessage: textMessage("edited body"),
	}})
	ephemeral := record("ephemeral", recent, &waE2E.Message{EphemeralMessage: &waE2E.FutureProofMessage{
		Message: textMessage("wrapped text"),
	}})
	timed := record("timed", recent, &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
		Text: proto.String("timed text"), ContextInfo: &waE2E.ContextInfo{Expiration: proto.Uint32(86400)},
	}})
	timedWeb := record("timed-web", recent, textMessage("timed sync"))
	timedWeb.Message.EphemeralDuration = proto.Uint32(86400)
	groupText := record("group-id", recent, &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("received group text")},
	})
	missingSender := record("no-author", recent, textMessage("invalid group sender"))
	missingSender.Message.Key.Participant = nil
	image := record("image", recent, &waE2E.Message{ImageMessage: &waE2E.ImageMessage{Caption: proto.String("caption")}})
	messages := make([]*waHistorySync.HistorySyncMsg, 0, textHistorySyncBatchSize+1)
	for i := range textHistorySyncBatchSize + 1 {
		messages = append(messages, record(fmt.Sprintf("message-%03d", i), recent, textMessage("another conversation")))
	}
	boot := event(waHistorySync.HistorySync_INITIAL_BOOTSTRAP, chat(direct.String(),
		record("direct-id", recent, textMessage("received direct text")),
		record("live-id", recent.Add(-time.Second), textMessage("duplicate from initial sync")),
		record("expired", now.Add(-2*ttl), textMessage("too old")),
		own, missingDate, edit, ephemeral, timed, timedWeb,
	), chat("status@broadcast", record("status", recent, textMessage("status text"))))
	recentBatch := event(waHistorySync.HistorySync_RECENT, chat(group.String(), groupText, missingSender, image), chat(many.String(), messages...))

	check := func(w *WhatsApp, jid types.JID, want ...string) []domain.ReceivedText {
		t.Helper()
		got, cursor, err := w.listTextHistory(ctx, owner, jid.String(), domain.TextHistoryPeriod{}, nil)
		if err != nil || cursor != nil {
			t.Fatalf("history of %s: cursor = %v, err = %v", jid, cursor, err)
		}
		texts := make([]string, 0, len(got))
		for _, message := range got {
			texts = append(texts, message.Text)
		}
		if !slices.Equal(texts, want) {
			t.Fatalf("history of %s = %q, want %q", jid, texts, want)
		}
		return got
	}
	disabled := open(NewWhatsAppPoolWithTextHistory(dir, true, ttl, false), "disabled")
	saveTestDevice(t, disabled, owner)
	disabled.handleEvent(boot)
	check(disabled, direct)
	noHistory := open(NewWhatsAppPoolWithTextHistory(dir, false, ttl, true), "no-history")
	saveTestDevice(t, noHistory, owner)
	noHistory.handleEvent(boot)
	settings := chat(direct.String())
	settings.EphemeralExpiration = proto.Uint32(604800)
	settings.EphemeralSettingTimestamp = proto.Int64(recent.Unix())
	noHistory.handleEvent(event(waHistorySync.HistorySync_FULL, nil, settings))
	out := textMessage("test")
	if err := noHistory.applyDisappearing(ctx, direct, out); err != nil || contentContext(out, false).GetExpiration() != 604800 {
		t.Fatalf("timer not applied independently of text sync: %v", err)
	}
	var tables int
	if err := noHistory.chatDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_schema WHERE name = 'zylpher_received_texts'").Scan(&tables); err != nil || tables != 0 {
		t.Fatalf("sync with history disabled: tables = %d, err = %v", tables, err)
	}

	enabled := open(NewWhatsAppPoolWithTextHistory(dir, true, ttl, true), "enabled")
	saveTestDevice(t, enabled, owner)
	var webhookEvents atomic.Int32
	enabled.SetEventHandler(func(domain.WebhookEvent) { webhookEvents.Add(1) })
	enabled.handleEvent(&events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{Chat: direct, Sender: direct},
			ID:            "live-id", Timestamp: recent.Add(-time.Second),
		},
		Message: textMessage("original live text"),
	})
	enabled.incoming.Wait()
	for range 2 {
		enabled.handleEvent(boot)
		enabled.handleEvent(recentBatch)
	}
	for _, kind := range []waHistorySync.HistorySync_HistorySyncType{waHistorySync.HistorySync_FULL, waHistorySync.HistorySync_ON_DEMAND} {
		enabled.handleEvent(event(kind, chat(direct.String(), record("other-type", recent, textMessage("unsupported batch")))))
	}
	enabled.handleEvent(&events.HistorySync{Data: &waHistorySync.HistorySync{
		Conversations: []*waHistorySync.Conversation{chat(direct.String(), record("unknown", recent, textMessage("missing type")))},
	}})
	enabled.incoming.Wait()
	if got := webhookEvents.Load(); got != 1 {
		t.Fatalf("got %d webhook events, want only the live text event", got)
	}
	if err := enabled.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := open(NewWhatsAppPoolWithTextHistory(dir, true, ttl, false), "enabled")
	check(reopened, direct, "received direct text", "original live text")
	groupHistory := check(reopened, group, "received group text")
	if groupHistory[0].From != sender.String() || groupHistory[0].ID != "group-id" || !groupHistory[0].Timestamp.Equal(recent) {
		t.Fatalf("imported group message = %+v", groupHistory[0])
	}
	check(reopened, types.NewJID("status", types.BroadcastServer))
	var count int
	err := reopened.chatDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM zylpher_received_texts WHERE chat_jid = ?", many.String()).Scan(&count)
	if err != nil || count != len(messages) {
		t.Fatalf("history across multiple transactions: rows = %d, err = %v, want %d", count, err, len(messages))
	}
	check(disabled, direct)
}
