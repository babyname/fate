// Package asset is the L1 read-only lexicon asset layer of the v4.y engine.
//
// An asset is an immutable, versioned JSON file paired with a MANIFEST that
// declares its checksum, record count and minimum field fill rates. Nothing in
// this package mutates an asset or performs IO beyond loading it.
package asset

// Strokes holds the three independent stroke scales declared by the design.
type Strokes struct {
	Modern      int `json:"modern"`
	Traditional int `json:"traditional"`
	Classical   int `json:"classical"`
}

// Entry is one immutable lexicon record.
type Entry struct {
	Glyph       string   `json:"glyph"`
	Strokes     Strokes  `json:"strokes"`
	Element     string   `json:"element"`
	Readings    []string `json:"readings"`
	Sense       string   `json:"sense"`
	Admissible  bool     `json:"admissible"`
	Tier        string   `json:"tier"`
	Variants    []string `json:"variants"`
	Attribution []string `json:"attribution"`
}
