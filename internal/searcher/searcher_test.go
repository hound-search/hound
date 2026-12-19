package searcher

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hound-search/hound/internal/config"
)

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
		MaxConcurrentIndexers: 2,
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
