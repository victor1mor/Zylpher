package domain

// Contact is an individual identifier known to the session.
type Contact struct {
	JID  string `json:"jid"`
	Name string `json:"name,omitempty"`
}
