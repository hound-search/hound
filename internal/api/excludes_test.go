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

func TestExcludesReturnsIndexedRevision(t *testing.T) {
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
	for _, path := range []string{"/api/v1/excludes", "/api/v1/excluded", "/api/v2/excluded"} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path+"?repo=test", nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d; body: %s", rec.Code, rec.Body)
			}

			var rev string
			var files []index.ExcludedFile
			if path == "/api/v2/excluded" {
				var result struct {
					Revision string
					Files    []index.ExcludedFile
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				rev, files = result.Revision, result.Files
			} else {
				rev = rec.Header().Get("X-Hound-Revision")
				if err := json.Unmarshal(rec.Body.Bytes(), &files); err != nil {
					t.Fatal(err)
				}
			}
			if rev == "" || rev != repo.Rev() {
				t.Errorf("revision = %q, want %q", rev, repo.Rev())
			}
			if len(files) != 1 || files[0].Filename != ".hidden" || files[0].Reason != "Dot files are excluded." {
				t.Errorf("unexpected exclusions: %+v", files)
			}
		})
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
		for _, path := range []string{"/api/v1/excludes", "/api/v1/excluded", "/api/v2/excluded"} {
			t.Run(path+"/"+tc.name, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodGet, path+tc.query, nil)
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)
				if rec.Code != tc.status {
					t.Fatalf("status = %d, want %d; body: %s", rec.Code, tc.status, rec.Body)
				}
			})
		}
	}
}
