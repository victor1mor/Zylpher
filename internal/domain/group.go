package domain

// Group identifies a WhatsApp group the session participates in.
type Group struct {
	JID  string `json:"jid"`
	Name string `json:"name"`
}

type GroupParticipant struct {
	JID          string `json:"jid"`
	IsAdmin      bool   `json:"is_admin"`
	IsSuperAdmin bool   `json:"is_super_admin"`
}

type GroupAdminRequest struct {
	IsAdmin *bool `json:"is_admin"`
}

type CreateGroupRequest struct {
	Name        string `json:"name"`
	Participant string `json:"participant"`
}

type CreatedGroup struct {
	Group
	ParticipantAdded *bool `json:"participant_added,omitempty"`
}
