package domain

import "time"

type ChatChange struct {
	Chat    string `json:"chat"`
	Action  string `json:"action"`
	Enabled *bool  `json:"enabled"`
	ID      string `json:"id,omitempty"`
	Sender  string `json:"sender,omitempty"`
}

type Chat struct {
	Archived           bool      `json:"archived,omitempty"`
	Pinned             bool      `json:"pinned,omitempty"`
	Muted              bool      `json:"muted,omitempty"`
	UnreadAtSync       *uint32   `json:"unread_at_sync,omitempty"`
	MarkedUnreadAtSync bool      `json:"marked_unread_at_sync,omitempty"`
	JID                string    `json:"jid"`
	LastMessageAt      time.Time `json:"last_message_at"`
}

type TextHistoryPosition struct {
	Timestamp time.Time `json:"timestamp"`
	From      string    `json:"from"`
	ID        string    `json:"id"`
}

type TextHistoryPeriod struct {
	Search string `json:"search,omitempty"`
	FromMS *int64 `json:"from_ms,omitempty"`
	ToMS   *int64 `json:"to_ms,omitempty"`
}

type ReceivedText struct {
	TextHistoryPosition
	FromMe bool   `json:"from_me,omitempty"`
	Kind   string `json:"kind,omitempty"`
	Edited bool   `json:"edited,omitempty"`
	Text   string `json:"text"`
}
