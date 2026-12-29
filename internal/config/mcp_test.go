package config

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestMCPUnmarshalJSON(t *testing.T) {
	for _, tt := range []struct {
		name    string
		input   string
		want    *MCP
		wantErr bool
	}{
		{name: "true", input: `true`, want: &MCP{Enabled: new(true)}},
		{name: "false", input: `false`, want: &MCP{Enabled: new(false)}},
		{name: "empty object", input: `{}`, want: &MCP{}},
		{name: "enabled", input: `{"enabled":true}`, want: &MCP{Enabled: new(true)}},
		{name: "disabled with path", input: `{"enabled":false,"path":"/custom"}`, want: &MCP{Enabled: new(false), Path: "/custom"}},
		{name: "path only", input: `{"path":"/custom"}`, want: &MCP{Path: "/custom"}},
		{name: "null enabled", input: `{"enabled":null}`, want: &MCP{}},
		{name: "null", input: `null`},
		{name: "string", input: `"true"`, wantErr: true},
		{name: "number", input: `1`, wantErr: true},
		{name: "array", input: `[]`, wantErr: true},
		{name: "invalid enabled", input: `{"enabled":"true"}`, wantErr: true},
		{name: "invalid path", input: `{"path":1}`, wantErr: true},
		{name: "malformed", input: `{`, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got *MCP
			err := json.Unmarshal([]byte(tt.input), &got)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Unmarshal() error = %v, want error = %v", err, tt.wantErr)
			}
			if !tt.wantErr && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Unmarshal() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestMCPIsEnabled(t *testing.T) {
	for _, tt := range []struct {
		name string
		m    *MCP
		want bool
	}{
		{"nil", nil, false},
		{"default", &MCP{}, true},
		{"enabled", &MCP{Enabled: new(true)}, true},
		{"disabled", &MCP{Enabled: new(false)}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.m.IsEnabled(); got != tt.want {
				t.Errorf("IsEnabled() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMCPValidate(t *testing.T) {
	if err := (*MCP)(nil).validate(); err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		path  string
		valid bool
	}{
		{"/", true},
		{"/mcp", true},
		{"/api/mcp/", true},
		{"/some%20path", true},
		{"", true},
		{"mcp", false},
		{"https://example.com/mcp", false},
		{"/mcp?query=value", false},
		{"/mcp?", false},
		{"/mcp#fragment", false},
		{"/mcp#", false},
		{"/some path", false},
		{"/bad%escape", false},
		{"/mcp\n", false},
	} {
		t.Run(tt.path, func(t *testing.T) {
			m := &MCP{Path: tt.path}
			err := m.validate()
			if (err == nil) != tt.valid {
				t.Errorf("validate() = %v, want valid = %v", err, tt.valid)
			}
			if tt.path == "" && m.Path != defaultMCPPath {
				t.Errorf("Path = %q, want %q", m.Path, defaultMCPPath)
			}
		})
	}
}
