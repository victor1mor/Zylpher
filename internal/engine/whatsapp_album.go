package engine

import (
	"context"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"

	"github.com/victor1mor/Zylpher/internal/domain"
)

func receivedAlbum(message *waE2E.Message, id types.MessageID) *domain.ReceivedAlbum {
	if album := message.GetAlbumMessage(); album != nil && id != "" {
		return &domain.ReceivedAlbum{ID: id, ExpectedImages: album.GetExpectedImageCount(), ExpectedVideos: album.GetExpectedVideoCount()}
	}
	association := message.GetMessageContextInfo().GetMessageAssociation()
	parent := association.GetParentMessageKey().GetID()
	if parent == "" || association.GetAssociationType() != waE2E.MessageAssociation_MEDIA_ALBUM ||
		(message.GetImageMessage() == nil && message.GetVideoMessage() == nil) {
		return nil
	}
	return &domain.ReceivedAlbum{ID: parent, Index: association.MessageIndex}
}

func (w *WhatsApp) SendAlbum(ctx context.Context, session domain.Session, to string, items []domain.MediaMessageRequest) (domain.AlbumResult, error) {
	recipient, to, err := ParseDestination(to)
	if err != nil || len(items) < 2 || len(items) > domain.MaxAlbumItems {
		return domain.AlbumResult{}, domain.ErrInvalidInput
	}
	var images, videos uint32
	for _, item := range items {
		if len(item.Data) == 0 || item.ViewOnce || item.GIF || item.VideoNoteSeconds != 0 {
			return domain.AlbumResult{}, domain.ErrInvalidInput
		}
		switch item.Kind {
		case domain.MediaImage:
			images++
		case domain.MediaVideo:
			videos++
		default:
			return domain.AlbumResult{}, domain.ErrInvalidInput
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.loggingOut {
		return domain.AlbumResult{}, domain.ErrSessionNotWorking
	}
	// Prepare every attachment before publishing a parent that expects all of them.
	messages := make([]*waE2E.Message, len(items)+1)
	messages[0] = &waE2E.Message{AlbumMessage: &waE2E.AlbumMessage{ExpectedImageCount: &images, ExpectedVideoCount: &videos}}
	for i, item := range items {
		upload, err := w.client.Upload(ctx, item.Data, uploadType(item.Kind))
		if err != nil {
			return domain.AlbumResult{}, sendError(err)
		}
		messages[i+1] = mediaMessage(item, upload)
	}
	for _, msg := range messages {
		if err := w.applyDisappearing(ctx, recipient, msg); err != nil {
			return domain.AlbumResult{}, err
		}
	}
	var last whatsmeow.SendResponse
	result, err := w.publishAlbum(session.Name, to, recipient, messages, func(msg *waE2E.Message) (whatsmeow.SendResponse, error) {
		sent, err := w.client.SendMessage(ctx, recipient, msg)
		if err == nil {
			last = sent
			w.recordOwnHistory(recipient, sent.ID, sent.Timestamp, msg)
		}
		return sent, err
	})
	if last.ID != "" {
		w.recordSentChat(recipient, last.Timestamp)
	}
	return result, err
}

func (w *WhatsApp) publishAlbum(session, to string, recipient types.JID, messages []*waE2E.Message, send func(*waE2E.Message) (whatsmeow.SendResponse, error)) (domain.AlbumResult, error) {
	parent, err := send(messages[0])
	if err != nil {
		return domain.AlbumResult{}, sendError(err)
	}
	key := w.client.BuildMessageKey(recipient, types.EmptyJID, parent.ID)
	result := domain.AlbumResult{AlbumID: parent.ID, Status: "sent", Items: []domain.MessageResult{}}
	for i, msg := range messages[1:] {
		if msg.MessageContextInfo == nil {
			msg.MessageContextInfo = &waE2E.MessageContextInfo{}
		}
		msg.MessageContextInfo.MessageAssociation = &waE2E.MessageAssociation{
			AssociationType:  waE2E.MessageAssociation_MEDIA_ALBUM.Enum(),
			ParentMessageKey: key, MessageIndex: proto.Int32(int32(i)),
		}
		response, err := send(msg)
		if err != nil {
			// The parent was accepted. Retrying the request could duplicate the album.
			result.Status = "partial"
			break
		}
		result.Items = append(result.Items, domain.MessageResult{
			ID: response.ID, Session: session, To: to, Status: "sent", Timestamp: response.Timestamp.UTC(),
		})
	}
	return result, nil
}
