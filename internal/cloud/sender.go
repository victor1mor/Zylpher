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

	"github.com/victor1mor/Zylpher/internal/config"
	"github.com/victor1mor/Zylpher/internal/domain"
)

var (
	sessionName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
	version     = regexp.MustCompile(`^v[0-9]+\.[0-9]+$`)
	phoneID     = regexp.MustCompile(`^[0-9]+$`)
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
		!phoneID.MatchString(cfg.PhoneNumberID) || cfg.AccessToken == "" ||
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
	// ponytail: the test channel sends the single Meta template without parameters.
	body, err := json.Marshal(map[string]any{
		"messaging_product": "whatsapp",
		"to":                to,
		"type":              "template",
		"template": map[string]any{
			"name":     "hello_world",
			"language": map[string]string{"code": "en_US"},
		},
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+s.accessToken)
	req.Header.Set("Content-Type", "application/json")
	res, err := s.http.Do(req)
	if err != nil {
		if os.IsTimeout(err) || errors.Is(err, context.DeadlineExceeded) {
			return "", domain.ErrSendTimedOut
		}
		return "", domain.ErrRemoteFailure
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", domain.ErrRemoteFailure
	}
	const maxResponseSize = 64 << 10
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxResponseSize+1))
	if os.IsTimeout(err) || errors.Is(err, context.DeadlineExceeded) {
		return "", domain.ErrSendTimedOut
	}
	var result struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	if err != nil || len(raw) > maxResponseSize || json.Unmarshal(raw, &result) != nil || len(result.Messages) != 1 {
		return "", domain.ErrRemoteFailure
	}
	id := result.Messages[0].ID
	if !strings.HasPrefix(id, "wamid.") || len(id) == len("wamid.") {
		return "", domain.ErrRemoteFailure
	}
	return id, nil
}
