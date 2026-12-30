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
		poetry := i >= 7 && (i-7)%3 == 0
		result.ExcellentTable.TryPush(fate.ExcellentEntry{
			Char1:     c1,
			Char2:     "远",
			Score:     float64(n - i),
			HasPoetry: poetry,
		})
	}
	result.CharMap["远"] = fate.CharInfo{Char: "远"}
	result.ExcellentTable.Finalize()
	// Public GenerateResult.Candidates falls back to TopNames for instances
	// constructed outside fate.Generate/GenerateStream.
	for i, e := range result.ExcellentTable.AllEntries() {
		result.TopNames = append(result.TopNames, fate.NameResult{
			Rank:     i + 1,
			FullName: e.Char1 + e.Char2,
			Char1:    fate.CharInfo{Char: e.Char1, HasPoetry: e.HasPoetry},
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

// /api/v1/names serves the full ranked catalogue; /api/v1/explore is a seeded
// sample drawn from ranks beyond catalogueLimit and is idempotent.
func TestExploreIsDisjointFromCatalogueAndIdempotent(t *testing.T) {
	h := newExploreHandler(t, newPopulatedResult(1200))

	// All 1200 entries are reachable through the unified catalogue (start=7 skips featured).
	catRec := httptest.NewRecorder()
	h.ServeHTTP(catRec, httptest.NewRequest(http.MethodGet, "/api/v1/names?task_id=example&page=1&size=100&start=7", nil))
	if catRec.Code != http.StatusOK {
		t.Fatalf("HTTP %d: %s", catRec.Code, catRec.Body.String())
	}
	var cat struct {
		Names []fate.NameResult `json:"names"`
		Total int               `json:"total"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &cat)
	if cat.Total != 1193 || len(cat.Names) != 100 {
		t.Fatalf("catalogue total=%d len=%d, want %d/100", cat.Total, len(cat.Names), 1193)
	}
	inCatalogue := map[string]bool{}
	for _, n := range cat.Names {
		inCatalogue[n.Char1.Char+n.Char2.Char] = true
	}
	// Explore draws only from ranks > catalogueLimit, i.e. the last 200 entries.
	for i := 0; i < catalogueLimit; i++ {
		inCatalogue[fmt.Sprintf("字%04d远", i)] = true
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

// The unified catalogue can page past the old 1000 boundary and filter by poetry.
func TestNamesFullCatalogueAndPoetryFilter(t *testing.T) {
	// newPopulatedResult sets HasPoetry on ranks 8, 11, 14... (398 of 1193).
	h := newExploreHandler(t, newPopulatedResult(1200))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/v1/names?task_id=example&page=11&size=100&start=7", nil))
	var body struct {
		Names []fate.NameResult `json:"names"`
		Total int               `json:"total"`
		Page  int               `json:"page"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Total != 1193 || len(body.Names) != 100 || body.Page != 11 {
		t.Fatalf("unexpected full catalogue page: total=%d len=%d page=%d", body.Total, len(body.Names), body.Page)
	}

	poetryRec := httptest.NewRecorder()
	h.ServeHTTP(poetryRec, httptest.NewRequest(http.MethodGet,
		"/api/v1/names?task_id=example&page=1&size=50&start=7&has_poetry=true", nil))
	var poetry struct {
		Names []fate.NameResult `json:"names"`
		Total int               `json:"total"`
	}
	if err := json.Unmarshal(poetryRec.Body.Bytes(), &poetry); err != nil {
		t.Fatal(err)
	}
	if poetry.Total != 398 || len(poetry.Names) != 50 {
		t.Fatalf("unexpected poetry filter: total=%d len=%d", poetry.Total, len(poetry.Names))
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
