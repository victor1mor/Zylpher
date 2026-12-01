package domain

// Group is a WhatsApp group the session participates in.
// Participants and phone numbers are deliberately left out.
type Group struct {
	JID  string `json:"jid"`
	Name string `json:"name"`
}
