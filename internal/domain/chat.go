package domain

import "time"

type Chat struct {
	JID           string    `json:"jid"`
	LastMessageAt time.Time `json:"last_message_at"`
}

type TextHistoryPosition struct {
	Timestamp time.Time `json:"timestamp"`
	From      string    `json:"from"`
	ID        string    `json:"id"`
}

type TextHistoryPeriod struct {
	FromMS *int64 `json:"from_ms,omitempty"`
	ToMS   *int64 `json:"to_ms,omitempty"`
}

type ReceivedText struct {
	TextHistoryPosition
	Text string `json:"text"`
}
