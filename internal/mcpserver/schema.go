package mcpserver

import (
	"fmt"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// addTool retains the SDK's inferred contracts while avoiding type arrays,
// which some clients cannot translate to their provider's schema dialect.
// For example, ListFilesResult.Files is inferred as:
//
//	{"type":["null","array"],"items":{"type":"string"}}
//
// We expose the equivalent schema:
//
//	{"anyOf":[{"type":"null"},{"type":"array"}],"items":{"type":"string"}}
//
// This removes the MCP inspector's type-array portability warning without
// changing nullability or item constraints.
func addTool[In, Out any](srv *mcp.Server, tool *mcp.Tool, handler mcp.ToolHandlerFor[In, Out]) error {
	input, err := toolSchema[In]()
	if err != nil {
		return fmt.Errorf("tool %q input schema: %w", tool.Name, err)
	}
	if input.Type != "object" {
		return fmt.Errorf("tool %q input schema: must have type object", tool.Name)
	}
	output, err := toolSchema[Out]()
	if err != nil {
		return fmt.Errorf("tool %q output schema: %w", tool.Name, err)
	}
	tool.InputSchema = input
	tool.OutputSchema = output
	mcp.AddTool(srv, tool, handler)
	return nil
}

func toolSchema[T any]() (*jsonschema.Schema, error) {
	schema, err := jsonschema.For[T](nil)
	if err != nil {
		return nil, fmt.Errorf("inferring schema: %w", err)
	}
	normalizeSchemaTypes(schema)
	if _, err := schema.Resolve(&jsonschema.ResolveOptions{ValidateDefaults: true}); err != nil {
		return nil, fmt.Errorf("resolving schema: %w", err)
	}
	return schema, nil
}

func normalizeSchemaTypes(s *jsonschema.Schema) {
	if s == nil {
		return
	}
	for _, children := range []map[string]*jsonschema.Schema{
		s.Defs, s.Definitions, s.Properties, s.PatternProperties,
		s.DependencySchemas, s.DependentSchemas,
	} {
		for _, child := range children {
			normalizeSchemaTypes(child)
		}
	}
	for _, children := range [][]*jsonschema.Schema{
		s.AllOf, s.AnyOf, s.OneOf, s.PrefixItems, s.ItemsArray,
	} {
		for _, child := range children {
			normalizeSchemaTypes(child)
		}
	}
	for _, child := range []*jsonschema.Schema{
		s.Items, s.AdditionalItems, s.Contains, s.UnevaluatedItems,
		s.AdditionalProperties, s.PropertyNames, s.UnevaluatedProperties,
		s.Not, s.If, s.Then, s.Else, s.ContentSchema,
	} {
		normalizeSchemaTypes(child)
	}
	if s.Types == nil {
		return
	}
	branches := make([]*jsonschema.Schema, 0, len(s.Types))
	for _, typ := range s.Types {
		branches = append(branches, &jsonschema.Schema{Type: typ})
	}
	s.Types = nil
	// Keep all other constraints in place. An existing anyOf must remain
	// conjunctive with the type constraint rather than being overwritten.
	if s.AnyOf != nil {
		s.AllOf = append(s.AllOf, &jsonschema.Schema{AnyOf: branches})
	} else {
		s.AnyOf = branches
	}
}
