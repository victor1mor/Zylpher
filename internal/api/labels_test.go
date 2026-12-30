package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
)

type labelTestEngine struct {
	*engine.Fake
	changes []domain.LabelChange
}

func (e *labelTestEngine) BusinessLabels(ctx context.Context, s domain.Session, c *domain.LabelChange) ([]domain.BusinessLabel, error) {
	if s.Name != "demo" {
		return nil, domain.ErrSessionNotWorking
	}
	if c == nil {
		return []domain.BusinessLabel{{ID: "7", Name: "Pedidos", Revision: "v", Color: 4}}, nil
	}
	if c.Revision != "v" || c.ID != "7" {
		return nil, domain.ErrConflict
	}
	e.changes = append(e.changes, *c)
	return nil, nil
}

func TestLabelHTTP(t *testing.T) {
	fake := &labelTestEngine{Fake: engine.NewFake()}
	router := NewRouter(nil, nil, fake, nil)
	const path = "/sessions/demo/labels"
	doJSON[domain.Session](t, router, "POST", "/sessions", `{"name":"demo"}`, 201)
	doJSON[domain.ErrorResponse](t, router, "GET", path, "", 409)
	doJSON[domain.Session](t, router, "POST", "/sessions/demo/start", "", 200)
	labels := doJSON[[]domain.BusinessLabel](t, router, "GET", path, "", 200)
	if len(labels) != 1 || labels[0].Revision != "v" {
		t.Fatal(labels)
	}
	const set = `{"revision":"v","labeled":true}`
	const clear = `{"revision":"v","labeled":false}`
	for _, test := range []struct {
		method, relative, body string
		status                 int
	}{
		{"PATCH", "/7", `{"name":"Novo","revision":"v","deleted":true}`, 400},
		{"DELETE", "/7", "", 405},
		{"PATCH", "/8", `{"name":"Novo","revision":"v"}`, 409},
		{"PATCH", "/7", `{"name":"Novo","revision":"stale"}`, 409},
		{"PATCH", "/7", `{"name":"Novo","revision":"v"}`, 204},
		{"PUT", "/7/chats/1@g.us", `{"revision":"v"}`, 400},
		{"PUT", "/7/chats/1@g.us", set, 204},
		{"PUT", "/7/chats/1@g.us", clear, 204},
		{"PUT", "/7/chats/1@g.us/messages/M", set, 400},
		{"PUT", "/7/chats/1@lid/messages/M", set, 204},
		{"PUT", "/7/chats/1@lid/messages/M", clear, 204},
		{"PUT", "/7/chats/1@lid/messages/M", `{"labeled":false}`, 400},
		{"PUT", "/7/chats/status@broadcast", set, 400},
	} {
		req := httptest.NewRequest(test.method, path+test.relative, strings.NewReader(test.body))
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != test.status {
			t.Errorf("%s %s got %d %s", test.method, test.relative, res.Code, res.Body.String())
		}
	}
	if len(fake.changes) != 5 || fake.changes[0].Name != "Novo" || fake.changes[2].Chat != "1@g.us" || *fake.changes[2].Labeled || fake.changes[3].MessageID != "M" || !*fake.changes[3].Labeled {
		t.Fatalf("changes = %+v", fake.changes)
	}
}
