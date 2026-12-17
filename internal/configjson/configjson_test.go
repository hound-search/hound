package configjson

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDecode(t *testing.T) {
	for _, tt := range []struct {
		name, data     string
		warning, fatal bool
	}{
		{"valid", `{"value":42}`, false, false},
		{"unknown", `{"unknown":true,"value":42}`, true, false},
		{"trailing value", `{"value":42} {"unknown":true}`, false, false},
		{"trailing garbage", `{"value":42} invalid`, false, false},
		{"wrong type", `{"value":"42"}`, false, true},
		{"syntax", `{"value":`, false, true},
		{"empty", ``, false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var dst struct {
				Value int `json:"value"`
			}
			warning, err := Decode(strings.NewReader(tt.data), &dst)
			if (err != nil) != tt.fatal || (warning != nil) != tt.warning {
				t.Fatalf("warning = %v, error = %v", warning, err)
			}
			if !tt.fatal && dst.Value != 42 {
				t.Fatalf("value = %d, want 42", dst.Value)
			}
		})
	}
}

func TestUnmarshal(t *testing.T) {
	type repo struct {
		Interval int `json:"ms-between-poll"`
	}
	type config struct {
		Repos map[string]repo `json:"repos"`
	}
	for _, tt := range []struct {
		name, data     string
		warning, fatal bool
	}{
		{"valid", `{"repos":{"example":{"ms-between-poll":600000}}}`, false, false},
		{"unknown root", `{"typo":true,"repos":{"example":{"ms-between-poll":600000}}}`, true, false},
		{"unknown nested", `{"repos":{"example":{"typo":true,"ms-between-poll":600000}}}`, true, false},
		{"wrong type", `{"repos":{"example":{"ms-between-poll":"10m"}}}`, false, true},
		{"syntax", `{"repos":`, false, true},
		{"trailing value", `{} {}`, false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var dst config
			warning, err := Unmarshal([]byte(tt.data), &dst)
			if (err != nil) != tt.fatal || (warning != nil) != tt.warning {
				t.Fatalf("warning = %v, error = %v", warning, err)
			}
			if !tt.fatal && dst.Repos["example"].Interval != 600000 {
				t.Fatalf("known field was not decoded: %+v", dst)
			}
		})
	}
}

func TestOpaqueConfigNeedsSeparateValidation(t *testing.T) {
	var outer struct {
		VCS json.RawMessage `json:"vcs-config"`
	}
	warning, err := Unmarshal([]byte(`{"vcs-config":{"ref":"main","ms-between-poll":"10m"}}`), &outer)
	if err != nil || warning != nil {
		t.Fatalf("warning = %v, error = %v", warning, err)
	}
	var git struct {
		Ref string `json:"ref"`
	}
	warning, err = Unmarshal(outer.VCS, &git)
	if err != nil || warning == nil || git.Ref != "main" {
		t.Fatalf("warning = %v, error = %v, ref = %q", warning, err, git.Ref)
	}
}
