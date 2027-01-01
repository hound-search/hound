package config

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

const defaultMCPPath = "/mcp"

type MCP struct {
	Enabled *bool  `json:"enabled"`
	Path    string `json:"path"`
}

func (m *MCP) UnmarshalJSON(b []byte) error {
	type raw MCP
	var v bool
	if err := json.Unmarshal(b, &v); err == nil {
		m.Enabled = &v
		return nil
	}
	return json.Unmarshal(b, (*raw)(m))
}

func (m *MCP) IsEnabled() bool {
	if m == nil {
		return false
	} else if e := m.Enabled; e != nil {
		return *e
	}
	return true
}

func (m *MCP) validate() error {
	if m == nil {
		return nil
	}

	if m.Path == "" {
		m.Path = defaultMCPPath
	}

	if !validEndpointPath(m.Path) {
		return fmt.Errorf("mcp path %q must be a valid absolute URL path", m.Path)
	}

	return nil
}

func validEndpointPath(path string) bool {
	u, err := url.ParseRequestURI(path)
	return err == nil && strings.HasPrefix(path, "/") &&
		!strings.ContainsAny(path, "?#") && !u.IsAbs() && u.Host == "" &&
		u.EscapedPath() == path
}
