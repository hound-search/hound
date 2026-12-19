package searcher

import (
	"encoding/json"
	"hash/maphash"
	"path/filepath"
	"sync"

	"github.com/kellegous/poop"

	"github.com/hound-search/hound/internal/config"
	"github.com/hound-search/hound/internal/vcs"
)

func vcsDirFor(repo *config.Repo, version string) string {
	if version == "" {
		return "vcs-" + hashFor(repo.Url)
	}
	// Encode the tuple unambiguously. Marshaling an array of strings cannot fail.
	key, _ := json.Marshal([3]string{repo.Vcs, version, repo.Url})
	return "vcs-" + hashFor(string(key))
}

type repoCache struct {
	dir, legacy string
	wd          *vcs.WorkDir
	err         error
}

func prepareCache(dbpath string, repo *config.Repo) repoCache {
	legacy := filepath.Join(dbpath, vcsDirFor(repo, ""))
	wd, err := vcs.New(repo.Vcs, repo.VcsConfig())
	cache := repoCache{dir: legacy, wd: wd, err: poop.Chain(err)}
	if err != nil {
		// A bad setting must not make startup forget this driver's cache path.
		wd, _ = vcs.New(repo.Vcs, nil)
	}
	if wd != nil {
		if version := wd.CacheVersion(); version != "" {
			cache.dir = filepath.Join(dbpath, vcsDirFor(repo, version))
			cache.legacy = legacy
		}
	}
	return cache
}

// Hold a lock across both sync and indexing: checkout-based drivers may read
// files changed by a concurrent pull. Lock the original URL-based path so a
// legacy checkout used as a fallback is protected too.
var (
	cacheLocks [64]sync.Mutex
	cacheSeed  = maphash.MakeSeed()
)

func (c repoCache) lock() func() {
	key := c.dir
	if c.legacy != "" {
		key = c.legacy
	}
	m := &cacheLocks[maphash.String(cacheSeed, key)%uint64(len(cacheLocks))]
	m.Lock()
	return m.Unlock
}
