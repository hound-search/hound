package ui

import (
	"fmt"
	"html"
	"net/http"
)

// ServeOpenSearch describes the search URL on the current Hound server.
func ServeOpenSearch(w http.ResponseWriter, r *http.Request) {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	w.Header().Set("Content-Type", "application/opensearchdescription+xml; charset=utf-8")
	_, _ = fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<OpenSearchDescription xmlns="http://a9.com/-/spec/opensearch/1.1/">
    <ShortName>Hound</ShortName>
    <Description>Search code with Hound</Description>
    <Tags>Hound</Tags>
    <Url type="text/html" method="get" template="%s://%s/?q={searchTerms}" />
</OpenSearchDescription>
`, scheme, html.EscapeString(r.Host))
}
