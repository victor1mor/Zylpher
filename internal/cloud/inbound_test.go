package cloud

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/victor1mor/Zylpher/internal/config"
	"github.com/victor1mor/Zylpher/internal/domain"
	"github.com/victor1mor/Zylpher/internal/media"
	"github.com/victor1mor/Zylpher/internal/webhook"
)

func webhookEnv(name string) string {
	switch name {
	case "ZYLPHER_CLOUD_APP_SECRET":
		return "test-secret"
	case "ZYLPHER_CLOUD_VERIFY_TOKEN":
		return "test-verify"
	}
	return ""
}

func incomingResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), ContentLength: -1}
}

type callbackTest struct {
	events       []domain.WebhookEvent
	store        *media.Store
	handler      http.Handler
	failDispatch bool
}

func newCallback(t *testing.T, graph transport) *callbackTest {
	t.Helper()
	x := &callbackTest{store: media.NewStore(t.TempDir(), 64)}
	cfg := config.Cloud{Session: "official", GraphVersion: "v24.0", PhoneNumberID: "7", AccessToken: "test-graph"}
	if graph == nil {
		graph = func(*http.Request) (*http.Response, error) { t.Fatal("unexpected Graph request"); return nil, nil }
	}
	s, err := New(cfg, graph)
	if err != nil {
		t.Fatal(err)
	}
	dispatch := webhook.NewDispatcher("http://127.0.0.1/fixture", "local-key", &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if r.Header.Get("X-Zylpher-Signature") == "" || strings.Contains(string(data), "test-") || strings.Contains(string(data), "lookaside.fbsbx.com") {
			t.Fatal("missing local signature or leaked credential/URL")
		}
		var event domain.WebhookEvent
		if err := json.Unmarshal(data, &event); err != nil {
			t.Fatal(err)
		}
		x.events = append(x.events, event)
		if x.failDispatch {
			return incomingResponse(503, ""), nil
		}
		return incomingResponse(204, ""), nil
	})})
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(418) })
	x.handler, err = WithWebhook(next, s, dispatch, x.store, cfg, webhookEnv)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

func (x *callbackTest) post(t *testing.T, body string, want int) {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/cloud/webhook", strings.NewReader(body))
	mac := hmac.New(sha256.New, []byte("test-secret"))
	mac.Write([]byte(body))
	r.Header.Set("X-Hub-Signature-256", fmt.Sprintf("sha256=%x", mac.Sum(nil)))
	w := httptest.NewRecorder()
	x.handler.ServeHTTP(w, r)
	if w.Code != want || w.Body.Len() != 0 {
		t.Fatalf("got HTTP %d, want %d; body %q", w.Code, want, w.Body.String())
	}
}

const cloudChange = `{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"7"},%s}}`

func changes(raw ...string) string {
	return `{"object":"whatsapp_business_account","entry":[{"changes":[` + strings.Join(raw, ",") + `]}]}`
}

func TestCloudCallbackProtection(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(418) })
	off, err := WithWebhook(next, nil, nil, nil, config.Cloud{}, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	off.ServeHTTP(rec, httptest.NewRequest("GET", "/cloud/webhook", nil))
	if rec.Code != 418 {
		t.Fatal("disabled route intercepted API")
	}
	if _, err := WithWebhook(next, nil, nil, nil, config.Cloud{}, webhookEnv); err == nil {
		t.Fatal("enabled callback without Cloud")
	}
	x := newCallback(t, nil)
	qs := "?hub.mode=subscribe&hub.verify_token=test-verify&hub.challenge=00042"
	for target, want := range map[string]int{
		"/cloud/webhook" + qs: 200, "/cloud/webhook": 403, "/cloud/webhook" + qs + "&hub.challenge=2": 403,
		"/cloud/webhook" + strings.Replace(qs, "test-verify", "wrong", 1): 403,
		"/cloud/webhook" + strings.Replace(qs, "subscribe", "wrong", 1):   403,
		"/cloud/webhook/" + qs: 418, "/cloud%2Fwebhook" + qs: 418, "/sessions" + qs: 418,
	} {
		w := httptest.NewRecorder()
		x.handler.ServeHTTP(w, httptest.NewRequest("GET", target, nil))
		if w.Code != want || want == 200 && w.Body.String() != "00042" || want != 200 && w.Body.Len() > 0 {
			t.Errorf("%s returned %d %q", target, w.Code, w.Body.String())
		}
	}
	for _, method := range []string{"POST", "HEAD", "DELETE"} {
		w := httptest.NewRecorder()
		x.handler.ServeHTTP(w, httptest.NewRequest(method, "/cloud/webhook", strings.NewReader("{")))
		if method == "POST" && w.Code != 401 || method != "POST" && w.Code != 405 {
			t.Fatal("unexpected signature/method response")
		}
	}
	r := httptest.NewRequest("POST", "/cloud/webhook", strings.NewReader("{}"))
	r.Header.Set("X-Hub-Signature-256", "sha256="+strings.Repeat("0", 64))
	w := httptest.NewRecorder()
	x.handler.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal("invalid signature accepted")
	}
	x.post(t, strings.Repeat(" ", webhookLimit+1), 413)
	x.post(t, "{", 400)
	msg := fmt.Sprintf(cloudChange, `"messages":[{"from":"8","id":"wamid.1","type":"text","text":{"body":"oi"},"timestamp":"10"}]`)
	x.post(t, changes(msg, strings.Replace(msg, `"7"`, `"8"`, 1)), 403)
	x.post(t, changes(strings.Replace(msg, `"7"`, `"8","phone_number_id":"7"`, 1)), 400)
	x.post(t, changes(msg, strings.Replace(msg, `"10"`, `"-1"`, 1)), 400)
	if len(x.events) != 0 {
		t.Fatal("dispatched invalid batch")
	}
}

func TestCloudMessagesAndReceipts(t *testing.T) {
	x := newCallback(t, nil)
	body := changes(fmt.Sprintf(cloudChange, `"messages":[
		{"from_user_id":"XX.fixture","id":"wamid.in","timestamp":"10","type":"text","text":{"body":"  oi  "}},
		{"from":"8","id":"wamid.geo","timestamp":"11","type":"location","location":{"latitude":0,"longitude":1}},
		{"from":"8","id":"wamid.reaction","timestamp":"12","type":"reaction","reaction":{"message_id":"wamid.in","emoji":"!"}},
		{"from":"8","id":"wamid.private","timestamp":"13","type":"image","image":{"view_once":true,"caption":"test-private"}},
		{"from":"8","id":"wamid.temp","timestamp":"14","type":"text","context":{"ephemeral_expiration":8},"text":{"body":"test-private"}},
		{"type":"unsupported"}
	]`), fmt.Sprintf(cloudChange, `"statuses":[
		{"id":"wamid.out","timestamp":"15","status":"delivered","recipient_id":"8"},
		{"id":"wamid.out","timestamp":"16","status":"read","recipient_user_id":"XX.fixture"},
		{"id":"wamid.fail","timestamp":"17","status":"failed","errors":[{"code":7,"details":"test-private"}]}
	]`))
	x.post(t, body, 200)
	if len(x.events) != 8 {
		t.Fatalf("got %d events", len(x.events))
	}
	payload := func(i int) map[string]any {
		e := x.events[i]
		if e.Session != "official" || e.Timestamp != int64(10+i)*1000 {
			t.Fatal("invalid session or timestamp")
		}
		return e.Payload.(map[string]any)
	}
	if x.events[0].Event != "message.received" || payload(0)["from"] != "XX.fixture" || payload(0)["to"] != "7" || payload(0)["text"] != "  oi  " ||
		payload(1)["location"] == nil || payload(2)["reaction"] == nil || payload(3)["view_once"] != true || payload(3)["media"] != nil || payload(4)["disappearing"] != true {
		t.Fatal("incorrect incoming message")
	}
	if x.events[5].ID == x.events[6].ID || x.events[6].Event != "message.status" || payload(6)["id"] != "wamid.out" || payload(7)["error_codes"].([]any)[0] != float64(7) {
		t.Fatal("invalid status event")
	}
	x.post(t, body, 200)
	for i := 0; i < 8; i++ {
		if x.events[i].ID != x.events[i+8].ID {
			t.Fatal("unstable event id")
		}
	}
}

func TestCloudInboundMedia(t *testing.T) {
	const data = "abc"
	sum := sha256.Sum256([]byte(data))
	digest := base64.StdEncoding.EncodeToString(sum[:])
	source := changes(fmt.Sprintf(cloudChange, fmt.Sprintf(`"messages":[{"id":"wamid.photo","timestamp":"25","from":"8","type":"image",
		"image":{"id":"42","caption":"hi","mime_type":"image/jpeg","sha256":%q,"url":"https://example.invalid/ignored"}}]`, digest)))
	for _, mode := range []string{"ok", "redirect", "foreign", "http", "incorrect_id", "wrong_sha", "bad_meta", "too_large", "truncated", "corrupt", "surplus", "store_failure", "dispatch_failure"} {
		t.Run(mode, func(t *testing.T) {
			graph, downloads := 0, 0
			x := newCallback(t, func(r *http.Request) (*http.Response, error) {
				if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer test-graph" || r.URL.Scheme != "https" {
					t.Fatal("unsafe media request")
				}
				switch r.URL.Host {
				case "graph.facebook.com":
					graph++
					if r.URL.RequestURI() != "/v24.0/42?phone_number_id=7" {
						t.Fatal("wrong Graph lookup")
					}
					link := "https://lookaside.fbsbx.com/whatsapp_business/attachments/?mid=42"
					size, id, hash := `"3"`, "42", fmt.Sprintf("%x", sum)
					switch mode {
					case "foreign":
						link = "https://lookaside.fbsbx.com.example.invalid/whatsapp_business/attachments/"
					case "http":
						link = strings.Replace(link, "https:", "http:", 1)
					case "incorrect_id":
						id = "99"
					case "wrong_sha":
						hash = strings.Repeat("a", 64)
					case "bad_meta":
						return incomingResponse(401, "test-graph"), nil
					case "too_large":
						size = "65"
					}
					return incomingResponse(200, fmt.Sprintf(`{"url":%q,"file_size":%s,"mime_type":"image/jpeg","sha256":%q,"id":%q}`, link, size, hash, id)), nil
				case "lookaside.fbsbx.com":
					downloads++
					switch mode {
					case "redirect":
						res := incomingResponse(307, "")
						res.Header.Set("Location", "https://example.invalid/unsafe")
						return res, nil
					case "truncated":
						return incomingResponse(200, "ab"), nil
					case "corrupt":
						return incomingResponse(200, "bad"), nil
					case "surplus":
						return incomingResponse(200, "abcd"), nil
					}
					return incomingResponse(200, data), nil
				default:
					t.Fatal("token sent to an untrusted URL")
					return nil, nil
				}
			})
			if mode == "store_failure" {
				*x.store = *media.NewStore("", 64)
			}
			x.failDispatch = mode == "dispatch_failure"
			if mode == "ok" || mode == "too_large" {
				x.post(t, source, 200)
			} else {
				x.post(t, source, 503)
			}
			switch mode {
			case "too_large":
				if downloads != 0 || x.events[0].Payload.(map[string]any)["media_error"] != "too_large" {
					t.Fatal("oversize media downloaded")
				}
			case "ok", "dispatch_failure":
				x.failDispatch = false
				x.post(t, source, 200)
				m := x.events[1].Payload.(map[string]any)
				id := m["media"].(map[string]any)["id"].(string)
				info, raw, err := x.store.Open("official", id)
				if err != nil || string(raw) != data || info.Kind != domain.MediaImage || graph != 1 || downloads != 1 || m["text"] != "hi" {
					t.Fatalf("media retry failed: %v", err)
				}
			default:
				if len(x.events) > 0 {
					t.Fatal("dispatched unverified media")
				}
				if strings.Contains("foreign http incorrect_id wrong_sha bad_meta", mode) && downloads != 0 {
					t.Fatal("downloaded after invalid metadata")
				}
			}
		})
	}
}
