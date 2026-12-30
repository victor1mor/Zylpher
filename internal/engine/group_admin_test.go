package engine_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/types"

	"github.com/victor1mor/Zylpher/internal/api"
	"github.com/victor1mor/Zylpher/internal/engine"
)

func TestGroupAdministration(t *testing.T) {
	server := engine.NewFakeServer(t)
	program := working(t, server, t.TempDir())
	var logs bytes.Buffer
	router := api.NewRouter(slog.New(slog.NewTextHandler(&logs, nil)), program.manager, program.pool, nil)
	const base = "/sessions/default/groups/"
	const group = "123@g.us/"
	check := func(method, endpoint, body string, want int, contains string) {
		t.Helper()
		req := httptest.NewRequest(method, base+endpoint, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != want || !strings.Contains(res.Body.String(), contains) || (want == http.StatusNoContent && res.Body.Len() != 0) {
			t.Fatalf("%s %s got %d %s", method, endpoint, res.Code, res.Body.String())
		}
		if want < 300 && res.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("group data must not be cached")
		}
	}

	chat := types.NewJID("123", types.GroupServer)
	server.SetGroupReply(waBinary.Node{Tag: "group", Attrs: waBinary.Attrs{"id": chat.User, "subject": "example"}, Content: []waBinary.Node{{Tag: "locked"}}})
	check("PATCH", group+"name", `{"name":"example"}`, 204, "")
	check("PATCH", group+"description", `{"description":""}`, 204, "")
	check("GET", group+"permissions", "", 200, `"only_admins_can_edit":true`)
	check("PATCH", group+"permissions", `{"permission":"only_admins_can_edit","enabled":false}`, 204, "")
	check("PATCH", group+"permissions", `{"permission":"only_admins_can_send","enabled":true}`, 204, "")
	check("PATCH", group+"permissions", `{"permission":"only_admins_can_add","enabled":false}`, 204, "")
	check("PATCH", group+"permissions", `{"permission":"join_approval_required","enabled":true}`, 204, "")
	check("DELETE", group+"photo", "", 204, "")
	check("PATCH", group+"name", `{"name":"   "}`, 400, "invalid_input")
	check("PATCH", group+"name", `{"name":"abcdefghijklmnopqrstuvwxyz"}`, 400, "invalid_input")
	check("PATCH", group+"description", `{}`, 400, "invalid_input")
	check("PATCH", group+"description", `{"description":null}`, 400, "invalid_input")
	check("PATCH", group+"description", `{"description":"`+strings.Repeat("x", 2049)+`"}`, 400, "invalid_input")
	check("PATCH", group+"permissions", `{"permission":"only_admins_can_edit"}`, 400, "invalid_input")
	check("PATCH", group+"permissions", `{"permission":"other","enabled":true}`, 400, "invalid_input")
	check("PATCH", group+"permissions", `{"permission":"only_admins_can_edit","enabled":true,"other":true}`, 400, "invalid_input")
	check("POST", "123@lid/leave", "", 400, "invalid_input")
	check("POST", "invites/join", `{"link":"https://chat.whatsapp.com.invalid/secretExample"}`, 400, "invalid_input")
	check("POST", "invites/preview", `{"link":"https://chat.whatsapp.com/secretExample?private=1"}`, 400, "invalid_input")
	check("POST", "invites/preview", `{"link":"https://chat.whatsapp.com/secretExample"}`, 200, `"name":"example"`)
	server.SetGroupReply(waBinary.Node{Tag: "membership_approval_request", Attrs: waBinary.Attrs{"jid": chat}})
	check("POST", "invites/join", `{"link":"https://chat.whatsapp.com/secretExample"}`, 200, `"jid":"123@g.us"`)
	person := types.NewJID("321", types.HiddenUserServer)
	server.SetGroupReply(waBinary.Node{Tag: "membership_approval_request", Attrs: waBinary.Attrs{"jid": person}})
	check("POST", "invites/join", `{"link":"https://chat.whatsapp.com/secretExample"}`, 502, "remote_failure")
	if strings.Contains(logs.String(), "secretExample") {
		t.Fatal("invite logged")
	}
	server.SetGroupReply(waBinary.Node{Tag: "membership_approval_requests", Content: []waBinary.Node{{
		Tag: "membership_approval_request", Attrs: waBinary.Attrs{"jid": person, "request_time": "1700000000"},
	}}})
	check("GET", group+"requests", "", 200, `"jid":"321@lid"`)
	check("PATCH", group+"requests/321@lid", `{"action":"other"}`, 400, "invalid_input")
	check("PATCH", group+"requests/123@g.us", `{"action":"approve"}`, 400, "invalid_input")
	reply := func(action string, attrs waBinary.Attrs) {
		server.SetGroupReply(waBinary.Node{Tag: "membership_requests_action", Content: []waBinary.Node{{
			Tag: action, Content: []waBinary.Node{{Tag: "participant", Attrs: attrs}},
		}}})
	}
	for _, action := range []string{"approve", "reject"} {
		reply(action, waBinary.Attrs{"jid": person})
		check("PATCH", group+"requests/321@lid", `{"action":"`+action+`"}`, 204, "")
	}
	reply("approve", waBinary.Attrs{"jid": person, "error": "403"})
	check("PATCH", group+"requests/321@lid", `{"action":"approve"}`, 403, "group_admin_forbidden")
	reply("approve", waBinary.Attrs{"jid": person})
	check("PATCH", group+"requests/111@lid", `{"action":"approve"}`, 502, "remote_failure")
	check("POST", group+"leave", "", 204, "")
}
