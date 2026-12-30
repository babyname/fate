// Package ledger defines the immutable result structures produced by the core.
package ledger

import "github.com/babyname/fate/v4/golden/oracle/kernel/aspects"

// Citation links an entry to a concrete lexicon record; the design forbids
// emitting citations that cannot be resolved to an actual asset record.
type Citation struct {
	Glyph  string `json:"glyph"`
	Source string `json:"source"`
}

// ScoreLedger holds facet results and the total derived from the same values.
type ScoreLedger struct {
	Aspects   []aspects.Result `json:"aspects"`
	Total     float64          `json:"total"`
	Citations []Citation       `json:"citations"`
}

// Entry is one ranked candidate.
type Entry struct {
	Surname string      `json:"surname"`
	Glyph1  string      `json:"glyph1"`
	Glyph2  string      `json:"glyph2"`
	Score   float64     `json:"score"`
	Ledger  ScoreLedger `json:"ledger"`
}

// Book is the complete immutable evaluation outcome for one profile.
type Book struct {
	AssetVersion   string  `json:"asset_version"`
	Surname        string  `json:"surname"`
	Entries        []Entry `json:"entries"`
	EvaluatedCount int     `json:"evaluated_count"`
	Truncated      bool    `json:"truncated"`
	Relaxation     string  `json:"relaxation"`
}
