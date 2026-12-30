package domain

// Group identifies a WhatsApp group the session participates in.
type Group struct {
	JID  string `json:"jid"`
	Name string `json:"name"`
}

type GroupDetails struct {
	Group
	Description         string `json:"description,omitempty"`
	ParticipantCount    int    `json:"participant_count,omitempty"`
	OnlyAdminsCanSend   bool   `json:"only_admins_can_send"`
	DisappearingSeconds uint32 `json:"disappearing_seconds"`
}

type GroupParticipant struct {
	JID          string `json:"jid"`
	IsAdmin      bool   `json:"is_admin"`
	IsSuperAdmin bool   `json:"is_super_admin"`
}

type GroupInvite struct {
	Link string `json:"link"`
}

type GroupAdminRequest struct {
	IsAdmin *bool `json:"is_admin"`
}

type GroupParticipantRequest struct {
	JID string `json:"jid"`
}

type GroupParticipantAddResult struct {
	Status string `json:"status"`
}

const (
	GroupParticipantAdded          = "added"
	GroupParticipantInviteRequired = "invite_required"
)

type CreateGroupRequest struct {
	HistorySharing string `json:"history_sharing,omitempty"`
	Name           string `json:"name"`
	Participant    string `json:"participant"`
}

type CreatedGroup struct {
	Group
	ParticipantAdded *bool `json:"participant_added,omitempty"`
}
