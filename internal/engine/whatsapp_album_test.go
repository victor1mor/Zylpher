package engine

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"testing"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/media"
)

func TestMediaImageDimensions(t *testing.T) {
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 17, 9))); err != nil {
		t.Fatal(err)
	}
	msg := mediaMessage(domain.MediaMessageRequest{Kind: domain.MediaImage, Data: data.Bytes(), Caption: "Álbum"}, whatsmeow.UploadResponse{})
	item, ok := mediaPart(msg)
	if !ok || item.info.Width != 17 || item.info.Height != 9 || item.caption != "Álbum" || item.info.HDParentID != "" {
		t.Fatalf("unexpected photo metadata: %+v", item.info)
	}
}

func TestMediaHDPair(t *testing.T) {
	w := &WhatsApp{client: &whatsmeow.Client{}}
	chat := types.NewJID("1", types.HiddenUserServer)
	for _, fail := range []int{-1, 0, 1} {
		sd := &waE2E.Message{ImageMessage: &waE2E.ImageMessage{ContextInfo: &waE2E.ContextInfo{Expiration: proto.Uint32(86400)}}}
		hd := proto.Clone(sd).(*waE2E.Message)
		calls := 0
		result, err := w.sendMediaParts(types.EmptyJID, sd, hd, func(msg *waE2E.Message) (whatsmeow.SendResponse, error) {
			i := calls
			calls++
			info := msg.GetImageMessage().GetContextInfo()
			if info.GetExpiration() != 86400 {
				t.Fatal("lost disappearing timer")
			}
			if i == fail {
				return whatsmeow.SendResponse{}, errors.New("offline")
			}
			if i == 0 {
				if msg != sd || info.GetPairedMediaType() != waE2E.ContextInfo_SD_IMAGE_PARENT {
					t.Fatal("first item is not SD")
				}
				return whatsmeow.SendResponse{ID: "sd", Chat: chat}, nil
			}
			association := msg.GetMessageContextInfo().GetMessageAssociation()
			if msg != hd || info.GetPairedMediaType() != waE2E.ContextInfo_HD_IMAGE_CHILD ||
				association.GetAssociationType() != waE2E.MessageAssociation_HD_IMAGE_DUAL_UPLOAD ||
				association.GetParentMessageKey().GetID() != "sd" || association.GetParentMessageKey().GetRemoteJID() != chat.String() {
				t.Fatal("HD association does not match the accepted SD message")
			}
			return whatsmeow.SendResponse{ID: "hd"}, nil
		})
		if fail == 0 {
			if err == nil || calls != 1 || result.ID != "" {
				t.Fatal("SD failure must stop the send")
			}
			continue
		}
		if err != nil || calls != 2 || result.HDParentID != "sd" ||
			(fail == 1 && (result.Status != "partial" || result.ID != "sd")) ||
			(fail < 0 && (result.Status != "sent" || result.ID != "hd")) {
			t.Fatalf("fail %d: %+v, %v", fail, result, err)
		}
	}
}

func TestMediaHDVideoPair(t *testing.T) {
	w := &WhatsApp{client: &whatsmeow.Client{}}
	chat := types.NewJID("1", types.GroupServer)
	req := domain.MediaMessageRequest{Kind: domain.MediaVideo, MimeType: "video/mp4", Caption: "teste", HDVideoSeconds: 2}
	sd := mediaMessage(req, whatsmeow.UploadResponse{})
	hd := mediaMessage(req, whatsmeow.UploadResponse{})
	result, err := w.sendMediaParts(chat, sd, hd, func(msg *waE2E.Message) (whatsmeow.SendResponse, error) {
		video := msg.GetVideoMessage()
		if video.GetSeconds() != 2 || video.GetCaption() != "teste" {
			t.Fatal("missing video metadata")
		}
		if msg == sd {
			if video.GetWidth() != 640 || video.GetHeight() != 360 || video.GetContextInfo().GetPairedMediaType() != waE2E.ContextInfo_SD_VIDEO_PARENT {
				t.Fatal("invalid SD video")
			}
			return whatsmeow.SendResponse{ID: "sd"}, nil
		}
		association := msg.GetMessageContextInfo().GetMessageAssociation()
		if video.GetWidth() != 1280 || video.GetHeight() != 720 || video.GetContextInfo().GetPairedMediaType() != waE2E.ContextInfo_HD_VIDEO_CHILD ||
			association.GetAssociationType() != waE2E.MessageAssociation_HD_VIDEO_DUAL_UPLOAD || association.GetParentMessageKey().GetID() != "sd" {
			t.Fatal("invalid HD video")
		}
		return whatsmeow.SendResponse{}, errors.New("offline")
	})
	if err != nil || result.Status != "partial" || result.HDParentID != "sd" || result.ID != "sd" {
		t.Fatalf("%+v, %v", result, err)
	}
}

func TestViewOnceOutgoing(t *testing.T) {
	for _, kind := range []domain.MediaKind{domain.MediaImage, domain.MediaVideo, domain.MediaAudio} {
		msg := mediaMessage(domain.MediaMessageRequest{Kind: kind, ViewOnce: true, Voice: kind == domain.MediaAudio}, whatsmeow.UploadResponse{})
		event := (&events.Message{RawMessage: msg}).UnwrapRaw()
		if !event.IsViewOnceV2 || event.IsViewOnceV2Extension != (kind == domain.MediaAudio) ||
			!viewOnceMessage(&events.Message{Message: event.Message}) {
			t.Fatalf("missing view-once envelope or inner flag for %s", kind)
		}
	}
	if mediaMessage(domain.MediaMessageRequest{Kind: domain.MediaDocument, ViewOnce: true}, whatsmeow.UploadResponse{}) != nil {
		t.Fatal("unsupported protected attachment fell back to an ordinary document")
	}
}

func TestAlbumAssociationsAndPartialFailure(t *testing.T) {
	w := &WhatsApp{client: &whatsmeow.Client{}}
	chat := types.NewJID("1", types.GroupServer)
	for _, fail := range []int{-1, 0, 1, 2} {
		calls := 0
		messages := []*waE2E.Message{
			{AlbumMessage: &waE2E.AlbumMessage{ExpectedImageCount: proto.Uint32(1), ExpectedVideoCount: proto.Uint32(1)}},
			{ImageMessage: &waE2E.ImageMessage{}},
			{VideoMessage: &waE2E.VideoMessage{}},
		}
		result, err := w.publishAlbum("test", chat.String(), chat, messages, func(msg *waE2E.Message) (whatsmeow.SendResponse, error) {
			i := calls
			calls++
			if i == fail {
				return whatsmeow.SendResponse{}, errors.New("offline")
			}
			id := []string{"parent", "photo", "clip"}[i]
			meta := receivedAlbum(msg, id)
			if meta == nil || meta.ID != "parent" || (i == 0 && (meta.ExpectedImages != 1 || meta.ExpectedVideos != 1)) ||
				(i > 0 && (meta.Index == nil || *meta.Index != int32(i-1))) {
				t.Fatalf("bad metadata for %s: %+v", id, meta)
			}
			return whatsmeow.SendResponse{ID: id}, nil
		})
		if fail == 0 {
			if err == nil || result.AlbumID != "" || calls != 1 {
				t.Fatal("parent failure must not publish any children")
			}
			continue
		}
		if err != nil || result.AlbumID != "parent" || (fail < 0 && (result.Status != "sent" || len(result.Items) != 2)) ||
			(fail > 0 && (result.Status != "partial" || len(result.Items) != fail-1 || calls != fail+1)) {
			t.Fatalf("failure %d: %+v, %v", fail, result, err)
		}
	}
}

func TestAlbumDownloadAndHDMetadata(t *testing.T) {
	store := media.NewStore(t.TempDir(), 3)
	event := mediaEvent("clip", &waE2E.Message{
		VideoMessage: &waE2E.VideoMessage{
			Width: proto.Uint32(1920), Height: proto.Uint32(1080), Seconds: proto.Uint32(3),
			Caption: proto.String("clip"), FileLength: proto.Uint64(3),
		},
		MessageContextInfo: &waE2E.MessageContextInfo{MessageAssociation: &waE2E.MessageAssociation{
			AssociationType:  waE2E.MessageAssociation_HD_VIDEO_DUAL_UPLOAD.Enum(),
			ParentMessageKey: (&whatsmeow.Client{}).BuildMessageKey(types.EmptyJID, types.EmptyJID, "parent"),
		}},
	})
	incoming, _ := mediaPart(event.Message)
	download := func(context.Context, whatsmeow.DownloadableMessage) ([]byte, error) { return []byte("abc"), nil }
	got := receivedMedia(t.Context(), store, download, "a", types.EmptyJID, event, incoming)
	if got.Text != "clip" || got.Album != nil || got.Media == nil || got.Media.Width != 1920 || got.Media.Height != 1080 ||
		got.Media.DurationSeconds != 3 || got.Media.HDParentID != "parent" {
		t.Fatalf("HD metadata: %+v", got.Media)
	}
	event.Message.MessageContextInfo.MessageAssociation.AssociationType = waE2E.MessageAssociation_MEDIA_ALBUM.Enum()
	for range cap(mediaDownloadSlots) {
		mediaDownloadSlots <- struct{}{}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	got = receivedMedia(ctx, store, download, "b", types.EmptyJID, event, incoming)
	for range cap(mediaDownloadSlots) {
		<-mediaDownloadSlots
	}
	if got.MediaError != MediaErrorDownloadFailed || got.Album == nil || got.Album.ID != "parent" || len(albumWaitSlots) != 0 {
		t.Fatalf("album cancellation lost association or leaked slot: %+v", got)
	}
}
