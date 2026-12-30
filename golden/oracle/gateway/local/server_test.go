package local

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/babyname/fate/v4/asset"
	"github.com/babyname/fate/v4/golden/oracle/conduct"
	"github.com/babyname/fate/v4/golden/oracle/gateway/sdk"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	view, _, err := asset.Open(
		filepath.Join("..", "..", "testdata", "lexicon-golden.json"),
		filepath.Join("..", "..", "testdata", "MANIFEST.json"),
	)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := sdk.NewDefaultEngine(view)
	if err != nil {
		t.Fatal(err)
	}
	srv, err := NewServer(engine, Config{ProgramVersion: "v4.3.1", Clock: func() int64 { return 0 }})
	if err != nil {
		t.Fatal(err)
	}
	return srv
}

func serve(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestRoutesAndReadOnlySemantics(t *testing.T) {
	srv := newTestServer(t)
	h := srv.Handler()
	body := `{"surname":"林","surname_strokes":{"modern":8,"traditional":8,"classical":8},"max_evaluations":10}`
	created := serve(h, http.MethodPost, "/namebooks", body)
	if created.Code != 201 {
		t.Fatalf("create status=%d body=%s", created.Code, created.Body.String())
	}
	var id struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &id); err != nil || id.Status != "queued" {
		t.Fatalf("unexpected create body: %s", created.Body.String())
	}
	status1 := serve(h, http.MethodGet, "/namebooks/"+id.ID, "")
	status2 := serve(h, http.MethodGet, "/namebooks/"+id.ID, "")
	if status1.Code != 200 || status1.Body.String() != status2.Body.String() {
		t.Fatal("GET status must be idempotent and side-effect free")
	}
	page := serve(h, http.MethodGet, "/namebooks/"+id.ID+"/entries?page=1&size=4", "")
	if page.Code != 200 {
		t.Fatalf("entries status=%d", page.Code)
	}
	var p conduct.Page
	if err := json.Unmarshal(page.Body.Bytes(), &p); err != nil || len(p.Items) != 4 {
		t.Fatalf("unexpected page: %+v", p)
	}
	beyond := serve(h, http.MethodGet, "/namebooks/"+id.ID+"/entries?page=999&size=4", "")
	if !strings.Contains(beyond.Body.String(), `"items":[]`) {
		t.Fatalf("out-of-range page must be empty array: %s", beyond.Body.String())
	}
	win := serve(h, http.MethodGet, "/namebooks/"+id.ID+"/window?cursor=w1:999&limit=4", "")
	if win.Code != 400 {
		t.Fatalf("out-of-range cursor should return 400, got %d", win.Code)
	}
	if serve(h, http.MethodGet, "/lexicon/林", "").Code != 200 {
		t.Fatal("lexicon lookup failed")
	}
	if serve(h, http.MethodGet, "/lexicon/𠮷", "").Code != 404 {
		t.Fatal("missing glyph should return 404")
	}
	health := serve(h, http.MethodGet, "/health", "")
	if health.Code != 200 || !strings.Contains(health.Body.String(), `"program_version":"v4.3.1"`) {
		t.Fatalf("unexpected health: %s", health.Body.String())
	}
	if serve(h, http.MethodGet, "/", "").Code != 200 {
		t.Fatal("local page failed")
	}
	if serve(h, http.MethodPost, "/health", "").Code != 405 {
		t.Fatal("POST /health should return 405")
	}
	if serve(h, http.MethodPost, "/namebooks", `{"surname":"林","unknown":1}`).Code != 400 {
		t.Fatal("unknown field should return 400")
	}
	if serve(h, http.MethodGet, "/namebooks/"+id.ID+"/unknown", "").Code != 404 {
		t.Fatal("unknown subresource should return 404")
	}
	if err := srv.ListenAndServe("0.0.0.0:0"); err == nil {
		t.Fatal("non-loopback bind must be rejected")
	}
}
