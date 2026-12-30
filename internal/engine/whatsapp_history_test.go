package engine

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func (w *WhatsApp) recordReceivedText(t *testing.T, device types.JID, info types.MessageInfo, text string) {
	t.Helper()
	if _, err := w.chatDB.ExecContext(t.Context(), insertReceivedText, receivedTextArgs(device, info, text, "", true)...); err != nil {
		t.Fatal(err)
	}
}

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

	enabledPool := NewWhatsAppPoolWithTextHistory(dir, true, 0, false)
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

func TestListTextHistoryPages(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	owner := types.NewJID("1001", types.DefaultUserServer)
	group := types.NewJID("2002", types.GroupServer)
	private := types.NewJID("2003", types.HiddenUserServer)
	firstSender := types.NewJID("3001", types.HiddenUserServer)
	secondSender := types.NewJID("3002", types.HiddenUserServer)
	at := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	open := func(pool *WhatsAppPool, name string) *WhatsApp {
		t.Helper()
		whatsapp, err := pool.client(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = whatsapp.Close() })
		return whatsapp
	}
	record := func(whatsapp *WhatsApp, chat, sender types.JID, when time.Time, id, body string) {
		t.Helper()
		whatsapp.recordReceivedText(t, owner, types.MessageInfo{
			MessageSource: types.MessageSource{Chat: chat, Sender: sender},
			ID:            id, Timestamp: when,
		}, body)
	}
	pool := NewWhatsAppPoolWithTextHistory(dir, true, 0, false)
	whatsapp := open(pool, "history")
	other := open(pool, "other")
	saveTestDevice(t, whatsapp, owner)
	saveTestDevice(t, other, owner)
	for i := range 48 {
		id := fmt.Sprintf("message-%02d", i)
		record(whatsapp, group, firstSender, at.Add(time.Millisecond), id, id)
	}
	record(whatsapp, group, secondSender, at, "same-id", "page boundary")
	record(whatsapp, group, secondSender, at, "top-id", "sort before the boundary")
	record(whatsapp, group, secondSender, at, "lower-id", "same sender and time")
	record(whatsapp, group, firstSender, at, "same-id", "same time and ID, another sender")
	record(whatsapp, group, firstSender, at.Add(-time.Millisecond), "oldest", "older text")
	record(whatsapp, private, firstSender, at, "direct", "private conversation")
	record(other, group, firstSender, at, "other", "other session")

	for search, want := range map[string]int{"boundary": 2, "Boundary": 0, "%": 0, "private": 0, "other session": 0, "message-0": 10} {
		got, next, err := whatsapp.listTextHistory(ctx, owner, group.String(), domain.TextHistoryPeriod{Search: search}, nil)
		if err != nil || len(got) != want || next != nil {
			t.Errorf("search %q: got %d, want %d, err=%v", search, len(got), want, err)
		}
	}
	// Reopen a temporary database with the previous schema, which had only the table.
	if _, err := whatsapp.chatDB.ExecContext(ctx, "DROP INDEX IF EXISTS zylpher_received_texts_by_chat"); err != nil {
		t.Fatal(err)
	}
	if err := whatsapp.Close(); err != nil {
		t.Fatal(err)
	}
	whatsapp = open(NewWhatsAppPoolWithTextHistory(dir, true, 0, false), "history")
	var index string
	err := whatsapp.chatDB.QueryRowContext(ctx, "SELECT name FROM sqlite_schema WHERE name = 'zylpher_received_texts_by_chat' AND type = 'index'").Scan(&index)
	if err != nil {
		t.Fatalf("history index migration: %v", err)
	}

	unfiltered := domain.TextHistoryPeriod{}
	page, cursor, err := whatsapp.listTextHistory(ctx, owner, group.String(), unfiltered, nil)
	boundary := domain.TextHistoryPosition{Timestamp: at, From: secondSender.String(), ID: "same-id"}
	if err != nil || len(page) != 50 || cursor == nil || *cursor != boundary {
		t.Fatalf("first page length = %d, cursor = %+v, err = %v", len(page), cursor, err)
	}
	for i, item := range page[:48] {
		want := fmt.Sprintf("message-%02d", 47-i)
		if item.ID != want || item.Text != want || !item.Timestamp.Equal(at.Add(time.Millisecond)) {
			t.Fatalf("item %d = %+v, want %q", i, item, want)
		}
	}
	if page[48].ID != "top-id" || page[49].ID != "same-id" {
		t.Fatalf("last items on first page = %+v", page[48:])
	}
	record(whatsapp, group, firstSender, at.Add(time.Second), "new", "new after first page")
	page, cursor, err = whatsapp.listTextHistory(ctx, owner, group.String(), unfiltered, cursor)
	if err != nil || cursor != nil || len(page) != 3 ||
		page[0].ID != "lower-id" || page[1].ID != "same-id" || page[1].From != firstSender.String() ||
		page[2].ID != "oldest" {
		t.Fatalf("second page = %+v, cursor = %+v, err = %v", page, cursor, err)
	}
	fresh, _, err := whatsapp.listTextHistory(ctx, owner, group.String(), unfiltered, nil)
	if err != nil || len(fresh) != 50 || fresh[0].ID != "new" {
		t.Fatalf("new first page = %+v, err = %v", fresh, err)
	}
	for _, check := range []struct {
		whatsapp *WhatsApp
		chat     types.JID
		want     string
	}{
		{whatsapp, private, "private conversation"},
		{other, group, "other session"},
		{whatsapp, types.NewJID("4001", types.GroupServer), ""},
	} {
		items, next, err := check.whatsapp.listTextHistory(ctx, owner, check.chat.String(), unfiltered, nil)
		if err != nil || items == nil || next != nil {
			t.Fatalf("isolated history = %+v, cursor = %+v, err = %v", items, next, err)
		}
		if check.want == "" {
			if len(items) != 0 {
				t.Fatalf("expected empty history, got %+v", items)
			}
		} else if len(items) != 1 || items[0].Text != check.want {
			t.Fatalf("history = %+v, want %q", items, check.want)
		}
	}

	t.Run("period", func(t *testing.T) {
		from := at.UnixMilli()
		to := at.Add(time.Second).UnixMilli()
		period := domain.TextHistoryPeriod{FromMS: &from, ToMS: &to}
		first, after, err := whatsapp.listTextHistory(ctx, owner, group.String(), period, nil)
		if err != nil || len(first) != 50 || after == nil || *after != boundary ||
			first[0].ID != "message-47" || first[49].ID != "same-id" {
			t.Fatalf("filtered first page length = %d, cursor = %+v, err = %v", len(first), after, err)
		}
		for _, item := range first {
			if millis := item.Timestamp.UnixMilli(); millis < from || millis >= to {
				t.Fatalf("item outside requested period: %+v", item)
			}
		}
		last, after, err := whatsapp.listTextHistory(ctx, owner, group.String(), period, after)
		if err != nil || after != nil || len(last) != 2 ||
			last[0].ID != "lower-id" || last[1].ID != "same-id" || last[1].From != firstSender.String() ||
			last[0].Timestamp.UnixMilli() != from || last[1].Timestamp.UnixMilli() != from {
			t.Fatalf("filtered last page = %+v, cursor = %+v, err = %v", last, after, err)
		}

		for _, check := range []struct {
			period domain.TextHistoryPeriod
			id     string
		}{
			{domain.TextHistoryPeriod{FromMS: &to}, "new"},
			{domain.TextHistoryPeriod{ToMS: &from}, "oldest"},
		} {
			items, next, err := whatsapp.listTextHistory(ctx, owner, group.String(), check.period, nil)
			if err != nil || next != nil || len(items) != 1 || items[0].ID != check.id {
				t.Fatalf("history with one bound = %+v, cursor = %+v, err = %v; want %q", items, next, err, check.id)
			}
		}
	})
}

func TestTextHistoryRetention(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	owner := types.NewJID("1001", types.DefaultUserServer)
	chat := types.NewJID("2002", types.GroupServer)
	ttl := time.Hour
	now := time.Now().UTC().Truncate(time.Millisecond)
	tick := now.Add(2 * time.Hour)
	cutoff := tick.Add(-ttl)

	open := func(pool *WhatsAppPool, name string) *WhatsApp {
		t.Helper()
		whatsapp, err := pool.client(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		return whatsapp
	}
	check := func(whatsapp *WhatsApp, want ...string) {
		t.Helper()
		items, next, err := whatsapp.listTextHistory(ctx, owner, chat.String(), domain.TextHistoryPeriod{}, nil)
		if err != nil || next != nil {
			t.Fatalf("read history: cursor = %v, err = %v", next, err)
		}
		got := make([]string, 0, len(items))
		for _, item := range items {
			got = append(got, item.ID)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("message IDs = %v, want %v", got, want)
		}
	}

	seed := NewWhatsAppPoolWithTextHistory(dir, true, 0, false)
	t.Cleanup(func() { _ = seed.Close() })
	for _, name := range []string{"first", "second", "closed"} {
		whatsapp := open(seed, name)
		saveTestDevice(t, whatsapp, owner)
		whatsapp.recordChat(t.Context(), owner, chat, now, false)
		for _, row := range []struct {
			id string
			at time.Time
		}{
			{"expired-at-open", now.Add(-3 * time.Hour)},
			{"expires-by-tick", cutoff.Add(-time.Millisecond)},
			{"at-cutoff", cutoff},
			{"after-cutoff", cutoff.Add(time.Millisecond)},
		} {
			whatsapp.recordReceivedText(t, owner, types.MessageInfo{
				MessageSource: types.MessageSource{Chat: chat, Sender: owner},
				ID:            row.id, Timestamp: row.at,
			}, row.id)
		}
	}
	if removed, err := seed.SweepTextHistory(ctx, tick); err != nil || removed != 0 {
		t.Fatalf("sweep with TTL disabled: removed = %d, err = %v", removed, err)
	}
	check(open(seed, "first"), "after-cutoff", "at-cutoff", "expires-by-tick", "expired-at-open")
	if err := seed.Close(); err != nil {
		t.Fatal(err)
	}

	withoutHistory := NewWhatsAppPoolWithTextHistory(dir, false, ttl, false)
	t.Cleanup(func() { _ = withoutHistory.Close() })
	disabled := open(withoutHistory, "first")
	if removed, err := withoutHistory.SweepTextHistory(ctx, tick); err != nil || removed != 0 {
		t.Fatalf("sweep with history disabled: removed = %d, err = %v", removed, err)
	}
	check(disabled, "after-cutoff", "at-cutoff", "expires-by-tick", "expired-at-open")
	if err := withoutHistory.Close(); err != nil {
		t.Fatal(err)
	}

	enabled := NewWhatsAppPoolWithTextHistory(dir, true, ttl, false)
	t.Cleanup(func() { _ = enabled.Close() })
	first, second := open(enabled, "first"), open(enabled, "second")
	for _, whatsapp := range []*WhatsApp{first, second} {
		check(whatsapp, "after-cutoff", "at-cutoff", "expires-by-tick")
	}
	otherOwner := types.NewJID("1002", types.DefaultUserServer)
	otherDevice := first.container.NewDevice()
	otherDevice.ID = &otherOwner
	otherDevice.Account = first.client.Store.Account
	if err := otherDevice.Save(ctx); err != nil {
		t.Fatal(err)
	}
	first.recordReceivedText(t, otherOwner, types.MessageInfo{
		MessageSource: types.MessageSource{Chat: chat, Sender: otherOwner},
		ID:            "other-device", Timestamp: now.Add(-3 * time.Hour),
	}, "other device")
	if removed, err := enabled.SweepTextHistory(ctx, tick); err != nil || removed != 2 {
		t.Fatalf("periodic sweep: removed = %d, err = %v; want 2", removed, err)
	}
	check(first, "after-cutoff", "at-cutoff")
	check(second, "after-cutoff", "at-cutoff")
	if removed, err := enabled.SweepTextHistory(ctx, tick); err != nil || removed != 0 {
		t.Fatalf("repeat sweep at same cutoff: removed = %d, err = %v", removed, err)
	}
	if removed, err := enabled.SweepTextHistory(ctx, tick.Add(time.Millisecond)); err != nil || removed != 2 {
		t.Fatalf("next sweep: removed = %d, err = %v; want 2", removed, err)
	}
	check(first, "after-cutoff")
	chats, err := first.listChats(ctx, owner)
	if err != nil || len(chats) != 1 || chats[0].JID != chat.String() ||
		first.client.Store.ID == nil || *first.client.Store.ID != owner {
		t.Fatalf("retention changed the observed chat or device: chats = %+v, err = %v", chats, err)
	}
	otherHistory, _, err := first.listTextHistory(ctx, otherOwner, chat.String(), domain.TextHistoryPeriod{}, nil)
	if err != nil || len(otherHistory) != 1 || otherHistory[0].ID != "other-device" {
		t.Fatalf("retention changed history for another device: history = %+v, err = %v", otherHistory, err)
	}

	inspection := NewWhatsAppPoolWithTextHistory(dir, true, 0, false)
	t.Cleanup(func() { _ = inspection.Close() })
	check(open(inspection, "closed"), "after-cutoff", "at-cutoff", "expires-by-tick", "expired-at-open")
	if err := inspection.Close(); err != nil {
		t.Fatal(err)
	}
	check(open(enabled, "closed"), "after-cutoff", "at-cutoff", "expires-by-tick")
}
