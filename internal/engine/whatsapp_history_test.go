package engine

import (
	"slices"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestReceivedTextHistory(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	owner := types.NewJID("1001", types.DefaultUserServer)
	person := types.NewJID("2001", types.HiddenUserServer)
	group := types.NewJID("2002", types.GroupServer)
	at := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	message := func(chat types.JID, id types.MessageID, body string) *events.Message {
		return &events.Message{
			Info: types.MessageInfo{
				MessageSource: types.MessageSource{Chat: chat, Sender: person},
				ID:            id, Timestamp: at,
			},
			Message: textMessage(body),
		}
	}
	open := func(pool *WhatsAppPool, name string) *WhatsApp {
		t.Helper()
		client, err := pool.client(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = client.Close() })
		client.session = name
		return client
	}
	defaultPool := NewWhatsAppPool(dir)
	disabled := open(defaultPool, "history")
	saveTestDevice(t, disabled, owner)
	disabled.handleEvent(message(person, "disabled", "before enabling"))
	disabled.incoming.Wait()
	var tables int
	err := disabled.chatDB.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sqlite_schema WHERE type = 'table' AND name = 'zylpher_received_texts'",
	).Scan(&tables)
	if err != nil || tables != 0 {
		t.Fatalf("history tables with default configuration = %d, err = %v", tables, err)
	}
	if err := disabled.Close(); err != nil {
		t.Fatal(err)
	}

	enabledPool := NewWhatsAppPoolWithTextHistory(dir, true)
	enabled := open(enabledPool, "history")
	other := open(enabledPool, "other")
	saveTestDevice(t, other, owner)
	enabled.handleEvent(message(person, "same-id", "direct text"))
	groupMessage := message(group, "same-id", "")
	groupMessage.Message = &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("group text")}}
	enabled.handleEvent(groupMessage)
	enabled.handleEvent(groupMessage)
	own := message(group, "own", "own text")
	own.Info.IsFromMe = true
	enabled.handleEvent(own)
	old := message(group, "old", "old text")
	old.SourceWebMsg = &waWeb.WebMessageInfo{}
	enabled.handleEvent(old)
	edit := message(group, "edit", "edited text")
	edit.IsEdit = true
	enabled.handleEvent(edit)
	image := message(group, "image", "")
	image.Message = &waE2E.Message{ImageMessage: &waE2E.ImageMessage{Caption: proto.String("caption")}}
	enabled.handleEvent(image)
	other.handleEvent(message(person, "same-id", "other session"))
	if err := enabled.Close(); err != nil {
		t.Fatal(err)
	}
	other.incoming.Wait()

	type row struct {
		device, chat, sender, id, body string
		at                             int64
	}
	checkRows := func(client *WhatsApp, want []row) {
		t.Helper()
		rows, err := client.chatDB.QueryContext(ctx, `
			SELECT device_jid, chat_jid, sender_jid, message_id, body, timestamp_ms
			FROM zylpher_received_texts ORDER BY chat_jid
		`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var got []row
		for rows.Next() {
			var entry row
			if err := rows.Scan(&entry.device, &entry.chat, &entry.sender, &entry.id, &entry.body, &entry.at); err != nil {
				t.Fatal(err)
			}
			got = append(got, entry)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("history = %+v, want %+v", got, want)
		}
	}

	reopened := open(NewWhatsAppPool(dir), "history")
	reopened.handleEvent(message(person, "disabled-again", "after disabling"))
	reopened.incoming.Wait()
	checkRows(reopened, []row{
		{owner.String(), person.String(), person.String(), "same-id", "direct text", at.UnixMilli()},
		{owner.String(), group.String(), person.String(), "same-id", "group text", at.UnixMilli()},
	})
	otherRows := []row{{owner.String(), person.String(), person.String(), "same-id", "other session", at.UnixMilli()}}
	checkRows(other, otherRows)
	if err := reopened.client.Store.Delete(ctx); err != nil {
		t.Fatal(err)
	}
	checkRows(reopened, nil)
	checkRows(other, otherRows)
}
