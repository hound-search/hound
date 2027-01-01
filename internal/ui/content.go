package ui

import (
	"bytes"
	_ "embed"
	htmltemplate "html/template"
	"io"
	"log/slog"
	"net/http"
	texttemplate "text/template"

	"github.com/hound-search/hound/internal/config"
)

const (
	ReactVersion = "0.12.2"
)

//go:embed index.html
var indexHTMLAsset string

var indexHTMLTpl = htmltemplate.Must(htmltemplate.New("index.html").Parse(indexHTMLAsset))

func indexHTML(cfg *config.Config, cfgJSON string) http.Handler {
	return newTemplateHandler(
		indexHTMLTpl,
		cfg,
		cfgJSON,
		"js/hound.js",
		"text/html;charset=utf-8",
	)
}

//go:embed excluded_files.html
var excludedFilesHTMLAsset string

var excludedFilesHTMLTpl = htmltemplate.Must(htmltemplate.New("excluded_files.html").Parse(excludedFilesHTMLAsset))

func excludedFilesHTML(cfg *config.Config, cfgJSON string) http.Handler {
	return newTemplateHandler(
		excludedFilesHTMLTpl,
		cfg,
		cfgJSON,
		"js/excluded_files.js",
		"text/html;charset=utf-8",
	)
}

//go:embed open_search.xml
var openSearchXMLAsset string

var openSearchXMLTpl = texttemplate.Must(texttemplate.New("open_search.xml").Parse(openSearchXMLAsset))

func openSearchXML(cfg *config.Config, cfgJSON string) http.Handler {
	return newTemplateHandler(
		openSearchXMLTpl,
		cfg,
		cfgJSON,
		"",
		"application/xml;charset=utf-8",
	)
}

// This interface abstracts the Execute method on template which is
// structurally similar in both html/template and text/template.
// We need to use an interface instead of a direct template field
// because then we will need two different fields for html template
// and text template.
type renderer interface {
	Execute(w io.Writer, data interface{}) error
}

func newTemplateHandler(
	t renderer,
	cfg *config.Config,
	cfgJSON string,
	source string,
	contentType string,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var buf bytes.Buffer
		if err := t.Execute(&buf, toTemplateData(r, cfg, cfgJSON, source)); err != nil {
			slog.Error("failed to render template", "path", r.URL.Path, "error", err)
			http.Error(w, "template error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(buf.Bytes())
	})
}

type templateData struct {
	ReactVersion string
	ReposAsJson  string
	Title        string
	Source       string
	Host         string
}

func toTemplateData(
	r *http.Request,
	cfg *config.Config,
	cfgJSON string,
	source string,
) *templateData {
	return &templateData{
		ReactVersion: ReactVersion,
		ReposAsJson:  cfgJSON,
		Title:        cfg.Title,
		Source:       source,
		Host:         r.Host,
	}
}

func withTemplates(
	tpls map[string]http.Handler,
	next http.Handler,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fn, ok := tpls[r.URL.Path]; ok {
			fn.ServeHTTP(w, r)
		} else {
			next.ServeHTTP(w, r)
		}
	})
}
