package api

import (
	"sort"
	"testing"

	"github.com/hound-search/hound/internal/config"
	"github.com/hound-search/hound/internal/searcher"
)

func repoIndex() map[string]*searcher.Searcher {
	repos := map[string]string{
		"project/repo1":                        "https://gitlab.com/project/repo1.git",
		"project/subproject/repo2":             "https://gitlab.com/project/subproject/repo2.git",
		"project/subproject/repo3":             "https://gitlab.com/project/subproject/repo3.git",
		"project/subproject/subproject2/repo4": "https://gitlab.com/project/subproject/subproject2/repo4.git",
		"project/subproject/subproject2/repo5": "https://gitlab.com/project/subproject/subproject2/repo5.git",
		"other/subproject/repo6":               "https://gitlab.com/other/subproject/repo6.git",
	}
	idx := make(map[string]*searcher.Searcher, len(repos))
	for name, url := range repos {
		idx[name] = &searcher.Searcher{Repo: &config.Repo{Url: url}}
	}
	return idx
}

func assertRepos(t *testing.T, got, want []string) {
	t.Helper()
	gotCopy := append([]string(nil), got...)
	wantCopy := append([]string(nil), want...)
	sort.Strings(gotCopy)
	sort.Strings(wantCopy)
	if len(gotCopy) != len(wantCopy) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range gotCopy {
		if gotCopy[i] != wantCopy[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestParseAsRepoList(t *testing.T) {
	idx := repoIndex()
	all := []string{
		"project/repo1",
		"project/subproject/repo2",
		"project/subproject/repo3",
		"project/subproject/subproject2/repo4",
		"project/subproject/subproject2/repo5",
		"other/subproject/repo6",
	}

	tests := map[string]struct {
		filter string
		want   []string
	}{
		"all repos":       {"*", all},
		"exact name":      {"project/repo1", []string{"project/repo1"}},
		"comma separated": {"project/repo1, project/subproject/repo2", []string{"project/repo1", "project/subproject/repo2"}},
		"subgroup":        {"project/subproject/*", []string{"project/subproject/repo2", "project/subproject/repo3", "project/subproject/subproject2/repo4", "project/subproject/subproject2/repo5"}},
		"nested subgroup": {"project/subproject/subproject2/*", []string{"project/subproject/subproject2/repo4", "project/subproject/subproject2/repo5"}},
		"wildcard by url": {"https://gitlab.com/project/subproject/*", []string{"project/subproject/repo2", "project/subproject/repo3", "project/subproject/subproject2/repo4", "project/subproject/subproject2/repo5"}},
		"mixed patterns":  {"project/repo1,other/subproject/*", []string{"project/repo1", "other/subproject/repo6"}},
		"dedupe":          {"project/subproject/*,project/subproject/repo2", []string{"project/subproject/repo2", "project/subproject/repo3", "project/subproject/subproject2/repo4", "project/subproject/subproject2/repo5"}},
		"unknown repos":   {"missing,project/nope/*", nil},
		"empty":           {"", nil},
		"middle wildcard": {"*/subproject2/*", []string{"project/subproject/subproject2/repo4", "project/subproject/subproject2/repo5"}},
	}

	for name, td := range tests {
		t.Run(name, func(t *testing.T) {
			assertRepos(t, parseAsRepoList(td.filter, idx), td.want)
		})
	}
}

var parseAsIntAndUintTests = map[string]struct {
	numResults string
	min        int
	max        int
	def        int
	expected   int
}{
	"parse error test case":      {"not a parsable integer", 101, 1000, 5000, 5000},
	"less than min test case":    {"100", 101, 1000, 5000, 101},
	"greater than max test case": {"1001", 101, 1000, 5000, 1000},
	"within limits test case":    {"100", 0, 100, 5000, 100},
}

func TestParseAsIntAndUint(t *testing.T) {
	for name, td := range parseAsIntAndUintTests {
		t.Run(name, func(t *testing.T) {
			if got, expected :=
				parseAsUintValue(td.numResults, uint(td.min), uint(td.max), uint(td.def)), uint(td.expected); got != expected {
				t.Fatalf("parseAsUintValue - %s: returned %d; expected %d", name, got, expected)
			}

			if got, expected :=
				parseAsIntValue(td.numResults, td.min, td.max, td.def), td.expected; got != expected {
				t.Fatalf("parseAsIntValue - %s: returned %d; expected %d", name, got, expected)
			}
		})
	}
}
