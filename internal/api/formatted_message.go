package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
)

func (s *Server) handleSendLocation(w http.ResponseWriter, r *http.Request) {
	var request struct {
		To        string   `json:"to"`
		Latitude  *float64 `json:"latitude"`
		Longitude *float64 `json:"longitude"`
		Name      string   `json:"name"`
		Address   string   `json:"address"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.Latitude == nil || *request.Latitude < -90 || *request.Latitude > 90 ||
		request.Longitude == nil || *request.Longitude < -180 || *request.Longitude > 180 ||
		utf8.RuneCountInString(request.Name) > 255 || utf8.RuneCountInString(request.Address) > 512 {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	s.sendFormatted(w, r, domain.FormattedMessageRequest{To: request.To, Location: &domain.Location{
		Latitude: *request.Latitude, Longitude: *request.Longitude, Name: request.Name, Address: request.Address,
	}})
}

var vCardText = strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`)

type contactInput struct {
	Name  string `json:"name"`
	Phone string `json:"phone"`
}

func (s *Server) handleSendContact(w http.ResponseWriter, r *http.Request) {
	var request struct {
		To       string         `json:"to"`
		Name     *string        `json:"name"`
		Phone    *string        `json:"phone"`
		Contacts []contactInput `json:"contacts"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	inputs := request.Contacts
	if inputs == nil && request.Name != nil && request.Phone != nil {
		inputs = []contactInput{{Name: *request.Name, Phone: *request.Phone}}
	} else if len(inputs) == 0 || request.Name != nil || request.Phone != nil {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	cards := make([]domain.ContactCard, 0, len(inputs))
	for _, input := range inputs {
		card, ok := contactCard(input)
		if !ok {
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
		cards = append(cards, card)
	}
	s.sendFormatted(w, r, domain.FormattedMessageRequest{To: request.To, Contacts: cards})
}

func contactCard(input contactInput) (domain.ContactCard, bool) {
	name := strings.TrimSpace(input.Name)
	_, phone, err := engine.ParseDestination(input.Phone)
	if err != nil || strings.Contains(phone, "@") || name == "" ||
		utf8.RuneCountInString(name) > 255 || strings.ContainsFunc(name, unicode.IsControl) {
		return domain.ContactCard{}, false
	}
	escaped := vCardText.Replace(name)
	card := "BEGIN:VCARD\r\nVERSION:3.0\r\nN:" + escaped + ";;;;\r\nFN:" + escaped +
		"\r\nTEL;TYPE=CELL;waid=" + phone + ":+" + phone + "\r\nEND:VCARD\r\n"
	return domain.ContactCard{Name: name, VCard: card}, true
}

func (s *Server) handleSendPoll(w http.ResponseWriter, r *http.Request) {
	var request struct {
		To            string   `json:"to"`
		Question      string   `json:"question"`
		Options       []string `json:"options"`
		MaxSelections uint32   `json:"max_selections"`
	}
	if !decodeStrictJSON(w, r, &request) {
		return
	}
	request.Question = strings.TrimSpace(request.Question)
	for i, option := range request.Options {
		request.Options[i] = strings.TrimSpace(option)
	}
	if request.MaxSelections == 0 {
		request.MaxSelections = 1
	}
	if request.Question == "" || utf8.RuneCountInString(request.Question) > 255 || len(request.Options) < 2 ||
		request.MaxSelections > uint32(len(request.Options)) || !validPollOptions(request.Options) {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	s.sendFormatted(w, r, domain.FormattedMessageRequest{To: request.To, Poll: &domain.Poll{
		Question: request.Question, Options: request.Options, MaxSelections: request.MaxSelections,
	}})
}

func (s *Server) handlePollTally(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	chat, err := engine.ParseChatJID(r.PathValue("jid"))
	id := r.PathValue("id")
	if err != nil || !validMessageID(id) || r.URL.RawQuery != "" {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	var closeAt *int64
	if r.Method == http.MethodPost {
		var body *struct {
			CloseAt json.RawMessage `json:"close_at"`
		}
		if !decodeStrictJSON(w, r, &body) {
			return
		}
		if body == nil {
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
		closeAt = new(time.Now().UnixMilli())
		if body.CloseAt != nil {
			var value string
			if json.Unmarshal(body.CloseAt, &value) != nil {
				writeDomainError(w, domain.ErrInvalidInput)
				return
			}
			closeAt, err = parseHistoryBound([]string{value})
			if err != nil || *closeAt <= time.Now().UnixMilli() {
				writeDomainError(w, domain.ErrInvalidInput)
				return
			}
		}
	}
	session, err := s.sessions.Get(r.Context(), r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if session.Status != domain.SessionWorking {
		writeDomainError(w, domain.ErrSessionNotWorking)
		return
	}
	result, err := s.engine.PollTally(r.Context(), session, chat.String(), id, closeAt)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleSendPollVote(w http.ResponseWriter, r *http.Request) {
	var request struct {
		To string `json:"to"`
		domain.PollVoteRequest
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	if !validMessageID(request.PollID) || request.Options == nil || !validPollOptions(request.Options) {
		writeDomainError(w, domain.ErrInvalidInput)
		return
	}
	if request.Creator != "" {
		creator, err := engine.ParseIndividualChat(request.Creator)
		if err != nil {
			writeDomainError(w, domain.ErrInvalidInput)
			return
		}
		request.Creator = creator.String()
	}
	s.sendFormatted(w, r, domain.FormattedMessageRequest{To: request.To, Vote: &request.PollVoteRequest})
}

func validPollOptions(options []string) bool {
	if len(options) > 12 {
		return false
	}
	seen := make(map[string]struct{}, len(options))
	for _, option := range options {
		if _, exists := seen[option]; exists || strings.TrimSpace(option) == "" || utf8.RuneCountInString(option) > 100 {
			return false
		}
		seen[option] = struct{}{}
	}
	return true
}

func (s *Server) sendFormatted(w http.ResponseWriter, r *http.Request, request domain.FormattedMessageRequest) {
	_, to, err := engine.ParseDestination(request.To)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	request.To = to
	session, err := s.sessions.Get(r.Context(), r.PathValue("name"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	release, err := s.sessions.BeginSend(session)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	defer release()
	result, err := s.engine.SendFormatted(r.Context(), session, request)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	s.dispatchWebhook(r, domain.WebhookEvent{
		ID: result.ID, Event: "message.sent", Session: session.Name,
		Timestamp: result.Timestamp.UnixMilli(), Payload: result,
	})
	writeJSON(w, http.StatusOK, result)
}
