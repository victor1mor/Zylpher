package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
	"github.com/victor1mor/Zylpher/internal/session"
)

type statusActionEngine struct {
	*engine.Fake
	requests []domain.StatusAction
}

func (e *statusActionEngine) InteractWithStatus(_ context.Context, _ domain.Session, request domain.StatusAction) error {
	e.requests = append(e.requests, request)
	return nil
}

func TestStatusActions(t *testing.T) {
	e := &statusActionEngine{Fake: engine.NewFake()}
	router := NewRouter(nil, session.NewManager(), e, nil)
	doJSON[domain.Session](t, router, "POST", "/sessions", `{"name":"test"}`, 201)
	doJSON[domain.Session](t, router, "POST", "/sessions/test/start", "", 200)
	const base = "/sessions/test/statuses"
	for _, suffix := range []string{"", "/audience"} {
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest("GET", base+suffix, nil))
		if res.Code != 200 || res.Header().Get("Cache-Control") != "no-store" || len(e.requests) != 0 {
			t.Fatalf("unsafe GET %q: %v, %v", suffix, res, e.requests)
		}
	}
	for _, tc := range []struct {
		action, body string
		code         int
	}{
		{"view", `{"from":"12345@lid"}`, 204},
		{"reply", `{"from":"12345@lid","text":"resposta"}`, 204},
		{"reaction", `{"from":"12345@lid","emoji":"👍"}`, 204},
		{"reaction", `{"from":"12345@lid","emoji":""}`, 204},
		{"view", `{"from":"12345@g.us"}`, 400},
		{"view", `{"from":"12345@lid","text":"extra"}`, 400},
		{"reply", `{"from":"12345@lid","text":" "}`, 400},
		{"reaction", `{"from":"12345@lid","emoji":null}`, 400},
		{"reaction", `{"from":"12345@lid","emoji":"bad"}`, 400},
	} {
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest("POST", base+"/STATUS/"+tc.action, strings.NewReader(tc.body)))
		if res.Code != tc.code {
			t.Fatalf("%s %+v: %d %s", tc.action, tc.body, res.Code, res.Body)
		}
	}
	if len(e.requests) != 4 || e.requests[0].Action != "view" || e.requests[0].From != "12345@lid" ||
		e.requests[1].Text != "resposta" || e.requests[2].Emoji != "👍" || e.requests[3].Emoji != "" {
		t.Fatalf("unexpected sends: %+v", e.requests)
	}
}
