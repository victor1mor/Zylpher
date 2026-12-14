package domain

import "time"

type StatusUpdate struct {
	ID        string    `json:"id"`
	From      string    `json:"from"`
	Kind      string    `json:"kind"`
	Timestamp time.Time `json:"timestamp"`
	ExpiresAt time.Time `json:"expires_at"`
	Text      string    `json:"text,omitempty"`
}

type StatusAudience struct {
	Mode        string `json:"mode"`
	ListedCount int    `json:"listed_count"`
}

type StatusAction struct {
	ID, From, Action, Text, Emoji string
}
