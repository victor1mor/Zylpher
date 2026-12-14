package api

import (
	"math"
	"slices"
	"strings"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
)

func validTextContext(request domain.TextMessageRequest) bool {
	metadata := request.Context
	if metadata == nil {
		return true
	}
	isGroup := strings.HasSuffix(request.To, "@g.us")
	if quote := metadata.ReplyTo; quote != nil {
		if !validMessageID(quote.ID) || strings.TrimSpace(quote.Text) == "" || (isGroup && quote.Sender == "") {
			return false
		}
		if quote.Sender != "" {
			sender, err := engine.ParseIndividualChat(quote.Sender)
			if err != nil {
				return false
			}
			quote.Sender = sender.String()
		}
	}
	if metadata.Forward != nil && metadata.Forward.Count == math.MaxUint32 {
		return false
	}
	if link := metadata.Link; link != nil && (!link.MatchesText(request.Text) ||
		(strings.TrimSpace(link.Title) == "" && strings.TrimSpace(link.Description) == "")) {
		return false
	}
	if (len(metadata.Mentions) != 0 || metadata.MentionAll) && !isGroup {
		return false
	}
	for i, value := range metadata.Mentions {
		member, err := engine.ParseIndividualChat(value)
		if err != nil {
			return false
		}
		metadata.Mentions[i] = member.String()
	}
	return !metadata.MentionAll || slices.Contains(strings.Fields(request.Text), "@all")
}
