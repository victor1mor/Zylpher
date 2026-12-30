package domain

type ContactDetails struct {
	JID          string `json:"jid"`
	PhoneJID     string `json:"phone_jid,omitempty"`
	LID          string `json:"lid,omitempty"`
	FirstName    string `json:"first_name,omitempty"`
	FullName     string `json:"full_name,omitempty"`
	PushName     string `json:"push_name,omitempty"`
	BusinessName string `json:"business_name,omitempty"`
}

type ContactProfile struct {
	JID          string `json:"jid"`
	PushName     string `json:"push_name,omitempty"`
	VerifiedName string `json:"verified_name,omitempty"`
	About        string `json:"about,omitempty"`
	PictureID    string `json:"picture_id,omitempty"`
}

type ContactAvatar struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

type ContactPrivacy struct {
	GroupAdd     string `json:"group_add,omitempty"`
	LastSeen     string `json:"last_seen,omitempty"`
	Status       string `json:"status,omitempty"`
	Profile      string `json:"profile,omitempty"`
	ReadReceipts string `json:"read_receipts,omitempty"`
	CallAdd      string `json:"call_add,omitempty"`
	Online       string `json:"online,omitempty"`
	Messages     string `json:"messages,omitempty"`
	Defense      string `json:"defense,omitempty"`
	Stickers     string `json:"stickers,omitempty"`
}
