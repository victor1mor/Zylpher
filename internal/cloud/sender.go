package cloud

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/victor1mor/Zylpher/internal/config"
	"github.com/victor1mor/Zylpher/internal/domain"
)

var (
	sessionName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
	version     = regexp.MustCompile(`^v[0-9]+\.[0-9]+$`)
	graphID     = regexp.MustCompile(`^[0-9]+$`)
	recipient   = regexp.MustCompile(`^[1-9][0-9]{7,14}$`)
)

type Sender struct {
	name        string
	url         string
	accessToken string
	http        *http.Client
}

// New returns nil when the optional channel is disabled.
func New(cfg config.Cloud, transport http.RoundTripper) (*Sender, error) {
	if cfg == (config.Cloud{}) {
		return nil, nil
	}
	if !sessionName.MatchString(cfg.Session) || !version.MatchString(cfg.GraphVersion) ||
		!graphID.MatchString(cfg.PhoneNumberID) || cfg.AccessToken == "" ||
		strings.ContainsAny(cfg.AccessToken, " \t\r\n") {
		return nil, errors.New("invalid Cloud setup: check ZYLPHER_CLOUD_SESSION, ZYLPHER_CLOUD_GRAPH_VERSION, ZYLPHER_CLOUD_PHONE_NUMBER_ID and ZYLPHER_CLOUD_ACCESS_TOKEN")
	}
	return &Sender{
		name:        cfg.Session,
		url:         "https://graph.facebook.com/" + cfg.GraphVersion + "/" + cfg.PhoneNumberID + "/messages",
		accessToken: cfg.AccessToken,
		http: &http.Client{
			Transport: transport,
			Timeout:   15 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func (s *Sender) Name() string { return s.name }

func (s *Sender) SendHelloWorld(ctx context.Context, to string) (string, error) {
	return s.SendTemplate(ctx, to, "hello_world", "en_US", nil)
}

var templateName = regexp.MustCompile("^[a-z0-9_]{1,512}$")
var languageCode = regexp.MustCompile("^[a-z]{2,3}(_[A-Z]{2})?$")

func (s *Sender) SendTemplate(ctx context.Context, to, name, language string, parameters []string) (string, error) {
	if !templateName.MatchString(name) || !languageCode.MatchString(language) || len(parameters) > 100 {
		return "", domain.ErrInvalidInput
	}
	template := map[string]any{"name": name, "language": map[string]string{"code": language}}
	if len(parameters) > 0 {
		values := make([]map[string]string, len(parameters))
		for i, v := range parameters {
			if strings.TrimSpace(v) == "" || strings.ContainsAny(v, "\r\n\t") || !utf8.ValidString(v) || utf8.RuneCountInString(v) > 1024 {
				return "", domain.ErrInvalidInput
			}
			values[i] = map[string]string{"type": "text", "text": v}
		}
		template["components"] = []map[string]any{{"type": "body", "parameters": values}}
	}
	return s.send(ctx, to, map[string]any{"type": "template", "template": template})
}

func (s *Sender) SendText(ctx context.Context, to, text string) (string, error) {
	if strings.TrimSpace(text) == "" || !utf8.ValidString(text) || utf8.RuneCountInString(text) > 4096 {
		return "", domain.ErrInvalidInput
	}
	return s.send(ctx, to, map[string]any{
		"recipient_type": "individual",
		"type":           "text",
		"text":           map[string]string{"body": text},
	})
}

// SendImageByID references an image already uploaded to the Cloud API.
func (s *Sender) SendImageByID(ctx context.Context, to, mediaID, caption string) (string, error) {
	if !graphID.MatchString(mediaID) || !utf8.ValidString(caption) || utf8.RuneCountInString(caption) > 1024 {
		return "", domain.ErrInvalidInput
	}
	image := map[string]string{"id": mediaID}
	if caption != "" {
		image["caption"] = caption
	}
	return s.send(ctx, to, map[string]any{
		"recipient_type": "individual",
		"type":           "image",
		"image":          image,
	})
}

func (s *Sender) send(ctx context.Context, to string, payload map[string]any) (string, error) {
	to = strings.TrimPrefix(strings.TrimSpace(to), "+")
	if !recipient.MatchString(to) {
		return "", domain.ErrInvalidInput
	}
	payload["messaging_product"] = "whatsapp"
	payload["to"] = to
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	raw, err := s.graph(req)
	if err != nil {
		return "", err
	}
	var result struct {
		Messages []struct {
			ID string
		}
	}
	if json.Unmarshal(raw, &result) != nil || len(result.Messages) != 1 {
		return "", domain.ErrRemoteFailure
	}
	id := result.Messages[0].ID
	if !strings.HasPrefix(id, "wamid.") || len(id) == len("wamid.") {
		return "", domain.ErrRemoteFailure
	}
	return id, nil
}

func (s *Sender) graph(req *http.Request) ([]byte, error) {
	req.Header.Set("Authorization", "Bearer "+s.accessToken)
	res, err := s.http.Do(req)
	if err != nil {
		if os.IsTimeout(err) || errors.Is(err, context.DeadlineExceeded) {
			return nil, domain.ErrSendTimedOut
		}
		return nil, domain.ErrRemoteFailure
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, domain.ErrRemoteFailure
	}
	const maxResponseSize = 64 << 10
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxResponseSize+1))
	if os.IsTimeout(err) || errors.Is(err, context.DeadlineExceeded) {
		return nil, domain.ErrSendTimedOut
	}
	if err != nil || len(raw) > maxResponseSize {
		return nil, domain.ErrRemoteFailure
	}
	return raw, nil
}
