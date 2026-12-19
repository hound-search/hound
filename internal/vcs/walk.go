package vcs

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/kellegous/poop"
)

// File is an entry relative to the root of a repository. Open is supplied for
// regular files only and may be called once, during the visit. The visitor
// must close the reader before returning.
type File struct {
	Path string
	Mode fs.FileMode
	Open func() (io.ReadCloser, error)
}

// Walk visits entries in path order, with each directory before its children.
// A visitor may return fs.SkipDir to skip a directory and its children.
type Walk func(visit func(File) error) error

type revisionWalker interface {
	Walk(dir, rev string) Walk
}

func (w *WorkDir) Walk(dir, rev string) Walk {
	if walker, ok := w.Driver.(revisionWalker); ok {
		return walker.Walk(dir, rev)
	}
	return WalkFiles(dir)
}

// WalkFiles walks a checkout or a local source directory. Only the root may
// be followed if it is a symlink, as used by the local driver.
func WalkFiles(dir string) Walk {
	return func(visit func(File) error) error {
		root, err := filepath.EvalSymlinks(dir)
		if err != nil {
			return poop.Chain(err)
		}
		return poop.Chain(filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return poop.Chain(err)
			}
			if path == root && entry.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return poop.Chain(err)
			}
			file := File{Path: rel, Mode: entry.Type()}
			if entry.Type().IsRegular() {
				file.Open = func() (io.ReadCloser, error) {
					r, err := os.Open(path)
					return r, poop.Chain(err)
				}
			}
			return visit(file) // WalkDir must see fs.SkipDir unwrapped.
		}))
	}
}
