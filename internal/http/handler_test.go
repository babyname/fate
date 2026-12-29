package http

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/babyname/fate/v4"
	"github.com/babyname/fate/v4/internal/service/naming"
)

// newPopulatedResult builds a finalized table with n distinct candidates.
func newPopulatedResult(n int) *fate.GenerateResult {
	result := &fate.GenerateResult{
		ExcellentTable: naming.NewExcellentTable(),
		CharMap:        make(map[string]fate.CharInfo),
	}
	for i := 0; i < n; i++ {
		c1 := fmt.Sprintf("字%04d", i)
		result.CharMap[c1] = fate.CharInfo{Char: c1}
		result.ExcellentTable.TryPush(fate.ExcellentEntry{
			Char1: c1,
			Char2: "远",
			Score: float64(n - i),
		})
	}
	result.CharMap["远"] = fate.CharInfo{Char: "远"}
	result.ExcellentTable.Finalize()
	// Public GenerateResult.Candidates falls back to TopNames for instances
	// constructed outside fate.Generate/GenerateStream.
	for i, e := range result.ExcellentTable.AllEntries() {
		if i >= catalogueLimit {
			break
		}
		result.TopNames = append(result.TopNames, fate.NameResult{
			Rank:     i + 1,
			FullName: e.Char1 + e.Char2,
			Char1:    fate.CharInfo{Char: e.Char1},
			Char2:    fate.CharInfo{Char: e.Char2},
			Score:    e.Score,
		})
	}
	return result
}

func newExploreHandler(t *testing.T, result *fate.GenerateResult) *Handler {
	t.Helper()
	entry := &taskEntry{}
	entry.storeResult(result)
	h := NewHandler(nil, nil, nil)
	h.store.Set("example", entry)
	return h
}

func exploreResponse(t *testing.T, h *Handler, path string) struct {
	Names          []fate.ExcellentEntry `json:"names"`
	Total          int                   `json:"total"`
	Offset         int                   `json:"offset"`
	HasMore        bool                  `json:"has_more"`
	ShownCount     int                   `json:"shown_count"`
	CatalogueLimit int                   `json:"catalogue_limit"`
} {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("HTTP %d: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Names          []fate.ExcellentEntry `json:"names"`
		Total          int                   `json:"total"`
		Offset         int                   `json:"offset"`
		HasMore        bool                  `json:"has_more"`
		ShownCount     int                   `json:"shown_count"`
		CatalogueLimit int                   `json:"catalogue_limit"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Names == nil {
		t.Fatalf("names must be a JSON array, got %s", rec.Body.String())
	}
	return body
}

// The catalogue and the exploration pool partition the ranked table by
// catalogueLimit; they share no entry, and exploration is idempotent.
func TestExploreIsDisjointFromCatalogueAndIdempotent(t *testing.T) {
	h := newExploreHandler(t, newPopulatedResult(1200))

	catRec := httptest.NewRecorder()
	h.ServeHTTP(catRec, httptest.NewRequest(http.MethodGet, "/api/v1/names?task_id=example&page=1&size=100", nil))
	if catRec.Code != http.StatusOK {
		t.Fatalf("HTTP %d: %s", catRec.Code, catRec.Body.String())
	}
	var cat struct {
		Names []fate.NameResult `json:"names"`
		Total int               `json:"total"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &cat)
	if cat.Total != catalogueLimit || len(cat.Names) != 100 {
		t.Fatalf("catalogue total=%d len=%d, want %d/100", cat.Total, len(cat.Names), catalogueLimit)
	}
	inCatalogue := map[string]bool{}
	for _, n := range cat.Names {
		inCatalogue[n.Char1.Char+n.Char2.Char] = true
	}

	first := exploreResponse(t, h, "/api/v1/explore?task_id=example&count=20")
	second := exploreResponse(t, h, "/api/v1/explore?task_id=example&count=20")
	if len(first.Names) != 20 || first.Total != 200 || !first.HasMore {
		t.Fatalf("unexpected explore pool: len=%d total=%d has_more=%v", len(first.Names), first.Total, first.HasMore)
	}
	if first.CatalogueLimit != catalogueLimit {
		t.Fatalf("catalogue_limit=%d, want %d", first.CatalogueLimit, catalogueLimit)
	}
	for i := range first.Names {
		key := first.Names[i].Char1 + first.Names[i].Char2
		if inCatalogue[key] {
			t.Fatalf("explore overlaps catalogue on %s", key)
		}
		if first.Names[i] != second.Names[i] {
			t.Fatalf("explore is not idempotent at %d", i)
		}
	}

	next := exploreResponse(t, h, "/api/v1/explore?task_id=example&count=20&offset=20")
	if len(next.Names) != 20 || next.Offset != 20 {
		t.Fatalf("unexpected next page: len=%d offset=%d", len(next.Names), next.Offset)
	}
	seen := map[string]bool{}
	for _, e := range append(first.Names, next.Names...) {
		key := e.Char1 + e.Char2
		if seen[key] {
			t.Fatalf("duplicate explore entry %s", key)
		}
		seen[key] = true
	}
}

// Exhausted explore must always return a JSON array rather than null.
func TestExploreReturnsArrayWhenPoolExhausted(t *testing.T) {
	h := newExploreHandler(t, newPopulatedResult(catalogueLimit+10))
	body := exploreResponse(t, h, "/api/v1/explore?task_id=example&count=20&offset=10")
	if len(body.Names) != 0 || body.HasMore || body.Total != 10 {
		t.Fatalf("exhausted explore returned %+v", body)
	}
}
