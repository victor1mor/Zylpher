package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/coder/websocket"
)

// OpenSocketIO delivers zylpher.event on the default namespace over TLS.
// The receiver must call ack({ok: true, id: event.id}) after accepting the event.
func (d *Dispatcher) OpenSocketIO(ctx context.Context, endpoint, token string, client *http.Client) (*Dispatcher, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errors.New("Socket.IO requires an HTTPS endpoint without credentials, query or fragment")
	}
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("Socket.IO token is required")
	}
	switch u.EscapedPath() {
	case "", "/", "/socket.io/":
		// Keep the origin as the queue key for every spelling of the default path.
		u.Path = ""
		endpoint = u.String()
		u.Path = "/socket.io/"
	}
	u.RawQuery = "EIO=4&transport=websocket"
	if client == nil {
		client = http.DefaultClient
	}
	transport := *client
	transport.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	auth, err := json.Marshal(map[string]string{"token": token})
	if err != nil {
		return nil, err
	}
	connect := append([]byte("40"), auth...)

	// ponytail: one event per connection, so packet ID 1 is local to this attempt.
	// Reuse connections with per-packet IDs if handshake costs become significant.
	return d.OpenPersistentSocketIODispatcher(ctx, endpoint, func(ctx context.Context, _ string, body []byte) error {
		var event struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(body, &event) != nil || event.ID == "" {
			return errors.New("Socket.IO event ID is required")
		}
		c, _, err := websocket.Dial(ctx, u.String(), &websocket.DialOptions{HTTPClient: &transport})
		if err != nil {
			return errors.New("Socket.IO WebSocket handshake failed")
		}
		defer c.CloseNow()
		var engine struct {
			SID          string   `json:"sid"`
			Upgrades     []string `json:"upgrades"`
			PingInterval int      `json:"pingInterval"`
			PingTimeout  int      `json:"pingTimeout"`
			MaxPayload   int      `json:"maxPayload"`
		}
		if !readSocketIO(ctx, c, "0", &engine) || engine.SID == "" || engine.Upgrades == nil ||
			engine.PingInterval <= 0 || engine.PingTimeout <= 0 || engine.MaxPayload <= 0 {
			return errors.New("invalid Engine.IO open packet")
		}
		var socket struct {
			SID string `json:"sid"`
		}
		if c.Write(ctx, websocket.MessageText, connect) != nil || !readSocketIO(ctx, c, "40", &socket) || socket.SID == "" {
			return errors.New("Socket.IO authentication failed")
		}
		packet := append(append([]byte(`421["zylpher.event",`), body...), ']')
		var ack []json.RawMessage
		if c.Write(ctx, websocket.MessageText, packet) != nil || !readSocketIO(ctx, c, "431", &ack) ||
			len(ack) != 1 || !validSocketIOAck(ack[0], event.ID) {
			return errors.New("Socket.IO acknowledgement missing or invalid")
		}
		return nil
	})
}

// readSocketIO already validated the JSON. Read tokens so duplicate and
// case-insensitive keys cannot overwrite a refusal or a different event ID.
func validSocketIOAck(raw json.RawMessage, id string) bool {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if first, err := dec.Token(); err != nil || first != json.Delim('{') {
		return false
	}
	expected := map[json.Token]json.Token{"ok": true, "id": id}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return false
		}
		value, err := dec.Token()
		if want, ok := expected[key]; err != nil || !ok || value != want {
			return false
		}
		delete(expected, key)
	}
	return len(expected) == 0
}

// Engine.IO heartbeats can arrive while waiting for CONNECT or ACK.
// Keep remote error text and close reasons out of delivery errors.
func readSocketIO(ctx context.Context, c *websocket.Conn, prefix string, target any) bool {
	for {
		kind, packet, err := c.Read(ctx)
		if err != nil || kind != websocket.MessageText {
			return false
		}
		if prefix != "0" && string(packet) == "2" {
			if c.Write(ctx, websocket.MessageText, []byte("3")) != nil {
				return false
			}
			continue
		}
		payload, ok := bytes.CutPrefix(packet, []byte(prefix))
		return ok && json.Unmarshal(payload, target) == nil
	}
}
