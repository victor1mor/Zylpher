package cloud

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
)

type incomingEvent struct {
	message *domain.ReceivedMessage
	file    *inboundFile
	event   domain.WebhookEvent
}

var businessUser = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,256}$`)

func cloudUser(phone, user string) string {
	if phone != "" && len(phone) <= 32 && graphID.MatchString(phone) {
		return phone
	}
	if businessUser.MatchString(user) {
		return user
	}
	return ""
}

func validCloudID(id string) bool {
	return len(id) > 6 && len(id) <= 512 && strings.HasPrefix(id, "wamid.") && !strings.ContainsAny(id, " \r\n\t")
}

func cloudTime(raw string) (time.Time, error) {
	sec, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || sec <= 0 || sec > 253402300799 {
		return time.Time{}, domain.ErrInvalidInput
	}
	return time.Unix(sec, 0).UTC(), nil
}

type inboundStatus struct {
	ID, Status, Timestamp string
	Recipient             string `json:"recipient_id"`
	User                  string `json:"recipient_user_id"`
	Errors                []struct{ Code int }
}

func (s inboundStatus) event(session string) (domain.WebhookEvent, error) {
	switch s.Status {
	case "sent", "delivered", "read", "failed", "played", "deleted":
	case "":
		return domain.WebhookEvent{}, domain.ErrInvalidInput
	default:
		return domain.WebhookEvent{}, nil
	}
	to := cloudUser(s.Recipient, s.User)
	at, err := cloudTime(s.Timestamp)
	if err != nil || !validCloudID(s.ID) || (to == "" && s.Status != "failed") {
		return domain.WebhookEvent{}, domain.ErrInvalidInput
	}
	payload := struct {
		domain.MessageResult
		Codes []int `json:"error_codes,omitempty"`
	}{MessageResult: domain.MessageResult{ID: s.ID, Session: session, Status: s.Status, To: to, Timestamp: at}}
	for _, issue := range s.Errors {
		if issue.Code > 0 {
			payload.Codes = append(payload.Codes, issue.Code)
		}
	}
	return domain.WebhookEvent{ID: s.ID + ":" + s.Status, Session: session, Event: "message.status", Timestamp: at.UnixMilli(), Payload: payload}, nil
}

func (h inbound) message(raw []byte) (incomingEvent, error) {
	var src struct {
		ID, Type, From, Timestamp string
		User                      string `json:"from_user_id"`
		Group                     string `json:"group_id"`
		Text                      struct{ Body string }
		Context                   struct{ ID, From string }
		Reaction                  *domain.ReceivedReaction
		Location                  *struct {
			Latitude, Longitude *float64
			Name, Address       string
		}
		Image, Video, Audio, Document, Sticker *inboundFile
	}
	if json.Unmarshal(raw, &src) != nil || src.Type == "" {
		return incomingEvent{}, domain.ErrInvalidInput
	}
	if src.Group != "" {
		return incomingEvent{}, nil
	}
	switch src.Type {
	case "text", "reaction", "location", "image", "video", "audio", "document", "sticker":
	default:
		return incomingEvent{}, nil
	}
	at, err := cloudTime(src.Timestamp)
	from := cloudUser(src.From, src.User)
	if err != nil || !validCloudID(src.ID) || from == "" {
		return incomingEvent{}, domain.ErrInvalidInput
	}
	m := &domain.ReceivedMessage{ID: src.ID, Session: h.sender.Name(), From: from, To: h.phone, Timestamp: at}
	item := incomingEvent{message: m}
	p, ok := domain.InspectJSON(raw)
	if !ok {
		return incomingEvent{}, domain.ErrInvalidInput
	}
	if p.Once || p.Temporary {
		m.ViewOnce, m.Disappearing = p.Once, p.Temporary
		return item, nil
	}
	if validCloudID(src.Context.ID) {
		m.Context = &domain.TextContext{ReplyTo: &domain.QuotedText{ID: src.Context.ID, Sender: cloudUser(src.Context.From, "")}}
	}
	switch src.Type {
	case "text":
		if src.Text.Body == "" {
			return incomingEvent{}, domain.ErrInvalidInput
		}
		m.Text = src.Text.Body
	case "reaction":
		if src.Reaction == nil || !validCloudID(src.Reaction.MessageID) {
			return incomingEvent{}, domain.ErrInvalidInput
		}
		m.Reaction = src.Reaction
	case "location":
		loc := src.Location
		if loc == nil || loc.Latitude == nil || loc.Longitude == nil || *loc.Latitude < -90 || *loc.Latitude > 90 || *loc.Longitude < -180 || *loc.Longitude > 180 {
			return incomingEvent{}, domain.ErrInvalidInput
		}
		m.Location = &domain.Location{Latitude: *loc.Latitude, Longitude: *loc.Longitude, Name: loc.Name, Address: loc.Address}
	default:
		file := map[string]*inboundFile{"image": src.Image, "video": src.Video, "audio": src.Audio, "document": src.Document, "sticker": src.Sticker}[src.Type]
		if file == nil || !graphID.MatchString(file.ID) || len(file.ID) > 64 || !file.prepare(domain.MediaKind(src.Type)) {
			return incomingEvent{}, domain.ErrInvalidInput
		}
		m.Text = file.Caption
		item.file = file
	}
	return item, nil
}

func (item incomingEvent) deliver(ctx context.Context, h inbound) error {
	if item.message != nil {
		item.event = domain.MessageReceivedEvent(*item.message)
	}
	// Status event IDs already include the state, so delivered and read are independent.
	key := sha256.Sum256([]byte(item.event.Session + "\x00" + h.phone + "\x00" + item.event.Event + "\x00" + item.event.ID))
	if item.file != nil {
		// Keep the existing media slot through the commit. A replay must see
		// the receipt before looking for (or recreating) the attachment.
		select {
		case h.slots <- struct{}{}:
			defer func() { <-h.slots }()
		default:
			return domain.ErrRemoteFailure
		}
		if seen, err := h.dispatcher.HasReceipt(ctx, key); err != nil || seen {
			return err
		}
		info, err := h.download(ctx, item.message.ID, item.file)
		switch {
		case errors.Is(err, domain.ErrTooLarge):
			item.message.MediaError = "too_large"
		case err != nil:
			return err
		default:
			item.message.Media = &info
		}
		item.event.Payload = *item.message
	}
	return h.dispatcher.DispatchOnce(ctx, key, item.event)
}
