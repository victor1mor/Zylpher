package domain

import "errors"

var (
	ErrPrecondition             = errors.New("session version changed")
	ErrInvalidInput             = errors.New("invalid input")
	ErrNotFound                 = errors.New("not found")
	ErrConflict                 = errors.New("conflict")
	ErrSessionNotWorking        = errors.New("session not working")
	ErrHistoryDisabled          = errors.New("text history is disabled")
	ErrSendTimedOut             = errors.New("message send timed out")
	ErrRemoteFailure            = errors.New("remote message delivery failed")
	ErrRecipientNotOnWhatsApp   = errors.New("recipient is not on WhatsApp")
	ErrLogoutFailed             = errors.New("WhatsApp logout failed")
	ErrTooLarge                 = errors.New("media too large")
	ErrGroupNotFound            = errors.New("group not found or session is not a participant")
	ErrGroupAdminForbidden      = errors.New("session cannot change group administrators")
	ErrGroupParticipantNotFound = errors.New("group participant not found")
	ErrGroupInviteForbidden     = errors.New("session cannot read the group invite link")
)

type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}
