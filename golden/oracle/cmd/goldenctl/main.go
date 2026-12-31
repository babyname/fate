// goldenctl verifies frozen result baselines and authoritative dependency
// cases. Any change to generated results or external package outputs fails
// verification with a structured diff; baselines cannot be silently updated.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/babyname/fate/v4"
	"github.com/babyname/fate/v4/asset"
	"github.com/babyname/fate/v4/golden/oracle/conduct"
	"github.com/babyname/fate/v4/golden/oracle/kernel/spec"
	"github.com/godcong/chronos/v2"
)

const (
	dir          = "golden/testdata"
	assetPath    = dir + "/lexicon-1000.json"
	manifestPath = dir + "/MANIFEST.json"
	candidates   = dir + "/candidates-1000.golden.json"
	dependencies = dir + "/dependencies.golden.json"
	manifestFile = dir + "/GOLDEN.sha256.json"
	evidenceDir  = "tests/acceptance/v4.4.0/evidence"
	goldenCount  = 1000
	expectEvals  = 40 * 39 // 40 admissible glyphs, ordered pairs without repeats
	surname      = "林"
	favored      = "水,木"
)

type manifest struct {
	Version            string            `json:"version"`
	AssetVersion       string            `json:"asset_version"`
	ZodiacAssetVersion string            `json:"zodiac_asset_version,omitempty"`
	Inputs             map[string]string `json:"inputs"`
	Dependencies       map[string]string `json:"dependencies"`
	Snapshots          map[string]string `json:"snapshots"`
}

type approval struct {
	Decision     string `json:"decision"`
	Reviewer     string `json:"reviewer"`
	Reason       string `json:"reason"`
	TargetSHA256 string `json:"target_sha256"`
}

type report struct {
	Mode                string            `json:"mode"`
	Passes              bool              `json:"passes"`
	AssetVersion        string            `json:"asset_version"`
	ZodiacAssetVersion  string            `json:"zodiac_asset_version"`
	Birth               string            `json:"birth"`
	ZodiacBranch        string            `json:"zodiac_branch"`
	Entries             int               `json:"entries"`
	Evaluated           int               `json:"evaluated"`
	Truncated           bool              `json:"truncated"`
	RepeatedIdentical   bool              `json:"repeated_identical"`
	AuthoritativeChecks int               `json:"authoritative_checks"`
	FailedChecks        []string          `json:"failed_checks,omitempty"`
	Snapshots           map[string]string `json:"snapshots"`
	Diffs               []string          `json:"diffs,omitempty"`
	Error               string            `json:"error,omitempty"`
}

func sha(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func writeEvidence(rep report) {
	if err := os.MkdirAll(evidenceDir, 0o755); err != nil {
		return
	}
	raw, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(evidenceDir, "golden-verify.json"), append(raw, '\n'), 0o644)
}

func loadManifest() (manifest, error) {
	raw, err := os.ReadFile(manifestFile)
	if err != nil {
		return manifest{}, err
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return manifest{}, err
	}
	return m, nil
}

func main() {
	mode := flag.String("mode", "verify", "verify | freeze | approve")
	reason := flag.String("reason", "", "required evaluation reason for approve")
	approvalPath := flag.String("approval", "", "user approval JSON for approve")
	inspect := flag.Bool("inspect", false, "print authoritative case values without writing")
	flag.Parse()

	rep := report{Mode: *mode, Snapshots: map[string]string{}}
	code := 0
	defer func() {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
		if !rep.Passes || rep.Error != "" {
			code = 1
		}
		os.Exit(code)
	}()

	view, gate, err := asset.Open(assetPath, manifestPath)
	if err != nil || !gate.Passes {
		rep.Error = fmt.Sprintf("asset gate failed: %v %v", err, gate.Violations)
		return
	}
	rep.AssetVersion = view.Version()
	zodiacTaboo, zRep, err := asset.EmbeddedZodiac()
	if err != nil || !zRep.Passes {
		rep.Error = fmt.Sprintf("zodiac asset gate failed: %v %v", err, zRep.Violations)
		return
	}
	rep.ZodiacAssetVersion = zodiacTaboo.Version()
	rep.Birth = fixedBirth

	born, err := time.Parse(time.RFC3339, fixedBirth)
	if err != nil {
		rep.Error = err.Error()
		return
	}
	cal := chronos.NewSolarCalendar(born).Lunar()
	pillars := cal.EightChar().FourPillars()
	// Earthly branch is the second rune of the year pillar (e.g. 乙亥 -> 亥).
	runes := []rune(pillars[0])
	if len(runes) < 2 {
		rep.Error = "unexpected year pillar"
		return
	}
	branch := string(runes[1])
	rep.ZodiacBranch = branch

	chronosList := chronosCases()
	yiList := yiCases()
	if *inspect {
		out := DependencySnapshot{Chronos: chronosList, Yi: yiList}
		raw, _ := json.MarshalIndent(out, "", "  ")
		fmt.Println(string(raw))
		os.Exit(0)
	}
	for _, c := range chronosList {
		rep.AuthoritativeChecks++
		if !c.Pass {
			rep.FailedChecks = append(rep.FailedChecks, "chronos/"+c.ID+": got="+c.Actual+", want="+c.Expected)
		}
	}
	for _, c := range yiList {
		if c.Expected == "frozen" {
			continue
		}
		rep.AuthoritativeChecks++
		if !c.Pass {
			rep.FailedChecks = append(rep.FailedChecks, "yi/"+c.ID+": got="+c.Actual+", want="+c.Expected)
		}
	}

	s := spec.DefaultSpecification()
	if s, err = s.WithStrokeRange(1, 64); err != nil {
		rep.Error = err.Error()
		return
	}
	if s, err = s.WithTopK(goldenCount); err != nil {
		rep.Error = err.Error()
		return
	}
	if s, err = s.WithMaxEvaluations(expectEvals); err != nil {
		rep.Error = err.Error()
		return
	}
	req := conduct.RunRequest{
		Surname:         surname,
		SurnameStrokes:  asset.Strokes{Modern: 8, Traditional: 8, Classical: 8},
		FavoredElements: strings.Split(favored, ","),
		ZodiacBranch:    branch,
		ZodiacTaboo:     zodiacTaboo,
		Specification:   &s,
	}
	out1, err := conduct.Run(view, req)
	if err != nil {
		rep.Error = err.Error()
		return
	}
	out2, err := conduct.Run(view, req)
	if err != nil {
		rep.Error = err.Error()
		return
	}
	first, err := json.MarshalIndent(out1, "", "  ")
	if err != nil {
		rep.Error = err.Error()
		return
	}
	second, err := json.MarshalIndent(out2, "", "  ")
	if err != nil {
		rep.Error = err.Error()
		return
	}
	rep.RepeatedIdentical = bytes.Equal(first, second)
	rep.Entries = len(out1.Book.Entries)
	rep.Evaluated = out1.Book.EvaluatedCount
	rep.Truncated = out1.Book.Truncated
	if !rep.RepeatedIdentical || rep.Entries != goldenCount ||
		rep.Evaluated != expectEvals || rep.Truncated {
		rep.FailedChecks = append(rep.FailedChecks, fmt.Sprintf(
			"candidates: entries=%d evaluated=%d truncated=%t repeated_identical=%t",
			rep.Entries, rep.Evaluated, rep.Truncated, rep.RepeatedIdentical))
	}
	depRaw, err := json.MarshalIndent(
		DependencySnapshot{Chronos: chronosList, Yi: yiList}, "", "  ")
	if err != nil {
		rep.Error = err.Error()
		return
	}
	first = append(first, '\n')
	depRaw = append(depRaw, '\n')
	rep.Snapshots[filepath.Base(candidates)] = sha(first)
	rep.Snapshots[filepath.Base(dependencies)] = sha(depRaw)

	switch *mode {
	case "verify", "freeze", "approve":
	default:
		rep.Error = "unknown mode: " + *mode
		return
	}

	old, oldErr := loadManifest()
	if *mode == "approve" {
		if err := checkApproval(*reason, *approvalPath, old, oldErr); err != nil {
			rep.Error = err.Error()
			return
		}
	}
	if *mode == "verify" {
		if oldErr != nil {
			rep.Error = "missing golden manifest: " + oldErr.Error()
			return
		}
		verifySnapshots(&rep, old, first, depRaw)
		writeEvidence(rep)
		return
	}
	if *mode == "freeze" && oldErr == nil {
		rep.Error = "baseline already frozen; use approve with evaluation"
		return
	}
	if len(rep.FailedChecks) > 0 {
		rep.Error = "authoritative checks failed; baseline not written"
		return
	}
	if err := writeBaseline(view.Version(), zodiacTaboo.Version(), first, depRaw, *reason); err != nil {
		rep.Error = err.Error()
		return
	}
	rep.Passes = true
	writeEvidence(rep)
}

func checkApproval(reason, path string, old manifest, oldErr error) error {
	if strings.TrimSpace(reason) == "" || strings.TrimSpace(path) == "" {
		return fmt.Errorf("approve requires -reason and -approval")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read approval: %w", err)
	}
	var a approval
	if err := json.Unmarshal(raw, &a); err != nil {
		return fmt.Errorf("decode approval: %w", err)
	}
	if a.Decision != "approve" || strings.TrimSpace(a.Reviewer) == "" ||
		strings.TrimSpace(a.Reason) != strings.TrimSpace(reason) {
		return fmt.Errorf("approval must have decision=approve, reviewer and matching reason")
	}
	if oldErr != nil {
		return fmt.Errorf("approval requires an existing baseline")
	}
	if old.Snapshots[filepath.Base(candidates)] != a.TargetSHA256 {
		return fmt.Errorf("approval target_sha256 does not match frozen candidates baseline")
	}
	return nil
}

func verifySnapshots(rep *report, old manifest, cand, dep []byte) {
	current := map[string][]byte{
		filepath.Base(candidates):   cand,
		filepath.Base(dependencies): dep,
	}
	for name, want := range old.Snapshots {
		got, ok := current[name]
		if !ok {
			rep.Diffs = append(rep.Diffs, name+": missing from current output")
			continue
		}
		if sha(got) != want {
			rep.Diffs = append(rep.Diffs, fmt.Sprintf("%s: generated want=%s got=%s", name, want, sha(got)))
		}
		onDisk := mustRead(filepath.Join(dir, name))
		if !bytes.Equal(onDisk, got) {
			rep.Diffs = append(rep.Diffs, fmt.Sprintf(
				"%s: frozen file modified (manifest=%s on_disk=%s generated=%s)",
				name, want, sha(onDisk), sha(got)))
		}
	}
	for name := range current {
		if _, ok := old.Snapshots[name]; !ok {
			rep.Diffs = append(rep.Diffs, name+": missing from golden manifest")
		}
	}
	if old.AssetVersion != rep.AssetVersion {
		rep.Diffs = append(rep.Diffs, "asset_version: want="+old.AssetVersion+" got="+rep.AssetVersion)
	}
	if old.ZodiacAssetVersion != rep.ZodiacAssetVersion {
		rep.Diffs = append(rep.Diffs, "zodiac_asset_version: want="+old.ZodiacAssetVersion+" got="+rep.ZodiacAssetVersion)
	}
	for name, want := range old.Dependencies {
		got := dependencyVersion(name)
		if want != got {
			rep.Diffs = append(rep.Diffs, "dependency "+name+": want="+want+" got="+got)
		}
	}
	if len(rep.Diffs) > 0 {
		line, snippet := firstDifferentLine(cand, mustRead(candidates))
		rep.Error = fmt.Sprintf("frozen result drift: %d diffs, first content line=%d (%s)",
			len(rep.Diffs), line, snippet)
	}
	rep.Passes = len(rep.FailedChecks) == 0 && len(rep.Diffs) == 0 && rep.Error == ""
}

func mustRead(path string) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return data
}

func firstDifferentLine(a, b []byte) (int, string) {
	la, lb := bytes.Split(a, []byte("\n")), bytes.Split(b, []byte("\n"))
	n := len(la)
	if len(lb) < n {
		n = len(lb)
	}
	for i := 0; i < n; i++ {
		if !bytes.Equal(la[i], lb[i]) {
			s := strings.TrimSpace(string(la[i]))
			if len(s) > 160 {
				s = s[:160] + "..."
			}
			return i + 1, s
		}
	}
	return n + 1, "end-of-file"
}

func dependencyVersion(module string) string {
	raw, err := os.ReadFile("go.mod")
	if err != nil {
		return "unknown"
	}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == module {
			return fields[1]
		}
	}
	return "missing"
}

func writeBaseline(assetVersion, zodiacVersion string, cand, dep []byte, reason string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(candidates, cand, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(dependencies, dep, 0o644); err != nil {
		return err
	}
	m := manifest{
		Version:            fate.Version,
		AssetVersion:       assetVersion,
		ZodiacAssetVersion: zodiacVersion,
		Inputs: map[string]string{
			"surname": surname, "birth": fixedBirth, "favored_elements": favored,
			"top_k": fmt.Sprint(goldenCount), "max_evaluations": fmt.Sprint(expectEvals),
		},
		Dependencies: map[string]string{
			"github.com/godcong/chronos/v2": dependencyVersion("github.com/godcong/chronos/v2"),
			"github.com/godcong/yi":         dependencyVersion("github.com/godcong/yi"),
		},
		Snapshots: map[string]string{
			filepath.Base(candidates):   sha(cand),
			filepath.Base(dependencies): sha(dep),
		},
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(manifestFile, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	if reason != "" {
		_ = os.MkdirAll(evidenceDir, 0o755)
		_ = os.WriteFile(filepath.Join(evidenceDir, "golden-baseline-reason.txt"),
			[]byte(reason+"\n"), 0o644)
	}
	return nil
}
