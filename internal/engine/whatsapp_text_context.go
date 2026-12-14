package engine

import (
	"github.com/victor1mor/Zylpher/internal/domain"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

const mentionAllFlag = 1

func buildTextMessage(request domain.TextMessageRequest, recipient types.JID) *waE2E.Message {
	metadata := request.Context
	if metadata == nil || (metadata.ReplyTo == nil && metadata.Forward == nil && metadata.Link == nil &&
		len(metadata.Mentions) == 0 && !metadata.MentionAll) {
		return textMessage(request.Text)
	}
	message := &waE2E.ExtendedTextMessage{Text: proto.String(request.Text)}
	info := &waE2E.ContextInfo{MentionedJID: metadata.Mentions}
	if quote := metadata.ReplyTo; quote != nil {
		sender := quote.Sender
		if sender == "" {
			sender = recipient.String()
		}
		info.StanzaID = proto.String(quote.ID)
		info.Participant = proto.String(sender)
		info.QuotedMessage = textMessage(quote.Text)
	}
	if forward := metadata.Forward; forward != nil {
		info.IsForwarded = proto.Bool(true)
		info.ForwardingScore = proto.Uint32(forward.Count + 1)
	}
	if metadata.MentionAll {
		info.NonJIDMentions = proto.Uint32(mentionAllFlag)
	}
	if link := metadata.Link; link != nil {
		message.MatchedText = proto.String(link.URL)
		message.Title = proto.String(link.Title)
		message.Description = proto.String(link.Description)
		message.PreviewType = waE2E.ExtendedTextMessage_NONE.Enum()
	}
	message.ContextInfo = info
	return &waE2E.Message{ExtendedTextMessage: message}
}

func receivedTextContext(message *waE2E.ExtendedTextMessage, text string) *domain.TextContext {
	info := message.GetContextInfo()
	metadata := domain.TextContext{Mentions: info.GetMentionedJID(), MentionAll: info.GetNonJIDMentions()&mentionAllFlag != 0}
	quoted := info.GetQuotedMessage()
	if id := info.GetStanzaID(); id != "" && info.GetRemoteJID() != types.StatusBroadcastJID.String() &&
		!isDisappearing(quoted) && quoted.GetStatusMentionMessage() == nil && quoted.GetGroupStatusMentionMessage() == nil {
		metadata.ReplyTo = &domain.QuotedText{ID: id, Text: receivedTextBody(info.GetQuotedMessage()), Sender: info.GetParticipant()}
	}
	if count := info.GetForwardingScore(); info.GetIsForwarded() || count != 0 {
		metadata.Forward = &domain.TextForward{Count: count}
	}
	link := domain.TextLink{URL: message.GetMatchedText(), Title: message.GetTitle(), Description: message.GetDescription()}
	if (link.Title != "" || link.Description != "") && link.MatchesText(text) {
		metadata.Link = &link
	}
	if metadata.ReplyTo == nil && metadata.Forward == nil && metadata.Link == nil && len(metadata.Mentions) == 0 && !metadata.MentionAll {
		return nil
	}
	return &metadata
}
