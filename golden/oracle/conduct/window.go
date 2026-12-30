package conduct

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/babyname/fate/v4/golden/oracle/kernel/ledger"
)

const cursorPrefix = "w1:"

// Page is one idempotent, page-numbered view over an immutable Book.
type Page struct {
	Page    int            `json:"page"`
	Size    int            `json:"size"`
	Total   int            `json:"total"`
	Items   []ledger.Entry `json:"items"`
	HasMore bool           `json:"has_more"`
}

// Window is one idempotent, cursor-driven view over an immutable Book.
type Window struct {
	Cursor     string         `json:"cursor"`
	Limit      int            `json:"limit"`
	Items      []ledger.Entry `json:"items"`
	NextCursor string         `json:"next_cursor"`
	Exhausted  bool           `json:"exhausted"`
}

// Observation exposes the bounded evaluation budget and truncation state.
type Observation struct {
	AssetVersion   string `json:"asset_version"`
	Surname        string `json:"surname"`
	Total          int    `json:"total"`
	EvaluatedCount int    `json:"evaluated_count"`
	Truncated      bool   `json:"truncated"`
	Relaxation     string `json:"relaxation"`
}

// Observe reads budget and truncation markers from an immutable Book.
func Observe(book ledger.Book) Observation {
	return Observation{
		AssetVersion:   book.AssetVersion,
		Surname:        book.Surname,
		Total:          len(book.Entries),
		EvaluatedCount: book.EvaluatedCount,
		Truncated:      book.Truncated,
		Relaxation:     book.Relaxation,
	}
}

// PageOf returns a read-only page slice. Repeated calls with the same arguments
// produce identical results, and out-of-range pages return an empty array.
func PageOf(book ledger.Book, page, size int) (Page, error) {
	if page < 1 || size < 1 {
		return Page{}, fmt.Errorf("page and size must be positive, got page=%d size=%d", page, size)
	}
	total := len(book.Entries)
	start := (int64(page) - 1) * int64(size)
	out := Page{
		Page:  page,
		Size:  size,
		Total: total,
		Items: []ledger.Entry{},
	}
	if start >= int64(total) {
		return out, nil
	}
	end := start + int64(size)
	if end > int64(total) {
		end = int64(total)
	}
	out.Items = append(out.Items, book.Entries[int(start):int(end)]...)
	out.HasMore = end < int64(total)
	return out, nil
}

// WindowOf returns a read-only batch from the given cursor. The empty cursor
// starts at offset zero; an exhausted window returns an empty array with
// Exhausted=true and an empty NextCursor, never null.
func WindowOf(book ledger.Book, cursor string, limit int) (Window, error) {
	if limit < 1 {
		return Window{}, fmt.Errorf("limit must be positive, got %d", limit)
	}
	offset, err := parseCursor(cursor)
	if err != nil {
		return Window{}, err
	}
	total := len(book.Entries)
	out := Window{
		Cursor: cursor,
		Limit:  limit,
		Items:  []ledger.Entry{},
	}
	if offset > int64(total) {
		return Window{}, fmt.Errorf("cursor %q is out of range for %d entries", cursor, total)
	}
	if offset == int64(total) {
		out.Exhausted = true
		return out, nil
	}
	end := offset + int64(limit)
	if end > int64(total) {
		end = int64(total)
	}
	out.Items = append(out.Items, book.Entries[int(offset):int(end)]...)
	out.NextCursor = encodeCursor(end)
	out.Exhausted = end == int64(total)
	return out, nil
}

func encodeCursor(offset int64) string {
	return cursorPrefix + strconv.FormatInt(offset, 10)
}

func parseCursor(cursor string) (int64, error) {
	if cursor == "" {
		return 0, nil
	}
	if !strings.HasPrefix(cursor, cursorPrefix) {
		return 0, fmt.Errorf("invalid cursor %q", cursor)
	}
	raw := strings.TrimPrefix(cursor, cursorPrefix)
	offset, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || offset < 0 || strconv.FormatInt(offset, 10) != raw {
		return 0, fmt.Errorf("invalid cursor %q", cursor)
	}
	return offset, nil
}
