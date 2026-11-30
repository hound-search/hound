package vcs

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

func init() {
	Register(newLocalGit, "local-git")
}

// LocalGitDriver indexes a git working tree that already exists on the local
// filesystem (for example a checkout you are actively editing). Unlike the
// "git" driver it does not clone anything; it symlinks the working tree into
// the dbpath and indexes exactly the files git considers part of the tree:
// tracked files plus (by default) untracked files that are not ignored. This
// keeps node_modules, build output and other .gitignore'd content out of the
// index, and means uncommitted edits are searchable.
//
// Change detection is cheap: the revision is derived from HEAD plus the output
// of `git status`, with the size and mtime of every dirty file mixed in.
type LocalGitDriver struct {
	// Index untracked (but not ignored) files as well as tracked ones.
	// Defaults to true.
	IncludeUntracked *bool `json:"include-untracked"`

	// Base names of files or directories that should never be indexed.
	IgnoredFiles []string `json:"ignored-files"`
}

func newLocalGit(b []byte) (Driver, error) {
	d := LocalGitDriver{}

	if b != nil {
		if err := json.Unmarshal(b, &d); err != nil {
			return nil, err
		}
	}

	return &d, nil
}

func (g *LocalGitDriver) includeUntracked() bool {
	return g.IncludeUntracked == nil || *g.IncludeUntracked
}

// Resolve the dbpath symlink back to the real working tree.
func resolveLocalDir(dir string) string {
	if s, err := filepath.EvalSymlinks(dir); err == nil {
		return s
	}
	return dir
}

func runGit(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("git %s (in %s): %s", strings.Join(args, " "), dir, msg)
	}
	return out, nil
}

func splitNul(b []byte) []string {
	var out []string
	for _, s := range bytes.Split(b, []byte{0}) {
		if len(s) > 0 {
			out = append(out, string(s))
		}
	}
	return out
}

// HeadRev returns a revision string that changes whenever the working tree
// changes. It looks like "<short-sha>" for a clean tree and
// "<short-sha>-dirty-<hash>" when there are uncommitted or untracked changes.
func (g *LocalGitDriver) HeadRev(dir string) (string, error) {
	dir = resolveLocalDir(dir)

	head := "0000000"
	if out, err := runGit(dir, "rev-parse", "--short=12", "HEAD"); err == nil {
		head = strings.TrimSpace(string(out))
	}

	// -z output: "XY path\0" entries (renames add a second "\0orig" entry).
	statusArgs := []string{"status", "--porcelain=v1", "-z", "--no-renames"}
	if g.includeUntracked() {
		statusArgs = append(statusArgs, "--untracked-files=all")
	} else {
		statusArgs = append(statusArgs, "--untracked-files=no")
	}
	out, err := runGit(dir, statusArgs...)
	if err != nil {
		return "", err
	}

	entries := splitNul(out)
	if len(entries) == 0 {
		return head, nil
	}

	sort.Strings(entries)
	h := sha1.New()
	_, _ = fmt.Fprintln(h, head)
	for _, e := range entries {
		if len(e) < 4 {
			continue
		}
		path := e[3:]
		if g.isIgnored(path) {
			continue
		}
		_, _ = fmt.Fprintln(h, e)
		// Mix in size/mtime so edits to an already-dirty file are noticed
		// without hashing file contents.
		if fi, err := os.Lstat(filepath.Join(dir, path)); err == nil {
			_, _ = fmt.Fprintf(h, "%d %d\n", fi.Size(), fi.ModTime().UnixNano())
		}
	}

	return head + "-dirty-" + hex.EncodeToString(h.Sum(nil))[:12], nil
}

func (g *LocalGitDriver) Pull(dir string) (string, error) {
	return g.HeadRev(dir)
}

func (g *LocalGitDriver) Clone(dir, url string) (string, error) {
	if !strings.HasPrefix(url, "file://") {
		return "", fmt.Errorf("expected 'file://' prefix in url: %s", url)
	}
	src := strings.TrimPrefix(url, "file://")

	if _, err := runGit(src, "rev-parse", "--show-toplevel"); err != nil {
		return "", fmt.Errorf("%s is not a git working tree: %s", src, err)
	}

	if err := os.Symlink(src, dir); err != nil {
		return "", err
	}
	return g.Pull(dir)
}

func (g *LocalGitDriver) SpecialFiles() []string {
	return append([]string{".git"}, g.IgnoredFiles...)
}

func (g *LocalGitDriver) isIgnored(rel string) bool {
	if len(g.IgnoredFiles) == 0 {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		for _, ign := range g.IgnoredFiles {
			if part == ign {
				return true
			}
		}
	}
	return false
}

// ListFiles returns the repo-relative paths that should be indexed: tracked
// files plus untracked, non-ignored files. Files deleted from the working tree
// but still in the git index are skipped by the indexer when it finds them
// missing.
func (g *LocalGitDriver) ListFiles(dir string) ([]string, error) {
	dir = resolveLocalDir(dir)

	args := []string{"ls-files", "-z", "--cached"}
	if g.includeUntracked() {
		args = append(args, "--others", "--exclude-standard")
	}
	out, err := runGit(dir, args...)
	if err != nil {
		return nil, err
	}

	seen := map[string]bool{}
	var files []string
	for _, f := range splitNul(out) {
		if seen[f] || g.isIgnored(f) {
			continue
		}
		seen[f] = true
		files = append(files, f)
	}
	sort.Strings(files)
	return files, nil
}

func (g *LocalGitDriver) AutoGeneratedFiles(dir string) []string {
	return (&GitDriver{}).AutoGeneratedFiles(resolveLocalDir(dir))
}
