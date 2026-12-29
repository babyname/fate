package http

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"math/rand"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/babyname/fate/v4"
	"github.com/babyname/fate/v4/ent"
	"github.com/babyname/fate/v4/internal/analysis"
	"github.com/babyname/fate/v4/internal/repository"
)

// catalogueLimit is the rank boundary between the ranked candidate catalogue
// (候选名册, page-based) and the exploration pool (探索更多, seeded sample).
// The two partitions are disjoint by construction and never depend on mutable
// server-side "shown" state.
const catalogueLimit = 1000

type Handler struct {
	fate       fate.Fate
	mux        *http.ServeMux
	store      *taskStore
	staticFS   fs.FS
	fileServer http.Handler
	repo       *repository.Repository
}

type taskSnapshot struct {
	state   string
	result  *fate.GenerateResult
	preview []analysis.NameResult
	total   int
	batch   int
	errMsg  string
}

type taskEntry struct {
	mu      sync.RWMutex
	result  *fate.GenerateResult
	preview []analysis.NameResult
	state   string // computing | done | failed
	total   int
	batch   int
	errMsg  string
	request generateRequest
	created time.Time
}

func (e *taskEntry) snapshot() taskSnapshot {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return taskSnapshot{
		state:   e.state,
		result:  e.result,
		preview: e.preview,
		total:   e.total,
		batch:   e.batch,
		errMsg:  e.errMsg,
	}
}

func (e *taskEntry) loadResult() *fate.GenerateResult {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.result
}

func (e *taskEntry) storeResult(r *fate.GenerateResult) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.result = r
	e.state = "done"
	e.total = r.ExcellentTable.Len()
	e.batch++
}

// storeBatch records a streaming preview batch or the final complete result.
func (e *taskEntry) storeBatch(b fate.StreamBatch) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.batch++
	if b.IsFinal {
		if b.Result != nil {
			e.result = b.Result
			e.total = b.Result.ExcellentTable.Len()
		}
		if b.TopResults != nil {
			e.preview = b.TopResults
		}
		e.state = "done"
		return
	}
	e.preview = b.TopResults
	e.total = b.Total
}

func (e *taskEntry) markFailed(msg string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.state = "failed"
	e.errMsg = msg
}

type taskStore struct {
	mu    sync.RWMutex
	tasks map[string]*taskEntry
	byKey map[string]string
	genMu sync.Mutex
}

type generateRequest struct {
	Surname      string `json:"surname"`
	Born         string `json:"born"`
	Sex          string `json:"sex"`
	PoetryMode   int    `json:"poetry_mode"`
	XiYongMethod string `json:"xi_yong_method"`
	AvoidChars   string `json:"avoid_chars"`
	RequireChars string `json:"require_chars"`
	FilterType   int    `json:"filter_type"`
}

// NewHandler creates an initialized Handler with all routes registered.
func NewHandler(f fate.Fate, staticFS fs.FS, repo *repository.Repository) *Handler {
	h := &Handler{
		fate:     f,
		mux:      http.NewServeMux(),
		store:    newTaskStore(),
		staticFS: staticFS,
		repo:     repo,
	}
	h.fileServer = http.FileServer(http.FS(h.staticFS))
	h.registerRoutes()
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if origin != "" {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	}
	if r.Method == http.MethodOptions {
		w.WriteHeader(204)
		return
	}
	h.mux.ServeHTTP(w, r)
}

func (h *Handler) registerRoutes() {
	h.mux.HandleFunc("POST /api/v1/generate", h.handleGenerate)
	h.mux.HandleFunc("GET /api/v1/status", h.handleStatus)
	h.mux.HandleFunc("GET /api/v1/result", h.handleResult)
	h.mux.HandleFunc("GET /api/v1/explore", h.handleExplore)
	h.mux.HandleFunc("GET /api/v1/names", h.handleNames)
	h.mux.HandleFunc("GET /api/v1/name_detail", h.handleNameDetail)
	h.mux.HandleFunc("GET /api/v1/characters", h.handleCharacters)
	h.mux.HandleFunc("GET /", h.handleStatic)
}

func newTaskStore() *taskStore {
	return &taskStore{
		tasks: make(map[string]*taskEntry),
		byKey: make(map[string]string),
	}
}

func (s *taskStore) Get(key string) (*taskEntry, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entry, ok := s.tasks[key]
	return entry, ok
}

func (s *taskStore) Set(key string, entry *taskEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tasks[key] = entry
}

// TaskIDForRequest returns the cached task for an identical generate request.
func (s *taskStore) TaskIDForRequest(fingerprint string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.byKey[fingerprint]
	return id, ok
}

func (s *taskStore) SetWithFingerprint(fingerprint, taskID string, entry *taskEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byKey[fingerprint] = taskID
	s.tasks[taskID] = entry
}

// Fingerprint identifies a semantically identical generate request so a repeat
// submission reuses the previous task instead of recomputing 10000 candidates.
func (req generateRequest) Fingerprint() string {
	raw, err := json.Marshal(req)
	if err != nil {
		return ""
	}
	return string(raw)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (h *Handler) handleGenerate(w http.ResponseWriter, r *http.Request) {
	var req generateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, 400, "invalid request body")
		return
	}
	if req.Surname == "" {
		writeError(w, 400, "surname is required")
		return
	}

	born, err := time.Parse("2006/01/02 15:04", req.Born)
	if err != nil {
		writeError(w, 400, "invalid born date format, use 2006/01/02 15:04")
		return
	}

	sex := fate.SexBoy
	if req.Sex == "girl" {
		sex = fate.SexGirl
	}

	// Parse optional comma-separated char lists.
	avoidChars := strings.Split(req.AvoidChars, ",")
	requireChars := strings.Split(req.RequireChars, ",")
	if len(avoidChars) == 1 && avoidChars[0] == "" {
		avoidChars = nil
	}
	if len(requireChars) == 1 && requireChars[0] == "" {
		requireChars = nil
	}

	genReq := fate.GenerateRequest{
		LastName: req.Surname,
		Born:     born,
		Sex:      sex,
		Filter: &fate.FilterOption{
			CharacterFilter:     true,
			RegularFilter:       true,
			WuXingFilter:        true,
			PoetryMode:          req.PoetryMode,
			XiYongMethod:        req.XiYongMethod,
			AvoidCharacters:     avoidChars,
			RequireCharacters:   requireChars,
			CharacterFilterType: fate.CharacterFilterType(req.FilterType),
		},
	}

	fingerprint := req.Fingerprint()
	// Deduplicate identical requests while the task is still computing as well
	// as after completion, without serializing distinct generation requests.
	h.store.genMu.Lock()
	if fingerprint != "" {
		if taskID, ok := h.store.TaskIDForRequest(fingerprint); ok {
			if entry, found := h.store.Get(taskID); found {
				h.store.genMu.Unlock()
				snap := entry.snapshot()
				writeJSON(w, 200, map[string]any{
					"task_id": taskID,
					"state":   snap.state,
					"total":   snap.total,
					"batch":   snap.batch,
					"cached":  true,
				})
				return
			}
		}
	}

	taskID := fmt.Sprintf("%d", time.Now().UnixNano())
	entry := &taskEntry{
		state:   "computing",
		request: req,
		created: time.Now(),
	}
	if fingerprint != "" {
		h.store.SetWithFingerprint(fingerprint, taskID, entry)
	} else {
		h.store.Set(taskID, entry)
	}
	h.store.genMu.Unlock()

	// Run generation asynchronously so the first preview batch reaches the UI
	// in seconds instead of blocking until the full 10000-candidate pass ends.
	go h.runGeneration(entry, genReq)

	writeJSON(w, 200, map[string]any{
		"task_id": taskID,
		"state":   "computing",
		"total":   0,
		"batch":   0,
		"cached":  false,
	})
}

func (h *Handler) runGeneration(entry *taskEntry, genReq fate.GenerateRequest) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	err := h.fate.GenerateStream(ctx, genReq, func(batch fate.StreamBatch) {
		entry.storeBatch(batch)
	})
	if err != nil {
		entry.markFailed(err.Error())
	}
}

func (h *Handler) handleStatus(w http.ResponseWriter, r *http.Request) {
	taskID := r.URL.Query().Get("task_id")
	if taskID == "" {
		writeError(w, 400, "task_id is required")
		return
	}

	entry, ok := h.store.Get(taskID)
	if !ok {
		writeError(w, 404, "task not found")
		return
	}

	snap := entry.snapshot()
	resp := map[string]any{
		"task_id": taskID,
		"state":   snap.state,
		"total":   snap.total,
		"batch":   snap.batch,
		"ready":   len(snap.preview) > 0 || snap.result != nil,
	}
	if snap.state == "done" && snap.result != nil {
		resp["total"] = snap.result.ExcellentTable.Len()
	}
	if snap.state == "failed" {
		resp["error"] = snap.errMsg
	}
	writeJSON(w, 200, resp)
}

func (h *Handler) handleResult(w http.ResponseWriter, r *http.Request) {
	taskID := r.URL.Query().Get("task_id")
	if taskID == "" {
		writeError(w, 400, "task_id is required")
		return
	}

	entry, ok := h.store.Get(taskID)
	if !ok {
		writeError(w, 404, "task not found")
		return
	}

	snap := entry.snapshot()
	if snap.state == "failed" {
		writeError(w, 409, snap.errMsg)
		return
	}
	if snap.result == nil {
		preview := snap.preview
		if preview == nil {
			preview = []analysis.NameResult{}
		}
		top3 := make([]analysis.NameResult, 0, 3)
		for i := range preview {
			if i >= 3 {
				break
			}
			top3 = append(top3, preview[i])
		}
		writeJSON(w, 200, map[string]any{
			"task_id":   taskID,
			"state":     snap.state,
			"batch":     snap.batch,
			"top_names": preview,
			"top3":      top3,
			"top10":     []fate.ExcellentEntry{},
			"total":     snap.total,
		})
		return
	}

	topNames := snap.result.TopNames
	top3 := make([]fate.NameResult, 0, 3)
	for i := range topNames {
		if i >= 3 {
			break
		}
		top3 = append(top3, topNames[i])
	}

	top10Entries := snap.result.ExcellentTable.TopN(10)
	if top10Entries == nil {
		top10Entries = []fate.ExcellentEntry{}
	}

	writeJSON(w, 200, map[string]any{
		"task_id":   taskID,
		"state":     snap.state,
		"batch":     snap.batch,
		"top_names": topNames,
		"top3":      top3,
		"top10":     top10Entries,
		"total":     snap.result.ExcellentTable.Len(),
	})
}

// explorePool returns a deterministic permutation of the ranks beyond
// catalogueLimit, derived from taskID so exploration is repeatable and never
// relies on mutable shown state.
func explorePool(taskID string, entries []fate.ExcellentEntry) []fate.ExcellentEntry {
	start := min(catalogueLimit, len(entries))
	if start >= len(entries) {
		return []fate.ExcellentEntry{}
	}
	pool := make([]fate.ExcellentEntry, len(entries)-start)
	copy(pool, entries[start:])
	h := fnv.New64a()
	_, _ = h.Write([]byte(taskID))
	rng := rand.New(rand.NewSource(int64(h.Sum64())))
	rng.Shuffle(len(pool), func(i, j int) {
		pool[i], pool[j] = pool[j], pool[i]
	})
	return pool
}

func (h *Handler) handleExplore(w http.ResponseWriter, r *http.Request) {
	taskID := r.URL.Query().Get("task_id")
	if taskID == "" {
		writeError(w, 400, "task_id is required")
		return
	}

	entry, ok := h.store.Get(taskID)
	if !ok {
		writeError(w, 404, "task not found")
		return
	}

	snap := entry.snapshot()
	if snap.result == nil {
		writeJSON(w, 200, map[string]any{
			"task_id": taskID, "state": snap.state, "names": []fate.ExcellentEntry{},
			"shown_count": 0, "total": 0, "offset": 0, "has_more": false,
			"catalogue_limit": catalogueLimit,
		})
		return
	}

	count := 10
	if c := r.URL.Query().Get("count"); c != "" {
		fmt.Sscanf(c, "%d", &count)
		if count <= 0 || count > 100 {
			count = 10
		}
	}
	offset := 0
	if o := r.URL.Query().Get("offset"); o != "" {
		fmt.Sscanf(o, "%d", &offset)
		if offset < 0 {
			offset = 0
		}
	}
	hasPoetry := r.URL.Query().Get("has_poetry")
	wuxing := r.URL.Query().Get("wuxing")

	pool := explorePool(taskID, snap.result.ExcellentTable.AllEntries())
	eligible := make([]fate.ExcellentEntry, 0, len(pool))
	for _, e := range pool {
		if hasPoetry == "true" && !e.HasPoetry {
			continue
		}
		if wuxing != "" && e.WuXing1 != wuxing && e.WuXing2 != wuxing {
			continue
		}
		eligible = append(eligible, e)
	}

	names := []fate.ExcellentEntry{}
	if offset < len(eligible) {
		end := min(offset+count, len(eligible))
		names = append(names, eligible[offset:end]...)
	}

	writeJSON(w, 200, map[string]any{
		"task_id":         taskID,
		"state":           "done",
		"names":           names,
		"shown_count":     offset + len(names),
		"total":           len(eligible),
		"offset":          offset,
		"has_more":        offset+len(names) < len(eligible),
		"catalogue_limit": catalogueLimit,
	})
}

func (h *Handler) handleNames(w http.ResponseWriter, r *http.Request) {
	taskID := r.URL.Query().Get("task_id")
	if taskID == "" {
		writeError(w, 400, "task_id is required")
		return
	}

	entry, ok := h.store.Get(taskID)
	if !ok {
		writeError(w, 404, "task not found")
		return
	}

	page := 1
	if p := r.URL.Query().Get("page"); p != "" {
		fmt.Sscanf(p, "%d", &page)
		if page < 1 {
			page = 1
		}
	}

	pageSize := 20
	if s := r.URL.Query().Get("size"); s != "" {
		fmt.Sscanf(s, "%d", &pageSize)
		if pageSize <= 0 || pageSize > 100 {
			pageSize = 20
		}
	}

	start := 0
	if s := r.URL.Query().Get("start"); s != "" {
		fmt.Sscanf(s, "%d", &start)
		if start < 0 {
			start = 0
		}
	}

	snap := entry.snapshot()
	if snap.result == nil {
		preview := snap.preview
		if preview == nil {
			preview = []analysis.NameResult{}
		}
		from := (page - 1) * pageSize
		to := min(from+pageSize, len(preview))
		items := []analysis.NameResult{}
		if from < len(preview) {
			items = append(items, preview[from:to]...)
		}
		writeJSON(w, 200, map[string]any{
			"task_id": taskID, "state": snap.state, "batch": snap.batch,
			"names": items, "page": page, "size": pageSize, "start": start,
			"total": len(preview), "catalogue_limit": catalogueLimit,
		})
		return
	}

	catalogueEnd := min(catalogueLimit, snap.result.ExcellentTable.Len())
	available := max(0, catalogueEnd-start)
	if available == 0 {
		writeJSON(w, 200, map[string]any{
			"task_id": taskID, "state": "done", "names": []analysis.NameResult{},
			"page": 1, "size": pageSize, "start": start, "total": 0,
			"catalogue_limit": catalogueEnd,
		})
		return
	}
	totalPages := (available-1)/pageSize + 1
	if page > totalPages {
		page = totalPages
	}
	offset := start + (page-1)*pageSize
	limit := min(pageSize, catalogueEnd-offset)
	pagedNames := snap.result.Candidates(offset, limit)
	if pagedNames == nil {
		pagedNames = []analysis.NameResult{}
	}

	writeJSON(w, 200, map[string]any{
		"task_id": taskID, "state": "done", "batch": snap.batch,
		"names": pagedNames, "page": page, "size": pageSize, "start": start,
		"total": available, "catalogue_limit": catalogueEnd,
	})
}

func (h *Handler) handleNameDetail(w http.ResponseWriter, r *http.Request) {
	taskID := r.URL.Query().Get("task_id")
	char1 := r.URL.Query().Get("char1")
	char2 := r.URL.Query().Get("char2")

	if char1 == "" || char2 == "" {
		writeError(w, 400, "char1, char2 are required")
		return
	}

	if taskID != "" {
		entry, ok := h.store.Get(taskID)
		if ok {
			result := entry.loadResult()
			if result != nil {
				if name, found := result.Candidate(char1, char2); found {
					writeJSON(w, 200, map[string]any{"name_result": name})
					return
				}

				// Return partial info from CharMap.
				c1, ok1 := result.CharMap[char1]
				c2, ok2 := result.CharMap[char2]
				if ok1 && ok2 {
					surname := ""
					if len(result.TopNames) > 0 {
						surname = result.TopNames[0].Surname
					}
					nr := fate.NameResult{
						FullName: surname + char1 + char2,
						Surname:  surname,
						Char1:    c1,
						Char2:    c2,
					}
					writeJSON(w, 200, map[string]any{"name_result": nr})
					return
				}
			}
		}
	}

	writeError(w, 404, "name not found")
}

func (h *Handler) handleCharacters(w http.ResponseWriter, r *http.Request) {
	char := r.URL.Query().Get("char")
	if char == "" {
		writeError(w, 400, "character is required")
		return
	}

	ctx := r.Context()
	results, err := h.repo.GetCharacters(ctx, repository.Char(char))
	if err != nil {
		writeError(w, 500, "query failed: "+err.Error())
		return
	}

	if results == nil {
		results = []*ent.Character{}
	}

	writeJSON(w, 200, map[string]any{"characters": results})
}

func (h *Handler) handleStatic(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if path == "/" || path == "" {
		path = "/index.html"
	}

	// If staticFS is nil, fallback gracefully.
	if h.staticFS == nil {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(200)
		_, _ = w.Write([]byte("Fate API Server\n\nAvailable endpoints:\n  POST /api/v1/generate\n  GET  /api/v1/status\n  GET  /api/v1/result\n  GET  /api/v1/names\n  GET  /api/v1/explore\n  GET  /api/v1/name_detail\n  GET  /api/v1/characters\n"))
		return
	}

	// Try the requested path.
	cleaned := strings.TrimPrefix(path, "/")
	f, err := h.staticFS.Open(cleaned)
	if err != nil {
		// Fallback to index.html for SPA routes.
		f, err = h.staticFS.Open("index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
	}
	defer f.Close()

	// Read file content and serve.
	data, err := io.ReadAll(f)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	// Set content type based on extension.
	switch {
	case strings.HasSuffix(path, ".html"):
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	case strings.HasSuffix(path, ".css"):
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case strings.HasSuffix(path, ".js"):
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	case strings.HasSuffix(path, ".png"):
		w.Header().Set("Content-Type", "image/png")
	case strings.HasSuffix(path, ".jpg") || strings.HasSuffix(path, ".jpeg"):
		w.Header().Set("Content-Type", "image/jpeg")
	case strings.HasSuffix(path, ".svg"):
		w.Header().Set("Content-Type", "image/svg+xml")
	case strings.HasSuffix(path, ".ico"):
		w.Header().Set("Content-Type", "image/x-icon")
	case strings.HasSuffix(path, ".json"):
		w.Header().Set("Content-Type", "application/json")
	case strings.HasSuffix(path, ".woff2"):
		w.Header().Set("Content-Type", "font/woff2")
	case strings.HasSuffix(path, ".ttf"):
		w.Header().Set("Content-Type", "font/ttf")
	}

	w.WriteHeader(200)
	_, _ = w.Write(data)
}
