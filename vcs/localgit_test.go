package vcs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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

// Create a git working tree with tracked, untracked and ignored files.
func makeRepo(t *testing.T) string {
	t.Helper()
	src := t.TempDir()
	gitCmd(t, src, "init", "-q")
	write(t, filepath.Join(src, ".gitignore"), "node_modules/\n*.log\n")
	write(t, filepath.Join(src, "main.go"), "package main\n")
	write(t, filepath.Join(src, "lib", "util.go"), "package lib\n")
	gitCmd(t, src, "add", "-A")
	gitCmd(t, src, "commit", "-q", "-m", "init")
	write(t, filepath.Join(src, "node_modules", "dep", "index.js"), "ignored\n")
	write(t, filepath.Join(src, "debug.log"), "ignored\n")
	write(t, filepath.Join(src, "untracked.txt"), "new\n")
	return src
}

func TestLocalGitListFiles(t *testing.T) {
	src := makeRepo(t)
	d, err := New("local-git", nil)
	if err != nil {
		t.Fatal(err)
	}

	dir := filepath.Join(t.TempDir(), "vcs-x")
	if _, err := d.Clone(dir, "file://"+src); err != nil {
		t.Fatal(err)
	}

	files, ok, err := d.ListFiles(dir)
	if err != nil || !ok {
		t.Fatalf("ListFiles: ok=%v err=%v", ok, err)
	}
	got := strings.Join(files, ",")
	want := ".gitignore,lib/util.go,main.go,untracked.txt"
	if got != want {
		t.Fatalf("ListFiles = %q, want %q", got, want)
	}
}

func TestLocalGitListFilesTrackedOnly(t *testing.T) {
	src := makeRepo(t)
	d, err := New("local-git", []byte(`{"include-untracked": false, "ignored-files": ["lib"]}`))
	if err != nil {
		t.Fatal(err)
	}
	files, _, err := d.ListFiles(src)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(files, ",")
	if got != ".gitignore,main.go" {
		t.Fatalf("ListFiles = %q", got)
	}
}

func TestLocalGitHeadRevTracksWorkingTree(t *testing.T) {
	src := makeRepo(t)
	d, err := New("local-git", nil)
	if err != nil {
		t.Fatal(err)
	}

	r1, err := d.HeadRev(src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r1, "-dirty-") {
		t.Fatalf("expected dirty rev with an untracked file, got %q", r1)
	}

	// Same tree, same rev.
	r2, _ := d.HeadRev(src)
	if r1 != r2 {
		t.Fatalf("rev not stable: %q vs %q", r1, r2)
	}

	// Editing an ignored file must not change the rev.
	write(t, filepath.Join(src, "debug.log"), "more\n")
	r3, _ := d.HeadRev(src)
	if r3 != r1 {
		t.Fatalf("ignored file changed the rev: %q vs %q", r1, r3)
	}

	// Editing a tracked file must change it.
	write(t, filepath.Join(src, "main.go"), "package main // edited\n")
	r4, _ := d.HeadRev(src)
	if r4 == r1 {
		t.Fatalf("tracked edit did not change the rev")
	}

	// Committing everything yields a clean rev.
	gitCmd(t, src, "add", "-A")
	gitCmd(t, src, "commit", "-q", "-m", "two")
	r5, _ := d.HeadRev(src)
	if strings.Contains(r5, "-dirty-") || len(r5) != 12 {
		t.Fatalf("expected clean short sha, got %q", r5)
	}
}

func TestLocalGitCloneRejectsNonRepo(t *testing.T) {
	d, _ := New("local-git", nil)
	if _, err := d.Clone(filepath.Join(t.TempDir(), "vcs-x"), "file://"+t.TempDir()); err == nil {
		t.Fatal("expected error for a non-git directory")
	}
	if _, err := d.Clone(filepath.Join(t.TempDir(), "vcs-y"), "/no/scheme"); err == nil {
		t.Fatal("expected error for a url without file://")
	}
}
