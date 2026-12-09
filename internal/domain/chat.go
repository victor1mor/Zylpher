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

type ReceivedText struct {
	TextHistoryPosition
	Text string `json:"text"`
}
