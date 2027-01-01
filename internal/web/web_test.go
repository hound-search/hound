package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hound-search/hound/internal/config"
	"github.com/hound-search/hound/internal/searcher"
)

func newTestServer(status func() *searcher.Status) *Server {
	return &Server{
		cfg:    &config.Config{HealthCheckURI: "/healthz"},
		status: status,
	}
}

func get(t *testing.T, s *Server, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

// While indexes are still building the status endpoint must already
// answer (with ready=false) and everything else must say when Hound
// will be ready, instead of a bare 503.
func TestStatusWhileIndexing(t *testing.T) {
	s := newTestServer(func() *searcher.Status {
		return &searcher.Status{
			Total:      4,
			Indexed:    1,
			Completed:  1,
			Remaining:  3,
			Percent:    25,
			InProgress: []string{"repo-in-flight"},
		}
	})

	rec := get(t, s, StatusPath)
	if rec.Code != http.StatusOK {
		t.Fatalf("status code = %d, want 200; body: %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("content-type = %q, want JSON", ct)
	}

	var snap searcher.Status
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if snap.Ready || snap.Total != 4 || snap.Indexed != 1 || snap.Completed != 1 || snap.Remaining != 3 {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
	if len(snap.InProgress) != 1 || snap.InProgress[0] != "repo-in-flight" {
		t.Fatalf("unexpected in-progress: %v", snap.InProgress)
	}

	rec = get(t, s, "/")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("root code = %d, want 503 while indexing", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Hound is not ready.") || !strings.Contains(body, "1/4") || !strings.Contains(body, StatusPath) {
		t.Fatalf("503 body should report progress and point at the status endpoint, got %q", body)
	}
}

func TestStatusAfterReady(t *testing.T) {
	s := newTestServer(func() *searcher.Status {
		return &searcher.Status{
			Ready:     true,
			Total:     1,
			Indexed:   1,
			Completed: 1,
			Percent:   100,
		}
	})

	rec := get(t, s, StatusPath)
	var snap searcher.Status
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || !snap.Ready || snap.Percent != 100 {
		t.Fatalf("status after ready = %d %+v", rec.Code, snap)
	}
}

func TestStatusWithNilProgress(t *testing.T) {
	s := newTestServer(nil)

	rec := get(t, s, StatusPath)
	if rec.Code != http.StatusOK {
		t.Fatalf("status code = %d, want 200 even without progress", rec.Code)
	}
	var snap searcher.Status
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if snap.Ready || snap.Total != 0 {
		t.Fatalf("unexpected snapshot for nil progress: %+v", snap)
	}

	rec = get(t, s, "/")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("root code = %d, want 503", rec.Code)
	}
}

func TestMetricsWhileIndexing(t *testing.T) {
	for _, tt := range []struct {
		name, config, path string
		enabled            bool
	}{
		{"omitted", `{}`, "/metrics", false},
		{"null", `{"metrics":null}`, "/metrics", false},
		{"false", `{"metrics":false}`, "/metrics", false},
		{"true", `{"metrics":true}`, "/metrics", true},
		{"empty object", `{"metrics":{}}`, "/metrics", true},
		{"custom path", `{"metrics":{"path":"/monitoring/metrics"}}`, "/monitoring/metrics", true},
		{"escaped path", `{"metrics":{"path":"/monitoring%20metrics"}}`, "/monitoring%20metrics", true},
		{"disabled object", `{"metrics":{"enabled":false,"path":"/monitoring/metrics"}}`, "/monitoring/metrics", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(tt.config), 0o600); err != nil {
				t.Fatal(err)
			}
			var cfg config.Config
			issues, err := cfg.LoadFromFile(path)
			if err != nil || len(issues) != 0 {
				t.Fatalf("loading config: issues = %v, error = %v", issues, err)
			}

			s := &Server{cfg: &cfg}
			rec := get(t, s, tt.path)
			if !tt.enabled {
				if rec.Code != http.StatusServiceUnavailable {
					t.Errorf("disabled metrics path status = %d, want 503", rec.Code)
				}
				return
			}
			if rec.Code != http.StatusOK {
				t.Fatalf("metrics status = %d, want 200; body: %s", rec.Code, rec.Body)
			}
			body := rec.Body.String()
			for _, metric := range []string{"go_goroutines ", "hound_search_request_duration_seconds_count "} {
				if !strings.Contains(body, metric) {
					t.Errorf("metrics response missing %q", metric)
				}
			}
			if tt.path != "/metrics" {
				if rec := get(t, s, "/metrics"); rec.Code != http.StatusServiceUnavailable {
					t.Errorf("default path status = %d, want 503 with a custom metrics path", rec.Code)
				}
			}
		})
	}
}

func TestHealthCheckUnaffected(t *testing.T) {
	s := newTestServer(nil)
	rec := get(t, s, "/healthz")
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz code = %d, want 200", rec.Code)
	}
}
