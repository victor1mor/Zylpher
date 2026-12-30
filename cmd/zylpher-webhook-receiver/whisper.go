package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/victor1mor/Zylpher/internal/domain"
)

// Only a plain filename enters the FFmpeg filter expression. The directory
// goes to the OS separately, even when its name includes spaces or a colon.
var whisperFile = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*\.bin$`)

func validWhisperModel(path string) bool {
	if !filepath.IsAbs(path) || strings.HasPrefix(filepath.ToSlash(path), "//") || !filepath.IsLocal(filepath.Base(path)) || !whisperFile.MatchString(filepath.Base(path)) {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Size() > 0
}

// This step is local and repeatable. Keep the job ready until its result
// and the next state are committed, even when the receiver is interrupted.
func (c integration) transcribeLocal(ctx context.Context, m domain.ReceivedMessage) (string, error) {
	format := map[string]string{"ogg": "ogg", "mp3": "mp3", "m4a": "mov", "wav": "wav", "webm": "matroska", "flac": "flac"}[audioExtension(m)]
	if format == "" || !validWhisperModel(c.transcriber) {
		return "", errConfig
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	var audio bytes.Buffer
	if err := c.copyAudio(ctx, m, &audio); err != nil {
		return "", err
	}
	filter := "whisper=model=" + filepath.Base(c.transcriber) + ":language=auto:queue=10:use_gpu=false:destination=-"
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-loglevel", "error", "-xerror", "-protocol_whitelist", "pipe", "-f", format, "-i", "pipe:0", "-map", "0:a:0", "-af", filter, "-f", "null", "-")
	cmd.Dir = filepath.Dir(c.transcriber)
	cmd.Stdin = &audio
	cmd.Env = []string{}
	out, err := cmd.Output()
	answer := strings.TrimSpace(string(out))
	if err != nil || !utf8.ValidString(answer) || (c.autoReply && utf8.RuneCountInString(answer) > 4096) {
		return "", errors.New("local transcription failed")
	}
	return answer, nil
}
