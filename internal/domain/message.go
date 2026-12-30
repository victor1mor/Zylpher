package domain

import "time"

type TextMessageRequest struct {
	Owner   string       `json:"-"` // Required only by the verified reply route.
	To      string       `json:"to"`
	Text    string       `json:"text"`
	Context *TextContext `json:"context,omitempty"`
}

type ReactionRequest struct {
	ID     string
	Chat   string
	Emoji  string
	Sender string
}

type MessageResult struct {
	ID         string    `json:"id"`
	Session    string    `json:"session"`
	To         string    `json:"to"`
	Status     string    `json:"status"`
	Timestamp  time.Time `json:"timestamp"`
	HDParentID string    `json:"hd_parent_id,omitempty"`
}

type ReceivedMessage struct {
	ID           string     `json:"id"`
	Session      string     `json:"session"`
	From         string     `json:"from"`
	To           string     `json:"to"`
	GroupJID     string     `json:"group_jid,omitempty"`
	Disappearing bool       `json:"disappearing,omitempty"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	Text         string     `json:"text"`
	Timestamp    time.Time  `json:"timestamp"`
	// Media is set when the message carries an attachment. Text then holds the caption, if any.
	// The bytes stay in the local media store until the consumer fetches and deletes them.
	Media *ReceivedMedia `json:"media,omitempty"`
	// MediaError says why an attachment was not stored ("too_large", "download_failed",
	// "no_store"). The message is still delivered so the consumer can answer.
	MediaError  string               `json:"media_error,omitempty"`
	Location    *Location            `json:"location,omitempty"`
	Contacts    []ContactCard        `json:"contacts,omitempty"`
	Poll        *Poll                `json:"poll,omitempty"`
	PollVote    *PollVote            `json:"poll_vote,omitempty"`
	Reaction    *ReceivedReaction    `json:"reaction,omitempty"`
	Context     *TextContext         `json:"context,omitempty"`
	VideoNote   *ReceivedVideoNote   `json:"video_note,omitempty"`
	ViewOnce    bool                 `json:"view_once,omitempty"`
	Album       *ReceivedAlbum       `json:"album,omitempty"`
	StickerPack *ReceivedStickerPack `json:"sticker_pack,omitempty"`
}

type ReceivedStickerPack struct {
	ID        string                `json:"id"`
	Name      string                `json:"name"`
	Publisher string                `json:"publisher,omitempty"`
	Stickers  []ReceivedPackSticker `json:"stickers"`
}

type ReceivedPackSticker struct {
	FileName string   `json:"file_name"`
	Animated bool     `json:"animated,omitempty"`
	Emojis   []string `json:"emojis,omitempty"`
	Label    string   `json:"label,omitempty"`
}

type ReceivedVideoNote struct {
	DurationSeconds uint32 `json:"duration_seconds"`
}

// MediaKind is the attachment family. Each one maps to one WhatsApp message type.
type MediaKind string

const (
	MediaImage       MediaKind = "image"
	MediaAudio       MediaKind = "audio"
	MediaVideo       MediaKind = "video"
	MediaDocument    MediaKind = "document"
	MediaSticker     MediaKind = "sticker"
	MediaStickerPack MediaKind = "sticker_pack"
)

func (k MediaKind) Valid() bool {
	switch k {
	case MediaImage, MediaAudio, MediaVideo, MediaDocument, MediaSticker, MediaStickerPack:
		return true
	}
	return false
}

// ReceivedMedia describes a stored attachment. Fetch it with GET /sessions/{name}/media/{id}.
type ReceivedMedia struct {
	ID              string    `json:"id"`
	Kind            MediaKind `json:"kind"`
	MimeType        string    `json:"mime_type"`
	Size            int64     `json:"size"`
	SHA256          string    `json:"sha256"`
	Voice           bool      `json:"voice,omitempty"`
	Animated        bool      `json:"animated,omitempty"`
	GIF             bool      `json:"gif,omitempty"`
	FileName        string    `json:"file_name,omitempty"`
	Width           uint32    `json:"width,omitempty"`
	Height          uint32    `json:"height,omitempty"`
	DurationSeconds uint32    `json:"duration_seconds,omitempty"`
	HDParentID      string    `json:"hd_parent_id,omitempty"`
}

const MaxAlbumItems = 10

type ReceivedAlbum struct {
	ID             string `json:"id"`
	ExpectedImages uint32 `json:"expected_images,omitempty"`
	ExpectedVideos uint32 `json:"expected_videos,omitempty"`
	Index          *int32 `json:"index,omitempty"`
}

type AlbumResult struct {
	AlbumID string          `json:"album_id"`
	Status  string          `json:"status"`
	Items   []MessageResult `json:"items"`
}

// MediaMessageRequest is an outgoing attachment. Voice sends audio as a voice note (OGG/Opus).
type MediaMessageRequest struct {
	To               string
	Kind             MediaKind
	MimeType         string
	Caption          string
	FileName         string
	Voice            bool
	ViewOnce         bool
	SDPreview        []byte
	HDVideoSeconds   uint32 // Only the fixed 1280x720 HD and 640x360 SD video pair.
	Animated         bool
	GIF              bool
	VideoNoteSeconds uint32
	PackName         string
	PackStickers     []ReceivedPackSticker
	Data             []byte
}
