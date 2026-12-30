package api

import (
	"encoding/json"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/victor1mor/Zylpher/internal/domain"
)

func TestOpenAPIContract(t *testing.T) {
	type response struct {
		Ref     string `json:"$ref"`
		Content map[string]json.RawMessage
		Headers map[string]struct{ Required bool }
	}
	type operation struct {
		OperationID string
		Security    json.RawMessage
		Responses   map[string]response
		RequestBody struct {
			Required bool
			Content  map[string]json.RawMessage
		}
		Parameters []struct {
			Name     string
			In       string
			Required bool
		}
	}
	var spec struct {
		OpenAPI    string
		Security   []map[string][]string
		Paths      map[string]map[string]json.RawMessage
		Webhooks   map[string]map[string]operation
		Components struct {
			Responses       map[string]response
			SecuritySchemes map[string]struct{ Type, Scheme string }
		}
	}
	data, err := os.ReadFile("../../openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(spec.OpenAPI, "3.1.") {
		t.Fatalf("expected OpenAPI 3.1, got %q", spec.OpenAPI)
	}
	bearer := spec.Components.SecuritySchemes["bearerAuth"]
	if len(spec.Security) != 1 || len(spec.Security[0]) != 1 || spec.Security[0]["bearerAuth"] == nil ||
		bearer.Type != "http" || bearer.Scheme != "bearer" {
		t.Fatal("OpenAPI must require the API's Bearer key")
	}
	hook := spec.Webhooks["webhookEvent"]["post"]
	var hookSecurity []map[string][]string
	if err := json.Unmarshal(hook.Security, &hookSecurity); err != nil || hookSecurity == nil || len(hookSecurity) != 0 ||
		len(hook.Parameters) != 1 ||
		hook.Parameters[0].Name != "X-Zylpher-Signature" || hook.Parameters[0].In != "header" || !hook.Parameters[0].Required {
		t.Fatal("webhooks must require the HMAC header without API Bearer authentication")
	}

	router, store, _ := newMediaRouter(t, 1024)
	if _, err := store.Save("default", domain.ReceivedMedia{ID: "attachment", Kind: domain.MediaImage, MimeType: "image/png"}, []byte("image")); err != nil {
		t.Fatal(err)
	}
	router = RequireAPIKey(router, "test-key")

	for _, tc := range []struct {
		method, path, target, body, contentType string
		status                                  int
	}{
		{"GET", "/health", "/health", "", "", 200},
		{"GET", "/metrics", "/metrics", "", "", 200},
		{"GET", "/sessions", "/sessions", "", "", 200},
		{"POST", "/sessions", "/sessions", `{"name":"second"}`, "application/json", 201},
		{"GET", "/sessions/{name}", "/sessions/default", "", "", 200},
		{"GET", "/sessions/{name}/qr", "/sessions/default/qr", "", "", 404},
		{"POST", "/sessions/{name}/start", "/sessions/second/start", "", "", 200},
		{"POST", "/sessions/{name}/stop", "/sessions/second/stop", "", "", 200},
		{"POST", "/sessions/{name}/logout", "/sessions/second/logout", "", "", 200},
		{"POST", "/sessions/{name}/logout", "/sessions/missing/logout", "", "", 404},
		{"GET", "/sessions/{name}/groups", "/sessions/default/groups", "", "", 200},
		{"GET", "/sessions/{name}/groups", "/sessions/missing/groups", "", "", 404},
		{"GET", "/sessions/{name}/groups", "/sessions/second/groups", "", "", 409},
		{"POST", "/sessions/{name}/groups", "/sessions/default/groups", `{"name":"monitoramento","participant":"12345@lid"}`, "application/json", 201},
		{"POST", "/sessions/{name}/groups", "/sessions/second/groups", `{"name":"monitoramento","participant":"12345@lid"}`, "application/json", 409},
		{"GET", "/sessions/{name}/groups/{jid}", "/sessions/default/groups/123@g.us", "", "", 404},
		{"GET", "/sessions/{name}/groups/{jid}", "/sessions/second/groups/123@g.us", "", "", 409},
		{"GET", "/sessions/{name}/groups/{jid}/participants", "/sessions/default/groups/1@g.us/participants", "", "", 200},
		{"GET", "/sessions/{name}/groups/{jid}/participants", "/sessions/second/groups/123@g.us/participants", "", "", 409},
		{"GET", "/sessions/{name}/groups/{jid}/invite", "/sessions/default/groups/1@g.us/invite", "", "", 200},
		{"GET", "/sessions/{name}/groups/{jid}/invite", "/sessions/second/groups/123@g.us/invite", "", "", 409},
		{"POST", "/sessions/{name}/groups/{jid}/invite/revoke", "/sessions/default/groups/1@g.us/invite/revoke", "", "", 200},
		{"POST", "/sessions/{name}/groups/{jid}/invite/revoke", "/sessions/second/groups/123@g.us/invite/revoke", "", "", 409},
		{"PATCH", "/sessions/{name}/groups/{jid}/participants/{participant}", "/sessions/default/groups/1@g.us/participants/12345@lid", `{"is_admin":true}`, "application/json", 204},
		{"PATCH", "/sessions/{name}/groups/{jid}/participants/{participant}", "/sessions/default/groups/1@g.us/participants/12345@lid", `{"is_admin":false}`, "application/json", 204},
		{"POST", "/sessions/{name}/groups/{jid}/participants", "/sessions/default/groups/1@g.us/participants", `{"jid":"98765@lid"}`, "application/json", 200},
		{"DELETE", "/sessions/{name}/groups/{jid}/participants/{participant}", "/sessions/default/groups/1@g.us/participants/98765@lid", "", "", 204},
		{"GET", "/sessions/{name}/contacts", "/sessions/default/contacts", "", "", 200},
		{"GET", "/sessions/{name}/contacts", "/sessions/missing/contacts", "", "", 404},
		{"GET", "/sessions/{name}/contacts", "/sessions/second/contacts", "", "", 409},
		{"GET", "/sessions/{name}/statuses", "/sessions/default/statuses", "", "", 200},
		{"GET", "/sessions/{name}/statuses", "/sessions/second/statuses", "", "", 409},
		{"GET", "/sessions/{name}/statuses/audience", "/sessions/default/statuses/audience", "", "", 200},
		{"POST", "/sessions/{name}/statuses/{id}/view", "/sessions/default/statuses/STATUS1/view", `{"from":"12345@lid"}`, "application/json", 404},
		{"POST", "/sessions/{name}/statuses/{id}/reply", "/sessions/default/statuses/STATUS1/reply", `{"from":"12345@lid","text":"oi"}`, "application/json", 404},
		{"POST", "/sessions/{name}/statuses/{id}/reaction", "/sessions/default/statuses/STATUS1/reaction", `{"from":"12345@lid","emoji":""}`, "application/json", 404},
		{"GET", "/sessions/{name}/chats", "/sessions/default/chats", "", "", 200},
		{"GET", "/sessions/{name}/chats", "/sessions/missing/chats", "", "", 404},
		{"GET", "/sessions/{name}/chats", "/sessions/second/chats", "", "", 409},
		{"GET", "/sessions/{name}/chats/{jid}/messages", "/sessions/default/chats/12345@lid/messages", "", "", 409},
		{"GET", "/sessions/{name}/chats/{jid}/messages", "/sessions/default/chats/12345@lid/messages?cursor=invalid", "", "", 400},
		{"GET", "/sessions/{name}/chats/{jid}/messages", "/sessions/missing/chats/12345@lid/messages", "", "", 404},
		{"POST", "/sessions/{name}/chats/disappearing", "/sessions/default/chats/disappearing", `{"chat":"12345@lid","seconds":0}`, "application/json", 204},
		{"POST", "/sessions/{name}/chats/disappearing", "/sessions/default/chats/disappearing", `{"chat":"12345@g.us","seconds":86400}`, "application/json", 204},
		{"POST", "/sessions/{name}/chats/disappearing", "/sessions/default/chats/disappearing", `{"chat":"12345@lid","seconds":300}`, "application/json", 400},
		{"POST", "/sessions/{name}/chats/disappearing", "/sessions/default/chats/disappearing", `{"chat":"12345@lid","seconds":0,"only_local":true}`, "application/json", 400},
		{"POST", "/sessions/{name}/statuses/{id}/reply", "/sessions/default/statuses/STATUS1/reply", `{"from":"12345@lid","text":"oi","view_once":true}`, "application/json", 400},
		{"POST", "/sessions/{name}/chats/disappearing", "/sessions/default/chats/disappearing", `{"chat":"12345@lid"}`, "application/json", 400},
		{"POST", "/sessions/{name}/chats/disappearing", "/sessions/second/chats/disappearing", `{"chat":"12345@lid","seconds":0}`, "application/json", 409},
		{"POST", "/sessions/{name}/chats/archive", "/sessions/default/chats/archive", `{"chat":"12345@lid","archived":true}`, "application/json", 204},
		{"POST", "/sessions/{name}/chats/archive", "/sessions/default/chats/archive", `{"chat":"12345@lid","archived":false}`, "application/json", 204},
		{"POST", "/sessions/{name}/chats/archive", "/sessions/default/chats/archive", `{"chat":"12345@lid"}`, "application/json", 400},
		{"POST", "/sessions/{name}/chats/archive", "/sessions/default/chats/archive", `{"chat":"12345@g.us","archived":true}`, "application/json", 204},
		{"POST", "/sessions/{name}/chats/archive", "/sessions/default/chats/archive", `{"chat":"12345@invalid","archived":true}`, "application/json", 400},
		{"POST", "/sessions/{name}/chats/archive", "/sessions/second/chats/archive", `{"chat":"12345@lid","archived":true}`, "application/json", 409},
		{"POST", "/sessions/{name}/numbers/check", "/sessions/default/numbers/check", `{"phone":"+12025550123"}`, "application/json", 200},
		{"POST", "/sessions/{name}/numbers/check", "/sessions/default/numbers/check", `{"phone":"123"}`, "application/json", 400},
		{"POST", "/sessions/{name}/numbers/check", "/sessions/second/numbers/check", `{"phone":"+12025550123"}`, "application/json", 409},
		{"POST", "/sessions/{name}/messages/read", "/sessions/default/messages/read", `{"id":"MESSAGE1","chat":"12345@lid"}`, "application/json", 204},
		{"POST", "/sessions/{name}/messages/read", "/sessions/default/messages/read", `{"id":"MESSAGE2","chat":"12025550123@s.whatsapp.net"}`, "application/json", 204},
		{"POST", "/sessions/{name}/messages/read", "/sessions/default/messages/read", `{"id":"","chat":"12345@lid"}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/read", "/sessions/default/messages/read", `{"id":"MESSAGE1","chat":"12345@g.us"}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/read", "/sessions/default/messages/read", `{"id":"MESSAGE1","sender":"9876@lid","chat":"12345@g.us"}`, "application/json", 204},
		{"POST", "/sessions/{name}/messages/read", "/sessions/default/messages/read", `{"id":"MESSAGE1","chat":"12025550123"}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/read", "/sessions/second/messages/read", `{"id":"MESSAGE1","chat":"12345@lid"}`, "application/json", 409},
		{"POST", "/sessions/{name}/presence", "/sessions/default/presence", `{"chat":"12345@lid","state":"composing"}`, "application/json", 204},
		{"POST", "/sessions/{name}/presence", "/sessions/default/presence", `{"chat":"12025550123@s.whatsapp.net","state":"paused"}`, "application/json", 204},
		{"POST", "/sessions/{name}/presence", "/sessions/default/presence", `{"chat":"12345@lid","state":"available"}`, "application/json", 400},
		{"POST", "/sessions/{name}/presence", "/sessions/default/presence", `{"chat":"12345@g.us","state":"composing"}`, "application/json", 204},
		{"POST", "/sessions/{name}/presence", "/sessions/default/presence", `{"chat":"12345@invalid","state":"composing"}`, "application/json", 400},
		{"POST", "/sessions/{name}/presence", "/sessions/second/presence", `{"chat":"12345@lid","state":"composing"}`, "application/json", 409},
		{"POST", "/sessions/{name}/messages/text", "/sessions/default/messages/text", `{"to":"12345@lid","text":"oi"}`, "application/json", 200},
		{"POST", "/sessions/{name}/messages/text", "/sessions/default/messages/text", `{"to":"120363012345678901@g.us","text":"oi"}`, "application/json", 200},
		{"POST", "/sessions/{name}/messages/text", "/sessions/default/messages/text", `{"to":"12345@lid","text":"Resposta","context":{"reply_to":{"id":"ORIGINAL","text":"oi"}}}`, "application/json", 200},
		{"POST", "/sessions/{name}/messages/text", "/sessions/default/messages/text", `{"to":"12345@g.us","text":"@all @54321 https://example.org/","context":{"reply_to":{"id":"ORIGINAL","sender":"54321@lid","text":"oi"},"forward":{"count":2},"link":{"url":"https://example.org/","title":"Exemplo"},"mentions":["54321@lid"],"mention_all":true}}`, "application/json", 200},
		{"POST", "/sessions/{name}/messages/text", "/sessions/default/messages/text", `{"to":"12345@g.us","text":"Resposta","context":{"reply_to":{"id":"ORIGINAL","text":"oi"}}}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/text", "/sessions/default/messages/text", `{"to":"12345@lid","text":"@54321 oi","context":{"mentions":["54321@lid"]}}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/text", "/sessions/default/messages/text", `{"to":"12345@g.us","text":"@all oi","context":{"mentions":["54321@g.us"]}}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/text", "/sessions/default/messages/text", `{"to":"12345@lid","text":"@all oi","context":{"mention_all":true}}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/text", "/sessions/default/messages/text", `{"to":"12345@g.us","text":"oi","context":{"mention_all":true}}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/text", "/sessions/default/messages/text", `{"to":"12345@lid","text":"https://example.org/","context":{"link":{"url":"https://example.com/","title":"Exemplo"}}}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/text", "/sessions/default/messages/text", `{"to":"12345@lid","text":"mailto:teste@example.org","context":{"link":{"url":"mailto:teste@example.org","title":"Exemplo"}}}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/text", "/sessions/default/messages/text", `{"to":"12345@lid","text":"oi","context":{"forward":{"count":4294967295}}}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/edit", "/sessions/default/messages/edit", `{"id":"MESSAGE1","chat":"12345@lid","text":"editado"}`, "application/json", 204},
		{"POST", "/sessions/{name}/messages/edit", "/sessions/default/messages/edit", `{"id":"bad id","chat":"12345@lid","text":"editado"}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/edit", "/sessions/default/messages/edit", `{"id":"MESSAGE1","chat":"12345@g.us","text":"editado"}`, "application/json", 204},
		{"POST", "/sessions/{name}/messages/edit", "/sessions/default/messages/edit", `{"id":"MESSAGE1","chat":"12025550123","text":"editado"}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/edit", "/sessions/default/messages/edit", `{"id":"MESSAGE1","chat":"invalido@g.us","text":"editado"}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/edit", "/sessions/default/messages/edit", `{"id":"MESSAGE1","chat":"12345@lid","text":"  "}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/edit", "/sessions/second/messages/edit", `{"id":"MESSAGE1","chat":"12345@lid","text":"editado"}`, "application/json", 409},
		{"POST", "/sessions/{name}/messages/revoke", "/sessions/default/messages/revoke", `{"id":"MESSAGE1","chat":"12345@lid"}`, "application/json", 204},
		{"POST", "/sessions/{name}/messages/revoke", "/sessions/default/messages/revoke", `{"id":"bad id","chat":"12345@lid"}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/revoke", "/sessions/default/messages/revoke", `{"id":"MESSAGE1","chat":"12345@g.us"}`, "application/json", 204},
		{"POST", "/sessions/{name}/messages/revoke", "/sessions/default/messages/revoke", `{"id":"MESSAGE1","chat":"12025550123"}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/revoke", "/sessions/default/messages/revoke", `{"id":"MESSAGE1","chat":"invalido@g.us"}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/revoke", "/sessions/second/messages/revoke", `{"id":"MESSAGE1","chat":"12345@lid"}`, "application/json", 409},
		{"POST", "/sessions/{name}/messages/reaction", "/sessions/default/messages/reaction", `{"id":"MESSAGE1","chat":"12345@lid","emoji":"👍"}`, "application/json", 204},
		{"POST", "/sessions/{name}/messages/reaction", "/sessions/default/messages/reaction", `{"id":"MESSAGE1","chat":"12025550123@s.whatsapp.net","emoji":"👩🏽‍💻"}`, "application/json", 204},
		{"POST", "/sessions/{name}/messages/reaction", "/sessions/default/messages/reaction", `{"id":"MESSAGE1","chat":"12345@g.us","emoji":"👍","sender":"54321@lid"}`, "application/json", 204},
		{"POST", "/sessions/{name}/messages/reaction", "/sessions/default/messages/reaction", `{"id":"MESSAGE1","chat":"12345@g.us","emoji":"👍"}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/reaction", "/sessions/default/messages/reaction", `{"id":"MESSAGE1","chat":"12345@g.us","emoji":"👍","sender":"12345@g.us"}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/reaction", "/sessions/default/messages/reaction", `{"id":"bad id","chat":"12345@lid","emoji":"👍"}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/reaction", "/sessions/default/messages/reaction", `{"id":"MESSAGE1","chat":"12345@lid","emoji":""}`, "application/json", 204},
		{"POST", "/sessions/{name}/messages/reaction", "/sessions/default/messages/reaction", `{"id":"MESSAGE1","chat":"12345@g.us","sender":"54321@lid","emoji":""}`, "application/json", 204},
		{"POST", "/sessions/{name}/messages/reaction", "/sessions/default/messages/reaction", `{"id":"MESSAGE1","chat":"12345@lid"}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/reaction", "/sessions/default/messages/reaction", `{"id":"MESSAGE1","chat":"12345@lid","emoji":null}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/reaction", "/sessions/default/messages/reaction", `{"id":"MESSAGE1","chat":"12345@g.us","sender":"54321@lid"}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/reaction", "/sessions/default/messages/reaction", `{"id":"MESSAGE1","chat":"12345@g.us","sender":"54321@lid","emoji":null}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/reaction", "/sessions/default/messages/reaction", `{"id":"MESSAGE1","chat":"12345@lid","emoji":"texto"}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/reaction", "/sessions/default/messages/reaction", `{"id":"MESSAGE1","chat":"12345@lid","emoji":"👍👍"}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/reaction", "/sessions/second/messages/reaction", `{"id":"MESSAGE1","chat":"12345@lid","emoji":"👍"}`, "application/json", 409},
		{"POST", "/sessions/{name}/messages/location", "/sessions/default/messages/location", `{"to":"12345@lid","latitude":0,"longitude":0}`, "application/json", 200},
		{"POST", "/sessions/{name}/messages/location", "/sessions/default/messages/location", `{"to":"12345@lid","longitude":0}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/location", "/sessions/default/messages/location", `{"to":"12345@lid","latitude":91,"longitude":0}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/location", "/sessions/second/messages/location", `{"to":"12345@lid","latitude":0,"longitude":0}`, "application/json", 409},
		{"POST", "/sessions/{name}/messages/contact", "/sessions/default/messages/contact", `{"to":"12345@lid","name":"Teste","phone":"+12025550123"}`, "application/json", 200},
		{"POST", "/sessions/{name}/messages/contact", "/sessions/default/messages/contact", `{"to":"12345@lid","name":"Teste\nTEL:123","phone":"+12025550123"}`, "application/json", 400},
		{"GET", "/sessions/{name}/chats/{jid}/polls/{id}", "/sessions/default/chats/12345@lid/polls/POLL", "", "", 409},
		{"POST", "/sessions/{name}/chats/{jid}/polls/{id}/close-tally", "/sessions/default/chats/12345@lid/polls/POLL/close-tally", "{}", "application/json", 409},
		{"POST", "/sessions/{name}/chats/{jid}/polls/{id}/close-tally", "/sessions/default/chats/12345@lid/polls/POLL/close-tally", `{"close_at":null}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/poll", "/sessions/default/messages/poll", `{"to":"12345@lid","question":"Qual?","options":["A","B"],"anonymous":true}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/poll", "/sessions/default/messages/poll", `{"to":"12345@lid","question":"Qual?","options":["A","B"]}`, "application/json", 200},
		{"POST", "/sessions/{name}/messages/poll", "/sessions/default/messages/poll", `{"to":"12345@lid","question":"Qual?","options":["A"," A "]}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/poll/vote", "/sessions/default/messages/poll/vote", `{"to":"12345@lid","poll_id":"POLL1","creator":"12345@lid","options":["A"]}`, "application/json", 200},
		{"POST", "/sessions/{name}/messages/poll/vote", "/sessions/default/messages/poll/vote", `{"to":"12345@lid","poll_id":"POLL1","options":[]}`, "application/json", 200},
		{"POST", "/sessions/{name}/messages/poll/vote", "/sessions/default/messages/poll/vote", `{"to":"12345@lid","poll_id":"POLL1"}`, "application/json", 400},
		{"POST", "/sessions/{name}/messages/album", "/sessions/default/messages/album?to=12345%40lid", "bad multipart", "multipart/form-data", 400},
		{"POST", "/sessions/{name}/messages/media", "/sessions/default/messages/media?to=12345%40lid&kind=image&view_once=true", "image", "image/png", 200},
		{"POST", "/sessions/{name}/messages/media", "/sessions/default/messages/media?to=12345%40lid&kind=image&view_once=bad", "image", "image/png", 400},
		{"POST", "/sessions/{name}/messages/media", "/sessions/default/messages/media?to=12345%40lid&kind=image", "image", "image/png", 200},
		{"POST", "/sessions/{name}/messages/media", "/sessions/default/messages/media?to=12345%40lid&kind=image", strings.Repeat("x", 1025), "image/png", 413},
		{"POST", "/sessions/{name}/messages/media", "/sessions/default/messages/media?to=12345%40lid&kind=sticker", "not-webp", "image/webp", 400},
		{"GET", "/sessions/{name}/media/{id}", "/sessions/default/media/attachment", "", "", 200},
		{"DELETE", "/sessions/{name}/media/{id}", "/sessions/default/media/attachment", "", "", 204},
		{"GET", "/sessions/{name}/media/{id}", "/sessions/default/media/attachment", "", "", 404},
		{"DELETE", "/sessions/{name}", "/sessions/default", "", "", 409},
		{"DELETE", "/sessions/{name}", "/sessions/second", "", "", 204},
		{"DELETE", "/sessions/{name}", "/sessions/second", "", "", 404},
	} {
		t.Run(tc.method+" "+tc.path+"/"+strconv.Itoa(tc.status), func(t *testing.T) {
			var op operation
			if err := json.Unmarshal(spec.Paths[tc.path][strings.ToLower(tc.method)], &op); err != nil {
				t.Fatalf("undocumented operation: %v", err)
			}
			if op.OperationID == "" || op.Security != nil {
				t.Fatal("operation must have an ID and inherit Bearer authentication")
			}
			if tc.body != "" && (!op.RequestBody.Required || op.RequestBody.Content[tc.contentType] == nil) {
				t.Fatalf("undocumented request body of type %q", tc.contentType)
			}

			for _, status := range []int{http.StatusUnauthorized, tc.status} {
				req := httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.body))
				req.Header.Set("Content-Type", tc.contentType)
				if status != http.StatusUnauthorized {
					req.Header.Set("Authorization", "Bearer test-key")
				}
				res := httptest.NewRecorder()
				router.ServeHTTP(res, req)
				if res.Code != status {
					t.Fatalf("HTTP status = %d, want %d: %s", res.Code, status, res.Body)
				}
				doc, ok := op.Responses[strconv.Itoa(status)]
				if doc.Ref != "" {
					doc, ok = spec.Components.Responses[strings.TrimPrefix(doc.Ref, "#/components/responses/")]
				}
				if !ok {
					t.Fatalf("undocumented response for HTTP %d", status)
				}
				if status == http.StatusNoContent {
					if len(doc.Content) != 0 || res.Body.Len() != 0 {
						t.Fatal("204 must have no content")
					}
					continue
				}
				contentType, _, err := mime.ParseMediaType(res.Header().Get("Content-Type"))
				if err != nil || (doc.Content[contentType] == nil && doc.Content["*/*"] == nil) {
					t.Fatalf("undocumented Content-Type %q for HTTP %d", res.Header().Get("Content-Type"), status)
				}
				for name, header := range doc.Headers {
					if header.Required && res.Header().Get(name) == "" {
						t.Errorf("missing documented response header %q", name)
					}
				}
			}
		})
	}
}

func TestOpenAPIDocumentsRecipientNotOnWhatsApp(t *testing.T) {
	var spec struct {
		Paths map[string]map[string]json.RawMessage
	}
	var op struct {
		Responses map[string]struct {
			Ref string `json:"$ref"`
		}
	}
	data, err := os.ReadFile("../../openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(spec.Paths["/sessions/{name}/messages/text"]["post"], &op); err != nil {
		t.Fatal(err)
	}
	got := op.Responses["422"].Ref
	if got != "#/components/responses/RecipientNotOnWhatsApp" {
		t.Fatalf("text send 422 = %q", got)
	}
}
