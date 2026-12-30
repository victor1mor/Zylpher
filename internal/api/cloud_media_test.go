package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/victor1mor/Zylpher/internal/cloud"
	"github.com/victor1mor/Zylpher/internal/config"
)

func TestCloudMediaAndTemplates(t *testing.T) {
	const doc = "%PDF-1.7 example"
	var uploads, sends int
	fail := false
	conf := config.Cloud{Session: "cloud", GraphVersion: "v27.0", PhoneNumberID: "123", AccessToken: "fake-token"}
	sender, err := cloud.New(conf, cloudTransport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Bearer fake-token" || r.Method != "POST" || r.URL.Host != "graph.facebook.com" {
			t.Errorf("invalid request")
		}
		reply := `{"messages":[{"id":"wamid.test"}]}`
		switch r.URL.Path {
		case "/v27.0/123/media":
			uploads++
			if err := r.ParseMultipartForm(1 << 16); err != nil {
				t.Fatal(err)
			}
			f, header, err := r.FormFile("file")
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(f)
			f.Close()
			if err != nil || string(data) != doc || header.Header.Get("Content-Type") != "application/pdf" || r.FormValue("messaging_product") != "whatsapp" {
				t.Error("invalid upload")
			}
			reply = `{"id":"1234"}`
			if fail {
				reply = `{"id":"bad"}`
			}
		case "/v27.0/123/messages":
			sends++
			payload, err := io.ReadAll(r.Body)
			if err != nil || !json.Valid(payload) {
				t.Fatal("bad payload")
			}
			if !(bytes.Contains(payload, []byte(`"document":{"caption":"teste","filename":"a.pdf","id":"1234"}`)) || bytes.Contains(payload, []byte(`"components":[{"parameters":[{"text":"pedido","type":"text"}],"type":"body"}]`))) {
				t.Errorf("payload %s", payload)
			}
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouterWithCloud(nil, nil, nil, nil, nil, sender)
	post := func(path, mt, body string, status int) {
		t.Helper()
		req := httptest.NewRequest("POST", "/sessions/cloud/messages/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", mt)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != status || status == 200 && !strings.Contains(rec.Body.String(), "wamid.test") {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
	}
	const path = "media?kind=document&to=12025550123&caption=teste&file_name=a.pdf"
	post(path, "application/pdf", doc, 200)
	post(path+"&view_once=true", "application/pdf", doc, 400)
	post("media?kind=image&to=12025550123&view_once=true", "image/jpeg", doc, 400)
	post("media?kind=image&to=12025550123", "image/jpeg", doc, 400)
	post("media?kind=document&to=123@g.us", "application/pdf", doc, 400)
	post("template/custom", "application/json", `{"to":"12025550123","name":"confirma","language":"pt_BR","parameters":["pedido"]}`, 200)
	post("template/custom", "application/json", `{"to":"12025550123","name":"confirma"}`, 400)
	fail = true
	post(path, "application/pdf", doc, 502)
	if uploads != 2 || sends != 2 {
		t.Errorf("uploads=%d sends=%d", uploads, sends)
	}
}
