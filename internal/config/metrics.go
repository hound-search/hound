package config

import (
	"encoding/json"

	"github.com/kellegous/poop"
)

const defaultMetricsPath = "/metrics"

type Metrics struct {
	Enabled *bool  `json:"enabled"`
	Path    string `json:"path"`
}

func (m *Metrics) UnmarshalJSON(b []byte) error {
	type raw Metrics
	var enabled bool
	if err := json.Unmarshal(b, &enabled); err == nil {
		*m = Metrics{Enabled: &enabled}
		return nil
	}
	if err := json.Unmarshal(b, (*raw)(m)); err != nil {
		return poop.Chain(err)
	}
	return nil
}

func (m *Metrics) IsEnabled() bool {
	return m != nil && optionToBool(m.Enabled, true)
}

func (m *Metrics) validate() error {
	if m == nil {
		return nil
	}

	if m.Path == "" {
		m.Path = defaultMetricsPath
	}

	if !validEndpointPath(m.Path) {
		return poop.Newf("metrics path %q must be a valid absolute URL path", m.Path)
	}
	return nil
}
