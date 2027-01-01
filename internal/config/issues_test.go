package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadConfigWarnings(t *testing.T) {
	for _, tt := range []struct {
		name  string
		data  string
		paths []string
		fail  bool
	}{
		{name: "nested unknown fields", data: `{"titel":"secret","other":1,"repos":{"a/b~c":{"url":"repo","typo":true,"url-pattern":{"anchor":"#L{line}","bad":1}}},"mcp":{"paht":"/custom"}}`, paths: []string{"/mcp/paht", "/other", "/repos/a~1b~0c/typo", "/repos/a~1b~0c/url-pattern/bad", "/titel"}},
		{name: "VCS unknown fields", data: `{"repos":{"arbitrary":{"vcs-config":{"anything":{"nested":true}}}},"vcs-config":{"git":{"future-setting":true}}}`, paths: []string{"/repos/arbitrary/vcs-config/anything", "/vcs-config/git/future-setting"}},
		{name: "boolean MCP", data: `{"mcp":true}`},
		{name: "null MCP", data: `{"mcp":null}`},
		{name: "case insensitive", data: `{"TITLE":"Search","REPOS":{"sample":{"URL":"repo","URL-PATTERN":{"ANCHOR":"#L{line}"}}},"MCP":{"ENABLED":false}}`},
		{name: "invalid JSON", data: `{`, fail: true},
		{name: "invalid type", data: `{"result-limit":"many"}`, fail: true},
		{name: "invalid MCP path", data: `{"mcp":{"path":"relative"}}`, fail: true},
		{name: "unknown metrics option", data: `{"metrics":{"paht":"/custom"}}`, paths: []string{"/metrics/paht"}},
		{name: "invalid metrics type", data: `{"metrics":"true"}`, fail: true},
		{name: "invalid metrics path", data: `{"metrics":{"path":"relative"}}`, fail: true},
		{name: "metrics path with query", data: `{"metrics":{"path":"/metrics?x=1"}}`, fail: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(filename, []byte(tt.data), 0600); err != nil {
				t.Fatal(err)
			}
			var cfg Config
			warnings, err := cfg.LoadFromFile(filename)
			if (err != nil) != tt.fail {
				t.Fatalf("load error = %v, want failure %v", err, tt.fail)
			}
			if tt.fail {
				return
			}
			var paths []string
			for _, w := range warnings {
				paths = append(paths, w.Path)
				if w.Code != "unknown-field" || w.Message != "unknown field; ignored" {
					t.Errorf("unexpected warning: %+v", w)
				}
			}
			if !reflect.DeepEqual(paths, tt.paths) {
				t.Errorf("paths = %v, want %v", paths, tt.paths)
			}
			if cfg.Title == "" || cfg.ResultLimit != defaultResultLimit || !filepath.IsAbs(cfg.DbPath) {
				t.Errorf("defaults not initialized: %+v", cfg)
			}
		})
	}
}

func TestExampleConfigHasNoWarnings(t *testing.T) {
	var cfg Config
	warnings, err := cfg.LoadFromFile(filepath.Join(rootDir(), exampleConfigFile))
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %+v", warnings)
	}
}

func TestVCSIssues(t *testing.T) {
	for _, tt := range []struct {
		name, data string
		want       []Issue
	}{
		{name: "known settings and aliases", data: `{"vcs-config":{"git":{"detect-ref":true,"ref":"main"},"svn":{"username":"user","password":"secret"},"subversion":{"PASSWORD":"secret"},"local":{"watch-changes":true,"ignored-files":["tmp"]},"hg":{},"mercurial":{},"bzr":{}},"repos":{"git":{"vcs-config":{"REF":"main"}},"svn":{"vcs":"subversion","vcs-config":{"username":"user"}},"local":{"vcs":"local","vcs-config":{"ignored-files":[]}}}}`},
		{name: "unknown driver", data: `{"vcs-config":{"gti":{"ref":"secret"}},"repos":{"test":{"vcs":"gti","vcs-config":{"ref":"secret"}}}}`, want: []Issue{
			{Path: "/repos/test/vcs", Code: IssueCodeUnknownVCS, Message: "unknown VCS driver; settings were not checked"},
			{Path: "/vcs-config/gti", Code: IssueCodeUnknownVCS, Message: "unknown VCS driver; settings were not checked"},
		}},
		{name: "raw paths and no inherited duplicates", data: `{"VCS-CONFIG":{"git":{"detect-refs":true}},"REPOS":{"a/b~c":{"VCS-CONFIG":{"branch":"secret"}},"other":{}}}`, want: []Issue{
			{Path: "/REPOS/a~1b~0c/VCS-CONFIG/branch", Code: IssueCodeUnknownField, Message: "unknown field; ignored"},
			{Path: "/VCS-CONFIG/git/detect-refs", Code: IssueCodeUnknownField, Message: "unknown field; ignored"},
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var cfg Config
			if err := json.Unmarshal([]byte(tt.data), &cfg); err != nil {
				t.Fatal(err)
			}
			got, err := configIssues([]byte(tt.data), &cfg)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("issues = %+v, want %+v", got, tt.want)
			}
		})
	}
	for _, driver := range []string{"git", "svn", "subversion", "local", "hg", "mercurial", "bzr"} {
		t.Run(driver, func(t *testing.T) {
			data, err := json.Marshal(map[string]any{"repos": map[string]any{"test": map[string]any{"vcs": driver, "vcs-config": map[string]any{"typo": "secret"}}}})
			if err != nil {
				t.Fatal(err)
			}
			var cfg Config
			if err := json.Unmarshal(data, &cfg); err != nil {
				t.Fatal(err)
			}
			got, err := configIssues(data, &cfg)
			if err != nil {
				t.Fatal(err)
			}
			want := []Issue{{Path: "/repos/test/vcs-config/typo", Code: IssueCodeUnknownField, Message: "unknown field; ignored"}}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("issues = %+v, want %+v", got, want)
			}
		})
	}
}
