// conductctl runs a deterministic end-to-end acceptance check of the L3
// orchestration layer and writes a structured JSON report to stdout.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/babyname/fate/v4/asset"
	"github.com/babyname/fate/v4/golden/oracle/conduct"
	"github.com/babyname/fate/v4/golden/oracle/kernel/spec"
)

type report struct {
	AssetVersion     string              `json:"asset_version"`
	Observation      conduct.Observation `json:"observation"`
	Page             conduct.Page        `json:"page"`
	Beyond           conduct.Page        `json:"beyond"`
	Window           conduct.Window      `json:"window"`
	Exhausted        conduct.Window      `json:"exhausted"`
	Status           conduct.Status      `json:"status"`
	Idempotent       bool                `json:"idempotent"`
	EmptyCollections bool                `json:"empty_collections"`
	Passes           bool                `json:"passes"`
	Error            string              `json:"error,omitempty"`
}

func main() {
	assetPath := flag.String("asset", "golden/oracle/testdata/lexicon-golden.json", "lexicon asset path")
	manifestPath := flag.String("manifest", "golden/oracle/testdata/MANIFEST.json", "manifest path")
	budget := flag.Int("budget", 12, "evaluation budget")
	limit := flag.Int("limit", 4, "cursor batch size")
	now := flag.Int64("now", 0, "injected clock value for store expiry checks")
	flag.Parse()

	rep, err := execute(*assetPath, *manifestPath, *budget, *limit, *now)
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

func execute(assetPath, manifestPath string, budget, limit int, now int64) (report, error) {
	rep := report{}
	view, gate, err := asset.Open(assetPath, manifestPath)
	if err != nil {
		return rep, err
	}
	if !gate.Passes {
		return rep, fmt.Errorf("asset gate failed: %v", gate.Violations)
	}
	rep.AssetVersion = view.Version()

	s, err := spec.DefaultSpecification().WithMaxEvaluations(budget)
	if err != nil {
		return rep, err
	}
	s, err = s.WithTopK(budget)
	if err != nil {
		return rep, err
	}
	req := conduct.RunRequest{
		Surname:        "林",
		SurnameStrokes: asset.Strokes{Modern: 8, Traditional: 8, Classical: 8},
		ZodiacBranch:   "寅",
		Specification:  &s,
	}
	first, err := conduct.Run(view, req)
	if err != nil {
		return rep, err
	}
	second, err := conduct.Run(view, req)
	if err != nil {
		return rep, err
	}
	a, _ := json.Marshal(first)
	b, _ := json.Marshal(second)
	rep.Idempotent = string(a) == string(b)
	rep.Observation = conduct.Observe(first.Book)

	rep.Page, err = conduct.PageOf(first.Book, 1, limit)
	if err != nil {
		return rep, err
	}
	rep.Beyond, err = conduct.PageOf(first.Book, 9999, limit)
	if err != nil {
		return rep, err
	}
	rep.Window, err = conduct.WindowOf(first.Book, "", limit)
	if err != nil {
		return rep, err
	}
	cursor := rep.Window.NextCursor
	for !rep.Window.Exhausted {
		rep.Window, err = conduct.WindowOf(first.Book, cursor, limit)
		if err != nil {
			return rep, err
		}
		cursor = rep.Window.NextCursor
	}
	rep.Exhausted, err = conduct.WindowOf(first.Book, cursor, limit)
	if err != nil {
		return rep, err
	}

	store, err := conduct.NewStore(4, 100)
	if err != nil {
		return rep, err
	}
	id, err := store.Put(now, first)
	if err != nil {
		return rep, err
	}
	rep.Status, _ = store.Status(id, now)
	rep.EmptyCollections = len(rep.Exhausted.Items) == 0 && len(rep.Beyond.Items) == 0 &&
		containsEmptyItems(rep.Exhausted) && containsEmptyItems(rep.Beyond)
	rep.Passes = rep.Idempotent && rep.EmptyCollections && len(first.Book.Entries) > 0 &&
		first.Book.EvaluatedCount <= budget && rep.Status.Status == "ready"
	if !rep.Passes {
		return rep, fmt.Errorf("acceptance assertions failed")
	}
	return rep, nil
}

func containsEmptyItems(v any) bool {
	data, err := json.Marshal(v)
	return err == nil && strings.Contains(string(data), `"items":[]`)
}
