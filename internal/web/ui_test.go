package web

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/hound-search/hound/houndconnect"
	"github.com/hound-search/hound/internal/ui"
)

func TestEmbeddedV2Routes(t *testing.T) {
	assets, err := ui.AssetsV2()
	if err != nil {
		t.Fatal(err)
	}
	s := newTestServer(nil)
	s.cfg.Title = "Example"
	s.ch = make(chan error, 1)
	s.ch <- nil
	if err := s.ServeWithIndex(nil, assets); err != nil {
		t.Fatal(err)
	}

	request := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "https://hound.example:6080"+path, strings.NewReader(body))
		if method == http.MethodPost {
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Connect-Protocol-Version", "1")
		}
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		return rec
	}

	assetPaths := regexp.MustCompile(`(?:src|href)="(/[^"<>]+\.(?:js|css|svg))"`)
	for _, path := range []string{"/?q=shared", "/excluded_files.html"} {
		t.Run(path, func(t *testing.T) {
			rec := request(http.MethodGet, path, "")
			body := rec.Body.String()
			if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
				t.Fatalf("entry not served as HTML: %d %s", rec.Code, rec.Header().Get("Content-Type"))
			}
			for _, marker := range []string{`id="root"`, `href="/open_search.xml"`, `href="/favicon.svg"`, `type="module"`} {
				if !strings.Contains(body, marker) {
					t.Errorf("entry missing %s", marker)
				}
			}
			for _, match := range assetPaths.FindAllStringSubmatch(body, -1) {
				if asset := request(http.MethodGet, match[1], ""); asset.Code != http.StatusOK {
					t.Errorf("%s: asset status = %d, want 200", match[1], asset.Code)
				}
			}
		})
	}

	for _, path := range []string{"/missing", "/missing.js"} {
		if rec := request(http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", path, rec.Code)
		}
	}

	rec := request(http.MethodGet, "/open_search.xml", "")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/opensearchdescription+xml") {
		t.Fatalf("OpenSearch response: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	var description struct {
		XMLName xml.Name `xml:"http://a9.com/-/spec/opensearch/1.1/ OpenSearchDescription"`
		URL     struct {
			Template string `xml:"template,attr"`
		} `xml:"Url"`
	}
	if err := xml.Unmarshal(rec.Body.Bytes(), &description); err != nil {
		t.Fatal(err)
	}
	if want := "https://hound.example:6080/?q={searchTerms}"; description.URL.Template != want {
		t.Errorf("OpenSearch template = %q, want %q", description.URL.Template, want)
	}

	rec = request(http.MethodPost, houndconnect.HoundServiceGetConfigProcedure, "{}")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"title":"Example"`) {
		t.Errorf("GetConfig: %d %s", rec.Code, rec.Body)
	}
}
