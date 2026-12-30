// Package cli is the command-line adapter of the v4.y engine. It only parses
// flags and renders the outcome produced by conduct; scoring stays in the core.
package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/babyname/fate/v4/asset"
	"github.com/babyname/fate/v4/golden/oracle/conduct"
	"github.com/babyname/fate/v4/golden/oracle/gateway/sdk"
	"github.com/babyname/fate/v4/golden/oracle/kernel/spec"
)

// Options holds the explicit CLI inputs.
type Options struct {
	AssetPath    string
	ManifestPath string
	Surname      string
	Strokes      string
	Zodiac       string
	Favored      string
	Avoid        string
	Require      string
	Budget       int
	Format       string
	Page         int
	Size         int
}

// Execute runs one generation against the shared facade and writes the result
// to stdout. It returns a non-nil error for invalid input or failed gates.
func Execute(args []string, stdout io.Writer) error {
	var o Options
	fs := flag.NewFlagSet("namebook", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.AssetPath, "asset", "golden/oracle/testdata/lexicon-golden.json", "lexicon asset path")
	fs.StringVar(&o.ManifestPath, "manifest", "golden/oracle/testdata/MANIFEST.json", "manifest path")
	fs.StringVar(&o.Surname, "surname", "", "surname")
	fs.StringVar(&o.Strokes, "strokes", "8,8,8", "surname strokes as modern,traditional,classical")
	fs.StringVar(&o.Zodiac, "zodiac", "", "zodiac branch")
	fs.StringVar(&o.Favored, "favored", "", "comma-separated favored elements")
	fs.StringVar(&o.Avoid, "avoid", "", "comma-separated glyphs to avoid")
	fs.StringVar(&o.Require, "require", "", "comma-separated required glyphs")
	fs.IntVar(&o.Budget, "budget", 0, "evaluation budget override")
	fs.StringVar(&o.Format, "format", "json", "output format: json or text")
	fs.IntVar(&o.Page, "page", 0, "optional page number")
	fs.IntVar(&o.Size, "size", 0, "optional page size")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}

	view, gate, err := asset.Open(o.AssetPath, o.ManifestPath)
	if err != nil {
		return err
	}
	if !gate.Passes {
		return fmt.Errorf("asset gate failed: %v", gate.Violations)
	}
	s := spec.DefaultSpecification()
	if o.Budget > 0 {
		s, err = s.WithMaxEvaluations(o.Budget)
		if err != nil {
			return err
		}
		s, err = s.WithTopK(o.Budget)
		if err != nil {
			return err
		}
	}
	engine, err := sdk.NewEngine(view, s, sdk.DefaultMaxLive, sdk.DefaultTTL)
	if err != nil {
		return err
	}
	strokes, err := parseStrokes(o.Strokes)
	if err != nil {
		return err
	}
	req := conduct.RunRequest{
		Surname:         o.Surname,
		SurnameStrokes:  strokes,
		FavoredElements: splitCSV(o.Favored),
		ZodiacBranch:    o.Zodiac,
		AvoidGlyphs:     splitCSV(o.Avoid),
		RequireGlyphs:   splitCSV(o.Require),
	}
	outcome, err := engine.Run(req)
	if err != nil {
		return err
	}

	if o.Page > 0 || o.Size > 0 {
		page, err := conduct.PageOf(outcome.Book, o.Page, o.Size)
		if err != nil {
			return err
		}
		return writeJSON(stdout, page)
	}
	switch o.Format {
	case "json":
		return writeJSON(stdout, outcome)
	case "text":
		return writeText(stdout, outcome)
	default:
		return fmt.Errorf("unknown format %q", o.Format)
	}
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func writeText(w io.Writer, outcome conduct.RunOutcome) error {
	if _, err := fmt.Fprintf(w, "asset=%s surname=%s evaluated=%d truncated=%t relaxation=%s\n",
		outcome.Book.AssetVersion, outcome.Book.Surname, outcome.Book.EvaluatedCount,
		outcome.Book.Truncated, outcome.Book.Relaxation); err != nil {
		return err
	}
	if outcome.Reason != "" {
		_, err := fmt.Fprintf(w, "reason=%s\n", outcome.Reason)
		return err
	}
	for _, e := range outcome.Book.Entries {
		if _, err := fmt.Fprintf(w, "%s%s%s\t%.4f\n", e.Surname, e.Glyph1, e.Glyph2, e.Score); err != nil {
			return err
		}
	}
	return nil
}

func parseStrokes(raw string) (asset.Strokes, error) {
	parts := strings.Split(raw, ",")
	if len(parts) == 1 {
		n, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil || n < 1 || n > 64 {
			return asset.Strokes{}, fmt.Errorf("invalid strokes %q", raw)
		}
		return asset.Strokes{Modern: n, Traditional: n, Classical: n}, nil
	}
	if len(parts) != 3 {
		return asset.Strokes{}, fmt.Errorf("strokes must be N or modern,traditional,classical")
	}
	var vals [3]int
	for i, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 1 || n > 64 {
			return asset.Strokes{}, fmt.Errorf("invalid strokes %q", raw)
		}
		vals[i] = n
	}
	return asset.Strokes{Modern: vals[0], Traditional: vals[1], Classical: vals[2]}, nil
}

func splitCSV(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if g := strings.TrimSpace(p); g != "" {
			out = append(out, g)
		}
	}
	return out
}
