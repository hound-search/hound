package index

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/hound-search/hound/internal/vcs"
)

const (
	url = "https://www.etsy.com/"
	rev = "r420"
)

func thisDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Dir(file)
}

func buildIndex(url, rev string) (*IndexRef, error) {
	dir, err := os.MkdirTemp(os.TempDir(), "hound")
	if err != nil {
		return nil, err
	}

	var opt IndexOptions

	return Build(&opt, dir, vcs.WalkFiles(thisDir()), url, rev)
}

func TestSearch(t *testing.T) {
	// Build an index
	ref, err := buildIndex(url, rev)
	if err != nil {
		t.Fatal(err)
	}
	defer ref.Remove() //nolint

	// Make sure the metadata in the ref is good.
	if ref.Rev != rev {
		t.Fatalf("expected rev of %s, got %s", rev, ref.Rev)
	}

	if ref.Url != url {
		t.Fatalf("expected url of %s got %s", url, ref.Url)
	}

	// Make sure the ref can be opened.
	idx, err := ref.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = idx.Close() }()

	// Make sure we can carry out a search
	if _, err := idx.Search("5a1c0dac2d9b3ea4085b30dd14375c18eab993d5", &SearchOptions{}); err != nil {
		t.Fatal(err)
	}
}

func TestSearchWithLimits(t *testing.T) {
	// Build an index
	ref, err := buildIndex(url, rev)
	if err != nil {
		t.Fatal(err)
	}
	defer ref.Remove() //nolint

	// Make sure the ref can be opened.
	idx, err := ref.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = idx.Close() }()

	// Make sure we can carry out a search within result limits
	expectedMatches := 100
	var debugBuf bytes.Buffer
	if results, err := idx.Search("8365a", &SearchOptions{MaxResults: 100}); err != nil {
		t.Fatal(err)
	} else {
		totalMatches := 0
		for _, fileWithMatch := range results.Matches {
			totalMatches += len(fileWithMatch.Matches)
			for _, match := range fileWithMatch.Matches {
				fmt.Fprintf(&debugBuf, "file: %v, line no: %d\n", fileWithMatch.Filename, match.LineNumber)
			}
		}
		if totalMatches != expectedMatches {
			t.Error(debugBuf.String())
			t.Fatalf("expected %d matches, got %d matches", expectedMatches, totalMatches)
		}
	}
}

func TestRemove(t *testing.T) {
	ref, err := buildIndex(url, rev)
	if err != nil {
		t.Fatal(err)
	}

	if err := ref.Remove(); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(ref.Dir()); err == nil {
		t.Fatalf("Remove did not delete directory: %s", ref.Dir())
	}
}

func TestRead(t *testing.T) {
	ref, err := buildIndex(url, rev)
	if err != nil {
		t.Fatal(err)
	}
	defer ref.Remove() //nolint

	r, err := Read(ref.Dir())
	if err != nil {
		t.Fatal(err)
	}

	if r.Url != url {
		t.Fatalf("expected url of %s, got %s", url, r.Url)
	}

	if r.Rev != rev {
		t.Fatalf("expected rev of %s, got %s", rev, r.Rev)
	}

	idx, err := r.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = idx.Close() }()
}

func TestReadFileRequiresIndexedName(t *testing.T) {
	src := t.TempDir()
	files := map[string]string{
		"a.txt":        "first file\n",
		"nested/m.txt": "nested file\n",
		"z.txt":        "last file\n",
		"rejected.txt": strings.Repeat("x", 3000) + "\n",
	}
	for name, content := range files {
		filename := filepath.Join(src, name)
		if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ref, err := Build(&IndexOptions{}, t.TempDir(), vcs.WalkFiles(src), url, rev)
	if err != nil {
		t.Fatal(err)
	}
	idx, err := ref.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = idx.Close() })

	// Rejection for excessive long lines leaves a valid compressed raw copy.
	if _, err := os.Stat(filepath.Join(ref.Dir(), "raw", "rejected.txt")); err != nil {
		t.Fatal(err)
	}
	for _, name := range idx.Files() {
		if name == "rejected.txt" {
			t.Fatal("test fixture was unexpectedly indexed")
		}
		data, err := idx.ReadFile(filepath.ToSlash(name))
		if err != nil || string(data) != files[filepath.ToSlash(name)] {
			t.Fatalf("ReadFile(%q) = %q, %v", name, data, err)
		}
	}
	for _, name := range []string{"rejected.txt", "missing.txt", "zz.txt", "nested", "../a.txt", filepath.Join(src, "a.txt")} {
		if _, err := idx.ReadFile(name); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("ReadFile(%q) error = %v, want os.ErrNotExist", name, err)
		}
	}
}
