package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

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
