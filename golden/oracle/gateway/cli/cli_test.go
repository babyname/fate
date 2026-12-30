package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/babyname/fate/v4/asset"
	"github.com/babyname/fate/v4/golden/oracle/conduct"
	"github.com/babyname/fate/v4/golden/oracle/gateway/sdk"
	"github.com/babyname/fate/v4/golden/oracle/kernel/spec"
)

func assetFlags() []string {
	return []string{
		"-asset", filepath.Join("..", "..", "testdata", "lexicon-golden.json"),
		"-manifest", filepath.Join("..", "..", "testdata", "MANIFEST.json"),
	}
}

func TestCLIMatchesSDK(t *testing.T) {
	view, _, err := asset.Open(assetFlags()[1], assetFlags()[3])
	if err != nil {
		t.Fatal(err)
	}
	s, err := spec.DefaultSpecification().WithMaxEvaluations(12)
	if err != nil {
		t.Fatal(err)
	}
	s, err = s.WithTopK(12)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := sdk.NewEngine(view, s, sdk.DefaultMaxLive, sdk.DefaultTTL)
	if err != nil {
		t.Fatal(err)
	}
	want, err := engine.Run(conduct.RunRequest{
		Surname:        "林",
		SurnameStrokes: asset.Strokes{Modern: 8, Traditional: 8, Classical: 8},
		ZodiacBranch:   "寅",
	})
	if err != nil {
		t.Fatal(err)
	}
	args := append(assetFlags(), "-surname", "林", "-strokes", "8,8,8", "-zodiac", "寅", "-budget", "12")
	var buf bytes.Buffer
	if err := Execute(args, &buf); err != nil {
		t.Fatal(err)
	}
	var got conduct.RunOutcome
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	gotBytes, _ := json.Marshal(got.Book)
	wantBytes, _ := json.Marshal(want.Book)
	if !bytes.Equal(gotBytes, wantBytes) {
		t.Fatalf("CLI outcome differs from SDK: got %s, want %s", gotBytes, wantBytes)
	}
}

func TestCLITextAndPage(t *testing.T) {
	args := append(assetFlags(), "-surname", "林", "-strokes", "8", "-budget", "6", "-format", "text")
	var buf bytes.Buffer
	if err := Execute(args, &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "asset=lexicon-golden-1") || !strings.Contains(buf.String(), "林") {
		t.Fatalf("unexpected text output: %s", buf.String())
	}
	pageArgs := append(assetFlags(), "-surname", "林", "-strokes", "8", "-budget", "9", "-page", "1", "-size", "3")
	buf.Reset()
	if err := Execute(pageArgs, &buf); err != nil {
		t.Fatal(err)
	}
	var p conduct.Page
	if err := json.Unmarshal(buf.Bytes(), &p); err != nil || len(p.Items) != 3 {
		t.Fatalf("unexpected page output: %s", buf.String())
	}
	bad := append(assetFlags(), "-surname", "林", "-strokes", "bad")
	if err := Execute(bad, &buf); err == nil {
		t.Fatal("expected error for invalid strokes")
	}
}
