package mcpserver

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hound-search/hound/config"
	"github.com/hound-search/hound/searcher"
)

func gitCmd(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Build a local-git repo, index it with a real Searcher, and connect an
// in-memory MCP client to the server.
func setup(t *testing.T) (*mcp.ClientSession, string) {
	t.Helper()
	src := t.TempDir()
	gitCmd(t, src, "init", "-q")
	write(t, filepath.Join(src, ".gitignore"), "node_modules/\n")
	write(t, filepath.Join(src, "main.go"), "package main\n\nfunc main() {\n\tprintln(\"hello hound\")\n}\n")
	write(t, filepath.Join(src, "lib", "util.go"), "package lib\n\n// Helper does things.\nfunc Helper() {}\n")
	write(t, filepath.Join(src, "node_modules", "x.js"), "hello hound from node_modules\n")
	gitCmd(t, src, "add", "-A")
	gitCmd(t, src, "commit", "-q", "-m", "init")

	cfg := &config.Config{Repos: map[string]*config.Repo{}}
	push := true
	repo := &config.Repo{
		Url:               "file://" + src,
		Vcs:               "local-git",
		MsBetweenPolls:    60000,
		EnablePushUpdates: &push,
		UrlPattern:        &config.UrlPattern{BaseUrl: "{url}/{path}", Anchor: "#L{line}"},
	}
	cfg.Repos["demo"] = repo

	sr, err := searcher.New(t.TempDir(), "demo", repo)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sr.Stop(); sr.Wait() })

	s := &Server{cfg: cfg, idx: map[string]*searcher.Searcher{"demo": sr}}
	server := s.newServer()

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
	return sess, src
}

func call(t *testing.T, sess *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := sess.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String(), res.IsError
}

func TestTools(t *testing.T) {
	sess, src := setup(t)

	tools, err := sess.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range tools.Tools {
		names = append(names, tl.Name)
	}
	if got := strings.Join(names, ","); got != "list_files,list_repos,read_file,reindex,search" {
		t.Fatalf("tools = %s", got)
	}

	out, isErr := call(t, sess, "search", map[string]any{"query": "hello hound"})
	if isErr {
		t.Fatalf("search error: %s", out)
	}
	if !strings.Contains(out, "### main.go") || !strings.Contains(out, "> 4  \tprintln(\"hello hound\")") {
		t.Fatalf("unexpected search output:\n%s", out)
	}
	if strings.Contains(out, "node_modules") {
		t.Fatalf("ignored file leaked into results:\n%s", out)
	}

	out, _ = call(t, sess, "search", map[string]any{"query": "HELPER", "ignore_case": true, "files": `\.go$`, "context": 0})
	if !strings.Contains(out, "### lib/util.go") || strings.Contains(out, "  3  ") {
		t.Fatalf("unexpected search output:\n%s", out)
	}

	out, _ = call(t, sess, "search", map[string]any{"query": "println(", "literal": true})
	if !strings.Contains(out, "### main.go") {
		t.Fatalf("literal search failed:\n%s", out)
	}

	out, _ = call(t, sess, "search", map[string]any{"query": "nothing-here-xyz"})
	if !strings.HasPrefix(out, "No matches") {
		t.Fatalf("expected no matches, got:\n%s", out)
	}

	out, isErr = call(t, sess, "search", map[string]any{"query": "x", "repos": []string{"nope"}})
	if !isErr || !strings.Contains(out, "unknown repositories: nope") {
		t.Fatalf("expected unknown repo error, got:\n%s", out)
	}

	out, _ = call(t, sess, "list_repos", map[string]any{})
	if !strings.Contains(out, "- demo") || !strings.Contains(out, "root: ") {
		t.Fatalf("list_repos:\n%s", out)
	}
	real, _ := filepath.EvalSymlinks(src)
	if !strings.Contains(out, "root: "+real) {
		t.Fatalf("list_repos root should be %s:\n%s", real, out)
	}

	out, _ = call(t, sess, "list_files", map[string]any{"repo": "demo"})
	if !strings.Contains(out, "3 files in demo") || !strings.Contains(out, "lib/util.go") {
		t.Fatalf("list_files:\n%s", out)
	}
	out, _ = call(t, sess, "list_files", map[string]any{"repo": "demo", "pattern": "util"})
	if !strings.Contains(out, "1 files in demo") {
		t.Fatalf("list_files pattern:\n%s", out)
	}

	out, _ = call(t, sess, "read_file", map[string]any{"repo": "demo", "path": "main.go", "start_line": 3, "end_line": 4})
	if !strings.Contains(out, "3  func main() {") || strings.Contains(out, "package main") {
		t.Fatalf("read_file:\n%s", out)
	}
	out, isErr = call(t, sess, "read_file", map[string]any{"repo": "demo", "path": "../etc/passwd"})
	if !isErr {
		t.Fatalf("expected error for path traversal:\n%s", out)
	}
	out, isErr = call(t, sess, "read_file", map[string]any{"repo": "demo", "path": "node_modules/x.js"})
	if !isErr {
		t.Fatalf("expected error for unindexed file:\n%s", out)
	}

	out, _ = call(t, sess, "reindex", map[string]any{})
	if !strings.Contains(out, "Reindex queued for: demo") {
		t.Fatalf("reindex:\n%s", out)
	}
}
