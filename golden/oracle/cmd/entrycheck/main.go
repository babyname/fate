// entrycheck verifies that CLI, loopback HTTP and SDK adapters produce the
// exact same outcome for the same input, and writes evidence as JSON.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"

	"github.com/babyname/fate/v4"
	"github.com/babyname/fate/v4/asset"
	"github.com/babyname/fate/v4/golden/oracle/conduct"
	"github.com/babyname/fate/v4/golden/oracle/gateway/cli"
	"github.com/babyname/fate/v4/golden/oracle/gateway/local"
	"github.com/babyname/fate/v4/golden/oracle/gateway/sdk"
	"github.com/babyname/fate/v4/golden/oracle/kernel/ledger"
	"github.com/babyname/fate/v4/golden/oracle/kernel/spec"
)

type report struct {
	AssetVersion    string         `json:"asset_version"`
	SDKMatchesCLI   bool           `json:"sdk_matches_cli"`
	SDKMatchesHTTP  bool           `json:"sdk_matches_http"`
	IDempotentGET   bool           `json:"idempotent_get"`
	CursorMatches   bool           `json:"cursor_matches"`
	LoopbackOnly    bool           `json:"loopback_only"`
	HTTPStatusCodes map[string]int `json:"http_status_codes"`
	EvaluatedCount  int            `json:"evaluated_count"`
	Truncated       bool           `json:"truncated"`
	Passes          bool           `json:"passes"`
	Error           string         `json:"error,omitempty"`
}

func main() {
	assetPath := flag.String("asset", "golden/oracle/testdata/lexicon-golden.json", "lexicon asset path")
	manifestPath := flag.String("manifest", "golden/oracle/testdata/MANIFEST.json", "manifest path")
	flag.Parse()

	rep, err := execute(*assetPath, *manifestPath)
	if err != nil {
		rep.Error = err.Error()
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if !rep.Passes || err != nil {
		os.Exit(1)
	}
}

func execute(assetPath, manifestPath string) (report, error) {
	rep := report{HTTPStatusCodes: map[string]int{}}
	view, gate, err := asset.Open(assetPath, manifestPath)
	if err != nil {
		return rep, err
	}
	if !gate.Passes {
		return rep, fmt.Errorf("asset gate failed: %v", gate.Violations)
	}
	rep.AssetVersion = view.Version()

	s, err := spec.DefaultSpecification().WithMaxEvaluations(12)
	if err != nil {
		return rep, err
	}
	s, err = s.WithTopK(12)
	if err != nil {
		return rep, err
	}
	engine, err := sdk.NewEngine(view, s, sdk.DefaultMaxLive, sdk.DefaultTTL)
	if err != nil {
		return rep, err
	}
	strokes := asset.Strokes{Modern: 8, Traditional: 8, Classical: 8}
	req := conduct.RunRequest{
		Surname:        "林",
		SurnameStrokes: strokes,
		ZodiacBranch:   "寅",
		Specification:  &s,
	}
	sdkOutcome, err := engine.Run(req)
	if err != nil {
		return rep, err
	}
	sdkBytes := encode(sdkOutcome)

	// CLI adapter: identical explicit inputs.
	var cliBuf bytes.Buffer
	cliArgs := []string{
		"-asset", assetPath, "-manifest", manifestPath,
		"-surname", "林", "-strokes", "8,8,8", "-zodiac", "寅",
		"-budget", "12", "-format", "json",
	}
	if err := cli.Execute(cliArgs, &cliBuf); err != nil {
		return rep, err
	}
	rep.SDKMatchesCLI = sdkBytes == cliBuf.String()

	// Local HTTP adapter: in-process loopback handler, no external network.
	srv, err := local.NewServer(engine, local.Config{
		ProgramVersion: fate.Version,
		Clock:          func() int64 { return 0 },
	})
	if err != nil {
		return rep, err
	}
	handler := srv.Handler()

	postBody := `{"surname":"林","surname_strokes":{"modern":8,"traditional":8,"classical":8},` +
		`"zodiac_branch":"寅","max_evaluations":12}`
	rec := call(handler, http.MethodPost, "/namebooks", postBody)
	rep.HTTPStatusCodes["POST /namebooks"] = rec.Code
	if rec.Code != http.StatusCreated {
		return rep, fmt.Errorf("POST /namebooks status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		return rep, err
	}
	if created.ID == "" || created.Status != "queued" {
		return rep, fmt.Errorf("unexpected create response: %+v", created)
	}

	statusRec := call(handler, http.MethodGet, "/namebooks/"+created.ID, "")
	rep.HTTPStatusCodes["GET /namebooks/{id}"] = statusRec.Code
	statusAgain := call(handler, http.MethodGet, "/namebooks/"+created.ID, "")
	rep.IDempotentGET = statusRec.Code == 200 && statusRec.Body.String() == statusAgain.Body.String()
	var status conduct.Status
	if err := json.Unmarshal(statusRec.Body.Bytes(), &status); err != nil {
		return rep, err
	}
	rep.EvaluatedCount = status.EvaluatedCount
	rep.Truncated = status.Truncated

	entriesRec := call(handler, http.MethodGet, "/namebooks/"+created.ID+"/entries?page=1&size=100", "")
	rep.HTTPStatusCodes["GET /namebooks/{id}/entries"] = entriesRec.Code
	var page conduct.Page
	if err := json.Unmarshal(entriesRec.Body.Bytes(), &page); err != nil {
		return rep, err
	}
	httpOutcome := conduct.RunOutcome{
		Book: ledger.Book{
			AssetVersion:   view.Version(),
			Surname:        "林",
			Entries:        page.Items,
			EvaluatedCount: status.EvaluatedCount,
			Truncated:      status.Truncated,
			Relaxation:     status.Relaxation,
		},
	}
	rep.SDKMatchesHTTP = sdkBytes == encode(httpOutcome)

	// Cursor walk must yield the same order as page-numbered entries.
	var cursorItems []ledger.Entry
	cursor := ""
	for {
		url := "/namebooks/" + created.ID + "/window?limit=4"
		if cursor != "" {
			url += "&cursor=" + cursor
		}
		wRec := call(handler, http.MethodGet, url, "")
		if wRec.Code != 200 {
			return rep, fmt.Errorf("window status=%d body=%s", wRec.Code, wRec.Body.String())
		}
		var w conduct.Window
		if err := json.Unmarshal(wRec.Body.Bytes(), &w); err != nil {
			return rep, err
		}
		cursorItems = append(cursorItems, w.Items...)
		if w.Exhausted {
			break
		}
		cursor = w.NextCursor
	}
	rep.CursorMatches = encode(cursorItems) == encode(page.Items)

	rep.HTTPStatusCodes["GET /lexicon/{glyph}"] = call(handler, http.MethodGet, "/lexicon/林", "").Code
	rep.HTTPStatusCodes["GET /health"] = call(handler, http.MethodGet, "/health", "").Code
	rep.HTTPStatusCodes["GET /"] = call(handler, http.MethodGet, "/", "").Code
	rep.HTTPStatusCodes["POST /namebooks unknown field"] = call(handler, http.MethodPost,
		"/namebooks", `{"surname":"林","unknown":1}`).Code
	rep.HTTPStatusCodes["GET /namebooks/{id} after reads"] = call(handler,
		http.MethodGet, "/namebooks/"+created.ID, "").Code
	rep.LoopbackOnly = srv.ListenAndServe("0.0.0.0:0") != nil

	rep.Passes = rep.SDKMatchesCLI && rep.SDKMatchesHTTP && rep.IDempotentGET &&
		rep.CursorMatches && rep.LoopbackOnly &&
		rep.HTTPStatusCodes["GET /lexicon/{glyph}"] == 200 &&
		rep.HTTPStatusCodes["GET /health"] == 200 &&
		rep.HTTPStatusCodes["GET /"] == 200 &&
		rep.HTTPStatusCodes["POST /namebooks unknown field"] == 400 &&
		rep.HTTPStatusCodes["GET /namebooks/{id} after reads"] == 200 &&
		len(page.Items) > 0
	if !rep.Passes {
		return rep, fmt.Errorf("gateway acceptance assertions failed")
	}
	return rep, nil
}

func call(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func encode(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
	return buf.String()
}
