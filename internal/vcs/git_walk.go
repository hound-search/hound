package vcs

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/kellegous/poop"
)

type gitEntry struct {
	path, key, oid string
	mode           fs.FileMode
}

func gitTree(dir, rev string) ([]gitEntry, error) {
	out, err := gitOutput(gitCommand(dir, "ls-tree", "-rtz", "--full-tree", rev))
	if err != nil {
		return nil, poop.Chain(err)
	}
	var entries []gitEntry
	for record := range bytes.SplitSeq(out, []byte{0}) {
		if len(record) == 0 {
			continue
		}
		header, path, ok := strings.Cut(string(record), "\t")
		fields := strings.Fields(header)
		if !ok || len(fields) != 3 {
			return nil, poop.Newf("invalid git ls-tree entry: %q", record)
		}
		local := filepath.FromSlash(path)
		if !filepath.IsLocal(local) || filepath.Clean(local) != local || filepath.ToSlash(local) != path || local == "." {
			return nil, poop.Newf("invalid git tree path: %q", path)
		}
		if runtime.GOOS == "windows" {
			for part := range strings.SplitSeq(path, "/") {
				if strings.TrimRight(part, ". ") != part {
					return nil, poop.Newf("git tree path is unsafe on Windows: %q", path)
				}
			}
		}
		entry := gitEntry{path: local, key: local, oid: fields[2]}
		switch fields[0] {
		case "040000":
			entry.mode = fs.ModeDir
			entry.key += string(filepath.Separator)
		case "100644", "100755":
		case "120000":
			entry.mode = fs.ModeSymlink
		case "160000":
			entry.mode = fs.ModeIrregular // gitlink; do not descend into submodules.
		default:
			return nil, poop.Newf("unknown git tree mode: %q", fields[0])
		}
		entries = append(entries, entry)
	}
	// Use native path order for the index's filename table. Directory keys end
	// with a separator so each directory stays immediately before its subtree.
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].key < entries[j].key
	})
	return entries, nil
}

func (g *GitDriver) Walk(dir, rev string) Walk {
	return func(visit func(File) error) (err error) {
		if rev == "" {
			return nil
		}
		entries, err := gitTree(dir, rev)
		if err != nil {
			return poop.Chain(err)
		}

		batch, err := startGitBatch(dir)
		if err != nil {
			return poop.Chain(err)
		}
		defer func() {
			if waitErr := batch.finish(err != nil); err == nil {
				err = poop.Chain(waitErr)
			}
		}()

		var skip string
		for _, entry := range entries {
			if skip != "" && strings.HasPrefix(entry.path, skip) {
				continue
			}
			skip = ""
			file := File{Path: entry.path, Mode: entry.mode}
			if file.Mode.IsRegular() {
				file.Open = func() (io.ReadCloser, error) {
					return batch.open(entry.oid)
				}
			}
			if err := visit(file); errors.Is(err, fs.SkipDir) && file.Mode.IsDir() {
				skip = entry.key
			} else if err != nil {
				return poop.Chain(err)
			}
			if batch.err != nil {
				return poop.Chain(batch.err)
			}
		}
		return nil
	}
}

type gitBatch struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	err    error
}

func startGitBatch(dir string) (*gitBatch, error) {
	cmd := gitCommand(dir, "cat-file", "--batch")

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, poop.Chain(err)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, poop.Chain(err)
	}

	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, poop.Chain(err)
	}

	return &gitBatch{
		cmd:    cmd,
		stdin:  stdin,
		stdout: bufio.NewReader(stdout),
	}, nil
}

func (b *gitBatch) finish(abort bool) error {
	_ = b.stdin.Close()
	if abort {
		_ = b.cmd.Process.Kill()
	}
	return poop.Chain(b.cmd.Wait())
}

func (b *gitBatch) open(oid string) (io.ReadCloser, error) {
	if _, err := io.WriteString(b.stdin, oid+"\n"); err != nil {
		return nil, poop.Chain(err)
	}
	header, err := b.stdout.ReadString('\n')
	if err != nil {
		return nil, poop.Chain(err)
	}
	fields := strings.Fields(header)
	if len(fields) != 3 || fields[0] != oid || fields[1] != "blob" {
		return nil, poop.Newf("unexpected git cat-file response for %s: %q", oid, header)
	}
	size, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil || size < 0 {
		return nil, poop.Newf("invalid git blob size: %q", fields[2])
	}
	return &gitBlob{
		R:     b.stdout,
		N:     size,
		batch: b,
	}, nil
}

type gitBlob struct {
	io.LimitedReader
	batch *gitBatch
}

func (r *gitBlob) Close() (err error) {
	// A visitor may stop early (binary or oversized files). Consume the rest
	// and the separator so the next request starts at a response boundary.
	defer func() {
		r.batch.err = err
	}()

	if _, err := io.Copy(io.Discard, &r.LimitedReader); err != nil {
		return poop.Chain(err)
	}

	if r.N != 0 {
		return poop.New("truncated git blob")
	}

	ch, err := r.batch.stdout.ReadByte()
	if err != nil {
		return poop.Chain(err)
	}

	if ch != '\n' {
		return poop.New("missing git blob separator")
	}

	return nil
}
