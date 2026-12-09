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

	"github.com/hound-search/hound/config"
	"github.com/hound-search/hound/searcher"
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
	sess   *mcp.ClientSession
	src    string
	dbpath string
}

// Index a small directory with a real Searcher (using the "local" driver so
// no network or git is needed) and connect an in-memory MCP client.
func setup(t *testing.T) *fixture {
	t.Helper()
	src := t.TempDir()
	write(t, filepath.Join(src, "main.go"), "package main\n\nfunc main() {\n\tprintln(\"hello hound\")\n}\n")
	write(t, filepath.Join(src, "lib", "util.go"), "package lib\n\n// Helper does things.\nfunc Helper() {}\n")
	write(t, filepath.Join(src, "image.bin"), "\xff\xfe\x00binary")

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

	server := (&Server{idx: map[string]*searcher.Searcher{"demo": sr}}).newServer()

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
	return &fixture{sess: sess, src: src, dbpath: dbpath}
}

// call runs a tool. On success it decodes the structured content into out
// and checks that the text content is that same value as JSON. On an error
// result it returns the error text.
func (f *fixture) call(t *testing.T, name string, args map[string]any, out any) (errText string, isErr bool) {
	t.Helper()
	res, err := f.sess.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var text strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	if res.IsError {
		return text.String(), true
	}

	structured, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var fromText, fromStructured any
	if err := json.Unmarshal([]byte(text.String()), &fromText); err != nil {
		t.Fatalf("%s: text content is not JSON: %q", name, text.String())
	}
	_ = json.Unmarshal(structured, &fromStructured)
	if !reflect.DeepEqual(fromText, fromStructured) {
		t.Fatalf("%s: text content differs from structured content:\n%s\n%s", name, text.String(), structured)
	}

	if out != nil {
		// Zero the destination so fields omitted from this result do not
		// keep values from a previous call.
		v := reflect.ValueOf(out).Elem()
		v.Set(reflect.Zero(v.Type()))
		if err := json.Unmarshal(structured, out); err != nil {
			t.Fatalf("%s: structured content %s: %v", name, structured, err)
		}
	}
	return "", false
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

func TestSearch(t *testing.T) {
	f := setup(t)

	var res SearchResult
	if errText, isErr := f.call(t, "search", map[string]any{"query": "hello hound"}, &res); isErr {
		t.Fatalf("search error: %s", errText)
	}
	if len(res.Results) != 1 || res.Results[0].Repo != "demo" || res.Results[0].FilesWithMatches != 1 || res.Results[0].Rev == "" {
		t.Fatalf("unexpected structured result: %+v", res)
	}
	m := res.Results[0].Files[0]
	if m.Path != "main.go" || len(m.Matches) != 1 || m.Matches[0].Line != 4 || m.Matches[0].Text != "\tprintln(\"hello hound\")" || len(m.Matches[0].Before) != 2 {
		t.Fatalf("unexpected file match: %+v", m)
	}

	f.call(t, "search", map[string]any{"query": "HELPER", "ignore_case": true, "files": `\.go$`, "context": 0}, &res)
	if len(res.Results) != 1 || res.Results[0].Files[0].Path != "lib/util.go" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if len(res.Results[0].Files[0].Matches[0].Before) != 0 {
		t.Fatalf("expected no context lines")
	}

	f.call(t, "search", map[string]any{"query": "println(", "literal": true}, &res)
	if len(res.Results) != 1 || res.Results[0].Files[0].Path != "main.go" {
		t.Fatalf("literal search failed: %+v", res)
	}

	f.call(t, "search", map[string]any{"query": "nothing-here-xyz"}, &res)
	if len(res.Results) != 0 || len(res.ReposSearched) != 1 {
		t.Fatalf("expected no matches, got: %+v", res)
	}

	f.call(t, "search", map[string]any{"query": "package", "max_files": 1}, &res)
	if res.Results[0].FilesWithMatches != 2 || len(res.Results[0].Files) != 1 || len(res.Notes) != 1 {
		t.Fatalf("expected a truncation note: %+v", res)
	}

	errText, isErr := f.call(t, "search", map[string]any{"query": "x", "repos": []string{"nope"}}, nil)
	if !isErr || !strings.Contains(errText, "unknown repositories: nope") {
		t.Fatalf("expected unknown repo error, got: %s", errText)
	}

	if _, isErr := f.call(t, "search", map[string]any{"query": "   "}, nil); !isErr {
		t.Fatal("expected error for empty query")
	}
}

func TestListReposDoesNotLeakServerPaths(t *testing.T) {
	f := setup(t)

	var res ListReposResult
	f.call(t, "list_repos", map[string]any{}, &res)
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
		if strings.Contains(string(raw), leak) {
			t.Fatalf("list_repos leaked %q:\n%s", leak, raw)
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

	var res ListFilesResult
	f.call(t, "list_files", map[string]any{"repo": "demo"}, &res)
	if res.Total != 2 || strings.Join(res.Files, ",") != "lib/util.go,main.go" || res.Truncated || res.Rev == "" {
		t.Fatalf("list_files: %+v", res)
	}
	f.call(t, "list_files", map[string]any{"repo": "demo", "pattern": "util"}, &res)
	if res.Total != 1 || res.Files[0] != "lib/util.go" {
		t.Fatalf("list_files pattern: %+v", res)
	}
	f.call(t, "list_files", map[string]any{"repo": "demo", "max": 1}, &res)
	if res.Total != 2 || len(res.Files) != 1 || !res.Truncated {
		t.Fatalf("list_files max: %+v", res)
	}
	if _, isErr := f.call(t, "list_files", map[string]any{"repo": "demo", "pattern": "("}, nil); !isErr {
		t.Fatal("expected error for invalid pattern")
	}
}

func TestReadFile(t *testing.T) {
	f := setup(t)

	var res ReadFileResult
	f.call(t, "read_file", map[string]any{"repo": "demo", "path": "main.go", "start_line": 3, "end_line": 4}, &res)
	if res.TotalLines != 5 || res.StartLine != 3 || res.EndLine != 4 || res.Content != "func main() {\n\tprintln(\"hello hound\")" || res.Rev == "" {
		t.Fatalf("read_file structured: %+v", res)
	}

	f.call(t, "read_file", map[string]any{"repo": "demo", "path": "main.go"}, &res)
	if res.StartLine != 1 || res.EndLine != 5 {
		t.Fatalf("read_file whole file: %+v", res)
	}

	// Names that are not in the index's own file list are refused, whatever
	// they point at: traversal, absolute paths, a file that was copied into
	// raw/ but excluded from the index, a missing file, a directory.
	for _, bad := range []string{"../etc/passwd", "/etc/passwd", "image.bin", "missing.go", "lib", "../../" + filepath.Base(f.dbpath), "./main.go"} {
		errText, isErr := f.call(t, "read_file", map[string]any{"repo": "demo", "path": bad}, nil)
		if !isErr || !strings.Contains(errText, "is not in the index") {
			t.Fatalf("expected not-in-index error for %q, got: %s", bad, errText)
		}
	}

	if _, isErr := f.call(t, "read_file", map[string]any{"repo": "demo", "path": "main.go", "start_line": 99}, nil); !isErr {
		t.Fatal("expected error for start_line past end")
	}
}

func TestReindex(t *testing.T) {
	f := setup(t)

	var res ReindexResult
	f.call(t, "reindex", map[string]any{}, &res)
	if strings.Join(res.Queued, ",") != "demo" || len(res.Refused) != 0 {
		t.Fatalf("reindex: %+v", res)
	}
}
