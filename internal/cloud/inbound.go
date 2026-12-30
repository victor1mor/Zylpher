package cloud

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/victor1mor/Zylpher/internal/domain"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/victor1mor/Zylpher/internal/config"
	"github.com/victor1mor/Zylpher/internal/media"
	"github.com/victor1mor/Zylpher/internal/webhook"
)

const webhookLimit = 3 << 20

type inbound struct {
	sender       *Sender
	dispatcher   *webhook.Dispatcher
	store        *media.Store
	phone, graph string
	slots        chan struct{}
}

// WithWebhook exempts only the literal Meta callback path from next's API key.
// Requests on that path have their own authentication, even on loopback.
func WithWebhook(next http.Handler, sender *Sender, dispatcher *webhook.Dispatcher, store *media.Store, cfg config.Cloud, getenv func(string) string) (http.Handler, error) {
	secret, verify := getenv("ZYLPHER_CLOUD_APP_SECRET"), getenv("ZYLPHER_CLOUD_VERIFY_TOKEN")
	if secret == "" && verify == "" {
		return next, nil
	}
	graph := "https://graph.facebook.com/" + cfg.GraphVersion + "/"
	if strings.TrimSpace(secret) == "" || strings.TrimSpace(verify) == "" || secret == verify || verify == cfg.AccessToken || secret == cfg.AccessToken ||
		sender == nil || sender.Name() != cfg.Session || sender.url != graph+cfg.PhoneNumberID+"/messages" ||
		sender.accessToken != cfg.AccessToken || !dispatcher.Enabled() {
		return nil, errors.New("Cloud webhook requires a matching Cloud session, an active event destination and separate app secret and verify token")
	}
	// ponytail: serialize downloads for the single Cloud session to avoid
	// concurrent replacement on replay. Use per-ID locking for higher throughput.
	h := inbound{sender: sender, dispatcher: dispatcher, store: store, phone: cfg.PhoneNumberID, graph: graph, slots: make(chan struct{}, 1)}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/cloud/webhook" {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		switch r.Method {
		case http.MethodGet:
			q, err := url.ParseQuery(r.URL.RawQuery)
			challenge := q.Get("hub.challenge")
			if err != nil || len(q["hub.mode"]) != 1 || q.Get("hub.mode") != "subscribe" ||
				len(q["hub.verify_token"]) != 1 || !hmac.Equal([]byte(verify), []byte(q.Get("hub.verify_token"))) ||
				len(q["hub.challenge"]) != 1 || challenge == "" || len(challenge) > 256 {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = io.WriteString(w, challenge)
		case http.MethodPost:
			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, webhookLimit))
			if err != nil {
				var large *http.MaxBytesError
				if errors.As(err, &large) {
					w.WriteHeader(http.StatusRequestEntityTooLarge)
				} else {
					w.WriteHeader(http.StatusBadRequest)
				}
				return
			}
			signature, ok := strings.CutPrefix(r.Header.Get("X-Hub-Signature-256"), "sha256=")
			given, err := hex.DecodeString(signature)
			mac := hmac.New(sha256.New, []byte(secret))
			mac.Write(body)
			if len(r.Header.Values("X-Hub-Signature-256")) != 1 || !ok || err != nil || !hmac.Equal(given, mac.Sum(nil)) {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(h.receive(r, body))
		default:
			w.Header().Set("Allow", "GET, POST")
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}), nil
}

func (h inbound) receive(r *http.Request, body []byte) int {
	var data struct {
		Object string
		Entry  []struct {
			Changes []struct {
				Field string
				Value struct {
					Product  string `json:"messaging_product"`
					Metadata struct {
						Phone string `json:"phone_number_id"`
					}
					Messages []json.RawMessage
					Statuses []inboundStatus
				}
			}
		}
	}
	if _, valid := domain.InspectJSON(body); !valid || json.Unmarshal(body, &data) != nil || data.Object != "whatsapp_business_account" || len(data.Entry) == 0 {
		return http.StatusBadRequest
	}
	// Validate the complete batch before downloading or dispatching anything.
	var batch []incomingEvent
	var count int
	for _, entry := range data.Entry {
		if len(entry.Changes) == 0 {
			return http.StatusBadRequest
		}
		for _, change := range entry.Changes {
			if change.Field != "messages" {
				continue
			}
			v := change.Value
			if v.Product != "whatsapp" || v.Metadata.Phone == "" {
				return http.StatusBadRequest
			}
			if v.Metadata.Phone != h.phone {
				return http.StatusForbidden
			}
			count += len(v.Messages) + len(v.Statuses)
			if count > 1000 {
				return http.StatusRequestEntityTooLarge
			}
			for _, raw := range v.Messages {
				item, err := h.message(raw)
				if err != nil {
					return http.StatusBadRequest
				}
				if item.message != nil {
					batch = append(batch, item)
				}
			}
			for _, status := range v.Statuses {
				event, err := status.event(h.sender.Name())
				if err != nil {
					return http.StatusBadRequest
				}
				if event.Event != "" {
					batch = append(batch, incomingEvent{event: event})
				}
			}
		}
	}
	for _, item := range batch {
		if err := item.deliver(r.Context(), h); err != nil {
			return http.StatusServiceUnavailable
		}
	}
	return http.StatusOK
}
