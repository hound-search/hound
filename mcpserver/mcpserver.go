// Package mcpserver exposes Hound's search index to AI agents through the
// Model Context Protocol (streamable HTTP transport, mounted at /mcp).
package mcpserver

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hound-search/hound/config"
	"github.com/hound-search/hound/index"
	"github.com/hound-search/hound/searcher"
)

const (
	// Path at which the MCP endpoint is mounted on the hound HTTP server.
	Path = "/mcp"

	defaultContext     = 2
	maxContext         = 20
	defaultMaxFiles    = 50
	maxMaxFiles        = 500
	defaultMaxMatches  = 200
	maxMaxMatches      = 5000
	maxOutputBytes     = 120 * 1024
	maxReadBytes       = 512 * 1024
	defaultListFiles   = 500
	maxListFiles       = 5000
	codesearchRegexURL = "https://github.com/google/re2/wiki/Syntax"
)

var (
	boolFalse = false
	boolTrue  = true
)

// Server wraps the hound searchers for use by MCP tools.
type Server struct {
	cfg *config.Config
	idx map[string]*searcher.Searcher
}

type searchArgs struct {
	Query        string   `json:"query" jsonschema:"Regular expression (RE2 syntax) to search for. Use literal=true to search for the exact text instead."`
	Repos        []string `json:"repos,omitempty" jsonschema:"Repository names to search (see list_repos). Omit or leave empty to search every repository."`
	Files        string   `json:"files,omitempty" jsonschema:"Only search files whose repo-relative path matches this regular expression, e.g. \\.go$ or ^src/api/"`
	ExcludeFiles string   `json:"exclude_files,omitempty" jsonschema:"Skip files whose path matches this regular expression, e.g. _test\\.go$|/vendor/"`
	IgnoreCase   bool     `json:"ignore_case,omitempty" jsonschema:"Case-insensitive match. Default false."`
	Literal      bool     `json:"literal,omitempty" jsonschema:"Treat query as a literal string rather than a regular expression. Default false."`
	Context      *int     `json:"context,omitempty" jsonschema:"Lines of context to show before and after each match (0-20). Default 2."`
	MaxFiles     int      `json:"max_files,omitempty" jsonschema:"Maximum number of matching files to return per repository (1-500). Default 50."`
	MaxMatches   int      `json:"max_matches,omitempty" jsonschema:"Maximum number of matching lines to return per repository (1-5000). Default 200."`
}

type listReposArgs struct{}

type listFilesArgs struct {
	Repo    string `json:"repo" jsonschema:"Repository name (see list_repos)."`
	Pattern string `json:"pattern,omitempty" jsonschema:"Optional regular expression; only paths matching it are returned, e.g. handler.*\\.go$ or (?i)readme"`
	Max     int    `json:"max,omitempty" jsonschema:"Maximum number of paths to return (1-5000). Default 500."`
}

type readFileArgs struct {
	Repo      string `json:"repo" jsonschema:"Repository name (see list_repos)."`
	Path      string `json:"path" jsonschema:"Repo-relative file path, exactly as returned by search or list_files."`
	StartLine int    `json:"start_line,omitempty" jsonschema:"First line to return (1-based). Default 1."`
	EndLine   int    `json:"end_line,omitempty" jsonschema:"Last line to return (inclusive). Default: end of file."`
}

type reindexArgs struct {
	Repos []string `json:"repos,omitempty" jsonschema:"Repository names to reindex. Omit to reindex every repository."`
}

// Handler returns an http.Handler serving the MCP endpoint for the given searchers.
func Handler(cfg *config.Config, idx map[string]*searcher.Searcher) http.Handler {
	s := &Server{cfg: cfg, idx: idx}
	srv := s.newServer()
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return srv
	}, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
	})
}

// Setup mounts the MCP endpoint on the given mux.
func Setup(m *http.ServeMux, cfg *config.Config, idx map[string]*searcher.Searcher) {
	m.Handle(Path, Handler(cfg, idx))
}

func (s *Server) instructions() string {
	names := s.repoNames()
	return strings.Join([]string{
		"Hound is a trigram-indexed regular-expression code search over these repositories: " +
			strings.Join(names, ", ") + ".",
		"Workflow: `search` to find code (regex, RE2 syntax, narrow with `files`/`repos`), " +
			"`read_file` to open a file at specific lines, `list_files` to find files by name, " +
			"`list_repos` for repository details including the local path on disk.",
		"Searches are fast; prefer several precise searches over one broad one. " +
			"Results report repo-relative paths; `list_repos` gives each repo's root directory if you need absolute paths.",
		"Indexes refresh automatically shortly after files change on disk; call `reindex` only if a very recent change is missing.",
	}, "\n")
}

func (s *Server) newServer() *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{
		Name:    "hound",
		Title:   "Hound code search",
		Version: "0.8.0",
	}, &mcp.ServerOptions{
		Instructions: s.instructions(),
	})

	ro := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &boolFalse, IdempotentHint: true}

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "search",
		Title:       "Search code",
		Description: "Regular-expression search across the indexed repositories. Returns matching lines with line numbers and surrounding context, grouped by repository and file. Syntax: RE2 (" + codesearchRegexURL + "). Tips: set literal=true for exact text with special characters; use files to restrict by path (e.g. \\.py$); use repos to restrict to specific repositories.",
		Annotations: ro,
	}, s.search)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_repos",
		Title:       "List repositories",
		Description: "List every indexed repository with its name, source URL, local root directory, indexed revision and index time.",
		Annotations: ro,
	}, s.listRepos)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_files",
		Title:       "List files",
		Description: "List the indexed file paths of one repository, optionally filtered by a regular expression on the path. Useful for locating a file by name.",
		Annotations: ro,
	}, s.listFiles)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "read_file",
		Title:       "Read file",
		Description: "Return the contents of an indexed file (as of the last index), with line numbers, optionally limited to a line range.",
		Annotations: ro,
	}, s.readFile)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "reindex",
		Title:       "Reindex repositories",
		Description: "Ask hound to re-scan repositories for changes now instead of waiting for the next poll. Returns immediately; the index swaps in once the rebuild finishes.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: &boolFalse, OpenWorldHint: &boolFalse, IdempotentHint: true},
	}, s.reindex)

	return srv
}

func (s *Server) repoNames() []string {
	names := make([]string, 0, len(s.idx))
	for name := range s.idx {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (s *Server) resolveRepos(repos []string) ([]string, error) {
	if len(repos) == 0 {
		return s.repoNames(), nil
	}
	var out []string
	var unknown []string
	for _, r := range repos {
		r = strings.TrimSpace(r)
		if r == "" || r == "*" {
			return s.repoNames(), nil
		}
		if s.idx[r] == nil {
			unknown = append(unknown, r)
			continue
		}
		out = append(out, r)
	}
	if len(unknown) > 0 {
		return nil, fmt.Errorf("unknown repositories: %s (known: %s)",
			strings.Join(unknown, ", "), strings.Join(s.repoNames(), ", "))
	}
	sort.Strings(out)
	return out, nil
}

func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

func errorResult(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
	}
}

func clamp(v, min, max, def int) int {
	if v == 0 {
		return def
	}
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

type repoResult struct {
	name string
	res  *index.SearchResponse
	err  error
}

func (s *Server) search(ctx context.Context, _ *mcp.CallToolRequest, args searchArgs) (*mcp.CallToolResult, any, error) {
	if strings.TrimSpace(args.Query) == "" {
		return errorResult(fmt.Errorf("query is required")), nil, nil
	}

	repos, err := s.resolveRepos(args.Repos)
	if err != nil {
		return errorResult(err), nil, nil
	}

	linesOfContext := defaultContext
	if args.Context != nil {
		linesOfContext = *args.Context
		if linesOfContext < 0 {
			linesOfContext = 0
		}
		if linesOfContext > maxContext {
			linesOfContext = maxContext
		}
	}

	opt := index.SearchOptions{
		IgnoreCase:        args.IgnoreCase,
		LiteralSearch:     args.Literal,
		LinesOfContext:    uint(linesOfContext),
		FileRegexp:        args.Files,
		ExcludeFileRegexp: args.ExcludeFiles,
		Limit:             clamp(args.MaxFiles, 1, maxMaxFiles, defaultMaxFiles),
		MaxResults:        clamp(args.MaxMatches, 1, maxMaxMatches, defaultMaxMatches),
	}

	ch := make(chan repoResult, len(repos))
	for _, name := range repos {
		go func(name string) {
			res, err := s.idx[name].Search(args.Query, &opt)
			ch <- repoResult{name, res, err}
		}(name)
	}

	results := map[string]*index.SearchResponse{}
	for range repos {
		r := <-ch
		if r.err != nil {
			return errorResult(fmt.Errorf("search failed in %s: %s", r.name, r.err)), nil, nil
		}
		if r.res != nil && len(r.res.Matches) > 0 {
			results[r.name] = r.res
		}
	}

	var b strings.Builder
	totalFiles, totalMatches := 0, 0
	truncated := false

	for _, name := range repos {
		res := results[name]
		if res == nil {
			continue
		}
		matchesInRepo := 0
		for _, fm := range res.Matches {
			matchesInRepo += len(fm.Matches)
		}
		totalFiles += res.FilesWithMatch
		totalMatches += matchesInRepo

		fmt.Fprintf(&b, "## %s (%d files with matches", name, res.FilesWithMatch)
		if res.FilesWithMatch > len(res.Matches) {
			fmt.Fprintf(&b, ", showing %d", len(res.Matches))
		}
		b.WriteString(")\n")

		for _, fm := range res.Matches {
			if b.Len() > maxOutputBytes {
				truncated = true
				break
			}
			fmt.Fprintf(&b, "### %s", fm.Filename)
			if fm.AutoGenerated {
				b.WriteString(" (auto-generated)")
			}
			b.WriteString("\n")
			writeMatches(&b, fm.Matches)
			b.WriteString("\n")
		}
		if truncated {
			break
		}
	}

	if totalMatches == 0 {
		return textResult(fmt.Sprintf("No matches for %q in %s.", args.Query, strings.Join(repos, ", "))), nil, nil
	}

	head := fmt.Sprintf("%d matching files across %d repositories searched; %d matching lines shown.\n",
		totalFiles, len(repos), totalMatches)
	notes := []string{}
	if truncated {
		notes = append(notes, "Output truncated: narrow the search with files, repos or a more specific query.")
	}
	for _, name := range repos {
		if res := results[name]; res != nil && res.FilesWithMatch > len(res.Matches) {
			notes = append(notes, fmt.Sprintf("%s: only %d of %d matching files shown (raise max_files or narrow with files).",
				name, len(res.Matches), res.FilesWithMatch))
		}
	}
	if len(notes) > 0 {
		head += strings.Join(notes, "\n") + "\n"
	}

	return textResult(head + "\n" + b.String()), nil, nil
}

// Write matches grep-style, merging overlapping context blocks so a line
// is never printed twice.
func writeMatches(b *strings.Builder, matches []*index.Match) {
	lastPrinted := 0
	for _, m := range matches {
		start := m.LineNumber - len(m.Before)
		if lastPrinted > 0 && start > lastPrinted+1 {
			b.WriteString("  ...\n")
		}
		for i, line := range m.Before {
			n := start + i
			if n <= lastPrinted {
				continue
			}
			fmt.Fprintf(b, "  %d  %s\n", n, line)
			lastPrinted = n
		}
		if m.LineNumber > lastPrinted {
			fmt.Fprintf(b, "> %d  %s\n", m.LineNumber, m.Line)
			lastPrinted = m.LineNumber
		}
		for i, line := range m.After {
			n := m.LineNumber + 1 + i
			if n <= lastPrinted {
				continue
			}
			fmt.Fprintf(b, "  %d  %s\n", n, line)
			lastPrinted = n
		}
	}
}

func (s *Server) listRepos(ctx context.Context, _ *mcp.CallToolRequest, _ listReposArgs) (*mcp.CallToolResult, any, error) {
	var b strings.Builder
	for _, name := range s.repoNames() {
		sr := s.idx[name]
		fmt.Fprintf(&b, "- %s\n    url: %s\n    root: %s\n    vcs: %s\n    rev: %s\n    indexed: %s\n",
			name, sr.Repo.Url, sr.SourceDir(), sr.Repo.Vcs, sr.Rev(), sr.IndexedAt().Format("2006-01-02 15:04:05 MST"))
	}
	if b.Len() == 0 {
		return textResult("No repositories are indexed."), nil, nil
	}
	return textResult(b.String()), nil, nil
}

func (s *Server) listFiles(ctx context.Context, _ *mcp.CallToolRequest, args listFilesArgs) (*mcp.CallToolResult, any, error) {
	sr := s.idx[args.Repo]
	if sr == nil {
		return errorResult(fmt.Errorf("unknown repository %q (known: %s)", args.Repo, strings.Join(s.repoNames(), ", "))), nil, nil
	}

	max := clamp(args.Max, 1, maxListFiles, defaultListFiles)

	var matcher func(string) bool
	if args.Pattern != "" {
		re, err := compileRegexp(args.Pattern)
		if err != nil {
			return errorResult(fmt.Errorf("invalid pattern: %s", err)), nil, nil
		}
		matcher = re
	}

	files := sr.Files()
	sort.Strings(files)
	var out []string
	total := 0
	for _, f := range files {
		if matcher != nil && !matcher(f) {
			continue
		}
		total++
		if len(out) < max {
			out = append(out, f)
		}
	}

	if total == 0 {
		return textResult(fmt.Sprintf("No indexed files in %s match %q.", args.Repo, args.Pattern)), nil, nil
	}

	head := fmt.Sprintf("%d files in %s", total, args.Repo)
	if args.Pattern != "" {
		head += fmt.Sprintf(" matching %q", args.Pattern)
	}
	if total > len(out) {
		head += fmt.Sprintf(" (showing first %d; raise max or refine pattern)", len(out))
	}
	return textResult(head + ":\n" + strings.Join(out, "\n") + "\n"), nil, nil
}

func (s *Server) readFile(ctx context.Context, _ *mcp.CallToolRequest, args readFileArgs) (*mcp.CallToolResult, any, error) {
	sr := s.idx[args.Repo]
	if sr == nil {
		return errorResult(fmt.Errorf("unknown repository %q (known: %s)", args.Repo, strings.Join(s.repoNames(), ", "))), nil, nil
	}
	if args.Path == "" {
		return errorResult(fmt.Errorf("path is required")), nil, nil
	}

	data, err := sr.ReadFile(args.Path)
	if err != nil {
		if os.IsNotExist(err) {
			return errorResult(fmt.Errorf("%s is not in the index for %s (binary, ignored, or wrong path; try list_files)", args.Path, args.Repo)), nil, nil
		}
		return errorResult(err), nil, nil
	}

	lines := strings.Split(string(data), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	total := len(lines)

	start := args.StartLine
	if start < 1 {
		start = 1
	}
	end := args.EndLine
	if end < 1 || end > total {
		end = total
	}
	if start > total {
		return errorResult(fmt.Errorf("start_line %d is past the end of the file (%d lines)", start, total)), nil, nil
	}
	if end < start {
		return errorResult(fmt.Errorf("end_line %d is before start_line %d", end, start)), nil, nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s/%s (%d lines total, showing %d-%d, rev %s)\n", args.Repo, filepath.ToSlash(args.Path), total, start, end, sr.Rev())
	width := len(fmt.Sprint(end))
	for n := start; n <= end; n++ {
		if b.Len() > maxReadBytes {
			fmt.Fprintf(&b, "... output truncated at line %d; request a smaller range ...\n", n-1)
			break
		}
		fmt.Fprintf(&b, "%*d  %s\n", width, n, lines[n-1])
	}

	return textResult(b.String()), nil, nil
}

func (s *Server) reindex(ctx context.Context, _ *mcp.CallToolRequest, args reindexArgs) (*mcp.CallToolResult, any, error) {
	repos, err := s.resolveRepos(args.Repos)
	if err != nil {
		return errorResult(err), nil, nil
	}

	var queued, refused []string
	for _, name := range repos {
		if s.idx[name].Update() {
			queued = append(queued, name)
		} else {
			refused = append(refused, name)
		}
	}

	var b strings.Builder
	if len(queued) > 0 {
		fmt.Fprintf(&b, "Reindex queued for: %s.\n", strings.Join(queued, ", "))
	}
	if len(refused) > 0 {
		fmt.Fprintf(&b, "Not queued (enable-push-updates is false in config for): %s.\n", strings.Join(refused, ", "))
	}
	return textResult(b.String()), nil, nil
}

func compileRegexp(pattern string) (func(string) bool, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	return re.MatchString, nil
}
