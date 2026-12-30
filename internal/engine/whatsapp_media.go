package engine

import (
	"bytes"
	"context"
	"crypto/aes"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"net/http/httptrace"
	"runtime/trace"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/media"
)

// downloadTimeout bounds one attachment download, outside the whatsmeow event loop.
const downloadTimeout = 60 * time.Second

// Two downloads across all sessions. Only album parts can wait, up to one full album.
var mediaDownloadSlots = make(chan struct{}, 2)
var albumWaitSlots = make(chan struct{}, domain.MaxAlbumItems)

type mediaDownloadLimitKey struct{}

type mediaDownloadTransport struct{ http.RoundTripper }

func (t mediaDownloadTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.RoundTripper.RoundTrip(req)
	if limit, ok := req.Context().Value(mediaDownloadLimitKey{}).(int64); ok && err == nil && resp.StatusCode == http.StatusOK {
		resp.Body = http.MaxBytesReader(nil, resp.Body, limit)
	}
	return resp, err
}

// Why an attachment was not stored. The message is still delivered, with its caption.
const (
	MediaErrorTooLarge       = "too_large"
	MediaErrorDownloadFailed = "download_failed"
	MediaErrorNoStore        = "no_store"
)

// incomingMedia is the attachment part of a received message, before download.
type incomingMedia struct {
	part     whatsmeow.DownloadableMessage
	info     domain.ReceivedMedia
	caption  string
	declared uint64
}

func viewOnceMessage(event *events.Message) bool {
	message := event.Message
	return event.IsViewOnce || message.GetExtendedTextMessage().GetViewOnce() || message.GetImageMessage().GetViewOnce() ||
		message.GetVideoMessage().GetViewOnce() || message.GetAudioMessage().GetViewOnce() ||
		message.GetPtvMessage().GetViewOnce()
}

// mediaPart finds a downloadable attachment in a message.
func mediaPart(message *waE2E.Message) (incomingMedia, bool) {
	switch {
	case message.GetImageMessage() != nil:
		image := message.GetImageMessage()
		return incomingMedia{
			part:     image,
			info:     domain.ReceivedMedia{Kind: domain.MediaImage, MimeType: image.GetMimetype(), Width: image.GetWidth(), Height: image.GetHeight()},
			caption:  image.GetCaption(),
			declared: image.GetFileLength(),
		}, true
	case message.GetAudioMessage() != nil:
		audio := message.GetAudioMessage()
		return incomingMedia{
			part:     audio,
			info:     domain.ReceivedMedia{Kind: domain.MediaAudio, MimeType: audio.GetMimetype(), Voice: audio.GetPTT(), DurationSeconds: audio.GetSeconds()},
			declared: audio.GetFileLength(),
		}, true
	case message.GetVideoMessage() != nil:
		video := message.GetVideoMessage()
		return incomingMedia{
			part: video,
			info: domain.ReceivedMedia{Kind: domain.MediaVideo, MimeType: video.GetMimetype(), GIF: video.GetGifPlayback(),
				Width: video.GetWidth(), Height: video.GetHeight(), DurationSeconds: video.GetSeconds()},
			caption:  video.GetCaption(),
			declared: video.GetFileLength(),
		}, true
	case message.GetDocumentMessage() != nil:
		document := message.GetDocumentMessage()
		return incomingMedia{
			part:     document,
			info:     domain.ReceivedMedia{Kind: domain.MediaDocument, MimeType: document.GetMimetype(), FileName: document.GetFileName()},
			caption:  document.GetCaption(),
			declared: document.GetFileLength(),
		}, true
	case message.GetStickerMessage() != nil && !message.GetStickerMessage().GetIsLottie():
		sticker := message.GetStickerMessage()
		return incomingMedia{
			part: sticker, info: domain.ReceivedMedia{Kind: domain.MediaSticker, MimeType: "image/webp", Animated: sticker.GetIsAnimated()},
			declared: sticker.GetFileLength(),
		}, true
	}
	return incomingMedia{}, false
}

// downloader is the part of the WhatsApp client used to fetch attachments (fakeable in tests).
type downloader func(ctx context.Context, part whatsmeow.DownloadableMessage) ([]byte, error)

// receivedMedia downloads and stores the attachment, then builds the webhook message. Failures
// do not drop the message: it goes out with MediaError set, so the consumer can answer.
func receivedMedia(ctx context.Context, store *media.Store, download downloader, session string, recipient types.JID, message *events.Message, incoming incomingMedia) domain.ReceivedMessage {
	ctx, task := trace.NewTask(ctx, "media.receive")
	defer task.End()
	received := newReceivedMessage(session, recipient, message.Info, incoming.caption)
	received.Album = receivedAlbum(message.Message, message.Info.ID)
	association := message.Message.GetMessageContextInfo().GetMessageAssociation()
	if (incoming.info.Kind == domain.MediaImage && association.GetAssociationType() == waE2E.MessageAssociation_HD_IMAGE_DUAL_UPLOAD) ||
		(incoming.info.Kind == domain.MediaVideo && association.GetAssociationType() == waE2E.MessageAssociation_HD_VIDEO_DUAL_UPLOAD) {
		incoming.info.HDParentID = association.GetParentMessageKey().GetID()
	}
	switch {
	case store == nil:
		received.MediaError = MediaErrorNoStore
	case incoming.declared > uint64(store.MaxBytes()):
		received.MediaError = MediaErrorTooLarge
	default:
		if !acquireDownload(ctx, received.Album != nil) {
			received.MediaError = MediaErrorDownloadFailed
			return received
		}
		defer func() { <-mediaDownloadSlots }()
		limit := store.MaxBytes()
		if incoming.part.GetFileEncSHA256() != nil {
			limit += aes.BlockSize + 10 // Maximum CBC padding plus the truncated WhatsApp HMAC.
		}
		downloadRegion := trace.StartRegion(ctx, "media.download")
		data, err := download(context.WithValue(ctx, mediaDownloadLimitKey{}, limit), incoming.part)
		downloadRegion.End()
		var tooLarge *http.MaxBytesError
		if err != nil {
			if errors.As(err, &tooLarge) {
				received.MediaError = MediaErrorTooLarge
			} else {
				received.MediaError = MediaErrorDownloadFailed
			}
			break
		}
		info := incoming.info
		info.ID = mediaID(received.ID)
		saveRegion := trace.StartRegion(ctx, "media.store_attachment")
		saved, err := store.Save(session, info, data)
		saveRegion.End()
		switch {
		case errors.Is(err, domain.ErrTooLarge):
			received.MediaError = MediaErrorTooLarge
		case err != nil:
			received.MediaError = MediaErrorDownloadFailed
		default:
			received.Media = &saved
		}
	}
	return received
}

func acquireDownload(ctx context.Context, album bool) bool {
	select {
	case mediaDownloadSlots <- struct{}{}:
		return true
	default:
	}
	if !album {
		return false
	}
	select {
	case albumWaitSlots <- struct{}{}:
		defer func() { <-albumWaitSlots }()
	default:
		return false
	}
	select {
	case mediaDownloadSlots <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

// mediaID keeps the WhatsApp ID when it is safe as a file name; otherwise it hashes it.
func mediaID(messageID string) string {
	if media.ValidID(messageID) {
		return messageID
	}
	return "m" + strings.ToLower(hashHex(messageID))
}

func uploadType(kind domain.MediaKind) whatsmeow.MediaType {
	switch kind {
	case domain.MediaImage, domain.MediaSticker:
		return whatsmeow.MediaImage
	case domain.MediaStickerPack:
		return whatsmeow.MediaStickerPack
	case domain.MediaAudio:
		return whatsmeow.MediaAudio
	case domain.MediaVideo:
		return whatsmeow.MediaVideo
	default:
		return whatsmeow.MediaDocument
	}
}

// mediaMessage builds the protobuf for an uploaded attachment.
func mediaMessage(request domain.MediaMessageRequest, upload whatsmeow.UploadResponse) *waE2E.Message {
	message := uploadedMedia(request, upload)
	if !request.ViewOnce {
		return message
	}
	wrapped := &waE2E.FutureProofMessage{Message: message}
	switch {
	case message.ImageMessage != nil:
		message.ImageMessage.ViewOnce = proto.Bool(true)
	case message.VideoMessage != nil && !request.GIF:
		message.VideoMessage.ViewOnce = proto.Bool(true)
	case message.AudioMessage != nil && request.Voice:
		message.AudioMessage.ViewOnce = proto.Bool(true)
		return &waE2E.Message{ViewOnceMessageV2Extension: wrapped}
	default:
		return nil
	}
	return &waE2E.Message{ViewOnceMessageV2: wrapped}
}

func uploadedMedia(request domain.MediaMessageRequest, upload whatsmeow.UploadResponse) *waE2E.Message {
	caption := optional(request.Caption)
	switch request.Kind {
	case domain.MediaImage:
		photo := &waE2E.ImageMessage{
			URL: proto.String(upload.URL), DirectPath: proto.String(upload.DirectPath),
			MediaKey: upload.MediaKey, FileEncSHA256: upload.FileEncSHA256, FileSHA256: upload.FileSHA256,
			FileLength: proto.Uint64(upload.FileLength), Mimetype: proto.String(request.MimeType),
			Caption: caption,
		}
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(request.Data)); err == nil {
			photo.Width, photo.Height = proto.Uint32(uint32(cfg.Width)), proto.Uint32(uint32(cfg.Height))
		}
		return &waE2E.Message{ImageMessage: photo}
	case domain.MediaAudio:
		return &waE2E.Message{AudioMessage: &waE2E.AudioMessage{
			URL: proto.String(upload.URL), DirectPath: proto.String(upload.DirectPath),
			MediaKey: upload.MediaKey, FileEncSHA256: upload.FileEncSHA256, FileSHA256: upload.FileSHA256,
			FileLength: proto.Uint64(upload.FileLength), Mimetype: proto.String(request.MimeType),
			PTT: proto.Bool(request.Voice),
		}}
	case domain.MediaVideo:
		video := &waE2E.VideoMessage{
			URL: proto.String(upload.URL), DirectPath: proto.String(upload.DirectPath),
			MediaKey: upload.MediaKey, FileEncSHA256: upload.FileEncSHA256, FileSHA256: upload.FileSHA256,
			FileLength: proto.Uint64(upload.FileLength), Mimetype: proto.String(request.MimeType),
			Caption: caption,
		}
		if request.VideoNoteSeconds != 0 {
			video.Seconds = proto.Uint32(request.VideoNoteSeconds)
			return &waE2E.Message{PtvMessage: video}
		}
		if request.GIF {
			video.GifPlayback = proto.Bool(true)
		}
		if request.HDVideoSeconds != 0 {
			video.Seconds = proto.Uint32(request.HDVideoSeconds)
		}
		return &waE2E.Message{VideoMessage: video}
	case domain.MediaSticker:
		return &waE2E.Message{StickerMessage: &waE2E.StickerMessage{
			URL: proto.String(upload.URL), DirectPath: proto.String(upload.DirectPath),
			MediaKey: upload.MediaKey, FileEncSHA256: upload.FileEncSHA256, FileSHA256: upload.FileSHA256,
			FileLength: proto.Uint64(upload.FileLength), Mimetype: proto.String("image/webp"),
			Height: proto.Uint32(512), Width: proto.Uint32(512), IsAnimated: proto.Bool(request.Animated),
		}}
	case domain.MediaStickerPack:
		pack := &waE2E.StickerPackMessage{
			StickerPackID: proto.String("zylpher-" + hashHex(string(upload.MediaKey))[:32]),
			Name:          proto.String(request.PackName), Publisher: proto.String("Zylpher"),
			PackDescription: caption, StickerPackOrigin: waE2E.StickerPackMessage_USER_CREATED.Enum(),
			TrayIconFileName: proto.String("tray.png"), DirectPath: proto.String(upload.DirectPath),
			MediaKey: upload.MediaKey, FileLength: proto.Uint64(upload.FileLength), FileSHA256: upload.FileSHA256,
			FileEncSHA256: upload.FileEncSHA256, MediaKeyTimestamp: proto.Int64(time.Now().Unix()),
			StickerPackSize: proto.Uint64(upload.FileLength),
		}
		for _, sticker := range request.PackStickers {
			pack.Stickers = append(pack.Stickers, &waE2E.StickerPackMessage_Sticker{
				FileName: proto.String(sticker.FileName), Mimetype: proto.String("image/webp"), IsAnimated: proto.Bool(sticker.Animated),
			})
		}
		return &waE2E.Message{StickerPackMessage: pack}
	default:
		return &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{
			URL: proto.String(upload.URL), DirectPath: proto.String(upload.DirectPath),
			MediaKey: upload.MediaKey, FileEncSHA256: upload.FileEncSHA256, FileSHA256: upload.FileSHA256,
			FileLength: proto.Uint64(upload.FileLength), Mimetype: proto.String(request.MimeType),
			FileName: optional(request.FileName), Title: optional(request.FileName), Caption: caption,
		}}
	}
}

func optional(text string) *string {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	return proto.String(text)
}

// SendMedia uploads the attachment to WhatsApp and sends it.
func (w *WhatsApp) SendMedia(ctx context.Context, session domain.Session, request domain.MediaMessageRequest) (domain.MessageResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.MessageResult{}, err
	}
	if request.SDPreview != nil {
		photo := request.Kind == domain.MediaImage && request.MimeType == "image/jpeg" && request.HDVideoSeconds == 0
		video := request.Kind == domain.MediaVideo && request.MimeType == "video/mp4" && request.HDVideoSeconds > 0 && request.HDVideoSeconds <= 10
		if (!photo && !video) || request.ViewOnce || request.GIF || request.VideoNoteSeconds != 0 || len(request.SDPreview) == 0 {
			return domain.MessageResult{}, domain.ErrInvalidInput
		}
	} else if request.HDVideoSeconds != 0 {
		return domain.MessageResult{}, domain.ErrInvalidInput
	}
	recipient, to, err := ParseDestination(request.To)
	if err != nil {
		return domain.MessageResult{}, err
	}

	lockWait := trace.StartRegion(ctx, "media.lock_wait")
	w.mu.Lock()
	lockWait.End()
	defer w.mu.Unlock()
	if w.loggingOut {
		return domain.MessageResult{}, domain.ErrSessionNotWorking
	}

	uploadRegion := trace.StartRegion(ctx, "media.upload")
	uploadCtx := ctx
	if trace.IsEnabled() {
		uploadCtx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
			GotConn: func(info httptrace.GotConnInfo) {
				trace.Logf(ctx, "media.upload_connection", "reused=%t", info.Reused)
			},
			WroteRequest: func(info httptrace.WroteRequestInfo) {
				trace.Logf(ctx, "media.upload_http", "request_written=%t", info.Err == nil)
			},
			GotFirstResponseByte: func() {
				trace.Log(ctx, "media.upload_http", "first_response_byte")
			},
		})
	}
	upload, err := w.client.Upload(uploadCtx, request.Data, uploadType(request.Kind))
	uploadRegion.End()
	if err != nil {
		return domain.MessageResult{}, sendError(err)
	}
	payload := mediaMessage(request, upload)
	if payload == nil {
		return domain.MessageResult{}, domain.ErrInvalidInput
	}
	if err := w.applyDisappearing(ctx, recipient, payload); err != nil {
		return domain.MessageResult{}, err
	}
	var sd *waE2E.Message
	if request.SDPreview != nil {
		request.Data = request.SDPreview
		sdUpload, err := w.client.Upload(ctx, request.Data, uploadType(request.Kind))
		if err != nil {
			return domain.MessageResult{}, sendError(err)
		}
		sd = mediaMessage(request, sdUpload)
		if err := w.applyDisappearing(ctx, recipient, sd); err != nil {
			return domain.MessageResult{}, err
		}
	}
	sendRegion := trace.StartRegion(ctx, "media.send_message")
	result, err := w.sendMediaParts(recipient, sd, payload, func(msg *waE2E.Message) (whatsmeow.SendResponse, error) {
		response, err := w.client.SendMessage(ctx, recipient, msg)
		if trace.IsEnabled() {
			trace.Logf(ctx, "media.send_timings", "%+v", response.DebugTimings)
		}
		return response, err
	})
	sendRegion.End()
	if err != nil {
		return domain.MessageResult{}, err
	}
	result.Session, result.To = session.Name, to
	chatWrite := trace.StartRegion(ctx, "media.schedule_chat")
	w.recordSentChat(recipient, result.Timestamp)
	if result.Status == "sent" {
		w.recordOwnHistory(recipient, result.ID, result.Timestamp, payload)
	}
	chatWrite.End()
	return result, nil
}

func (w *WhatsApp) sendMediaParts(chat types.JID, sd, payload *waE2E.Message, send func(*waE2E.Message) (whatsmeow.SendResponse, error)) (domain.MessageResult, error) {
	var result domain.MessageResult
	if sd != nil {
		parentType, childType := waE2E.ContextInfo_SD_IMAGE_PARENT, waE2E.ContextInfo_HD_IMAGE_CHILD
		association := waE2E.MessageAssociation_HD_IMAGE_DUAL_UPLOAD
		if payload.VideoMessage != nil {
			parentType, childType = waE2E.ContextInfo_SD_VIDEO_PARENT, waE2E.ContextInfo_HD_VIDEO_CHILD
			association = waE2E.MessageAssociation_HD_VIDEO_DUAL_UPLOAD
			sd.VideoMessage.Width, sd.VideoMessage.Height = proto.Uint32(640), proto.Uint32(360)
			payload.VideoMessage.Width, payload.VideoMessage.Height = proto.Uint32(1280), proto.Uint32(720)
		}
		contentContext(sd, true).PairedMediaType = parentType.Enum()
		contentContext(payload, true).PairedMediaType = childType.Enum()
		parent, err := send(sd)
		if err != nil {
			return domain.MessageResult{}, sendError(err)
		}
		if !parent.Chat.IsEmpty() {
			chat = parent.Chat
		}
		if payload.MessageContextInfo == nil {
			payload.MessageContextInfo = &waE2E.MessageContextInfo{}
		}
		payload.MessageContextInfo.MessageAssociation = &waE2E.MessageAssociation{
			AssociationType:  association.Enum(),
			ParentMessageKey: w.client.BuildMessageKey(chat, types.EmptyJID, parent.ID),
		}
		result.ID, result.HDParentID, result.Timestamp = parent.ID, parent.ID, parent.Timestamp.UTC()
	}
	response, err := send(payload)
	if err != nil {
		if sd == nil {
			return domain.MessageResult{}, sendError(err)
		}
		// The first message was accepted. Do not ask the caller to retry both.
		result.Status = "partial"
		return result, nil
	}
	result.ID, result.Timestamp, result.Status = response.ID, response.Timestamp.UTC(), "sent"
	return result, nil
}

// SetMediaStore enables attachments. Without a store, received attachments are reported with
// MediaError "no_store" and never written to disk.
func (w *WhatsApp) SetMediaStore(store *media.Store) {
	w.mu.Lock()
	w.media = store
	w.mu.Unlock()
}
