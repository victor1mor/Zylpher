package domain

import "time"

type GroupPermissions struct {
	OnlyAdminsCanEdit    bool  `json:"only_admins_can_edit"`
	OnlyAdminsCanSend    bool  `json:"only_admins_can_send"`
	OnlyAdminsCanAdd     *bool `json:"only_admins_can_add,omitempty"`
	JoinApprovalRequired bool  `json:"join_approval_required"`
}

type GroupJoinRequest struct {
	JID         string    `json:"jid"`
	RequestedAt time.Time `json:"requested_at"`
}
