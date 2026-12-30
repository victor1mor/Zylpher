package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
	"github.com/victor1mor/Zylpher/internal/session"
	"go.mau.fi/whatsmeow/types"
)

type socialFixture struct {
	*engine.Fake
	t    *testing.T
	seen []string
	deny bool
}

func (f *socialFixture) Social(s domain.Session) (engine.Social, error) {
	if s.Name != "demo" || s.Status != domain.SessionWorking {
		f.t.Fatal("unrelated or stopped session")
	}
	return f, nil
}
func (f *socialFixture) called(action string, jid types.JID) {
	f.seen = append(f.seen, action)
	if !jid.IsEmpty() && jid.String() != "7@newsletter" && jid.String() != "8@g.us" {
		f.t.Fatal("unexpected target")
	}
}
func (f *socialFixture) Channels(context.Context) ([]domain.Channel, error) {
	f.called("list", types.EmptyJID)
	return []domain.Channel{}, nil
}
func (f *socialFixture) Channel(_ context.Context, jid types.JID) (domain.Channel, error) {
	f.called("get", jid)
	return domain.Channel{JID: jid.String()}, nil
}
func (f *socialFixture) PreviewChannel(_ context.Context, invite string) (domain.Channel, error) {
	if invite != "code" {
		f.t.Fatal("wrong invite")
	}
	f.called("preview", types.EmptyJID)
	return domain.Channel{}, nil
}
func (f *socialFixture) CreateChannel(_ context.Context, name, description string) (domain.Channel, error) {
	if name != "one" || description != "two" {
		f.t.Fatal("wrong name or description")
	}
	f.called("create", types.EmptyJID)
	return domain.Channel{}, nil
}
func (f *socialFixture) SetChannelFollowing(_ context.Context, jid types.JID, follow bool) error {
	if follow {
		f.called("follow", jid)
	} else {
		f.called("unfollow", jid)
	}
	return nil
}
func (f *socialFixture) SetChannelMute(_ context.Context, jid types.JID, mute bool) error {
	if mute {
		f.t.Fatal("wrong mute state")
	}
	f.called("mute", jid)
	return nil
}
func (f *socialFixture) ChannelMessages(_ context.Context, jid types.JID, count, cursor int, updates bool) ([]domain.ChannelMessage, error) {
	if count != 10 || cursor != 3 {
		f.t.Fatal("wrong cursor")
	}
	if updates {
		f.called("updates", jid)
	} else {
		f.called("messages", jid)
	}
	return []domain.ChannelMessage{}, nil
}
func (f *socialFixture) ReactChannel(_ context.Context, jid types.JID, id int, emoji string) error {
	if id != 1 || emoji != "" {
		f.t.Fatal("wrong reaction")
	}
	f.called("react", jid)
	return nil
}
func (f *socialFixture) ViewChannel(_ context.Context, jid types.JID, id int) error {
	if id != 1 {
		f.t.Fatal("wrong view")
	}
	f.called("view", jid)
	return nil
}
func (f *socialFixture) PostChannel(_ context.Context, jid types.JID, id, text string, revoke bool) (domain.ChannelPost, error) {
	if f.deny {
		return domain.ChannelPost{}, engine.ErrChannelForbidden
	}
	switch {
	case revoke && id == "msg" && text == "":
		f.called("delete", jid)
	case !revoke && id == "msg" && text == "new":
		f.called("edit", jid)
	case !revoke && id == "" && text == "new":
		f.called("post", jid)
	default:
		f.t.Fatal("wrong publication parameters")
	}
	return domain.ChannelPost{ID: "msg"}, nil
}
func (f *socialFixture) Communities(context.Context) ([]domain.Group, error) {
	f.called("communities", types.EmptyJID)
	return []domain.Group{}, nil
}
func (f *socialFixture) Community(_ context.Context, jid types.JID) (domain.Community, error) {
	f.called("community", jid)
	return domain.Community{}, nil
}
func (f *socialFixture) CreateCommunityGroup(_ context.Context, jid types.JID, name string) (domain.Group, error) {
	if name != "one" {
		f.t.Fatal("wrong group name")
	}
	if jid.IsEmpty() {
		f.called("parent", jid)
	} else {
		f.called("child", jid)
	}
	return domain.Group{}, nil
}
func (f *socialFixture) SetCommunityLink(_ context.Context, parent, child types.JID, link bool) error {
	if child.String() != "9@g.us" {
		f.t.Fatal("wrong child")
	}
	if link {
		f.called("link", parent)
	} else {
		f.called("unlink", parent)
	}
	return nil
}

func TestSocialRoutes(t *testing.T) {
	ctx := t.Context()
	driver := &socialFixture{Fake: engine.NewFake(), t: t}
	manager := session.NewManagerWithEngine(driver)
	if _, err := manager.Create(ctx, "demo"); err != nil {
		t.Fatal(err)
	}
	router := RequireAPIKey(NewRouter(nil, manager, driver, nil), "local")
	run := func(method, path, body string, want int) {
		t.Helper()
		req := httptest.NewRequest(method, "/sessions/demo/"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer local")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: HTTP %d, want %d, %s", method, path, w.Code, want, w.Body.String())
		}
	}
	run("GET", "channels", "", 409)
	if _, err := manager.Start(ctx, "demo"); err != nil {
		t.Fatal(err)
	}
	const channel = "channels/7@newsletter"
	const community = "communities/8@g.us"
	for _, tc := range []struct {
		method, path, body, action string
		status                     int
	}{
		{"GET", "channels", "", "list", 200},
		{"POST", "channels", `{"name":"one","description":"two"}`, "create", 201},
		{"POST", "channels/preview", `{"invite":"code"}`, "preview", 200},
		{"GET", channel, "", "get", 200},
		{"PUT", channel + "/follow", "", "follow", 204},
		{"DELETE", channel + "/follow", "", "unfollow", 204},
		{"PATCH", channel + "/mute", `{"muted":false}`, "mute", 204},
		{"GET", channel + "/messages?limit=10&before=3", "", "messages", 200},
		{"GET", channel + "/updates?limit=10&after=3", "", "updates", 200},
		{"POST", channel + "/messages", `{"text":"new"}`, "post", 200},
		{"PATCH", channel + "/messages/msg", `{"text":"new"}`, "edit", 200},
		{"DELETE", channel + "/messages/msg", "", "delete", 200},
		{"POST", channel + "/messages/1/reaction", `{"emoji":""}`, "react", 204},
		{"POST", channel + "/messages/1/view", "", "view", 204},
		{"GET", "communities", "", "communities", 200},
		{"POST", "communities", `{"name":"one"}`, "parent", 201},
		{"GET", community, "", "community", 200},
		{"POST", community + "/groups", `{"name":"one"}`, "child", 201},
		{"PUT", community + "/groups/9@g.us", "", "link", 204},
		{"DELETE", community + "/groups/9@g.us", "", "unlink", 204},
	} {
		driver.seen = nil
		run(tc.method, tc.path, tc.body, tc.status)
		if len(driver.seen) != 1 || driver.seen[0] != tc.action {
			t.Fatalf("wanted %s, got %v", tc.action, driver.seen)
		}
	}
	driver.seen = nil
	run("GET", "channels/7@g.us", "", 400)
	run("GET", channel+"/updates?before=1", "", 400)
	run("GET", channel+"/messages?limit=101", "", 400)
	run("GET", channel+"/messages?limit=2&limit=3", "", 400)
	run("PATCH", channel+"/mute", `{}`, 400)
	run("POST", channel+"/messages", `{"text":"new","view_once":true}`, 400)
	run("POST", channel+"/messages", `{"text":" "}`, 400)
	run("POST", channel+"/messages/1/reaction", `{"emoji":"test"}`, 400)
	run("POST", channel+"/messages/1/reaction", `{}`, 400)
	run("POST", channel+"/messages/0/view", "", 400)
	run("POST", channel+"/messages/+1/view", "", 400)
	run("DELETE", community+"/groups/8@g.us", "", 400)
	run("PUT", community+"/groups/7@newsletter", "", 400)
	driver.deny = true
	run("POST", channel+"/messages", `{"text":"new"}`, 403)
	if len(driver.seen) != 0 {
		t.Fatal("invalid request reached client")
	}
	if _, err := manager.Stop(ctx, "demo"); err != nil && !errors.Is(err, domain.ErrSessionNotWorking) {
		t.Fatal(err)
	}
	run(http.MethodGet, "channels", "", 409)
}
