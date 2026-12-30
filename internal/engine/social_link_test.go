package engine_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/victor1mor/Zylpher/internal/api"
	"github.com/victor1mor/Zylpher/internal/engine"
	waBinary "go.mau.fi/whatsmeow/binary"
)

// Exercise the real pool and whatsmeow on the local transport. A normal
// group, a community without admin rights, and missing channel metadata
// must not authorize writes.
func TestSocialLinkedAccountGuards(t *testing.T) {
	server := engine.NewFakeServer(t)
	group := waBinary.Node{Tag: "group", Attrs: waBinary.Attrs{"id": "8"}}
	server.SetGroupReply(group)
	p := working(t, server, t.TempDir())
	router := api.NewRouter(nil, p.manager, p.pool, nil)
	check := func(method, path, body string, status int) {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, "/sessions/default/"+path, strings.NewReader(body)))
		if w.Code != status {
			t.Fatalf("%s %s: got %d want %d (%s)", method, path, w.Code, status, w.Body.String())
		}
	}
	check("GET", "communities/8@g.us", "", 404)
	check("PUT", "communities/8@g.us/groups/9@g.us", "", 409)
	group.Content = []waBinary.Node{{Tag: "parent"}}
	server.SetGroupReply(group)
	check("POST", "communities/8@g.us/groups", `{"name":"sub"}`, 403)
	check("DELETE", "communities/8@g.us/groups/9@g.us", "", 403)
	check("POST", "channels/7@newsletter/messages", `{"text":"private"}`, 502)
	if server.MessageCount() != 0 {
		t.Fatal("published without channel role metadata")
	}
}
