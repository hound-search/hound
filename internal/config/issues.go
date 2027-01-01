package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/hound-search/hound/internal/vcs"
)

// Issue describes a nonfatal config problem. Path is a JSON Pointer into the
// source document. Messages never include config values, which may be secret.
type Issue struct {
	Path    string
	Code    IssueCode
	Message string
}

type IssueCode string

func (c IssueCode) String() string {
	return string(c)
}

const (
	IssueCodeUnknownField IssueCode = "unknown-field"
	IssueCodeUnknownVCS   IssueCode = "unknown-vcs"
)

func configIssues(data []byte, cfg *Config) ([]Issue, error) {
	// MCP and metrics also accept booleans. Only their object forms need
	// schemas for unknown-field checks; scalar values are skipped below.
	type mcpObject MCP
	mcpSchema, err := jsonschema.For[mcpObject](nil)
	if err != nil {
		return nil, fmt.Errorf("config warning schema: %w", err)
	}
	type metricsObject Metrics
	metricsSchema, err := jsonschema.For[metricsObject](nil)
	if err != nil {
		return nil, fmt.Errorf("config warning schema: %w", err)
	}
	schema, err := jsonschema.For[Config](&jsonschema.ForOptions{
		TypeSchemas: map[reflect.Type]*jsonschema.Schema{
			reflect.TypeFor[MCP]():           mcpSchema,
			reflect.TypeFor[Metrics]():       metricsSchema,
			reflect.TypeFor[SecretMessage](): {},
			reflect.TypeFor[regexp.Regexp](): {Type: "string"},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("config warning schema: %w", err)
	}
	var document any
	if err := json.NewDecoder(bytes.NewReader(data)).Decode(&document); err != nil {
		return nil, err
	}
	var warnings []Issue
	collectUnknownFields(document, schema, "", &warnings)
	if err := collectVCSIssues(document, cfg, &warnings); err != nil {
		return nil, err
	}
	slices.SortFunc(warnings, func(a, b Issue) int { return strings.Compare(a.Path, b.Path) })
	return warnings, nil
}

// Walk independently rather than calling Validate, which can stop after the
// first failure. This intentionally checks only unknown fields: inferred
// required properties do not reflect the loader's defaults.
func collectUnknownFields(
	value any,
	schema *jsonschema.Schema,
	path string,
	warnings *[]Issue,
) {
	object, ok := value.(map[string]any)
	if !ok || schema == nil {
		return
	}

	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}

	slices.Sort(keys)

	for _, key := range keys {
		childPath := pointerChild(path, key)
		child, known := schema.Properties[key]
		if !known {
			// encoding/json accepts case-insensitive field names too.
			for name, candidate := range schema.Properties {
				if strings.EqualFold(name, key) {
					child, known = candidate, true
					break
				}
			}
		}
		if known {
			collectUnknownFields(object[key], child, childPath, warnings)
		} else if schema.AdditionalProperties != nil && schema.AdditionalProperties.Not != nil &&
			reflect.ValueOf(*schema.AdditionalProperties.Not).IsZero() {
			*warnings = append(*warnings, Issue{
				Path:    childPath,
				Code:    IssueCodeUnknownField,
				Message: "unknown field; ignored",
			})
		} else {
			collectUnknownFields(
				object[key],
				schema.AdditionalProperties,
				childPath,
				warnings)
		}
	}
}

func pointerChild(path, key string) string {
	return path + "/" + strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1")
}

func collectVCSIssues(document any, cfg *Config, issues *[]Issue) error {
	root, _ := document.(map[string]any)
	for key, value := range root {
		switch {
		case strings.EqualFold(key, "vcs-config"):
			settings, _ := value.(map[string]any)
			for name, settings := range settings {
				if err := checkVCSSettings(name, settings, pointerChild(pointerChild("", key), name), "", issues); err != nil {
					return err
				}
			}
		case strings.EqualFold(key, "repos"):
			repos, _ := value.(map[string]any)
			for name, value := range repos {
				repo := cfg.Repos[name]
				if repo == nil {
					continue
				}
				driver := repo.Vcs
				if driver == "" {
					driver = defaultVcs
				}
				path := pointerChild(pointerChild("", key), name)
				fields, _ := value.(map[string]any)
				var settings any
				settingsPath := pointerChild(path, "vcs-config")
				driverPath := pointerChild(path, "vcs")
				for field, value := range fields {
					if strings.EqualFold(field, "vcs-config") {
						settings, settingsPath = value, pointerChild(path, field)
					}
					if strings.EqualFold(field, "vcs") {
						driverPath = pointerChild(path, field)
					}
				}
				if err := checkVCSSettings(driver, settings, settingsPath, driverPath, issues); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func checkVCSSettings(driver string, settings any, path, driverPath string, issues *[]Issue) error {
	schema, known, err := vcs.ConfigSchema(driver)
	if err != nil {
		return fmt.Errorf("VCS config warning schema: %w", err)
	}
	if !known {
		if driverPath != "" {
			path = driverPath
		}
		*issues = append(*issues, Issue{Path: path, Code: IssueCodeUnknownVCS, Message: "unknown VCS driver; settings were not checked"})
		return nil
	}
	collectUnknownFields(settings, schema, path, issues)
	return nil
}
