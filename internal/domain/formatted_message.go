package domain

import "time"

type Location struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Name      string  `json:"name,omitempty"`
	Address   string  `json:"address,omitempty"`
}

type ContactCard struct {
	Name  string `json:"name"`
	VCard string `json:"vcard"`
}

type Poll struct {
	Question            string   `json:"question"`
	Options             []string `json:"options"`
	MaxSelections       uint32   `json:"max_selections"`
	EndTime             int64    `json:"end_time,omitempty"`
	HideParticipantName bool     `json:"hide_participant_name,omitempty"`
	AllowAddOption      bool     `json:"allow_add_option,omitempty"`
}

type PollTally struct {
	Poll
	PollID  string     `json:"poll_id"`
	Counts  []int      `json:"counts"`
	Voters  int        `json:"voters"`
	Closed  bool       `json:"closed"`
	CloseAt *time.Time `json:"close_at,omitempty"`
}

// PollVote is the voter's complete current selection, including withdrawal.
type PollVote struct {
	PollID       string   `json:"poll_id"`
	OptionHashes []string `json:"option_hashes"`
	TimestampMS  int64    `json:"timestamp_ms"`
}

type ReceivedReaction struct {
	MessageID string `json:"message_id"`
	Emoji     string `json:"emoji"`
}

type PollVoteRequest struct {
	PollID  string   `json:"poll_id"`
	Creator string   `json:"creator,omitempty"`
	Options []string `json:"options"`
}

// FormattedMessageRequest carries one of the supported formats.
type FormattedMessageRequest struct {
	To       string
	Location *Location
	Contacts []ContactCard
	Poll     *Poll
	Vote     *PollVoteRequest
}
