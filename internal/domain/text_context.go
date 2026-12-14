package domain

import (
	"net/url"
	"slices"
	"strings"
)

type TextContext struct {
	ReplyTo    *QuotedText  `json:"reply_to,omitempty"`
	Forward    *TextForward `json:"forward,omitempty"`
	Link       *TextLink    `json:"link,omitempty"`
	Mentions   []string     `json:"mentions,omitempty"`
	MentionAll bool         `json:"mention_all,omitempty"`
}

type QuotedText struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Sender string `json:"sender,omitempty"`
}

type TextForward struct {
	Count uint32 `json:"count"`
}

type TextLink struct {
	URL         string `json:"url"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
}

func (link TextLink) MatchesText(text string) bool {
	parsed, err := url.Parse(link.URL)
	return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") &&
		parsed.Hostname() != "" && parsed.User == nil && slices.Contains(strings.Fields(text), link.URL)
}
