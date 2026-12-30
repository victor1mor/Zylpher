package engine

import (
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func TestActivityMetadata(t *testing.T) {
	w := newFakeServer(t).connect(t)
	from := types.NewJID("12345", types.HiddenUserServer)
	group := types.NewJID("9876", types.GroupServer)
	at := time.Now()
	input := &events.Receipt{MessageSource: types.MessageSource{Sender: from, Chat: group}, Timestamp: at, MessageIDs: []string{"first", "second"}, Type: types.ReceiptTypeRead}
	results := make(chan domain.WebhookEvent, 10)
	w.mu.Lock()
	w.session = "test"
	w.activity = func(e domain.WebhookEvent) { results <- e }
	w.mu.Unlock()
	w.handleEvent(input)
	w.handleEvent(&events.CallOffer{BasicCallMeta: types.BasicCallMeta{From: from, CallID: "example", Timestamp: at}})
	w.handleEvent(&events.Receipt{MessageSource: input.MessageSource, Timestamp: at, MessageIDs: input.MessageIDs, Type: types.ReceiptTypeReadSelf})
	w.incoming.Wait()
	if len(results) != 3 {
		t.Fatalf("events=%d", len(results))
	}
	seen := map[string]string{}
	for range 3 {
		event := <-results
		item := event.Payload.(activity)
		if event.Session != "test" || item.From != from.String() || event.ID == "" {
			t.Fatal("invalid event")
		}
		seen[item.ID] = item.State
	}
	if seen["first"] != "read" || seen["second"] != "read" || seen["example"] != "offered" {
		t.Fatal(seen)
	}
}
