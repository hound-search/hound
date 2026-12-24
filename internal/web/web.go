package web

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	"github.com/hound-search/hound/houndconnect"
	"github.com/hound-search/hound/internal/api"
	"github.com/hound-search/hound/internal/config"
	"github.com/hound-search/hound/internal/mcpserver"
	"github.com/hound-search/hound/internal/searcher"
	"github.com/hound-search/hound/internal/ui"
)

// StatusPath is where indexing progress is reported as JSON. Unlike
// the search UI and APIs it is answered while indexes are still
// building, so operators can poll it to see how far indexing has
// got and when Hound will be ready to use.
const StatusPath = "/api/v1/status"

// Server is an HTTP server that handles all
// http traffic for hound. It is able to serve
// some traffic before indexes are built and
// then transition to all traffic afterwards.
type Server struct {
	cfg    *config.Config
	dev    bool
	ch     chan error
	status func() *searcher.Status

	mux *http.ServeMux
	lck sync.RWMutex
}

func (s *Server) currentStatus() *searcher.Status {
	if s.status == nil {
		return &searcher.Status{InProgress: []string{}}
	}
	return s.status()
}

func (s *Server) serveStatus(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json;charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if err := json.NewEncoder(w).Encode(s.currentStatus()); err != nil {
		log.Printf("Failed to encode status JSON: %v", err)
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == s.cfg.HealthCheckURI {
		_, _ = fmt.Fprintln(w, "👍")
		return
	}

	if r.URL.Path == StatusPath {
		s.serveStatus(w)
		return
	}

	s.lck.RLock()
	defer s.lck.RUnlock()
	if m := s.mux; m != nil {
		m.ServeHTTP(w, r)
	} else {
		snap := s.currentStatus()
		http.Error(w,
			fmt.Sprintf(
				"Hound is not ready. Indexing %d/%d repositories (%.1f%%). See %s for details.",
				snap.Completed, snap.Total, snap.Percent, StatusPath),
			http.StatusServiceUnavailable)
	}
}

func (s *Server) serveWith(m *http.ServeMux) {
	s.lck.Lock()
	defer s.lck.Unlock()
	s.mux = m
}

// Start creates a new server that will immediately start handling HTTP traffic.
// The HTTP server will return 200 on the health check and on StatusPath, but a
// 503 on every other request until ServeWithIndex is called to begin serving
// search traffic with the given searchers. builder, if non-nil, backs StatusPath
// and is shared with the code building the indexes.
func Start(cfg *config.Config, addr string, dev bool, builder *searcher.Builder) *Server {
	ch := make(chan error)

	s := &Server{
		cfg:    cfg,
		dev:    dev,
		ch:     ch,
		status: builder.Status,
	}

	go func() {
		ch <- http.ListenAndServe(addr, s)
	}()

	return s
}

// ServeWithIndex allow the server to start offering the search UI and the
// search APIs operating on the given indexes.
func (s *Server) ServeWithIndex(
	idx map[string]*searcher.Searcher,
	assets http.Handler,
) error {
	m := http.NewServeMux()
	if assets == nil {
		h, err := ui.Content(s.dev, s.cfg)
		if err != nil {
			return err
		}
		assets = h
	} else {
		// Serve the discovery document from the Hound origin in both v2 modes.
		m.HandleFunc("GET /open_search.xml", ui.ServeOpenSearch)
	}

	m.Handle("/", assets)

	api.Setup(m, idx, s.cfg.ResultLimit)
	if mcp := s.cfg.MCP; mcp.IsEnabled() {
		if err := mcpserver.Setup(
			m,
			idx,
			mcpserver.WithPath(mcp.Path),
		); err != nil {
			return err
		}
	}

	rpc := connect.NewServer()
	houndconnect.RegisterHoundServiceHandler(
		rpc,
		&service{idx: idx, cfg: s.cfg})
	connecthttp.Mount(m, rpc)

	s.serveWith(m)

	return <-s.ch
}
