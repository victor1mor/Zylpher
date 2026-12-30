package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/victor1mor/Zylpher/client"
	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/media"
)

var botHTTP = http.Client{Timeout: 90 * time.Second, CheckRedirect: chatwootHTTP.CheckRedirect}
var errBot = errors.New("invalid bot response")

func audioExtension(m domain.ReceivedMessage) string {
	a := m.Media
	if a == nil || a.Kind != domain.MediaAudio || a.ID != m.ID || !media.ValidID(a.ID) || a.Size <= 0 || a.Size > 24_000_000 ||
		a.Animated || a.GIF || a.HDParentID != "" || a.Width != 0 || a.Height != 0 {
		return ""
	}
	if sum, err := hex.DecodeString(a.SHA256); err != nil || len(sum) != sha256.Size {
		return ""
	}
	kind, _, err := mime.ParseMediaType(a.MimeType)
	if err != nil {
		return ""
	}
	return map[string]string{"audio/ogg": "ogg", "audio/mpeg": "mp3", "audio/mp4": "m4a", "audio/wav": "wav", "audio/webm": "webm", "audio/flac": "flac"}[kind]
}

// Never dereference URLs from the event. Only the authenticated local media
// route can provide the bytes, and they must match the signed length and hash.
func (c integration) copyAudio(ctx context.Context, m domain.ReceivedMessage, dst io.Writer) error {
	sdk, err := client.New(fmt.Sprintf("http://127.0.0.1:%d", c.zylpherPort), c.apiKey, nil)
	if err != nil {
		return err
	}
	res, err := sdk.DownloadMedia(ctx, m.Session, m.Media.ID)
	if err != nil {
		return errors.New("audio unavailable")
	}
	defer res.Body.Close()
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(hash, dst), io.LimitReader(res.Body, m.Media.Size+1))
	if err != nil || n != m.Media.Size || hex.EncodeToString(hash.Sum(nil)) != m.Media.SHA256 {
		return errors.New("audio integrity mismatch")
	}
	return nil
}

func (c integration) audio(ctx context.Context, m domain.ReceivedMessage, buf *bytes.Buffer) (string, error) {
	ext := audioExtension(m)
	if ext == "" {
		return "", errors.New("unsupported audio")
	}
	w := multipart.NewWriter(buf)
	if err := w.WriteField("model", c.transcriber); err != nil {
		return "", err
	}
	file, err := w.CreateFormFile("file", "audio."+ext)
	if err != nil {
		return "", err
	}
	if err := c.copyAudio(ctx, m, file); err != nil {
		return "", err
	}
	return w.FormDataContentType(), w.Close()
}

func (c integration) botRequest(ctx context.Context, m domain.ReceivedMessage, cursor string) (*http.Request, error) {
	var buf bytes.Buffer
	path, contentType := "", "application/json"
	var input any
	switch c.provider {
	case "typebot":
		path = "/api/v1/typebots/" + c.model + "/startChat"
		if cursor != "" {
			if !providerID.MatchString(cursor) {
				return nil, errBot
			}
			path = "/api/v1/sessions/" + cursor + "/continueChat"
		}
		input = map[string]any{"message": map[string]string{"type": "text", "text": m.Text}, "textBubbleContentFormat": "richText", "isStreamEnabled": false}
	case "dify":
		path = "/v1/chat-messages"
		input = map[string]any{"inputs": map[string]string{}, "query": m.Text, "response_mode": "blocking", "conversation_id": cursor, "user": c.route()}
	case "openai":
		if m.Media != nil {
			path = "/v1/audio/transcriptions"
			var err error
			contentType, err = c.audio(ctx, m, &buf)
			if err != nil {
				return nil, err
			}
		} else {
			path = "/v1/responses"
			input = map[string]any{"model": c.model, "input": m.Text, "store": false}
		}
	default:
		return nil, errConfig
	}
	if input != nil {
		if err := json.NewEncoder(&buf).Encode(input); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", contentType)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	return req, nil
}

func (c integration) callBot(ctx context.Context, db *sql.DB, source string, m domain.ReceivedMessage) error {
	if c.provider == "whisper" {
		answer, err := c.transcribeLocal(ctx, m)
		if err != nil {
			return err
		}
		return c.saveAnswer(ctx, db, source, answer, "", "", "ready")
	}
	cursor, err := c.cursor(ctx, db)
	if err != nil {
		return err
	}
	req, err := c.botRequest(ctx, m, cursor)
	if err != nil {
		return err
	}
	// The claim precedes the POST. Timeout, malformed response or a crash
	// must not automatically consume another turn or incur another charge.
	var claimed string
	if err := db.QueryRowContext(ctx, `UPDATE integration_jobs SET state='sending'
		WHERE source=? AND route=? AND state='ready' RETURNING source`, source, c.route()).Scan(&claimed); err != nil {
		return err
	}
	res, err := botHTTP.Do(req)
	if err != nil {
		return errors.New("unconfirmed bot delivery")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		if rejectedBeforeSend(res.StatusCode) {
			if _, err := db.ExecContext(ctx, `UPDATE integration_jobs SET state='ready' WHERE source=?`, source); err != nil {
				return err
			}
		}
		return fmt.Errorf("provider HTTP %d", res.StatusCode)
	}
	answer, next, err := c.botAnswer(ctx, db, res.Body, cursor, m.Media != nil)
	if err != nil || strings.TrimSpace(answer) == "" {
		return errBot
	}
	return c.saveAnswer(ctx, db, source, answer, cursor, next, "sending")
}

func (c integration) saveAnswer(ctx context.Context, db *sql.DB, source, answer, cursor, next, prior string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	state := "done"
	// A successful local transcription can contain only silence.
	if c.autoReply && answer != "" {
		state = "reply"
	}
	var saved string
	if err := tx.QueryRowContext(ctx, `UPDATE integration_jobs SET answer=?,state=?
		WHERE source=? AND route=? AND state=? RETURNING source`, answer, state, source, c.route(), prior).Scan(&saved); err != nil {
		return err
	}
	if cursor != next {
		if err := c.saveCursor(ctx, tx, next); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (c integration) botAnswer(ctx context.Context, db *sql.DB, r io.Reader, cursor string, audio bool) (string, string, error) {
	var lines []string
	switch c.provider {
	case "typebot":
		var response struct {
			Session  string `json:"sessionId"`
			Messages []struct {
				Type    string
				Content struct {
					RichText []struct{ Children []struct{ Text *string } }
				}
			}
			Input json.RawMessage
		}
		if readProviderJSON(ctx, db, r, &response) != nil {
			return "", "", errBot
		}
		if response.Session != "" {
			if !providerID.MatchString(response.Session) || cursor != "" && cursor != response.Session {
				return "", "", errBot
			}
			cursor = response.Session
		}
		if response.Input == nil || string(response.Input) == "null" {
			cursor = ""
		} else if cursor == "" {
			return "", "", errBot
		}
		for _, msg := range response.Messages {
			if msg.Type != "text" {
				return "", "", errBot
			}
			for _, block := range msg.Content.RichText {
				var line strings.Builder
				for _, leaf := range block.Children {
					if leaf.Text == nil {
						return "", "", errBot
					}
					line.WriteString(*leaf.Text)
				}
				lines = append(lines, line.String())
			}
		}
	case "dify":
		var response struct {
			Answer, Event string
			Conversation  string `json:"conversation_id"`
		}
		if readProviderJSON(ctx, db, r, &response) != nil || response.Event != "message" || !providerID.MatchString(response.Conversation) ||
			cursor != "" && cursor != response.Conversation {
			return "", "", errBot
		}
		return response.Answer, response.Conversation, nil
	case "openai":
		if audio {
			var response struct{ Text string }
			if readProviderJSON(ctx, db, r, &response) != nil {
				return "", "", errBot
			}
			return response.Text, "", nil
		}
		var response struct {
			Status string
			Error  any
			Output []struct {
				Type, Role, Status string
				Content            []struct{ Type, Text string }
			}
		}
		if readProviderJSON(ctx, db, r, &response) != nil || response.Error != nil || response.Status != "completed" {
			return "", "", errBot
		}
		for _, item := range response.Output {
			if item.Type == "reasoning" {
				continue
			}
			if item.Type != "message" || item.Role != "assistant" || item.Status != "completed" {
				return "", "", errBot
			}
			for _, part := range item.Content {
				if part.Type != "output_text" {
					return "", "", errBot
				}
				lines = append(lines, part.Text)
			}
		}
	}
	return strings.Join(lines, "\n"), cursor, nil
}
