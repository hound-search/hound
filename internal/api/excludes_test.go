package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/hound-search/hound/internal/config"
	"github.com/hound-search/hound/internal/index"
	"github.com/hound-search/hound/internal/searcher"
)

func TestExcludesReturnsFilesWithoutRevisionHeader(t *testing.T) {
	db, src := t.TempDir(), t.TempDir()
	if err := os.Symlink(src, filepath.Join(db, "symlink-probe")); err != nil {
		t.Skipf("local VCS requires symlinks: %v", err)
	}
	if err := os.WriteFile(filepath.Join(src, ".hidden"), []byte("hidden\n"), 0600); err != nil {
		t.Fatal(err)
	}
	repo, err := searcher.New(db, "test", &config.Repo{
		Url:               "file://" + src,
		Vcs:               "local",
		ExcludeDotFiles:   true,
		EnablePollUpdates: new(false),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := repo.Close(); err != nil {
			t.Error(err)
		}
	})

	mux := http.NewServeMux()
	Setup(mux, map[string]*searcher.Searcher{"test": repo}, 0)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/excludes?repo=test", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body: %s", rec.Code, rec.Body)
	}
	if values := rec.Header().Values("X-Hound-Revision"); len(values) != 0 {
		t.Errorf("unexpected X-Hound-Revision header: %q", values)
	}
	var files []index.ExcludedFile
	if err := json.Unmarshal(rec.Body.Bytes(), &files); err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Filename != ".hidden" || files[0].Reason != "Dot files are excluded." {
		t.Errorf("unexpected exclusions: %+v", files)
	}
}

func TestExcludesRejectsInvalidRepo(t *testing.T) {
	mux := http.NewServeMux()
	Setup(mux, nil, 0)

	for _, tc := range []struct {
		name   string
		query  string
		status int
	}{
		{"missing repo", "", http.StatusBadRequest},
		{"empty repo", "?repo=", http.StatusBadRequest},
		{"unknown repo", "?repo=unknown", http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/excludes"+tc.query, nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d; body: %s", rec.Code, tc.status, rec.Body)
			}
		})
	}
}
