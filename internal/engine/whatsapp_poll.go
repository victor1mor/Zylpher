package engine

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func createPollTables(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS zylpher_polls (
			device_jid TEXT NOT NULL REFERENCES whatsmeow_device(jid) ON DELETE CASCADE,
			chat_jid TEXT NOT NULL, poll_id TEXT NOT NULL,
			creator BLOB NOT NULL, body TEXT NOT NULL, created_ms INTEGER NOT NULL,
			updated_ms INTEGER NOT NULL, close_ms INTEGER,
			PRIMARY KEY (device_jid, chat_jid, poll_id)
		);
		CREATE INDEX IF NOT EXISTS zylpher_polls_by_age ON zylpher_polls(device_jid, created_ms);
		CREATE TABLE IF NOT EXISTS zylpher_poll_votes (
			device_jid TEXT NOT NULL, chat_jid TEXT NOT NULL, poll_id TEXT NOT NULL,
			voter BLOB NOT NULL, at_ms INTEGER NOT NULL, event_id TEXT NOT NULL, choices TEXT NOT NULL,
			PRIMARY KEY (device_jid, chat_jid, poll_id, voter),
			FOREIGN KEY (device_jid, chat_jid, poll_id)
				REFERENCES zylpher_polls(device_jid, chat_jid, poll_id) ON DELETE CASCADE
		)
	`)
	return err
}

func (w *WhatsApp) handlePoll(session string, device types.JID, event *events.Message, handler domain.EventHandler) bool {
	msg := event.Message
	secret := msg.GetSecretEncryptedMessage()
	kind := secret.GetSecretEncType()
	edit := kind == waE2E.SecretEncryptedMessage_POLL_EDIT || kind == waE2E.SecretEncryptedMessage_POLL_ADD_OPTION
	poll := receivedPoll(msg)
	if poll == nil && msg.GetPollUpdateMessage() == nil && !edit {
		return false
	}
	info := event.Info
	if info.Sender.IsEmpty() || info.ID == "" {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if edit {
		id := secret.GetTargetMessageKey().GetID()
		if id == "" || id == info.ID {
			return true
		}
		if !w.recordTextHistory {
			if kind == waE2E.SecretEncryptedMessage_POLL_EDIT {
				w.publicPoll(device, w.pollJID(ctx, info.Chat), id, &domain.Poll{HideParticipantName: true})
			}
			return true
		}
		decoded, err := w.client.DecryptSecretEncryptedMessage(ctx, event)
		if err != nil {
			slog.Warn("could not decrypt WhatsApp poll change")
		}
		if kind == waE2E.SecretEncryptedMessage_POLL_EDIT {
			// A nil replacement invalidates the previous visibility decision.
			w.observePoll(device, info, id, receivedPoll(decoded), nil, "")
		} else if option := decoded.GetPollAddOptionMessage().GetAddOption().GetOptionName(); option != "" {
			w.observePoll(device, info, id, nil, nil, option)
		}
		return true
	}
	received := newReceivedMessage(session, device, info, "")
	received.Poll = poll
	if poll == nil {
		var ok bool
		received, ok = w.receivedFormatted(ctx, session, device, event)
		if !ok || received.PollVote == nil {
			return true
		}
	}
	if w.observePoll(device, info, info.ID, poll, received.PollVote, "") {
		return true
	}
	if handler != nil && !info.IsFromMe {
		handler(domain.MessageReceivedEvent(received))
	}
	return true
}

// Use the same account for linked devices and for PN/LID aliases known to the session.
func (w *WhatsApp) pollJID(ctx context.Context, jid types.JID) string {
	jid = jid.ToNonAD()
	if jid.Server == types.HiddenUserServer {
		if phone, err := w.client.Store.GetAltJID(ctx, jid); err == nil && !phone.IsEmpty() {
			return phone.ToNonAD().String()
		}
	}
	return jid.String()
}

// Without history, only forward votes for known public polls. No voters or contents are retained.
func (w *WhatsApp) publicPoll(device types.JID, chat, id string, poll *domain.Poll) bool {
	key := sha256.Sum256([]byte(device.String() + "\x00" + chat + "\x00" + id))
	w.pollMu.Lock()
	defer w.pollMu.Unlock()
	if poll != nil {
		if visible, known := w.publicPolls[key]; known && !visible {
			// A replayed creation cannot undo a privacy change.
			return false
		}
		if w.publicPolls == nil {
			w.publicPolls = make(map[[32]byte]bool)
		}
		// ponytail: cap memory at 4096 entries. An evicted poll stops emitting voter events.
		if len(w.publicPolls) >= 4096 {
			for old := range w.publicPolls {
				delete(w.publicPolls, old)
				break
			}
		}
		w.publicPolls[key] = !poll.HideParticipantName
	}
	return w.publicPolls[key]
}

type pollVoteKey struct {
	poll, voter [32]byte
}

type pollBallot struct {
	atMS           int64
	event, choices string
}

type pendingPollVote struct {
	pollBallot
	expires time.Time
	timer   *time.Timer
}

// ponytail: only buffer hashes for brief event reordering. Never journal unmatched
// votes, because the parent could be a disappearing message. Caller holds pollMu.
func (w *WhatsApp) waitForPoll(key pollVoteKey, vote pollBallot) {
	if old := w.pendingPollVotes[key]; old != nil {
		if vote.atMS > old.atMS || vote.atMS == old.atMS && vote.event > old.event {
			old.pollBallot = vote
		}
		return
	}
	if len(w.pendingPollVotes) >= 256 {
		slog.Warn("WhatsApp pending poll vote limit reached")
		return
	}
	if w.pendingPollVotes == nil {
		w.pendingPollVotes = make(map[pollVoteKey]*pendingPollVote)
	}
	const ttl = 30 * time.Second
	pending := &pendingPollVote{pollBallot: vote, expires: time.Now().Add(ttl)}
	w.pendingPollVotes[key] = pending
	pending.timer = time.AfterFunc(ttl, func() {
		w.pollMu.Lock()
		defer w.pollMu.Unlock()
		if w.pendingPollVotes[key] == pending {
			delete(w.pendingPollVotes, key)
		}
	})
}

func (w *WhatsApp) savePollVote(ctx context.Context, device, chat, id string, voter [32]byte, vote pollBallot) error {
	// Retain the timestamp even for [] so replay cannot resurrect a withdrawn vote.
	_, err := w.chatDB.ExecContext(ctx, `
		INSERT INTO zylpher_poll_votes
		SELECT device_jid, chat_jid, poll_id, ?, ?, ?, ? FROM zylpher_polls
		WHERE device_jid = ? AND chat_jid = ? AND poll_id = ?
			AND (close_ms IS NULL OR close_ms > ?)
		ON CONFLICT(device_jid, chat_jid, poll_id, voter) DO UPDATE
			SET at_ms = excluded.at_ms, event_id = excluded.event_id, choices = excluded.choices
			WHERE (excluded.at_ms, excluded.event_id) > (at_ms, event_id)
	`, voter[:], vote.atMS, vote.event, vote.choices, device, chat, id, vote.atMS)
	return err
}

// An accepted WhatsApp send must never be retried because local bookkeeping failed.
// Return true to suppress the voter webhook when names are hidden.
func (w *WhatsApp) observePoll(device types.JID, info types.MessageInfo, id string, poll *domain.Poll, vote *domain.PollVote, addition string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if vote != nil {
		id = vote.PollID
	}
	if id == "" || device.IsEmpty() || info.Timestamp.IsZero() {
		return true
	}
	chat := w.pollJID(ctx, info.Chat)
	if !w.recordTextHistory {
		return !w.publicPoll(device, chat, id, poll) && vote != nil
	}
	sender := info.Sender
	if info.IsFromMe {
		sender = device
	}
	// Pseudonym scoped to this poll. This is not anonymity on WhatsApp.
	who := sha256.Sum256([]byte(id + "\x00" + w.pollJID(ctx, sender)))
	key := sha256.Sum256([]byte(device.String() + "\x00" + chat + "\x00" + id))
	// Serialize checking the parent and buffering with creation and replay.
	w.pollMu.Lock()
	defer w.pollMu.Unlock()
	now := time.Now().UnixMilli()
	var err error
	hidden := false
	switch {
	case vote != nil:
		if len(vote.OptionHashes) > 12 {
			return true
		}
		for _, hash := range vote.OptionHashes {
			if len(hash) != sha256.Size*2 {
				return true
			}
		}
		// Sender milliseconds disambiguate same-second events. Fall back to the
		// WhatsApp timestamp if the sender's clock differs by more than 30s.
		at, server := vote.TimestampMS, info.Timestamp.UnixMilli()
		if at <= 0 || at < server-30000 || at > server+30000 {
			at = server
		}
		choices, _ := json.Marshal(vote.OptionHashes)
		event := sha256.Sum256([]byte(info.ID))
		ballot := pollBallot{atMS: at, event: hex.EncodeToString(event[:]), choices: string(choices)}
		err = w.chatDB.QueryRowContext(ctx, `
			SELECT COALESCE(json_extract(body,'$.hide_participant_name'),0)
				OR json_extract(body,'$._visibility_unknown') IS NOT NULL
			FROM zylpher_polls WHERE device_jid = ? AND chat_jid = ? AND poll_id = ?
		`, device.String(), chat, id).Scan(&hidden)
		if errors.Is(err, sql.ErrNoRows) {
			w.waitForPoll(pollVoteKey{poll: key, voter: who}, ballot)
			return true
		}
		if err == nil {
			err = w.savePollVote(ctx, device.String(), chat, id, who, ballot)
		}
	case addition != "":
		_, err = w.chatDB.ExecContext(ctx, `
			UPDATE zylpher_polls SET body = json_insert(body, '$.options[#]', ?)
			WHERE device_jid = ? AND chat_jid = ? AND poll_id = ?
				AND (close_ms IS NULL OR close_ms > ?) AND json_extract(body,'$.allow_add_option') = 1
				AND json_array_length(body,'$.options') < 12
				AND NOT EXISTS (SELECT 1 FROM json_each(body,'$.options') WHERE value = ?)
		`, addition, device.String(), chat, id, now, addition)
	case poll != nil || id != info.ID:
		body, _ := json.Marshal(poll)
		if id == info.ID {
			_, err = w.chatDB.ExecContext(ctx, `
				INSERT INTO zylpher_polls(device_jid,chat_jid,poll_id,creator,body,created_ms,updated_ms)
				VALUES(?,?,?,?,?,?,?) ON CONFLICT DO NOTHING
			`, device.String(), chat, id, who[:], string(body), info.Timestamp.UnixMilli(), info.Timestamp.UnixMilli())
			for k, pending := range w.pendingPollVotes {
				if err != nil || k.poll != key {
					continue
				}
				if time.Now().Before(pending.expires) {
					err = w.savePollVote(ctx, device.String(), chat, id, k.voter, pending.pollBallot)
					if err != nil {
						break
					}
				}
				pending.timer.Stop()
				delete(w.pendingPollVotes, k)
			}
		} else {
			// The local cutoff freezes the result, not the privacy of new votes.
			// Keep uncertainty private to SQLite until a newer applicable edit.
			at := info.Timestamp.UnixMilli()
			_, err = w.chatDB.ExecContext(ctx, `
				UPDATE zylpher_polls SET body = CASE
					WHEN ? AND updated_ms < ? AND (close_ms IS NULL OR close_ms > ?) THEN ?
					ELSE json_set(body, '$._visibility_unknown', 1) END, updated_ms = ?
				WHERE device_jid = ? AND chat_jid = ? AND poll_id = ? AND creator = ?
					AND updated_ms <= ?
			`, poll != nil, at, now, string(body), at, device.String(), chat, id, who[:], at)
		}
	}
	if err != nil {
		slog.Warn("could not record WhatsApp poll update")
	}
	return hidden || (vote != nil && err != nil)
}

func (w *WhatsApp) pollTally(ctx context.Context, device, jid types.JID, id string, closeAt *int64) (domain.PollTally, error) {
	var tally domain.PollTally
	chat := w.pollJID(ctx, jid)
	w.pollMu.Lock()
	defer w.pollMu.Unlock()
	now := time.Now().UnixMilli()
	if closeAt != nil {
		_, err := w.chatDB.ExecContext(ctx, `
			UPDATE zylpher_polls SET close_ms = ?
			WHERE device_jid = ? AND chat_jid = ? AND poll_id = ?
				AND (close_ms IS NULL OR close_ms > ?)
		`, *closeAt, device.String(), chat, id, now)
		if err != nil {
			return tally, err
		}
	}
	rows, err := w.chatDB.QueryContext(ctx, `
		SELECT p.body, p.close_ms, v.choices FROM zylpher_polls p
		LEFT JOIN zylpher_poll_votes v USING(device_jid, chat_jid, poll_id)
		WHERE p.device_jid = ? AND p.chat_jid = ? AND p.poll_id = ?
	`, device.String(), chat, id)
	if err != nil {
		return tally, err
	}
	defer rows.Close()
	var hashes []string
	for rows.Next() {
		var body string
		var deadline sql.NullInt64
		var choices sql.NullString
		if err := rows.Scan(&body, &deadline, &choices); err != nil {
			return tally, err
		}
		if tally.PollID == "" {
			if err := json.Unmarshal([]byte(body), &tally.Poll); err != nil {
				return tally, err
			}
			tally.PollID = id
			tally.Counts = make([]int, len(tally.Options))
			if deadline.Valid {
				tally.CloseAt = new(time.UnixMilli(deadline.Int64).UTC())
				tally.Closed = deadline.Int64 <= now
			}
			for _, option := range tally.Options {
				hash := sha256.Sum256([]byte(option))
				hashes = append(hashes, hex.EncodeToString(hash[:]))
			}
		}
		if !choices.Valid {
			continue
		}
		var selected []string
		if err := json.Unmarshal([]byte(choices.String), &selected); err != nil {
			return tally, err
		}
		if tally.MaxSelections != 0 && len(selected) > int(tally.MaxSelections) {
			continue
		}
		counted := false
		for i, hash := range hashes {
			if slices.Contains(selected, hash) {
				tally.Counts[i]++
				counted = true
			}
		}
		if counted {
			tally.Voters++
		}
	}
	if err := rows.Err(); err != nil {
		return tally, err
	}
	if tally.PollID == "" {
		return tally, domain.ErrNotFound
	}
	return tally, nil
}
