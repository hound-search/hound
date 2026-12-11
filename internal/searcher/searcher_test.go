package searcher

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hound-search/hound/internal/config"
)

func boolPtr(b bool) *bool { return &b }

// MakeAll should record one completion per repo in the shared
// Progress (successes and failures alike) and mark it ready when the
// initial build is over, so the status endpoint can report it.
func TestMakeAllUpdatesProgress(t *testing.T) {
	dbpath := t.TempDir()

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
			EnablePollUpdates: boolPtr(false),
			EnablePushUpdates: boolPtr(false),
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

	prog := NewProgress(0)
	searchers, errs, err := MakeAll(cfg, prog)
	if err != nil {
		t.Fatal(err)
	}
	if len(searchers) != 2 {
		t.Fatalf("searchers = %d, want 2 (errs: %v)", len(searchers), errs)
	}
	if len(errs) != 1 || errs["broken"] == nil {
		t.Fatalf("errs = %v, want only the broken repo to fail", errs)
	}

	snap := prog.Snapshot()
	if !snap.Ready {
		t.Fatal("progress should be ready after MakeAll returns")
	}
	if snap.Total != 3 || snap.Indexed != 2 || snap.Failed != 1 || snap.Completed != 3 || snap.Remaining != 0 {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
	if snap.Percent != 100 {
		t.Fatalf("percent = %v, want 100", snap.Percent)
	}
	if len(snap.InProgress) != 0 {
		t.Fatalf("in-progress should be empty after MakeAll, got %v", snap.InProgress)
	}
}
