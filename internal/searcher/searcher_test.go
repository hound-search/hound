package searcher

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hound-search/hound/internal/config"
	"github.com/hound-search/hound/internal/index"
	"github.com/hound-search/hound/internal/vcs"
)

func TestReadExcludedFiles(t *testing.T) {
	const revision = "test-revision"
	dir := t.TempDir()
	ref, err := index.Build(&index.IndexOptions{}, dir, func(func(vcs.File) error) error {
		return nil
	}, "test-repo", revision)
	if err != nil {
		t.Fatal(err)
	}
	idx, err := ref.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := idx.Close(); err != nil {
			t.Error(err)
		}
	})
	s := &Searcher{idx: idx}
	filename := filepath.Join(dir, "excluded_files.json")

	t.Run("empty", func(t *testing.T) {
		files, rev, err := s.ReadExcludedFiles()
		if err != nil || rev != revision || files == nil || len(files) != 0 {
			t.Fatalf("ReadExcludedFiles() = (%#v, %q, %v), want ([], %q, nil)", files, rev, err, revision)
		}
	})

	t.Run("decoded", func(t *testing.T) {
		if err := os.WriteFile(filename, []byte(`[{"Filename":".hidden","Reason":"Dot files are excluded."}]`), 0600); err != nil {
			t.Fatal(err)
		}
		want := []index.ExcludedFile{{Filename: ".hidden", Reason: "Dot files are excluded."}}
		files, rev, err := s.ReadExcludedFiles()
		if err != nil || rev != revision || !slices.Equal(files, want) {
			t.Fatalf("ReadExcludedFiles() = (%#v, %q, %v), want (%#v, %q, nil)", files, rev, err, want, revision)
		}
	})

	t.Run("invalid shape", func(t *testing.T) {
		if err := os.WriteFile(filename, []byte(`{"Filename":".hidden"}`), 0600); err != nil {
			t.Fatal(err)
		}
		var typeErr *json.UnmarshalTypeError
		if files, _, err := s.ReadExcludedFiles(); files != nil || !errors.As(err, &typeErr) {
			t.Fatalf("ReadExcludedFiles() returned (%#v, %v), want nil files and a JSON type error", files, err)
		}
	})

	t.Run("missing file", func(t *testing.T) {
		if err := os.Remove(filename); err != nil {
			t.Fatal(err)
		}
		if files, _, err := s.ReadExcludedFiles(); files != nil || !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("ReadExcludedFiles() returned (%#v, %v), want nil files and a missing file error", files, err)
		}
	})
}

// Build should record one completion per repo in the shared Builder
// (successes and failures alike) and mark it ready when the initial
// build is over, so the status endpoint can report it.
func TestBuildUpdatesProgress(t *testing.T) {
	dbpath := t.TempDir()

	// The local VCS driver clones by creating a symlink. Windows only
	// allows that with SeCreateSymbolicLinkPrivilege (an elevated
	// process or Developer Mode), so skip where it is unavailable.
	if err := os.Symlink(dbpath, filepath.Join(dbpath, "symlink-probe")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	makeSrc := func(name string) string {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("hello world\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return "file://" + dir
	}

	localRepo := func(url string) *config.Repo {
		return &config.Repo{
			Url:               url,
			Vcs:               "local",
			EnablePollUpdates: new(false),
			EnablePushUpdates: new(false),
		}
	}

	cfg := &config.Config{
		DbPath:                dbpath,
		MaxConcurrentIndexers: 1,
		Repos: map[string]*config.Repo{
			"one": localRepo(makeSrc("one")),
			"two": localRepo(makeSrc("two")),
			// Unknown VCS driver: newSearcher fails immediately.
			"broken": {Url: "https://example.invalid/repo.git", Vcs: "no-such-vcs"},
		},
	}

	brokenCache := filepath.Join(dbpath, vcsDirFor(cfg.Repos["broken"], ""))
	unusedCache := filepath.Join(dbpath, "vcs-"+hashFor("removed"))
	unusedLink := filepath.Join(dbpath, "vcs-"+hashFor("removed local"))
	unrelated := filepath.Join(dbpath, "vcs-not-a-cache")
	for _, dir := range []string{brokenCache, unusedCache, unrelated} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	target := t.TempDir()
	if err := os.Symlink(target, unusedLink); err != nil {
		t.Fatal(err)
	}

	builder := MakeAll(cfg)
	searchers, errs, err := builder.Build()
	if err != nil {
		t.Fatal(err)
	}
	// Stop the searchers and close their indexes before the TempDir
	// cleanup runs: on Windows open memory-mapped files cannot be
	// removed.
	t.Cleanup(func() {
		for name, s := range searchers {
			s.Wait()
			if err := s.idx.Close(); err != nil {
				t.Errorf("closing index for %s: %v", name, err)
			}
		}
	})
	if len(searchers) != 2 {
		t.Fatalf("searchers = %d, want 2 (errs: %v)", len(searchers), errs)
	}
	if len(errs) != 1 || errs["broken"] == nil {
		t.Fatalf("errs = %v, want only the broken repo to fail", errs)
	}

	for _, path := range []string{unusedCache, unusedLink} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Errorf("expected %s to be reaped, got %v", path, err)
		}
	}
	for _, path := range []string{brokenCache, unrelated, target, filepath.Join(dbpath, vcsDirFor(cfg.Repos["one"], ""))} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("expected %s to be retained: %v", path, err)
		}
	}

	snap := builder.Status()
	if !snap.Ready {
		t.Fatal("progress should be ready after Build returns")
	}
	if snap.Total != 3 || snap.Indexed != 2 || snap.Failed != 1 || snap.Completed != 3 || snap.Remaining != 0 {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
	if snap.Percent != 100 {
		t.Fatalf("percent = %v, want 100", snap.Percent)
	}
	if len(snap.InProgress) != 0 {
		t.Fatalf("in-progress should be empty after Build, got %v", snap.InProgress)
	}
}

func TestBuildReportsProgressBeforeWorkersFinish(t *testing.T) {
	// Hold one repo in newSearcher while the other fails before needing a
	// cache lock. Neither repo needs network access or a symlink.
	blocked := &config.Repo{Url: "missing-file-prefix", Vcs: "local"}
	cfg := &config.Config{
		DbPath:                t.TempDir(),
		MaxConcurrentIndexers: 2,
		Repos: map[string]*config.Repo{
			"blocked": blocked,
			"broken":  {Vcs: "no-such-vcs"},
		},
	}
	builder := MakeAll(cfg)
	done := make(chan struct{})
	unlock := prepareCache(cfg.DbPath, blocked).lock()
	t.Cleanup(func() {
		unlock()
		<-done
	})
	go func() {
		defer close(done)
		searchers, errs, err := builder.Build()
		if err != nil || len(searchers) != 0 || len(errs) != 2 {
			t.Errorf("Build returned %d searchers, repo errors %v, fatal error %v", len(searchers), errs, err)
		}
	}()

	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for {
		snap := builder.Status()
		if snap.Failed == 1 && slices.Equal(snap.InProgress, []string{"blocked"}) {
			if snap.Ready || snap.Completed != 1 {
				t.Fatalf("unexpected live progress: %+v", snap)
			}
			return
		}
		select {
		case <-tick.C:
		case <-deadline.C:
			t.Fatalf("timed out waiting for live progress: %+v", builder.Status())
		}
	}
}

func TestBuildWithNoRepos(t *testing.T) {
	builder := MakeAll(&config.Config{DbPath: t.TempDir()})
	searchers, errs, err := builder.Build()
	if err != nil || searchers == nil || errs == nil || len(searchers) != 0 || len(errs) != 0 {
		t.Fatalf("empty build returned (%v, %v, %v), want empty maps and no error", searchers, errs, err)
	}
	if snap := builder.Status(); !snap.Ready || snap.Percent != 100 {
		t.Fatalf("unexpected empty build status: %+v", snap)
	}
}

func TestBuildRejectsInvalidIndexerLimit(t *testing.T) {
	for _, limit := range []int{0, -1} {
		cfg := &config.Config{
			DbPath:                t.TempDir(),
			MaxConcurrentIndexers: limit,
			Repos:                 map[string]*config.Repo{"broken": {Vcs: "no-such-vcs"}},
		}
		searchers, errs, err := MakeAll(cfg).Build()
		if searchers != nil || errs != nil || err == nil || !strings.Contains(err.Error(), "max-concurrent-indexers") {
			t.Errorf("limit %d: got (%v, %v, %v), want a fatal limit error", limit, searchers, errs, err)
		}
	}
}
