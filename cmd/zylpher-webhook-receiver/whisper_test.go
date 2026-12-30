package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/victor1mor/Zylpher/internal/domain"
)

func TestLocalSpeech(t *testing.T) {
	dir := t.TempDir()
	env := testSettings("whisper", "")
	env["ZYLPHER_INTEGRATION_TOKEN"] = ""
	env["ZYLPHER_INTEGRATION_REPLY"] = "false"
	model := filepath.Join(dir, "tiny.bin")
	get := func(k string) string { return env[k] }
	for _, bad := range []string{"tiny.bin", filepath.Join(dir, "a:pipe.bin"), filepath.Join(dir, "a,b.bin"), filepath.Join(dir, "x[y].bin")} {
		env["ZYLPHER_INTEGRATION_TRANSCRIPTION_MODEL"] = bad
		if _, err := loadIntegration(get); err == nil {
			t.Fatal("unsafe filter path")
		}
	}
	env["ZYLPHER_INTEGRATION_TRANSCRIPTION_MODEL"] = model
	if _, err := loadIntegration(get); err == nil {
		t.Fatal("missing model allowed")
	}
	if err := os.WriteFile(model, []byte("test only"), 0600); err != nil {
		t.Fatal(err)
	}
	env["ZYLPHER_INTEGRATION_URL"] = "https://example.invalid"
	if _, err := loadIntegration(get); err == nil {
		t.Fatal("remote URL allowed")
	}
	env["ZYLPHER_INTEGRATION_URL"] = ""
	// Always check the signed route, including failure before invoking FFmpeg.
	clip := []byte("test")
	real := os.Getenv("ZYLPHER_TEST_WHISPER_MODEL")
	if real != "" {
		env["ZYLPHER_INTEGRATION_TRANSCRIPTION_MODEL"] = real
		var err error
		clip, err = exec.CommandContext(t.Context(), "ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "flite=text=Please confirm the meeting tomorrow at ten in the morning:voice=slt", "-ar", "16000", "-ac", "1", "-f", "ogg", "-c:a", "libopus", "pipe:1").Output()
		if err != nil {
			t.Fatal(err)
		}
	}
	var repaired atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/sessions/demo/media/audio1" || r.Header.Get("Authorization") != "Bearer mock-zylpher" {
			t.Error("wrong media request")
			w.WriteHeader(403)
			return
		}
		if !repaired.Load() {
			w.Write(bytes.Repeat([]byte{0}, len(clip)))
			return
		}
		w.Write(clip)
	}))
	defer srv.Close()
	env["ZYLPHER_INTEGRATION_PORT"] = strconv.Itoa(srv.Listener.Addr().(*net.TCPAddr).Port)
	c, err := loadIntegration(get)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "inbox.db")
	db, h := integrationDB(t, path, c)
	m := domain.ReceivedMessage{ID: "text1", From: c.from, To: c.to, Session: c.session, Timestamp: time.Now().UTC(), Text: "should not enter the speech queue"}
	enqueue(t, h, m)
	if ok, err := c.next(t.Context(), db); err != nil || ok {
		t.Fatal("queued a text message")
	}
	m.Text = ""
	m.ID = "audio2"
	m.Media = &domain.ReceivedMedia{ID: m.ID, Kind: domain.MediaAudio, MimeType: "audio/ogg; codecs=opus", Size: int64(len(clip)), SHA256: fmt.Sprintf("%x", sha256.Sum256(clip))}
	m.ViewOnce = true
	enqueue(t, h, m)
	if ok, err := c.next(t.Context(), db); err != nil || ok {
		t.Fatal("queued protected audio")
	}
	m.ViewOnce = false
	m.ID = "audio1"
	m.Media.ID = m.ID
	source := enqueue(t, h, m)
	if _, err := c.next(t.Context(), db); err == nil || err.Error() != "audio integrity mismatch" {
		t.Fatalf("expected digest check: %v", err)
	}
	if real == "" {
		return
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, h = integrationDB(t, path, c)
	repaired.Store(true)
	if ok, err := c.next(t.Context(), db); !ok || err != nil {
		t.Fatalf("transcription: %v", err)
	}
	var answer string
	if err := db.QueryRow("SELECT answer FROM integration_jobs WHERE source=? AND state='done'", source).Scan(&answer); err != nil || !strings.Contains(strings.ToLower(answer), "meeting tomorrow") {
		t.Fatalf("transcript check: %v", err)
	}
	enqueue(t, h, m)
	if ok, err := c.next(t.Context(), db); ok || err != nil {
		t.Fatal("duplicate job")
	}
}

func TestWhisperSilence(t *testing.T) {
	c := &integration{provider: "whisper", autoReply: true}
	db, _ := integrationDB(t, filepath.Join(t.TempDir(), "events.db"), c)
	if _, err := db.Exec("INSERT INTO integration_jobs(source,digest,route,state) VALUES('silent',zeroblob(32),?,'ready')", c.route()); err != nil {
		t.Fatal(err)
	}
	if err := c.saveAnswer(t.Context(), db, "silent", "", "", "", "ready"); err != nil {
		t.Fatal(err)
	}
	if ok, err := c.next(t.Context(), db); err != nil || ok {
		t.Fatal("silence must not trigger a reply or block the queue")
	}
}
