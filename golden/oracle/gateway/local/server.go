// Package local is the loopback HTTP adapter of the v4.y engine.
//
// All GET routes are strictly read-only: they never mutate the result ledger or
// the stored Book. Time is injected so this package reads no system clock.
package local

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/babyname/fate/v4/asset"
	"github.com/babyname/fate/v4/golden/oracle/conduct"
	"github.com/babyname/fate/v4/golden/oracle/gateway/sdk"
)

// Config supplies deployment metadata and an injected clock.
type Config struct {
	ProgramVersion string
	LookupBaseURL  string
	Clock          func() int64
}

// Server binds the shared facade to a loopback-only HTTP handler.
type Server struct {
	engine *sdk.Engine
	cfg    Config
}

// NewServer validates its dependencies and returns a ready handler holder.
func NewServer(engine *sdk.Engine, cfg Config) (*Server, error) {
	if engine == nil {
		return nil, fmt.Errorf("engine is required")
	}
	if cfg.ProgramVersion == "" {
		return nil, fmt.Errorf("program version is required")
	}
	if cfg.Clock == nil {
		cfg.Clock = func() int64 { return 0 }
	}
	return &Server{engine: engine, cfg: cfg}, nil
}

// Handler returns the complete route table.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/namebooks", s.handleNamebooks)
	mux.HandleFunc("/namebooks/", s.handleNamebookResource)
	mux.HandleFunc("/lexicon/", s.handleLexicon)
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/", s.handleIndex)
	return mux
}

// ListenAndServe binds strictly to loopback; remote exposure is rejected.
func (s *Server) ListenAndServe(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return fmt.Errorf("local server may only bind loopback, got %q", host)
	}
	return http.ListenAndServe(addr, s.Handler())
}

type createRequest struct {
	Surname         string        `json:"surname"`
	SurnameStrokes  asset.Strokes `json:"surname_strokes"`
	FavoredElements []string      `json:"favored_elements,omitempty"`
	ZodiacBranch    string        `json:"zodiac_branch,omitempty"`
	AvoidGlyphs     []string      `json:"avoid_glyphs,omitempty"`
	RequireGlyphs   []string      `json:"require_glyphs,omitempty"`
	MaxEvaluations  int           `json:"max_evaluations,omitempty"`
}

type createResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type healthResponse struct {
	ProgramVersion string `json:"program_version"`
	AssetVersion   string `json:"asset_version"`
	Status         string `json:"status"`
}

func (s *Server) handleNamebooks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var body createRequest
	if err := dec.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request: "+err.Error())
		return
	}
	if body.MaxEvaluations < 0 {
		writeError(w, http.StatusBadRequest, "max_evaluations must be non-negative")
		return
	}
	schema := s.engine.Specification()
	if body.MaxEvaluations > 0 {
		var err error
		schema, err = schema.WithMaxEvaluations(body.MaxEvaluations)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		schema, err = schema.WithTopK(body.MaxEvaluations)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	req := conduct.RunRequest{
		Surname:         body.Surname,
		SurnameStrokes:  body.SurnameStrokes,
		FavoredElements: body.FavoredElements,
		ZodiacBranch:    body.ZodiacBranch,
		AvoidGlyphs:     body.AvoidGlyphs,
		RequireGlyphs:   body.RequireGlyphs,
		Specification:   &schema,
	}
	id, _, err := s.engine.Submit(s.cfg.Clock(), req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, createResponse{ID: id, Status: "queued"})
}

func (s *Server) handleNamebookResource(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	tail := strings.TrimPrefix(r.URL.Path, "/namebooks/")
	parts := strings.Split(tail, "/")
	if len(parts) < 1 || len(parts) > 2 || parts[0] == "" {
		writeError(w, http.StatusNotFound, "unknown resource")
		return
	}
	id := parts[0]
	now := s.cfg.Clock()
	switch {
	case len(parts) == 1:
		status, ok := s.engine.Status(id, now)
		if !ok {
			writeError(w, http.StatusNotFound, "namebook not found or expired")
			return
		}
		writeJSON(w, http.StatusOK, status)
	case parts[1] == "entries":
		page, size, err := parsePage(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		result, err := s.engine.Page(id, now, page, size)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, result)
	case parts[1] == "window":
		limit, err := parseLimit(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		result, err := s.engine.Window(id, now, r.URL.Query().Get("cursor"), limit)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, result)
	default:
		writeError(w, http.StatusNotFound, "unknown resource")
	}
}

func (s *Server) handleLexicon(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	glyph := strings.TrimPrefix(r.URL.Path, "/lexicon/")
	if glyph == "" || strings.Contains(glyph, "/") {
		writeError(w, http.StatusNotFound, "unknown glyph")
		return
	}
	entry, ok := s.engine.Lexicon(glyph)
	if !ok {
		writeError(w, http.StatusNotFound, "glyph not found")
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, healthResponse{
		ProgramVersion: s.cfg.ProgramVersion,
		AssetVersion:   s.engine.AssetVersion(),
		Status:         "ok",
	})
}

// handleIndex serves a local-only page with same-name lookup assistance:
// copying the full name, opening a configured official lookup entry and
// recording notes in browser storage. No request carries personal input out.
func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(localPage(s.cfg.LookupBaseURL)))
}

func parsePage(r *http.Request) (int, int, error) {
	page, size := 1, 20
	if raw := r.URL.Query().Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			return 0, 0, fmt.Errorf("invalid page %q", raw)
		}
		page = n
	}
	if raw := r.URL.Query().Get("size"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			return 0, 0, fmt.Errorf("invalid size %q", raw)
		}
		size = n
	}
	return page, size, nil
}

func parseLimit(r *http.Request) (int, error) {
	raw := r.URL.Query().Get("limit")
	if raw == "" {
		return 20, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid limit %q", raw)
	}
	return n, nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
