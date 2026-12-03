package domain

import "time"

type Chat struct {
	JID           string    `json:"jid"`
	LastMessageAt time.Time `json:"last_message_at"`
}
