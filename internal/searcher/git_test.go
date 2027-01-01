package searcher

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/hound-search/hound/internal/config"
	"github.com/hound-search/hound/internal/index"
	"github.com/hound-search/hound/internal/vcs"
)

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func newGitOrigin(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := filepath.Join(t.TempDir(), "origin")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "init")
	gitRun(t, dir, "symbolic-ref", "HEAD", "refs/heads/main")
	gitRun(t, dir, "config", "user.name", "Hound Test")
	gitRun(t, dir, "config", "user.email", "hound@example.com")
	gitRun(t, dir, "config", "commit.gpgsign", "false")
	gitRun(t, dir, "config", "core.autocrlf", "false")
	return dir
}

func putGitFile(t *testing.T, dir, name, contents string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func commitGit(t *testing.T, dir string) string {
	t.Helper()
	gitRun(t, dir, "add", "--all")
	gitRun(t, dir, "commit", "-m", "test commit")
	return gitRun(t, dir, "rev-parse", "HEAD")
}

func gitTestConfig(t *testing.T, origin string) *config.Config {
	t.Helper()
	return &config.Config{
		DbPath:                t.TempDir(),
		MaxConcurrentIndexers: 2,
		Repos: map[string]*config.Repo{
			"git": {
				Url: origin, Vcs: "git", ExcludeDotFiles: true,
				EnablePollUpdates: new(false), EnablePushUpdates: new(false),
			},
		},
	}
}

func buildGitSearchers(t *testing.T, cfg *config.Config) map[string]*Searcher {
	t.Helper()
	s, repoErrs, err := MakeAll(cfg).Build()
	if err != nil || len(repoErrs) != 0 {
		t.Fatalf("build: %v (%v)", err, repoErrs)
	}
	return s
}

func closeGitSearcher(t *testing.T, s *Searcher) {
	t.Helper()
	if err := s.Close(); err != nil {
		t.Error(err)
	}
}

func assertMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("expected %s to be absent, got %v", path, err)
	}
}

type indexBuildSamples struct {
	durations  uint64
	fileCounts uint64
	files      float64
}

func readIndexBuildSamples(t *testing.T, repository string) indexBuildSamples {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatal(err)
	}
	var samples indexBuildSamples
	for _, family := range families {
		name := family.GetName()
		if name != "hound_search_index_build_duration_seconds" && name != "hound_search_index_build_files_indexed" {
			continue
		}
		for _, metric := range family.GetMetric() {
			for _, label := range metric.GetLabel() {
				if label.GetName() != "repository" || label.GetValue() != repository {
					continue
				}
				h := metric.GetHistogram()
				if name == "hound_search_index_build_duration_seconds" {
					samples.durations = h.GetSampleCount()
				} else {
					samples.fileCounts = h.GetSampleCount()
					samples.files = h.GetSampleSum()
				}
			}
		}
	}
	return samples
}

func assertIndexBuildSamples(t *testing.T, repo string, before, added indexBuildSamples) {
	t.Helper()
	want := indexBuildSamples{
		durations:  before.durations + added.durations,
		fileCounts: before.fileCounts + added.fileCounts,
		files:      before.files + added.files,
	}
	if got := readIndexBuildSamples(t, repo); got != want {
		t.Errorf("index build samples for %q = %+v, want %+v", repo, got, want)
	}
}

func TestBareGitFreshAndUpdate(t *testing.T) {
	origin := newGitOrigin(t)
	putGitFile(t, origin, "a.txt", "first version\n")
	putGitFile(t, origin, "sub/second.txt", "search term\n")
	putGitFile(t, origin, "sub.txt", "also searchable\n")
	putGitFile(t, origin, "binary", "\xff"+strings.Repeat("b", 9000)) // forces an early read stop
	putGitFile(t, origin, ".hidden/ignore", "not indexed\n")
	putGitFile(t, origin, ".gitattributes", "*.txt linguist-generated=true\n")
	initial := commitGit(t, origin)
	blob := gitRun(t, origin, "rev-parse", "HEAD:a.txt")
	gitRun(t, origin, "update-index", "--add", "--cacheinfo", "120000,"+blob+",symlink")
	gitRun(t, origin, "update-index", "--add", "--cacheinfo", "160000,"+initial+",submodule")
	gitRun(t, origin, "commit", "-m", "add symlink and gitlink")
	rev := gitRun(t, origin, "rev-parse", "HEAD")

	cfg := gitTestConfig(t, origin)
	repo := cfg.Repos["git"]
	// Both entries use the same cache but must have independent search indexes.
	cfg.Repos["other"] = repo
	cache := prepareCache(cfg.DbPath, repo)
	beforeGit := readIndexBuildSamples(t, "git")
	beforeOther := readIndexBuildSamples(t, "other")
	ss := buildGitSearchers(t, cfg)
	s := ss["git"]
	defer closeGitSearcher(t, s)
	defer closeGitSearcher(t, ss["other"])
	assertIndexBuildSamples(t, "git", beforeGit, indexBuildSamples{1, 1, 3})
	assertIndexBuildSamples(t, "other", beforeOther, indexBuildSamples{1, 1, 3})
	if s.idx.GetDir() == ss["other"].idx.GetDir() || s.idx.Ref.Rev != rev {
		t.Fatal("expected independent indexes of the remote default branch")
	}
	if got := gitRun(t, cache.dir, "rev-parse", "--is-bare-repository"); got != "true" {
		t.Fatalf("cache is not bare: %s", got)
	}
	if got := gitRun(t, cache.dir, "rev-parse", "--is-shallow-repository"); got != "true" {
		t.Fatalf("cache is not shallow: %s", got)
	}
	assertMissing(t, filepath.Join(cache.dir, "a.txt"))
	assertMissing(t, filepath.Join(cache.dir, "index"))
	if got := s.idx.Ref.AutoGeneratedFiles; !slices.Contains(got, filepath.Join("sub", "second.txt")) {
		t.Fatalf("generated files = %v", got)
	}
	if files := s.idx.Files(); !slices.Equal(files, []string{"a.txt", "sub.txt", filepath.Join("sub", "second.txt")}) {
		t.Fatalf("files = %v", files)
	}
	if got, err := s.idx.ReadFile("sub/second.txt"); string(got) != "search term\n" || err != nil {
		t.Fatalf("indexed blob = %q, err = %v", got, err)
	}

	putGitFile(t, origin, "a.txt", "second version\n")
	putGitFile(t, origin, ".gitattributes", "sub.txt linguist-generated=true\n")
	newRev := commitGit(t, origin)
	if got, ok := updateAndReindex(s, cfg.DbPath, "git", rev, cache, makeLimiter(1)); !ok || got != newRev {
		t.Fatalf("update = %q, %v; want %s", got, ok, newRev)
	}
	assertIndexBuildSamples(t, "git", beforeGit, indexBuildSamples{2, 2, 6})
	assertIndexBuildSamples(t, "other", beforeOther, indexBuildSamples{1, 1, 3})
	if got := s.idx.Ref.AutoGeneratedFiles; !slices.Equal(got, []string{"sub.txt"}) {
		t.Fatalf("generated files after update = %v", got)
	}
	if got, err := s.idx.ReadFile("a.txt"); string(got) != "second version\n" || err != nil {
		t.Fatalf("updated blob = %q, err = %v", got, err)
	}
	if got, err := ss["other"].idx.ReadFile("a.txt"); string(got) != "first version\n" || err != nil {
		t.Fatalf("second searcher's blob = %q, err = %v", got, err)
	}

	missingDir := filepath.Join(t.TempDir(), "missing")
	if _, err := buildRepoIndex(missingDir, "git", repo, cache, newRev); err == nil {
		t.Fatal("expected index build in missing directory to fail")
	}
	assertIndexBuildSamples(t, "git", beforeGit, indexBuildSamples{3, 2, 6})
}

func TestBareGitMigration(t *testing.T) {
	for _, tc := range []struct {
		name    string
		offline bool
	}{
		{name: "reuse matching index"},
		{name: "offline startup and retry", offline: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			origin := newGitOrigin(t)
			putGitFile(t, origin, "legacy.txt", "searchable before the upgrade\n")
			rev := commitGit(t, origin)
			cfg := gitTestConfig(t, origin)
			repo := cfg.Repos["git"]
			cache := prepareCache(cfg.DbPath, repo)
			legacy := filepath.Join(cfg.DbPath, vcsDirFor(repo, ""))
			gitRun(t, cfg.DbPath, "clone", "--", origin, legacy)
			saved := filepath.Join(cfg.DbPath, "idx-legacy")
			if _, err := index.Build(&index.IndexOptions{SpecialFiles: []string{".git"}}, saved, vcs.WalkFiles(legacy), origin, rev); err != nil {
				t.Fatal(err)
			}

			// Simulate an interrupted clone from an earlier attempt.
			staging := filepath.Join(cfg.DbPath, "."+filepath.Base(cache.dir)+".clone")
			putGitFile(t, staging, "interrupted", "partial clone")
			if tc.offline {
				if err := os.Rename(origin, origin+".offline"); err != nil {
					t.Fatal(err)
				}
				ss, repoErrs, err := MakeAll(cfg).Build()
				if s := ss["git"]; s != nil {
					closeGitSearcher(t, s)
					t.Fatal("startup unexpectedly used the old cache or index")
				}
				if err != nil || repoErrs["git"] == nil {
					t.Fatalf("expected a repository startup error, got %v (%v)", err, repoErrs)
				}
				for _, path := range []string{cache.dir, staging, legacy, saved} {
					assertMissing(t, path)
				}
				if err := os.Rename(origin+".offline", origin); err != nil {
					t.Fatal(err)
				}
			}

			before := readIndexBuildSamples(t, "git")
			s := buildGitSearchers(t, cfg)["git"]
			defer closeGitSearcher(t, s)
			wantReuse := !tc.offline
			if wantReuse {
				assertIndexBuildSamples(t, "git", before, indexBuildSamples{})
			} else {
				assertIndexBuildSamples(t, "git", before, indexBuildSamples{1, 1, 1})
			}
			if got := s.idx.GetDir(); (got == saved) != wantReuse {
				t.Errorf("index after migration = %s; want reuse of %s: %t", got, saved, wantReuse)
			}
			assertMissing(t, legacy)
			assertMissing(t, staging)
			if got := gitRun(t, cache.dir, "rev-parse", "HEAD"); got != rev {
				t.Errorf("bare HEAD = %s, want %s", got, rev)
			}
		})
	}
}

func TestBareGitRefSelection(t *testing.T) {
	origin := newGitOrigin(t)
	putGitFile(t, origin, "file", "main branch\n")
	mainRev := commitGit(t, origin)
	gitRun(t, origin, "checkout", "-b", "other")
	putGitFile(t, origin, "file", "other branch\n")
	otherRev := commitGit(t, origin)
	gitRun(t, origin, "checkout", "main")

	for _, tc := range []struct {
		name, settings, rev string
	}{
		{"detect default", `{"detect-ref":true}`, mainRev},
		{"override default", `{"detect-ref":true,"ref":"other"}`, otherRev},
		{"missing explicit ref", `{"ref":"missing"}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wd, err := vcs.New("git", []byte(tc.settings))
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(t.TempDir(), "cache")
			got, err := wd.PullOrClone(dir, origin)
			if tc.rev == "" {
				if err == nil {
					t.Fatal("missing explicit ref should fail")
				}
				assertMissing(t, dir)
			} else if got != tc.rev || err != nil {
				t.Fatalf("revision = %q, err = %v; want %s", got, err, tc.rev)
			}
		})
	}
}

func TestBareGitPatternChangeRebuildsIndex(t *testing.T) {
	origin := newGitOrigin(t)
	putGitFile(t, origin, "main.go", "package main\n")
	putGitFile(t, origin, "tests/main_test.go", "package main\n")
	commitGit(t, origin)
	cfg := gitTestConfig(t, origin)
	repo := cfg.Repos["git"]
	testFile := filepath.Join("tests", "main_test.go")

	prevDir := ""
	for _, step := range []struct {
		name    string
		include []*regexp.Regexp
		exclude []*regexp.Regexp
		want    []string
		reused  bool
	}{
		{name: "no patterns", want: []string{"main.go", testFile}},
		{name: "empty patterns", include: []*regexp.Regexp{}, exclude: []*regexp.Regexp{}, want: []string{"main.go", testFile}, reused: true},
		{name: "exclude added", exclude: []*regexp.Regexp{regexp.MustCompile("^tests/")}, want: []string{"main.go"}},
		{name: "exclude unchanged", exclude: []*regexp.Regexp{regexp.MustCompile("^tests/")}, want: []string{"main.go"}, reused: true},
		{name: "moved to include", include: []*regexp.Regexp{regexp.MustCompile("^tests/")}, want: []string{testFile}},
		{name: "patterns removed", want: []string{"main.go", testFile}},
	} {
		repo.Include, repo.Exclude = step.include, step.exclude
		s := buildGitSearchers(t, cfg)["git"]
		files, dir := s.Files(), s.idx.GetDir()
		closeGitSearcher(t, s)
		if !slices.Equal(files, step.want) {
			t.Fatalf("%s: files = %q, want %q", step.name, files, step.want)
		}
		if reused := dir == prevDir; reused != step.reused {
			t.Fatalf("%s: index reused = %v, want %v", step.name, reused, step.reused)
		}
		prevDir = dir
	}
}
