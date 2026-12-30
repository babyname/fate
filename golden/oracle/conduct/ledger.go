package conduct

import (
	"fmt"
	"sort"
	"sync"

	"github.com/babyname/fate/v4/golden/oracle/kernel/ledger"
)

// Store is a bounded, expiring result ledger for browsing only. Scoring never
// reads from it. Time is injected by the caller as an int64 so this package
// never reads the system clock.
type Store struct {
	mu      sync.Mutex
	maxLive int
	ttl     int64
	items   map[string]*record
	seq     int64
}

type record struct {
	outcome  RunOutcome
	created  int64
	canceled bool
}

// Status is the read-only progress view of one stored outcome.
type Status struct {
	ID             string `json:"id"`
	Status         string `json:"status"`
	EvaluatedCount int    `json:"evaluated_count"`
	Truncated      bool   `json:"truncated"`
	Relaxation     string `json:"relaxation"`
	Reason         string `json:"reason,omitempty"`
}

// NewStore creates a ledger with an upper bound on live entries and a TTL in
// the same time unit as the values passed to its methods.
func NewStore(maxLive int, ttl int64) (*Store, error) {
	if maxLive < 1 || ttl < 1 {
		return nil, fmt.Errorf("maxLive and ttl must be positive, got maxLive=%d ttl=%d", maxLive, ttl)
	}
	return &Store{
		maxLive: maxLive,
		ttl:     ttl,
		items:   make(map[string]*record),
	}, nil
}

// Put stores a completed outcome and returns a deterministic identifier.
// Expired records are removed and the oldest live record is evicted when the
// capacity is reached.
func (s *Store) Put(now int64, outcome RunOutcome) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune(now)
	if outcome.Book.Entries == nil {
		outcome.Book.Entries = []ledger.Entry{}
	}
	id := fmt.Sprintf("nb-%06d", s.seq+1)
	s.seq++
	if len(s.items) >= s.maxLive {
		s.evictOldest()
	}
	s.items[id] = &record{outcome: outcome, created: now}
	return id, nil
}

// Get returns a stored outcome without mutating the ledger or the outcome.
func (s *Store) Get(id string, now int64) (RunOutcome, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.live(id, now)
	if !ok {
		return RunOutcome{}, false
	}
	return rec.outcome, true
}

// Status returns budget, truncation and error metadata for one stored outcome.
func (s *Store) Status(id string, now int64) (Status, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.live(id, now)
	if !ok {
		return Status{}, false
	}
	return Status{
		ID:             id,
		Status:         "ready",
		EvaluatedCount: rec.outcome.Book.EvaluatedCount,
		Truncated:      rec.outcome.Book.Truncated,
		Relaxation:     rec.outcome.Book.Relaxation,
		Reason:         rec.outcome.Reason,
	}, true
}

// Cancel marks a live outcome as canceled.
func (s *Store) Cancel(id string, now int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.live(id, now)
	if !ok {
		return false
	}
	rec.canceled = true
	return true
}

// Len reports the number of live, non-canceled entries without mutating state.
func (s *Store) Len(now int64) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for id := range s.items {
		if _, ok := s.live(id, now); ok {
			n++
		}
	}
	return n
}

func (s *Store) live(id string, now int64) (*record, bool) {
	rec, ok := s.items[id]
	if !ok || rec.canceled {
		return nil, false
	}
	if now >= rec.created && now-rec.created >= s.ttl {
		return nil, false
	}
	return rec, true
}

func (s *Store) prune(now int64) {
	for id := range s.items {
		if now >= s.items[id].created && now-s.items[id].created >= s.ttl {
			delete(s.items, id)
		}
	}
}

func (s *Store) evictOldest() {
	ids := make([]string, 0, len(s.items))
	for id := range s.items {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := s.items[ids[i]], s.items[ids[j]]
		if a.created != b.created {
			return a.created < b.created
		}
		return ids[i] < ids[j]
	})
	if len(ids) > 0 {
		delete(s.items, ids[0])
	}
}
