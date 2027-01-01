package searcher

import (
	"crypto/sha1"
	"os"
	"path/filepath"
	"strings"

	"github.com/kellegous/poop"
)

// foundVCSDirs tracks the cache paths present at startup. The builder claims
// paths on behalf of configured repositories, even if their startup fails.
type foundVCSDirs struct {
	dirs    []string
	claimed map[string]bool
}

func findExistingVCSDirs(dbpath string) (*foundVCSDirs, error) {
	found := &foundVCSDirs{claimed: make(map[string]bool)}
	entries, err := os.ReadDir(dbpath)
	if os.IsNotExist(err) {
		return found, nil
	}
	if err != nil {
		return nil, poop.Chain(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		digest, ok := strings.CutPrefix(name, "vcs-")
		if !ok || len(digest) != sha1.Size*2 || strings.Trim(digest, "0123456789abcdef") != "" {
			continue
		}
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			found.dirs = append(found.dirs, filepath.Join(dbpath, name))
		}
	}
	return found, nil
}

func (f *foundVCSDirs) claim(dir string) {
	f.claimed[dir] = true
}

func (f *foundVCSDirs) removeUnclaimed() error {
	for _, dir := range f.dirs {
		if f.claimed[dir] {
			continue
		}
		// For a local cache symlink, RemoveAll removes only the link.
		if err := os.RemoveAll(dir); err != nil {
			return poop.Chain(err)
		}
	}
	return nil
}
