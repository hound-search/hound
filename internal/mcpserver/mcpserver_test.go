package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/hound-search/hound/internal/config"
	"github.com/hound-search/hound/internal/searcher"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

type fixture struct {
	server *Server
	sess   *mcp.ClientSession
	src    string
	dbpath string
}

// Index a small directory with a real Searcher (using the "local" driver so
// no network or git is needed) and connect an in-memory MCP client.
func setup(t *testing.T) *fixture {
	t.Helper()
	return setupFiles(t, nil)
}

func setupFiles(t *testing.T, files map[string]string) *fixture {
	t.Helper()
	src := t.TempDir()
	write(t, filepath.Join(src, "main.go"), "package main\n\nfunc main() {\n\tprintln(\"hello hound\")\n}\n")
	write(t, filepath.Join(src, "lib", "util.go"), "package lib\n\n// Helper does things.\nfunc Helper() {}\n")
	write(t, filepath.Join(src, "image.bin"), "\xff\xfe\x00binary")

	for name, content := range files {
		write(t, filepath.Join(src, name), content)
	}

	push := true
	repo := &config.Repo{
		Url:               "file://" + src,
		Vcs:               "local",
		MsBetweenPolls:    60000,
		EnablePushUpdates: &push,
		UrlPattern:        &config.UrlPattern{BaseUrl: "{url}/{path}", Anchor: "#L{line}"},
	}

	dbpath := t.TempDir()
	sr, err := searcher.New(dbpath, "demo", repo)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sr.Close() })

	s := &Server{idx: map[string]*searcher.Searcher{"demo": sr}}
	server, err := s.newServer()
	if err != nil {
		t.Fatal(err)
	}

	ct, st := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := server.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	sess, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sess.Close() })
	return &fixture{server: s, sess: sess, src: src, dbpath: dbpath}
}

// call runs a tool and returns its text content, its structured content
// decoded into out (if non-nil), and whether it was an error result.
func (f *fixture) call(t *testing.T, name string, args map[string]any, out any) (string, bool) {
	t.Helper()
	res, err := f.sess.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	if !res.IsError {
		if len(res.Content) != 1 {
			t.Fatalf("%s: expected one JSON text block, got %d", name, len(res.Content))
		}
		var textValue, structuredValue any
		if err := json.Unmarshal([]byte(b.String()), &textValue); err != nil {
			t.Fatalf("%s: text fallback is not JSON: %v", name, err)
		}
		raw, err := json.Marshal(res.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &structuredValue); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(textValue, structuredValue) {
			t.Fatalf("%s: text and structured content differ", name)
		}
	}

	if out != nil && !res.IsError {
		// Zero the destination so fields omitted from this result do not
		// keep values from a previous call.
		v := reflect.ValueOf(out).Elem()
		v.Set(reflect.Zero(v.Type()))
		raw, err := json.Marshal(res.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatalf("%s: structured content %s: %v", name, raw, err)
		}
	}
	return b.String(), res.IsError
}

func TestToolsDeclareOutputSchemas(t *testing.T) {
	f := setup(t)
	tools, err := f.sess.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range tools.Tools {
		names = append(names, tl.Name)
		if tl.OutputSchema == nil {
			t.Errorf("tool %s has no output schema", tl.Name)
		}
	}
	if got := strings.Join(names, ","); got != "list_files,list_repos,read_file,reindex,search" {
		t.Fatalf("tools = %s", got)
	}
}

func TestSearchRecordsRepoMetrics(t *testing.T) {
	f := setup(t)
	counts := func() map[string]uint64 {
		t.Helper()
		families, err := prometheus.DefaultGatherer.Gather()
		if err != nil {
			t.Fatal(err)
		}
		got := make(map[string]uint64)
		for _, family := range families {
			for _, metric := range family.GetMetric() {
				for _, label := range metric.GetLabel() {
					if label.GetName() == "repository" && label.GetValue() == "demo" {
						got[family.GetName()] = metric.GetHistogram().GetSampleCount()
					}
				}
			}
		}
		return got
	}

	before := counts()
	if text, isErr := f.call(t, "search", map[string]any{"query": "hello hound"}, nil); isErr {
		t.Fatalf("search error: %s", text)
	}
	after := counts()
	for _, name := range []string{"hound_search_repo_duration_seconds", "hound_search_repo_files_opened"} {
		if got, want := after[name], before[name]+1; got != want {
			t.Errorf("%s observations = %d, want %d", name, got, want)
		}
	}
}

func TestSearch(t *testing.T) {
	f := setup(t)

	var res SearchResult
	text, isErr := f.call(t, "search", map[string]any{"query": "hello hound"}, &res)
	if isErr {
		t.Fatalf("search error: %s", text)
	}
	if len(res.Results) != 1 || res.Results[0].Repo != "demo" || res.Results[0].FilesWithMatches != 1 {
		t.Fatalf("unexpected structured result: %+v", res)
	}
	m := res.Results[0].Files[0]
	if m.Path != "main.go" || len(m.Matches) != 1 || m.Matches[0].Line != 4 || len(m.Matches[0].Before) != 2 {
		t.Fatalf("unexpected file match: %+v", m)
	}

	_, _ = f.call(t, "search", map[string]any{"query": "HELPER", "ignore_case": true, "files": `\.go$`, "context": 0}, &res)
	if len(res.Results[0].Files[0].Matches[0].Before) != 0 {
		t.Fatalf("expected no context lines")
	}

	text, _ = f.call(t, "search", map[string]any{"query": "println(", "literal": true}, &res)
	if len(res.Results) != 1 || res.Results[0].Files[0].Path != "main.go" {
		t.Fatalf("literal search failed:\n%s", text)
	}

	text, _ = f.call(t, "search", map[string]any{"query": "nothing-here-xyz"}, &res)
	if len(res.Results) != 0 {
		t.Fatalf("expected no matches, got:\n%s", text)
	}

	text, isErr = f.call(t, "search", map[string]any{"query": "x", "repos": []string{"nope"}}, nil)
	if !isErr || !strings.Contains(text, "unknown repositories: nope") {
		t.Fatalf("expected unknown repo error, got:\n%s", text)
	}

	_, isErr = f.call(t, "search", map[string]any{"query": "   "}, nil)
	if !isErr {
		t.Fatal("expected error for empty query")
	}
}

func TestSearchCanceled(t *testing.T) {
	f := setup(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, _, err := f.server.search(ctx, nil, SearchArgs{Query: "hello hound"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("search error = %v, want %v", err, context.Canceled)
	}
}

func TestListReposDoesNotLeakServerPaths(t *testing.T) {
	f := setup(t)

	var res ListReposResult
	text, _ := f.call(t, "list_repos", map[string]any{}, &res)
	if len(res.Repos) != 1 || res.Repos[0].Name != "demo" || res.Repos[0].Vcs != "local" || !res.Repos[0].PushUpdatesEnabled {
		t.Fatalf("unexpected repos: %+v", res)
	}
	if res.Repos[0].Rev == "" || res.Repos[0].IndexedAt.IsZero() {
		t.Fatalf("missing rev or index time: %+v", res.Repos[0])
	}
	if res.Repos[0].URL != "" {
		t.Fatalf("url of a file:// repo must be omitted, got %q", res.Repos[0].URL)
	}
	raw, _ := json.Marshal(res)
	for _, leak := range []string{f.src, f.dbpath, "vcs-", "idx-", "file://"} {
		if strings.Contains(string(raw), leak) || strings.Contains(text, leak) {
			t.Fatalf("list_repos leaked %q:\n%s\n%s", leak, raw, text)
		}
	}
}

func TestPublicURL(t *testing.T) {
	cases := map[string]string{
		"https://github.com/hound-search/hound.git": "https://github.com/hound-search/hound.git",
		"git@github.com:hound-search/hound.git":     "git@github.com:hound-search/hound.git",
		"file:///srv/repos/hound":                   "",
		"/srv/repos/hound":                          "",
	}
	for in, want := range cases {
		if got := publicURL(in); got != want {
			t.Errorf("publicURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSearchErrorHidesPaths(t *testing.T) {
	err := searchError("demo", &os.PathError{Op: "open", Path: "/srv/hound/data/idx-1/raw/x", Err: os.ErrNotExist})
	if strings.Contains(err.Error(), "/srv") {
		t.Fatalf("path leaked: %s", err)
	}
	err = searchError("demo", errors.New("error parsing regexp: missing closing )"))
	if !strings.Contains(err.Error(), "missing closing") {
		t.Fatalf("regexp error should pass through: %s", err)
	}
}

func TestListFiles(t *testing.T) {
	f := setup(t)
	var repos ListReposResult
	f.call(t, "list_repos", map[string]any{}, &repos)

	var res ListFilesResult
	text, _ := f.call(t, "list_files", map[string]any{"repo": "demo"}, &res)
	if res.Rev == "" || res.Rev != repos.Repos[0].Rev {
		t.Fatalf("list_files revision = %q, want %q", res.Rev, repos.Repos[0].Rev)
	}
	if res.Total != 2 || strings.Join(res.Files, ",") != "lib/util.go,main.go" || res.Truncated {
		t.Fatalf("list_files: %+v\n%s", res, text)
	}
	_, _ = f.call(t, "list_files", map[string]any{"repo": "demo", "pattern": "util"}, &res)
	if res.Total != 1 || res.Files[0] != "lib/util.go" {
		t.Fatalf("list_files pattern: %+v", res)
	}
	_, _ = f.call(t, "list_files", map[string]any{"repo": "demo", "max": 1}, &res)
	if res.Total != 2 || len(res.Files) != 1 || !res.Truncated {
		t.Fatalf("list_files max: %+v", res)
	}
	_, isErr := f.call(t, "list_files", map[string]any{"repo": "demo", "pattern": "("}, nil)
	if !isErr {
		t.Fatal("expected error for invalid pattern")
	}
}

func TestReadFile(t *testing.T) {
	f := setup(t)

	var res ReadFileResult
	_, _ = f.call(t, "read_file", map[string]any{"repo": "demo", "path": "main.go", "start_line": 3, "end_line": 4}, &res)
	if res.TotalLines != 5 || res.StartLine != 3 || res.EndLine != 4 || res.Content != "func main() {\n\tprintln(\"hello hound\")" {
		t.Fatalf("read_file structured: %+v", res)
	}

	_, _ = f.call(t, "read_file", map[string]any{"repo": "demo", "path": "main.go"}, &res)
	if res.StartLine != 1 || res.EndLine != 5 {
		t.Fatalf("read_file whole file: %+v", res)
	}

	for _, bad := range []string{"../etc/passwd", "/etc/passwd", "image.bin", "missing.go", "../../" + filepath.Base(f.dbpath)} {
		text, isErr := f.call(t, "read_file", map[string]any{"repo": "demo", "path": bad}, nil)
		if !isErr || !strings.Contains(text, "is not in the index") {
			t.Fatalf("expected not-in-index error for %q, got: %s", bad, text)
		}
	}

	_, isErr := f.call(t, "read_file", map[string]any{"repo": "demo", "path": "main.go", "start_line": 99}, nil)
	if !isErr {
		t.Fatal("expected error for start_line past end")
	}
}

func TestReindex(t *testing.T) {
	f := setup(t)

	var res ReindexResult
	text, _ := f.call(t, "reindex", map[string]any{}, &res)
	if strings.Join(res.Queued, ",") != "demo" || len(res.Refused) != 0 {
		t.Fatalf("reindex: %+v\n%s", res, text)
	}
}

func TestOutputLimits(t *testing.T) {
	line := "needle " + strings.Repeat("x", 100) + "\n"
	f := setupFiles(t, map[string]string{
		"large-a.txt": strings.Repeat(line, 1500),
		"large-b.txt": strings.Repeat(line, 1500),
		"read.txt":    strings.Repeat("read "+strings.Repeat("x", 100)+"\n", 6000),
	})

	var search SearchResult
	_, isErr := f.call(t, "search", map[string]any{"query": "needle", "context": 0, "max_matches": 5000}, &search)
	if isErr || len(search.Results) != 1 || len(search.Results[0].Files) != 1 || len(search.Notes) == 0 {
		t.Fatalf("expected limited search with notes: error=%v results=%d notes=%v", isErr, len(search.Results), search.Notes)
	}

	var file ReadFileResult
	_, isErr = f.call(t, "read_file", map[string]any{"repo": "demo", "path": "read.txt"}, &file)
	if isErr || !file.Truncated || file.EndLine >= file.TotalLines || file.EndLine < 1 {
		t.Fatalf("expected truncated read: error=%v truncated=%v end=%d total=%d", isErr, file.Truncated, file.EndLine, file.TotalLines)
	}
	if file.Content != strings.TrimSuffix(strings.Repeat("read "+strings.Repeat("x", 100)+"\n", file.EndLine), "\n") {
		t.Fatal("truncated content does not match the returned line range")
	}
}
