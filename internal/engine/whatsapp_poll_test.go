package engine

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func TestPollPrivacyWithoutHistory(t *testing.T) {
	w := &WhatsApp{}
	device := types.NewJID("1001", types.DefaultUserServer)
	chat := types.NewJID("3003", types.GroupServer)
	info := types.MessageInfo{MessageSource: types.MessageSource{Chat: chat, Sender: device}, ID: "P", Timestamp: time.Now()}
	vote := &domain.PollVote{PollID: "P"}
	hidden := func() bool {
		return w.observePoll(device, info, "V", nil, vote, "")
	}
	if !hidden() {
		t.Fatal("unknown poll exposed a voter")
	}
	w.observePoll(device, info, "P", &domain.Poll{}, nil, "")
	if hidden() {
		t.Fatal("common vote suppressed")
	}
	w.observePoll(device, info, "P", &domain.Poll{HideParticipantName: true}, nil, "")
	if !hidden() {
		t.Fatal("hidden vote exposed a voter")
	}
	w.observePoll(device, info, "P", &domain.Poll{}, nil, "")
	if !hidden() {
		t.Fatal("replayed creation exposed a voter")
	}
}

func TestPollTally(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	open := func() *WhatsApp {
		t.Helper()
		w, err := NewWhatsAppPoolWithTextHistory(dir, true, time.Hour, false).client(ctx, "poll")
		if err != nil {
			t.Fatal(err)
		}
		w.session = "poll"
		return w
	}
	w := open()
	owner := types.NewJID("1001", types.DefaultUserServer)
	peer := types.NewJID("2002", types.HiddenUserServer)
	chat := types.NewJID("3003", types.GroupServer)
	saveTestDevice(t, w, owner)
	at := time.Now().Add(-time.Minute).Truncate(time.Second)
	info := types.MessageInfo{MessageSource: types.MessageSource{Chat: chat, Sender: peer}, ID: "POLL", Timestamp: at}
	m := w.client.BuildPollCreation("Qual?", []string{"A", "B"}, 1)
	m.PollCreationMessage.AllowAddOption = new(true)
	m.PollCreationMessage.EndTime = new(int64(1234))
	w.handleEvent(&events.Message{Info: info, Message: m})
	w.incoming.Wait()
	read := func(closeAt *int64, voters int, counts ...int) domain.PollTally {
		t.Helper()
		got, err := w.pollTally(ctx, owner, chat, "POLL", closeAt)
		if err != nil || got.Voters != voters || !slices.Equal(got.Counts, counts) {
			t.Fatalf("tally = %+v, err = %v, expected %d voters, counts %v", got, err, voters, counts)
		}
		return got
	}
	if tally := read(nil, 0, 0, 0); tally.EndTime != 1234 || !tally.AllowAddOption {
		t.Fatalf("missing native metadata: %+v", tally)
	}
	vote := func(own bool, seq int64, labels ...string) bool {
		t.Helper()
		sender := info
		sender.ID = "VOTE"
		sender.IsFromMe = own
		selection := &waE2E.PollVoteMessage{SelectedOptions: whatsmeow.HashPollOptions(labels)}
		update := &waE2E.PollUpdateMessage{PollCreationMessageKey: w.client.BuildMessageKey(chat, peer, "POLL")}
		sender.Timestamp = at.Add(time.Duration(seq) * time.Millisecond)
		return w.observePoll(owner, sender, "VOTE", nil, receivedPollVote(update, selection, sender.Timestamp.UnixMilli()), "")
	}
	vote(false, 1, "A")
	vote(true, 1, "A")
	read(nil, 2, 2, 0)
	vote(false, 2, "B")
	vote(false, 2, "B")
	read(nil, 2, 1, 1)
	vote(true, 3)
	vote(true, 2, "B")
	read(nil, 1, 0, 1)
	if _, err := w.pollTally(ctx, owner, peer, "POLL", nil); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("chat isolation: %v", err)
	}
	future := time.Now().Add(time.Hour).UnixMilli()
	read(&future, 1, 0, 1)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	w = open()
	defer w.Close()
	if got := read(nil, 1, 0, 1); got.Closed || got.CloseAt == nil || got.CloseAt.UnixMilli() != future {
		t.Fatalf("scheduled close after restart: %+v", got)
	}
	change := info
	change.ID = "EDIT"
	change.Timestamp = at.Add(time.Second)
	w.observePoll(owner, change, "POLL", nil, nil, "C")
	w.observePoll(owner, change, "POLL", nil, nil, "C")
	got := read(nil, 1, 0, 1, 0)
	got.Question = "Nova?"
	got.HideParticipantName = true
	w.observePoll(owner, change, "POLL", &got.Poll, nil, "")
	if !vote(false, 4, "C") {
		t.Fatal("participant webhook should be suppressed")
	}
	now := time.Now().UnixMilli()
	if got := read(&now, 1, 0, 0, 1); !got.Closed || got.Question != "Nova?" {
		t.Fatalf("closed tally: %+v", got)
	}
	vote(false, now-at.UnixMilli())
	if got := read(&future, 1, 0, 0, 1); !got.Closed {
		t.Fatal("closed tally reopened")
	}
	if _, err := w.sweepTextHistory(ctx, at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pollTally(ctx, owner, chat, "POLL", nil); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expired tally: %v", err)
	}
	if !vote(false, 6, "C") {
		t.Fatal("unknown poll exposed a voter")
	}
	var n int
	if err := w.chatDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM zylpher_poll_votes").Scan(&n); err != nil || n != 0 {
		t.Fatalf("votes after expiry = %d, err = %v", n, err)
	}
}

func TestPollCausalDelivery(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	w, err := NewWhatsAppPoolWithTextHistory(dir, true, 0, false).client(ctx, "late")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if w != nil {
			w.Close()
		}
	}()
	owner := types.NewJID("1001", types.DefaultUserServer)
	peer := types.NewJID("2002", types.HiddenUserServer)
	chat := types.NewJID("3003", types.GroupServer)
	saveTestDevice(t, w, owner)
	closeMS := time.Now().Add(-time.Second).UnixMilli()
	info := types.MessageInfo{MessageSource: types.MessageSource{Chat: chat, Sender: peer}, ID: "P", Timestamp: time.UnixMilli(closeMS - 5000)}
	vote := func(own bool, sentMS, serverMS int64, labels ...string) bool {
		sender := info
		sender.ID, sender.IsFromMe, sender.Timestamp = "V", own, time.UnixMilli(serverMS)
		selection := &waE2E.PollVoteMessage{SelectedOptions: whatsmeow.HashPollOptions(labels)}
		update := &waE2E.PollUpdateMessage{PollCreationMessageKey: w.client.BuildMessageKey(chat, peer, "P")}
		return w.observePoll(owner, sender, "V", nil, receivedPollVote(update, selection, sentMS), "")
	}
	if !vote(false, closeMS-3000, closeMS-3000, "A") || !vote(true, closeMS-3000, closeMS-3000, "B") ||
		!vote(false, closeMS-2000, closeMS-2000) || !vote(false, closeMS-3000, closeMS-3000, "A") {
		t.Fatal("unmatched vote exposed a voter")
	}
	var n int
	if err := w.chatDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM zylpher_poll_votes").Scan(&n); err != nil || n != 0 {
		t.Fatalf("unmatched votes persisted = %d, err = %v", n, err)
	}
	w.pollMu.Lock()
	n = len(w.pendingPollVotes)
	w.pollMu.Unlock()
	if n != 2 {
		t.Fatalf("pending votes = %d, expected one per voter", n)
	}
	w.observePoll(owner, info, "P", &domain.Poll{Question: "Qual?", Options: []string{"A", "B"}}, nil, "")
	check := func(a, b int) {
		t.Helper()
		tally, err := w.pollTally(ctx, owner, chat, "P", &closeMS)
		if err != nil || !tally.Closed || !slices.Equal(tally.Counts, []int{a, b}) {
			t.Errorf("expected [%d,%d] after close, got %+v, err = %v", a, b, tally, err)
		}
	}
	check(0, 1)
	vote(false, closeMS-1, closeMS+10, "A")
	check(1, 1)
	vote(false, closeMS, closeMS+10, "B")
	vote(true, closeMS+1, closeMS+10)
	vote(true, closeMS-86400000, closeMS+10)
	check(1, 1)
	vote(true, 0, closeMS-1)
	check(1, 0)
	vote(true, closeMS+86400000, closeMS-2, "B")
	check(1, 0)

	// A local cutoff freezes counts, but an unreadable edit makes the
	// visibility of subsequent votes unknown, even on a closed tally.
	change := info
	change.ID, change.Timestamp = "EDIT", time.Now()
	w.session = "late"
	w.handleEvent(&events.Message{Info: change, Message: &waE2E.Message{
		SecretEncryptedMessage: &waE2E.SecretEncryptedMessage{
			SecretEncType:    waE2E.SecretEncryptedMessage_POLL_EDIT.Enum(),
			TargetMessageKey: w.client.BuildMessageKey(chat, peer, "P"),
		},
	}})
	if !vote(false, closeMS+500, closeMS+500, "B") {
		t.Fatal("unreadable poll edit exposed a voter")
	}
	check(1, 0)

	// Simulate delivery of a parent beyond the in-memory window, without sleeping.
	voteInfo := info
	voteInfo.ID = "LATEVOTE"
	w.observePoll(owner, voteInfo, voteInfo.ID, nil, &domain.PollVote{PollID: "LATE"}, "")
	w.pollMu.Lock()
	n = len(w.pendingPollVotes)
	for _, pending := range w.pendingPollVotes {
		pending.expires = time.Now().Add(-time.Second)
	}
	w.pollMu.Unlock()
	if n != 1 {
		t.Fatalf("reconciled entries did not leave memory, pending = %d", n)
	}
	info.ID = "LATE"
	w.observePoll(owner, info, info.ID, &domain.Poll{Question: "Qual?", Options: []string{"A", "B"}}, nil, "")
	if err := w.chatDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM zylpher_poll_votes WHERE poll_id='LATE'").Scan(&n); err != nil || n != 0 {
		t.Fatalf("expired votes persisted = %d, err = %v", n, err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	w, err = NewWhatsAppPoolWithTextHistory(dir, true, 0, false).client(ctx, "late")
	if err != nil {
		t.Fatal(err)
	}
	if !vote(false, closeMS+800, closeMS+800, "A") {
		t.Fatal("reopening exposed a voter after an unreadable edit")
	}
	check(1, 0)
}
