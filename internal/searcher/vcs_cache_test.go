package searcher

import (
	"testing"

	"github.com/hound-search/hound/internal/config"
)

func TestVCSCacheVersion(t *testing.T) {
	repo := &config.Repo{Vcs: "git", Url: "https://example.org/repo"}
	legacy := "vcs-" + hashFor(repo.Url)
	if got := vcsDirFor(repo, ""); got != legacy {
		t.Fatalf("unversioned path = %s, want %s", got, legacy)
	}
	v1 := vcsDirFor(repo, "1")
	if v1 == legacy || v1 == vcsDirFor(repo, "2") {
		t.Fatal("cache versions must have different paths")
	}
	other := &config.Repo{Vcs: "hg", Url: repo.Url}
	if v1 == vcsDirFor(other, "1") {
		t.Fatal("versioned paths must also include the driver")
	}
}
