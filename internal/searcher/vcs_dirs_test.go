package searcher

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVCSCleanupOnlyReapsStartupSnapshot(t *testing.T) {
	dbpath := t.TempDir()
	old := filepath.Join(dbpath, "vcs-"+hashFor("old"))
	if err := os.Mkdir(old, 0o755); err != nil {
		t.Fatal(err)
	}
	found, err := findExistingVCSDirs(dbpath)
	if err != nil {
		t.Fatal(err)
	}
	late := filepath.Join(dbpath, "vcs-"+hashFor("late"))
	if err := os.Mkdir(late, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := found.removeUnclaimed(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("expected startup cache to be reaped, got %v", err)
	}
	if _, err := os.Stat(late); err != nil {
		t.Errorf("expected cache created after discovery to be retained: %v", err)
	}
}
