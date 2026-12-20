package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestAddToolSchemaErrors(t *testing.T) {
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	tests := []struct {
		name string
		err  error
	}{
		{"input", addTool(srv, &mcp.Tool{Name: "bad_input"},
			func(context.Context, *mcp.CallToolRequest, struct{ Value chan int }) (*mcp.CallToolResult, ListFilesResult, error) {
				return nil, ListFilesResult{}, nil
			})},
		{"output", addTool(srv, &mcp.Tool{Name: "bad_output"},
			func(context.Context, *mcp.CallToolRequest, ListFilesArgs) (*mcp.CallToolResult, chan int, error) {
				return nil, nil, nil
			})},
		{"input", addTool(srv, &mcp.Tool{Name: "bad_input"},
			func(context.Context, *mcp.CallToolRequest, string) (*mcp.CallToolResult, ListFilesResult, error) {
				return nil, ListFilesResult{}, nil
			})},
	}
	for _, tc := range tests {
		if tc.err == nil || !strings.Contains(tc.err.Error(), `tool "bad_`+tc.name+`" `+tc.name+` schema:`) {
			t.Errorf("%s: expected contextual schema error, got %v", tc.name, tc.err)
		}
	}
}

func TestToolSchemasUseSingleTypes(t *testing.T) {
	f := setup(t)
	tools, err := f.sess.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var check func(any, string)
	check = func(value any, path string) {
		switch v := value.(type) {
		case map[string]any:
			if _, ok := v["type"].([]any); ok {
				t.Errorf("%s.type is an array", path)
			}
			for key, child := range v {
				check(child, path+"."+key)
			}
		case []any:
			for i, child := range v {
				check(child, fmt.Sprintf("%s[%d]", path, i))
			}
		}
	}
	for _, tool := range tools.Tools {
		for name, schema := range map[string]any{"inputSchema": tool.InputSchema, "outputSchema": tool.OutputSchema} {
			raw, err := json.Marshal(schema)
			if err != nil {
				t.Fatal(err)
			}
			var value any
			if err := json.Unmarshal(raw, &value); err != nil {
				t.Fatal(err)
			}
			check(value, tool.Name+"."+name)
		}
	}
}

func TestListFilesSchemaPreservesContract(t *testing.T) {
	schema, err := toolSchema[ListFilesResult]()
	if err != nil {
		t.Fatal(err)
	}
	files := schema.Properties["files"]
	if len(files.AnyOf) != 2 || files.AnyOf[0].Type != "null" || files.AnyOf[1].Type != "array" {
		t.Fatalf("files schema has unexpected branches: %+v", files)
	}
	if files.Description != "repo-relative paths, sorted" || files.Items == nil || files.Items.Type != "string" {
		t.Fatalf("files schema lost metadata or item constraint: %+v", files)
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		value string
		valid bool
	}{
		{"null", `{"repo":"demo","rev":"abc","total":0,"files":null}`, true},
		{"empty", `{"repo":"demo","rev":"abc","total":0,"files":[]}`, true},
		{"paths", `{"repo":"demo","rev":"abc","total":1,"files":["main.go"]}`, true},
		{"missing", `{"repo":"demo","rev":"abc","total":0}`, false},
		{"wrong item", `{"repo":"demo","rev":"abc","total":1,"files":[42]}`, false},
		{"wrong type", `{"repo":"demo","rev":"abc","total":0,"files":"main.go"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var value any
			if err := json.Unmarshal([]byte(tc.value), &value); err != nil {
				t.Fatal(err)
			}
			if err := resolved.Validate(value); (err == nil) != tc.valid {
				t.Fatalf("Validate = %v, want valid=%v", err, tc.valid)
			}
		})
	}
}

func TestNormalizeTypesPreservesAnyOf(t *testing.T) {
	schema := &jsonschema.Schema{
		Types: []string{"null", "string"},
		AnyOf: []*jsonschema.Schema{{Type: "string", Pattern: "^ok$"}},
	}
	normalizeSchemaTypes(schema)
	resolved, err := schema.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := resolved.Validate("ok"); err != nil {
		t.Fatal(err)
	}
	for _, value := range []any{nil, "bad", 42} {
		if err := resolved.Validate(value); err == nil {
			t.Errorf("unexpectedly accepted %v", value)
		}
	}
}
