package vcs_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hound-search/hound/internal/vcs"
)

func gitRunEmpty(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func newEmptyGitOrigin(t *testing.T, branch string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := filepath.Join(t.TempDir(), "origin")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitRunEmpty(t, dir, "init", "--bare", "-b", branch)
	return dir
}

func TestUnbornHEADWithExplicitExistingRef(t *testing.T) {
	origin := newEmptyGitOrigin(t, "main")
	wd, err := vcs.New("git", []byte(`{"ref":"feature"}`))
	if err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	gitRunEmpty(t, work, "init", "-b", "feature")
	gitRunEmpty(t, work, "config", "user.name", "Hound Test")
	gitRunEmpty(t, work, "config", "user.email", "hound@example.com")
	gitRunEmpty(t, work, "config", "commit.gpgsign", "false")
	if err := os.WriteFile(filepath.Join(work, "file"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRunEmpty(t, work, "add", "file")
	gitRunEmpty(t, work, "commit", "-m", "initial")
	gitRunEmpty(t, work, "remote", "add", "origin", origin)
	gitRunEmpty(t, work, "push", "origin", "HEAD:refs/heads/feature")
	want := gitRunEmpty(t, work, "rev-parse", "HEAD")

	dir := filepath.Join(t.TempDir(), "cache")
	got, err := wd.PullOrClone(dir, origin)
	if err != nil || got != want {
		t.Fatalf("PullOrClone = %q, %v; want %s", got, err, want)
	}
}

func TestEmptyGitRepository(t *testing.T) {
	for _, tc := range []struct {
		name, settings, branch, wantAfterCommit string
	}{
		{"default master", "", "master", "commit"},
		{"default main", "", "main", "commit"},
		{"detect-ref main", `{"detect-ref":true}`, "main", "commit"},
		{"explicit existing ref", `{"ref":"master"}`, "master", "commit"},
		{"explicit missing ref", `{"ref":"missing"}`, "master", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			origin := newEmptyGitOrigin(t, tc.branch)
			var cfg []byte
			if tc.settings != "" {
				cfg = []byte(tc.settings)
			}
			wd, err := vcs.New("git", cfg)
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(t.TempDir(), "cache")
			rev, err := wd.PullOrClone(dir, origin)
			if err != nil {
				t.Fatalf("PullOrClone on empty repository: %v", err)
			}
			if rev != "" {
				t.Fatalf("rev = %q, want empty", rev)
			}
			// Cloning the empty repository must not leave a broken cache dir behind,
			// or the next PullOrClone would treat it as an existing cache.
			if _, err := os.Stat(dir); !os.IsNotExist(err) {
				t.Fatalf("cache dir %s exists for empty repository", dir)
			}
			// Once the repository gets a commit, the same cache path becomes usable.
			work := t.TempDir()
			gitRunEmpty(t, work, "init", "-b", tc.branch)
			gitRunEmpty(t, work, "config", "user.name", "Hound Test")
			gitRunEmpty(t, work, "config", "user.email", "hound@example.com")
			gitRunEmpty(t, work, "config", "commit.gpgsign", "false")
			if err := os.WriteFile(filepath.Join(work, "file"), []byte("hello\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			gitRunEmpty(t, work, "add", "file")
			gitRunEmpty(t, work, "commit", "-m", "initial")
			gitRunEmpty(t, work, "remote", "add", "origin", origin)
			gitRunEmpty(t, work, "push", "origin", "HEAD:refs/heads/"+tc.branch)
			want := ""
			if tc.wantAfterCommit == "commit" {
				want = gitRunEmpty(t, work, "rev-parse", "HEAD")
			}
			got, err := wd.PullOrClone(dir, origin)
			if tc.wantAfterCommit == "" {
				if err == nil {
					t.Fatalf("PullOrClone after first commit = %q, want error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("PullOrClone after first commit: %v", err)
			}
			if got != want {
				t.Fatalf("rev after first commit = %q, want %q", got, want)
			}
		})
	}
}
