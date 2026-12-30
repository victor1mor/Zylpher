package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/media"
)

// ponytail: one private conversation per receiver. A second route needs
// its own database or an explicit routing policy before any fan-out.
type integration struct {
	provider, base, token        string
	session, from, to            string
	since                        time.Time
	account, conversation, agent int
	model, transcriber           string
	autoReply                    bool
	zylpherPort                  uint16
	apiKey                       string
}

var (
	privateAddress = regexp.MustCompile(`^[0-9]{1,32}(:[0-9]{1,5})?@(s\.whatsapp\.net|lid)$`)
	providerID     = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,256}$`)
	errConfig      = errors.New("invalid ZYLPHER_INTEGRATION configuration")
)

// WhatsApp can include a device in the signed sender. The text API returns
// the conversation address. Keep the owner untouched for the device check.
func conversationAddress(jid string) string {
	user, server, _ := strings.Cut(jid, "@")
	account, _, _ := strings.Cut(user, ":")
	return account + "@" + server
}

func validProviderURL(base string) bool {
	u, err := url.Parse(base)
	return err == nil && u.Hostname() != "" && u.User == nil && u.Path == "" && !strings.ContainsAny(base, "?#") &&
		(u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"))
}

func loadIntegration(getenv func(string) string) (*integration, error) {
	provider := getenv("ZYLPHER_INTEGRATION")
	if provider == "" {
		return nil, nil
	}
	get := func(name string) string { return getenv("ZYLPHER_INTEGRATION_" + name) }
	c := &integration{
		provider: provider, base: strings.TrimSuffix(get("URL"), "/"), token: get("TOKEN"),
		session: get("SESSION"), from: get("PEER"), to: get("OWNER"),
	}
	if provider == "whisper" {
		if c.base != "" || c.token != "" || !validWhisperModel(get("TRANSCRIPTION_MODEL")) {
			return nil, errConfig
		}
		// Local jobs never construct a provider URL or use a provider token.
	} else if !validProviderURL(c.base) || (provider != "typebot" && strings.TrimSpace(c.token) == "") || strings.ContainsAny(c.token, "\r\n") {
		return nil, errConfig
	}
	var err error
	if !media.ValidID(c.session) || len(c.session) > 64 || conversationAddress(c.from) == conversationAddress(c.to) ||
		!privateAddress.MatchString(c.from) || !privateAddress.MatchString(c.to) {
		return nil, errConfig
	}
	c.since, err = time.Parse(time.RFC3339, get("SINCE"))
	if err != nil || c.since.IsZero() {
		return nil, errConfig
	}
	switch get("REPLY") {
	case "true":
		c.autoReply = true
	case "", "false":
	default:
		return nil, errConfig
	}
	switch provider {
	case "chatwoot":
		c.account, err = strconv.Atoi(get("ACCOUNT"))
		if err != nil {
			return nil, errConfig
		}
		c.conversation, err = strconv.Atoi(get("CONVERSATION"))
		if err != nil {
			return nil, errConfig
		}
		if c.autoReply {
			c.agent, err = strconv.Atoi(get("AGENT"))
		}
		if err != nil || c.account <= 0 || c.conversation <= 0 || c.autoReply && c.agent <= 0 {
			return nil, errConfig
		}
	case "typebot":
		c.model = get("TYPEBOT_ID")
		if !providerID.MatchString(c.model) {
			return nil, errConfig
		}
	case "dify":
	case "whisper":
		c.transcriber = get("TRANSCRIPTION_MODEL")
	case "openai":
		c.model = get("MODEL")
		c.transcriber = get("TRANSCRIPTION_MODEL")
		if strings.TrimSpace(c.model) == "" && strings.TrimSpace(c.transcriber) == "" {
			return nil, errConfig
		}
	default:
		return nil, errConfig
	}
	if c.autoReply || c.transcriber != "" {
		c.apiKey = getenv("ZYLPHER_API_KEY")
		c.zylpherPort = 7360
		if raw := get("PORT"); raw != "" {
			port, err := strconv.ParseUint(raw, 10, 16)
			if err != nil || port == 0 {
				return nil, errConfig
			}
			c.zylpherPort = uint16(port)
		}
		if strings.TrimSpace(c.apiKey) == "" || strings.ContainsAny(c.apiKey, "\r\n") {
			return nil, errConfig
		}
	}
	return c, nil
}

// Exclude rotating credentials, bind pending work to all routing decisions.
func (c integration) route() string {
	id, _ := json.Marshal([]any{c.provider, c.base, c.session, c.from, c.to, c.since.UTC(), c.account, c.conversation, c.agent, c.model, c.transcriber, c.autoReply, c.zylpherPort})
	return fmt.Sprintf("%x", sha256.Sum256(id))
}

func (c integration) match(body []byte) (string, domain.ReceivedMessage) {
	var m domain.ReceivedMessage
	event := domain.WebhookEvent{Payload: &m}
	if json.Unmarshal(body, &event) != nil || strings.TrimSpace(m.ID) == "" ||
		m.Timestamp.Before(c.since) || m.Timestamp.After(time.Now()) ||
		c.session == "" || conversationAddress(c.from) == conversationAddress(c.to) || !privateAddress.MatchString(c.from) || !privateAddress.MatchString(c.to) || c.since.IsZero() {
		return "", m
	}
	want := domain.ReceivedMessage{ID: m.ID, Session: c.session, From: c.from, To: c.to, Text: m.Text, Timestamp: m.Timestamp}
	if m.Media != nil {
		if c.transcriber == "" || m.Text != "" || audioExtension(m) == "" {
			return "", m
		}
		want.Media = m.Media
	} else if strings.TrimSpace(m.Text) == "" || c.provider == "whisper" || c.provider == "openai" && c.model == "" {
		return "", m
	}
	// Compare exact dispatcher bytes. Any extra protected/group metadata,
	// duplicate keys, alternate participant, or non-inbound event fails closed.
	canonical, err := json.Marshal(domain.MessageReceivedEvent(want))
	if err != nil || !bytes.Equal(body, canonical) {
		return "", m
	}
	identity, _ := json.Marshal([4]string{c.session, c.from, c.to, m.ID})
	return fmt.Sprintf("zylpher:%x", sha256.Sum256(identity)), m
}

func (c integration) selected(ctx context.Context, db *sql.DB, digest [sha256.Size]byte) (string, domain.ReceivedMessage, error) {
	var body []byte
	if err := db.QueryRowContext(ctx, `SELECT body FROM events WHERE digest = ? AND received_at >= ?`,
		digest[:], c.since.UTC().Format(time.DateTime)).Scan(&body); err != nil {
		return "", domain.ReceivedMessage{}, err
	}
	source, m := c.match(body)
	if source == "" || sha256.Sum256(body) != digest {
		return "", m, errors.New("event outside configured route")
	}
	return source, m, nil
}
