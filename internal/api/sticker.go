package api

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/jpeg"
	"image/png"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
)

var errStickerEncoderUnavailable = errors.New("sticker encoder unavailable")

// ponytail: conversions share one encoder slot. Move them to bounded workers if
// simultaneous conversions make the request queue too slow.
var stickerEncoderSlot = make(chan struct{}, 1)
var packWebPName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}\.webp$`)

func prepareStickerPack(data []byte) ([]byte, []domain.ReceivedPackSticker, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(archive.File) < 4 || len(archive.File) > 31 {
		return nil, nil, domain.ErrInvalidInput
	}
	seen := make(map[string]bool, len(archive.File))
	stickers := make([]domain.ReceivedPackSticker, 0, len(archive.File)-1)
	var clean bytes.Buffer
	zipOut := zip.NewWriter(&clean)
	for _, entry := range archive.File {
		tray := entry.Name == "tray.png"
		name := strings.ToLower(entry.Name)
		if seen[name] || !entry.Mode().IsRegular() || (!tray && !packWebPName.MatchString(entry.Name)) {
			return nil, nil, domain.ErrInvalidInput
		}
		seen[name] = true
		limit := uint64(engine.MaxAnimatedStickerBytes)
		if tray {
			limit = 50 << 10
		}
		if entry.UncompressedSize64 > limit {
			return nil, nil, domain.ErrTooLarge
		}
		file, err := entry.Open()
		if err != nil {
			return nil, nil, domain.ErrInvalidInput
		}
		payload, readErr := io.ReadAll(io.LimitReader(file, int64(limit)+1))
		file.Close()
		if readErr != nil || uint64(len(payload)) != entry.UncompressedSize64 {
			return nil, nil, domain.ErrInvalidInput
		}
		if tray {
			icon, err := png.DecodeConfig(bytes.NewReader(payload))
			if err != nil || icon.Width != 252 || icon.Height != 252 {
				return nil, nil, domain.ErrInvalidInput
			}
			if _, err := png.Decode(bytes.NewReader(payload)); err != nil {
				return nil, nil, domain.ErrInvalidInput
			}
		} else {
			animated, valid := engine.StickerFormat(payload)
			if !valid {
				return nil, nil, domain.ErrInvalidInput
			}
			if !animated && len(payload) > engine.MaxStickerBytes {
				return nil, nil, domain.ErrTooLarge
			}
			stickers = append(stickers, domain.ReceivedPackSticker{FileName: entry.Name, Animated: animated})
		}
		out, err := zipOut.CreateHeader(&zip.FileHeader{Name: entry.Name, Method: zip.Store})
		if err != nil {
			return nil, nil, err
		}
		if _, err := out.Write(payload); err != nil {
			return nil, nil, err
		}
	}
	if !seen["tray.png"] {
		return nil, nil, domain.ErrInvalidInput
	}
	if err := zipOut.Close(); err != nil {
		return nil, nil, err
	}
	return clean.Bytes(), stickers, nil
}

func makeSticker(ctx context.Context, data []byte, mimeType string) ([]byte, error) {
	format := "png"
	if mimeType == "image/jpeg" {
		format = "jpeg"
	}
	config, actual, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || actual != format || config.Width < 1 || config.Height < 1 ||
		config.Width > 4096 || config.Height > 4096 {
		return nil, domain.ErrInvalidInput
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	select {
	case stickerEncoderSlot <- struct{}{}:
		defer func() { <-stickerEncoderSlot }()
	case <-ctx.Done():
		return nil, errStickerEncoderUnavailable
	}
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-v", "error", "-protocol_whitelist", "pipe",
		"-threads", "1", "-filter_threads", "1", "-f", format+"_pipe", "-i", "pipe:0",
		"-frames:v", "1", "-vf", "format=rgba,scale=512:512:force_original_aspect_ratio=decrease,pad=512:512:(ow-iw)/2:(oh-ih)/2:color=black@0",
		"-an", "-threads", "1", "-c:v", "libwebp", "-quality", "65", "-fs", "102401", "-f", "webp", "pipe:1")
	cmd.Stdin = bytes.NewReader(data)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, errStickerEncoderUnavailable
	}
	if err := cmd.Start(); err != nil {
		return nil, errStickerEncoderUnavailable
	}
	output, readErr := io.ReadAll(io.LimitReader(stdout, engine.MaxStickerBytes+1))
	oversized := len(output) > engine.MaxStickerBytes
	if oversized || readErr != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	if oversized {
		return nil, domain.ErrTooLarge
	}
	if ctx.Err() != nil || bytes.Contains(stderr.Bytes(), []byte("Unknown encoder")) ||
		bytes.Contains(stderr.Bytes(), []byte("Error selecting an encoder")) {
		return nil, errStickerEncoderUnavailable
	}
	if readErr != nil || waitErr != nil {
		return nil, domain.ErrInvalidInput
	}
	return output, nil
}
