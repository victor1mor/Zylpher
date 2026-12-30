package domain

import "time"

type Channel struct {
	JID         string `json:"jid"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Subscribers int    `json:"subscribers"`
	Verified    bool   `json:"verified"`
	State       string `json:"state"`
	Role        string `json:"role,omitempty"`
	Mute        string `json:"mute,omitempty"`
}

type ChannelMessage struct {
	ID        string                 `json:"id,omitempty"`
	ServerID  int                    `json:"server_id"`
	Type      string                 `json:"type,omitempty"`
	Timestamp time.Time              `json:"timestamp"`
	Text      string                 `json:"text,omitempty"`
	MediaKind MediaKind              `json:"media_kind,omitempty"`
	Caption   string                 `json:"caption,omitempty"`
	Views     int                    `json:"views"`
	Forwards  int                    `json:"forwards"`
	Reactions []ChannelReactionCount `json:"reactions"`
}

type ChannelReactionCount struct {
	Emoji string `json:"emoji"`
	Count int    `json:"count"`
}

type ChannelPost struct {
	ID       string `json:"id"`
	ServerID int    `json:"server_id,omitempty"`
}

type Community struct {
	Group
	AdminConfirmed bool             `json:"admin_confirmed"`
	Description    string           `json:"description"`
	Subgroups      []CommunityGroup `json:"subgroups"`
}

type CommunityGroup struct {
	Group
	Announcements bool `json:"announcements"`
}
