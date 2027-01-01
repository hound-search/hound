package ui

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/kellegous/glue/devmode"

	"github.com/hound-search/hound/internal/config"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func testConfig() *config.Config {
	return &config.Config{
		Title: "Test Hound",
		Repos: map[string]*config.Repo{
			"example": {
				Url: "https://github.com/example/repo.git",
			},
		},
	}
}

func TestAssetsV1Production(t *testing.T) {
	h, err := AssetsV1(t.Context(), &devmode.Flag{}, testConfig(), ":6080")
	if err != nil {
		t.Fatalf("AssetsV1 failed: %v", err)
	}

	t.Run("index", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if got := rec.Header().Get("Content-Type"); got != "text/html;charset=utf-8" {
			t.Errorf("Content-Type = %q, want %q", got, "text/html;charset=utf-8")
		}

		body := rec.Body.String()
		for _, want := range []string{
			"<title>Test Hound</title>",
			`href="//example.test/open_search.xml"`,
			`var ModelData =`,
			`example`,
			`<script src="js/react-` + ReactVersion + `.min.js"></script>`,
			`<script src="js/hound.js"></script>`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("index body missing %q:\n%s", want, body)
			}
		}
	})

	t.Run("excluded_files", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "http://example.test/excluded_files.html", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if got := rec.Header().Get("Content-Type"); got != "text/html;charset=utf-8" {
			t.Errorf("Content-Type = %q, want %q", got, "text/html;charset=utf-8")
		}

		body := rec.Body.String()
		for _, want := range []string{
			`<script src="js/react-` + ReactVersion + `.min.js"></script>`,
			`<script src="js/excluded_files.js"></script>`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("excluded_files body missing %q:\n%s", want, body)
			}
		}
	})

	t.Run("open_search", func(t *testing.T) {
		assertOpenSearchXML(t, h)
	})

	t.Run("static and bundled assets", func(t *testing.T) {
		for _, path := range []string{"/js/hound.js", "/js/excluded_files.js", "/css/hound.css", "/favicon.svg"} {
			req := httptest.NewRequest(http.MethodGet, "http://example.test"+path, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Errorf("GET %s: status = %d, want %d", path, rec.Code, http.StatusOK)
			}
			if rec.Body.Len() == 0 {
				t.Errorf("GET %s: empty response body", path)
			}
		}
	})

	t.Run("not found", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "http://example.test/does-not-exist", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})
}

func TestAssetsV2Production(t *testing.T) {
	h, err := AssetsV2(t.Context(), &devmode.Flag{}, testConfig(), ":6080")
	if err != nil {
		t.Fatalf("AssetsV2 failed: %v", err)
	}

	for _, entry := range []struct{ name, path string }{
		{"index", "/?q=shared"},
		{"excluded_files", "/excluded_files.html"},
	} {
		t.Run(entry.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "http://example.test"+entry.path, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
				t.Fatalf("entry not served as HTML: %d %s", rec.Code, rec.Header().Get("Content-Type"))
			}
			body := rec.Body.String()
			for _, want := range []string{`<div id="root">`, `href="/open_search.xml"`, `href="/favicon.svg"`} {
				if !strings.Contains(body, want) {
					t.Errorf("entry body missing %q", want)
				}
			}
			for _, pattern := range []string{`src="(/[^"<>]+\.js)"`, `href="(/[^"<>]+\.css)"`} {
				match := regexp.MustCompile(pattern).FindStringSubmatch(body)
				if match == nil {
					t.Errorf("entry missing bundled asset matching %q", pattern)
					continue
				}
				req := httptest.NewRequest(http.MethodGet, "http://example.test"+match[1], nil)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
					t.Errorf("GET %s: status = %d, body length = %d", match[1], rec.Code, rec.Body.Len())
				}
			}
		})
	}

	t.Run("not found", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "http://example.test/missing.js", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})

	t.Run("open_search", func(t *testing.T) {
		assertOpenSearchXML(t, h)
	})

	t.Run("favicon", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "http://example.test/favicon.svg", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if rec.Body.Len() == 0 {
			t.Errorf("empty favicon response body")
		}
	})
}

func assertOpenSearchXML(t *testing.T, h http.Handler) {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "http://example.test/open_search.xml", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/xml;charset=utf-8" {
		t.Errorf("Content-Type = %q, want %q", got, "application/xml;charset=utf-8")
	}

	body := rec.Body.String()
	if !strings.HasPrefix(body, `<?xml version="1.0" encoding="UTF-8"?>`) {
		t.Fatalf("open_search.xml does not start with XML declaration:\n%s", body)
	}

	var doc struct {
		ShortName string `xml:"ShortName"`
		URL       struct {
			Template string `xml:"template,attr"`
		} `xml:"Url"`
	}
	if err := xml.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("open_search.xml is not valid XML: %v\n%s", err, body)
	}
	if want := "http://example.test/?q={searchTerms}"; doc.URL.Template != want {
		t.Errorf("Url template = %q, want %q", doc.URL.Template, want)
	}
}

func TestAllowedOriginsForAddr(t *testing.T) {
	tests := []struct {
		addr string
		want []string
	}{
		{
			addr: ":6080",
			want: []string{
				"http://localhost:6080",
				"http://127.0.0.1:6080",
				"http://[::1]:6080",
			},
		},
		{
			addr: ":7070",
			want: []string{
				"http://localhost:7070",
				"http://127.0.0.1:7070",
				"http://[::1]:7070",
			},
		},
		{
			addr: "0.0.0.0:8080",
			want: []string{
				"http://localhost:8080",
				"http://127.0.0.1:8080",
				"http://[::1]:8080",
			},
		},
		{
			addr: "[::]:8080",
			want: []string{
				"http://localhost:8080",
				"http://127.0.0.1:8080",
				"http://[::1]:8080",
			},
		},
		{
			addr: "127.0.0.1:9000",
			want: []string{
				"http://localhost:9000",
				"http://127.0.0.1:9000",
				"http://[::1]:9000",
			},
		},
		{
			addr: "hound.local:8080",
			want: []string{
				"http://localhost:8080",
				"http://127.0.0.1:8080",
				"http://[::1]:8080",
				"http://hound.local:8080",
			},
		},
		{
			addr: "invalid",
			want: nil,
		},
	}

	for _, tt := range tests {
		got := allowedOriginsForAddr(tt.addr)
		if !slices.Equal(got, tt.want) {
			t.Errorf("allowedOriginsForAddr(%q) = %v, want %v", tt.addr, got, tt.want)
		}
	}
}

func TestWaitForWebpack(t *testing.T) {
	t.Run("becomes ready", func(t *testing.T) {
		var attempts atomic.Int32
		client := &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodHead || r.URL.Path != "/js/hound.js" {
					return &http.Response{
						StatusCode: http.StatusNotFound,
						Body:       io.NopCloser(strings.NewReader("")),
					}, nil
				}
				switch attempts.Add(1) {
				case 1:
					return nil, errors.New("connection refused")
				case 2:
					return &http.Response{
						StatusCode: http.StatusServiceUnavailable,
						Body:       io.NopCloser(strings.NewReader("")),
					}, nil
				default:
					return &http.Response{
						StatusCode: http.StatusOK,
						Body:       io.NopCloser(strings.NewReader("")),
					}, nil
				}
			}),
		}

		done := make(chan error, 1)
		if err := waitForWebpack(t.Context(), client, "http://localhost:6081/js/hound.js", done); err != nil {
			t.Fatalf("waitForWebpack failed: %v", err)
		}
		if got := attempts.Load(); got != 3 {
			t.Errorf("attempts = %d, want 3", got)
		}
	})

	t.Run("exits with error", func(t *testing.T) {
		wantErr := errors.New("webpack crashed")
		done := make(chan error, 1)
		done <- wantErr

		err := waitForWebpack(t.Context(), http.DefaultClient, "http://localhost:6081/js/hound.js", done)
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("exits unexpectedly", func(t *testing.T) {
		done := make(chan error, 1)
		done <- nil

		err := waitForWebpack(t.Context(), http.DefaultClient, "http://localhost:6081/js/hound.js", done)
		if err == nil {
			t.Fatal("expected error when webpack exits before becoming ready")
		}
	})

	t.Run("context canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		done := make(chan error, 1)
		err := waitForWebpack(ctx, http.DefaultClient, "http://localhost:6081/js/hound.js", done)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want %v", err, context.Canceled)
		}
	})
}

type failingRenderer struct{}

func (failingRenderer) Execute(w io.Writer, _ any) error {
	_, _ = io.WriteString(w, "partial output")
	return errors.New("boom")
}

func TestNewTemplateHandlerError(t *testing.T) {
	h := newTemplateHandler(failingRenderer{}, testConfig(), "{}", "", "text/html;charset=utf-8")

	req := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if strings.Contains(rec.Body.String(), "partial output") {
		t.Errorf("error response leaked partial output: %q", rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/plain") {
		t.Errorf("Content-Type = %q, want text/plain error response", got)
	}
}
