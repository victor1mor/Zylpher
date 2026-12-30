package api

import (
	"context"
	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/engine"
	"github.com/victor1mor/Zylpher/internal/session"
	"net/http"
	"testing"
)

type requestHistoryEngine struct {
	*engine.Fake
	calls int
}

func (e *requestHistoryEngine) RequestHistory(_ context.Context, s domain.Session, jid string) (string, error) {
	e.calls++
	if s.Name != "history" || jid != "111@lid" {
		return "", domain.ErrConflict
	}
	return "test-request", nil
}

func TestRequestHistoryRoute(t *testing.T) {
	eng := &requestHistoryEngine{Fake: engine.NewFake()}
	router := NewRouter(nil, session.NewManagerWithEngine(eng), eng, nil)
	const path = "/sessions/history/chats/111@lid/history/request"
	doJSON[domain.Session](t, router, http.MethodPost, "/sessions", `{"name":"history"}`, 201)
	doJSON[domain.ErrorResponse](t, router, "POST", path, "", 409)
	doJSON[domain.Session](t, router, "POST", "/sessions/history/start", "", 200)
	doJSON[domain.ErrorResponse](t, router, "POST", path, "{}", 400)
	doJSON[domain.ErrorResponse](t, router, "POST", path+"?count=100", "", 400)
	doJSON[domain.ErrorResponse](t, router, "POST", "/sessions/history/chats/status@broadcast/history/request", "", 400)
	result := doJSON[map[string]any](t, router, "POST", path, "", 202)
	if eng.calls != 1 || result["status"] != "requested" || result["request_id"] != "test-request" || result["limit"] != float64(50) {
		t.Fatalf("calls=%d result=%v", eng.calls, result)
	}
}
