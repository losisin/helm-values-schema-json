package pkg

import (
	"encoding/json/v2"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/losisin/helm-values-schema-json/v2/internal/testutil"
	"github.com/losisin/helm-values-schema-json/v2/internal/yamlutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func TestSchemaKindString(t *testing.T) {
	tests := []struct {
		name string
		kind SchemaKind
		want string
	}{
		{name: "zero", kind: SchemaKind(0), want: "object"},
		{name: "object", kind: SchemaKindObject, want: "object"},
		{name: "true", kind: SchemaKindTrue, want: "true"},
		{name: "false", kind: SchemaKindFalse, want: "false"},
		{name: "undefined", kind: SchemaKind(123), want: "SchemaKind(123)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.Equal(t, tt.want, tt.kind.String(), "SchemaKind.String()")
			testutil.Equal(t, tt.want, tt.kind.GoString(), "SchemaKind.GoString()")
		})
	}
}

func TestSchemaKindIsBool(t *testing.T) {
	tests := []struct {
		name string
		kind SchemaKind
		want bool
	}{
		{name: "zero", kind: SchemaKind(0), want: false},
		{name: "object", kind: SchemaKindObject, want: false},
		{name: "true", kind: SchemaKindTrue, want: true},
		{name: "false", kind: SchemaKindFalse, want: true},
		{name: "undefined", kind: SchemaKind(123), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.Equal(t, tt.want, tt.kind.IsBool())
		})
	}
}

func TestSchemaBool(t *testing.T) {
	tests := []struct {
		name  string
		value bool
	}{
		{name: "true", value: true},
		{name: "false", value: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			schema1 := SchemaBool(tt.value)
			testutil.Equal(t, true, schema1.Kind().IsBool(), "Schema.Kind().IsBool()")

			schema2 := SchemaBool(tt.value)
			// Must not be the same pointer.
			// We want each call to return a newly allocated instance so
			// we don't get weird bugs where the "SchemaTrue" value is modified.
			assert.NotSame(t, schema1, schema2)
		})
	}
}

func TestSchemaIsZero(t *testing.T) {
	var (
		exampleUint64      = uint64(1)
		exampleFloat64     = float64(1)
		exampleString      = "foo"
		exampleBool        = true
		exampleSchema      = &Schema{ID: exampleString}
		exampleMap         = map[string]*Schema{exampleString: exampleSchema}
		exampleSchemaSlice = []*Schema{exampleSchema}
		exampleAnySlice    = []any{exampleString}
	)
	tests := []struct {
		name   string
		schema *Schema
		want   bool
	}{
		{name: "nil", schema: nil, want: true},
		{name: "empty", schema: &Schema{}, want: true},
		{name: "SkipProperties", schema: &Schema{SkipProperties: true}, want: true},
		{name: "MergeProperties", schema: &Schema{MergeProperties: true}, want: true},
		{name: "Hidden", schema: &Schema{Hidden: true}, want: true},
		{name: "RequiredByParent", schema: &Schema{RequiredByParent: true}, want: true},

		{name: "Kind", schema: &Schema{kind: SchemaKindTrue}},
		{name: "Schema", schema: &Schema{Schema: exampleString}},
		{name: "ID", schema: &Schema{ID: exampleString}},
		{name: "Vocabulary", schema: &Schema{Vocabulary: map[string]bool{exampleString: exampleBool}}},
		{name: "Anchor", schema: &Schema{Anchor: exampleString}},
		{name: "DynamicAnchor", schema: &Schema{DynamicAnchor: exampleString}},
		{name: "RecursiveAnchor", schema: &Schema{RecursiveAnchor: exampleString}},
		{name: "Title", schema: &Schema{Title: exampleString}},
		{name: "Description", schema: &Schema{Description: exampleString}},
		{name: "MarkdownDescription", schema: &Schema{MarkdownDescription: exampleString}},
		{name: "Comment", schema: &Schema{Comment: exampleString}},
		{name: "Examples", schema: &Schema{Examples: exampleAnySlice}},
		{name: "Deprecated", schema: &Schema{Deprecated: exampleBool}},
		{name: "DeprecationMessage", schema: &Schema{DeprecationMessage: exampleString}},
		{name: "ReadOnly", schema: &Schema{ReadOnly: exampleBool}},
		{name: "WriteOnly", schema: &Schema{WriteOnly: exampleBool}},
		{name: "Default", schema: &Schema{Default: exampleString}},
		{name: "Ref", schema: &Schema{Ref: exampleString}},
		{name: "DynamicRef", schema: &Schema{DynamicRef: exampleString}},
		{name: "RecursiveRef", schema: &Schema{RecursiveRef: exampleString}},
		{name: "Type", schema: &Schema{Type: exampleString}},
		{name: "Const", schema: &Schema{Const: exampleString}},
		{name: "Enum", schema: &Schema{Enum: exampleAnySlice}},
		{name: "AllOf", schema: &Schema{AllOf: exampleSchemaSlice}},
		{name: "AnyOf", schema: &Schema{AnyOf: exampleSchemaSlice}},
		{name: "OneOf", schema: &Schema{OneOf: exampleSchemaSlice}},
		{name: "Not", schema: &Schema{Not: &Schema{ID: exampleString}}},
		{name: "If", schema: &Schema{If: exampleSchema}},
		{name: "Then", schema: &Schema{Then: exampleSchema}},
		{name: "Else", schema: &Schema{Else: exampleSchema}},
		{name: "ExclusiveMaximum", schema: &Schema{ExclusiveMaximum: &exampleFloat64}},
		{name: "Maximum", schema: &Schema{Maximum: &exampleFloat64}},
		{name: "ExclusiveMinimum", schema: &Schema{ExclusiveMinimum: &exampleFloat64}},
		{name: "Minimum", schema: &Schema{Minimum: &exampleFloat64}},
		{name: "MultipleOf", schema: &Schema{MultipleOf: &exampleFloat64}},
		{name: "Pattern", schema: &Schema{Pattern: exampleString}},
		{name: "Format", schema: &Schema{Format: exampleString}},
		{name: "MaxLength", schema: &Schema{MaxLength: &exampleUint64}},
		{name: "MinLength", schema: &Schema{MinLength: &exampleUint64}},
		{name: "ContentEncoding", schema: &Schema{ContentEncoding: exampleString}},
		{name: "ContentMediaType", schema: &Schema{ContentMediaType: exampleString}},
		{name: "ContentSchema", schema: &Schema{ContentSchema: exampleSchema}},
		{name: "MaxItems", schema: &Schema{MaxItems: &exampleUint64}},
		{name: "MinItems", schema: &Schema{MinItems: &exampleUint64}},
		{name: "UniqueItems", schema: &Schema{UniqueItems: exampleBool}},
		{name: "MaxContains", schema: &Schema{MaxContains: &exampleUint64}},
		{name: "MinContains", schema: &Schema{MinContains: &exampleUint64}},
		{name: "Contains", schema: &Schema{Contains: exampleSchema}},
		{name: "PrefixItems", schema: &Schema{PrefixItems: exampleSchemaSlice}},
		{name: "Items", schema: &Schema{Items: &Schema{ID: exampleString}}},
		{name: "AdditionalItems", schema: &Schema{AdditionalItems: &Schema{ID: exampleString}}},
		{name: "Required", schema: &Schema{Required: []string{exampleString}}},
		{name: "MaxProperties", schema: &Schema{MaxProperties: &exampleUint64}},
		{name: "MinProperties", schema: &Schema{MinProperties: &exampleUint64}},
		{name: "UnevaluatedItems", schema: &Schema{UnevaluatedItems: exampleSchema}},
		{name: "Properties", schema: &Schema{Properties: exampleMap}},
		{name: "PatternProperties", schema: &Schema{PatternProperties: exampleMap}},
		{name: "AdditionalProperties", schema: &Schema{AdditionalProperties: exampleSchema}},
		{name: "UnevaluatedProperties", schema: &Schema{UnevaluatedProperties: exampleSchema}},
		{name: "DependentRequired", schema: &Schema{DependentRequired: map[string][]string{exampleString: {exampleString}}}},
		{name: "Dependencies", schema: &Schema{Dependencies: exampleAnySlice}},
		{name: "DependentSchemas", schema: &Schema{DependentSchemas: exampleMap}},
		{name: "Defs", schema: &Schema{Defs: exampleMap}},
		{name: "Definitions", schema: &Schema{Definitions: exampleMap}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.schema.IsZero()
			if got != tt.want {
				t.Errorf("wrong result\nwant: %t\ngot:  %t", tt.want, got)
			}
		})
	}
}

func TestSchemaJSONUnmarshal(t *testing.T) {
	tests := []struct {
		name     string
		json     string
		want     *Schema
		wantKind SchemaKind
	}{
		{
			name:     "null",
			json:     `null`,
			want:     nil,
			wantKind: SchemaKindObject,
		},
		{
			name:     "true",
			json:     `true`,
			want:     SchemaTrue(),
			wantKind: SchemaKindTrue,
		},
		{
			name:     "false",
			json:     `false`,
			want:     SchemaFalse(),
			wantKind: SchemaKindFalse,
		},
		{
			name: "object",
			json: `{"$id": "hello there"}`,
			want: &Schema{
				kind: SchemaKindObject,
				ID:   "hello there",
			},
			wantKind: SchemaKindObject,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var result struct {
				Schema *Schema `json:"schema"`
			}
			err := json.Unmarshal([]byte(`{"schema":`+tt.json+`}`), &result)
			require.NoError(t, err)
			testutil.Equal(t, tt.want, result.Schema)
			testutil.Equal(t, tt.wantKind, result.Schema.Kind())
		})
	}
}

func TestSchemaJSONMarshal(t *testing.T) {
	tests := []struct {
		name   string
		schema *Schema
		want   string
	}{
		{
			name:   "null",
			schema: nil,
			want:   `{"schema": null}`,
		},
		{
			name:   "true",
			schema: SchemaTrue(),
			want:   `{"schema": true}`,
		},
		{
			name:   "false",
			schema: SchemaFalse(),
			want:   `{"schema": false}`,
		},
		{
			name: "object",
			schema: &Schema{
				kind: SchemaKindObject,
				ID:   "hello there",
			},
			want: `{"schema": {"$id": "hello there"}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			obj := struct {
				Schema *Schema `json:"schema"`
			}{
				Schema: tt.schema,
			}
			b, err := json.Marshal(obj)
			require.NoError(t, err)
			assert.JSONEq(t, tt.want, string(b))
		})
	}
}

func TestSchemaYAMLUnmarshal(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want *Schema
	}{
		{
			name: "null",
			yaml: ` null `,
			want: nil,
		},
		{
			name: "true",
			yaml: ` true `,
			want: SchemaTrue(),
		},
		{
			name: "false",
			yaml: ` false `,
			want: SchemaFalse(),
		},
		{
			name: "object",
			yaml: `{"$id": "hello there"}`,
			want: &Schema{
				kind: SchemaKindObject,
				ID:   "hello there",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var result struct {
				Schema *Schema `yaml:"schema"`
			}
			err := yaml.Unmarshal([]byte(`{"schema":`+tt.yaml+`}`), &result)
			require.NoError(t, err)
			testutil.Equal(t, tt.want, result.Schema)
		})
	}
}

func TestSchemaYAMLUnmarshal_error(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{
			name:    "bool",
			yaml:    `!!bool not a bool`,
			wantErr: "cannot decode !!str `not a bool` as a !!bool",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var result struct {
				Schema *Schema `yaml:"schema"`
			}
			err := yaml.Unmarshal([]byte(`{"schema":`+tt.yaml+`}`), &result)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestSchemaYAMLMarshal(t *testing.T) {
	tests := []struct {
		name   string
		schema *Schema
		want   string
	}{
		{
			name:   "null",
			schema: nil,
			want:   `schema: null`,
		},
		{
			name:   "true",
			schema: SchemaTrue(),
			want:   `schema: true`,
		},
		{
			name:   "false",
			schema: SchemaFalse(),
			want:   `schema: false`,
		},
		{
			name: "object",
			schema: &Schema{
				kind: SchemaKindObject,
				ID:   "hello there",
			},
			want: `schema: {"$id": "hello there"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			obj := struct {
				Schema *Schema `yaml:"schema"`
			}{
				Schema: tt.schema,
			}
			b, err := yaml.Marshal(obj)
			require.NoError(t, err)
			assert.YAMLEq(t, tt.want, string(b))
		})
	}
}

func TestSchemaSetKind(t *testing.T) {
	tests := []struct {
		name   string
		kind   SchemaKind
		schema *Schema
		want   *Schema
	}{
		{
			name:   "set true resets other fields",
			kind:   SchemaKindTrue,
			schema: &Schema{kind: SchemaKindTrue, ID: "foobar"},
			want:   &Schema{kind: SchemaKindTrue},
		},
		{
			name:   "set false resets other fields",
			kind:   SchemaKindFalse,
			schema: &Schema{kind: SchemaKindFalse, ID: "foobar"},
			want:   &Schema{kind: SchemaKindFalse},
		},
		{
			name:   "set object keeps other fields",
			kind:   SchemaKindObject,
			schema: &Schema{kind: SchemaKindTrue, ID: "foobar"},
			want:   &Schema{kind: SchemaKindObject, ID: "foobar"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.schema.SetKind(tt.kind)
			testutil.Equal(t, tt.schema, tt.want)
		})
	}
}

func TestSchemaSetKind_panics(t *testing.T) {
	tests := []struct {
		name    string
		kind    SchemaKind
		schema  *Schema
		wantErr string
	}{
		{
			name:    "set nil",
			kind:    SchemaKindObject,
			schema:  nil,
			wantErr: "Schema.SetKind(object): method receiver must not be nil",
		},
		{
			name:    "set invalid kind",
			kind:    SchemaKind(123),
			schema:  &Schema{},
			wantErr: "Schema.SetKind(SchemaKind(123)): unexpected kind",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.PanicsWithError(t, tt.wantErr, func() { tt.schema.SetKind(tt.kind) })
		})
	}
}

func TestGetScalarType(t *testing.T) {
	tests := []struct {
		name     string
		value    string
		expected string
	}{
		{
			name:     "Boolean true",
			value:    "true",
			expected: "boolean",
		},
		{
			name:     "Boolean false",
			value:    "false",
			expected: "boolean",
		},
		{
			name:     "Integer zero",
			value:    "0",
			expected: "integer",
		},
		{
			name:     "Positive integer",
			value:    "123",
			expected: "integer",
		},
		{
			name:     "Negative integer",
			value:    "-123",
			expected: "integer",
		},
		{
			name:     "Float",
			value:    "123.456",
			expected: "number",
		},
		{
			name:     "Float with exponent",
			value:    "5e7",
			expected: "number",
		},
		{
			name:     "Non-empty string",
			value:    "test",
			expected: "string",
		},
		{
			name:     "Unknown tag",
			value:    "!!foo hello",
			expected: "string",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var doc yaml.Node
			if err := yaml.Unmarshal([]byte(tt.value), &doc); err != nil {
				t.Fatal(err)
			}
			require.Equal(t, yaml.DocumentNode, doc.Kind, "document node kind")
			require.Len(t, doc.Content, 1, "document content")
			node := doc.Content[0]
			require.Equal(t, yaml.ScalarNode, node.Kind, "scalar node kind")
			require.Equal(t, tt.expected, getScalarType(node.ShortTag()), "scalar node type")
		})
	}
}

func TestSchemaIsType(t *testing.T) {
	tests := []struct {
		name   string
		schema *Schema
		isType string
		want   bool
	}{
		{name: "empty", schema: &Schema{}, isType: "string", want: false},
		{name: "string equal", schema: &Schema{Type: "string"}, isType: "string", want: true},
		{name: "string not equal", schema: &Schema{Type: "integer"}, isType: "string", want: false},
		{name: "slice contains", schema: &Schema{Type: []any{"boolean", "string"}}, isType: "string", want: true},
		{name: "slice not contains", schema: &Schema{Type: []any{"boolean", "integer"}}, isType: "string", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.schema.IsType(tt.isType)
			testutil.Equalf(t, tt.want, got, "Type: %#v", tt.schema.Type)
		})
	}
}

func TestGetSchemaURL(t *testing.T) {
	tests := []struct {
		name        string
		draft       int
		expectedURL string
		expectedErr error
	}{
		{
			name:        "Draft 4",
			draft:       4,
			expectedURL: "http://json-schema.org/draft-04/schema#",
			expectedErr: nil,
		},
		{
			name:        "Draft 6",
			draft:       6,
			expectedURL: "http://json-schema.org/draft-06/schema#",
			expectedErr: nil,
		},
		{
			name:        "Draft 7",
			draft:       7,
			expectedURL: "http://json-schema.org/draft-07/schema#",
			expectedErr: nil,
		},
		{
			name:        "Draft 2019",
			draft:       2019,
			expectedURL: "https://json-schema.org/draft/2019-09/schema",
			expectedErr: nil,
		},
		{
			name:        "Draft 2020",
			draft:       2020,
			expectedURL: "https://json-schema.org/draft/2020-12/schema",
			expectedErr: nil,
		},
		{
			name:        "Invalid Draft",
			draft:       5,
			expectedURL: "",
			expectedErr: errors.New("invalid draft version. Please use one of: 4, 6, 7, 2019, 2020"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url, err := getSchemaURL(tt.draft)
			if url != tt.expectedURL {
				t.Errorf("getSchemaURL(%d) got URL = %s, want %s", tt.draft, url, tt.expectedURL)
			}
			if (err != nil && tt.expectedErr == nil) || (err == nil && tt.expectedErr != nil) {
				t.Errorf("getSchemaURL(%d) got err = %v, want %v", tt.draft, err, tt.expectedErr)
			}
			if err != nil && tt.expectedErr != nil && err.Error() != tt.expectedErr.Error() {
				t.Errorf("getSchemaURL(%d) got err = %v, want %v", tt.draft, err, tt.expectedErr)
			}
		})
	}
}

func TestParseNode(t *testing.T) {
	tests := []struct {
		name                string
		keyNode             *yaml.Node
		valNode             *yaml.Node
		expectedType        string
		expectedProps       map[string]*Schema
		expectedItems       *Schema
		expectedReq         []string
		expectedReqByParent bool
	}{
		{
			name: "parse object node",
			valNode: yamlutil.Map(
				yamlutil.String("key"),
				yamlutil.String("value"),
			),
			expectedType:  "object",
			expectedProps: map[string]*Schema{"key": {Type: "string"}},
			expectedReq:   nil,
		},
		{
			name: "parse array node",
			valNode: yamlutil.Seq(
				yamlutil.String("value"),
			),
			expectedType:  "array",
			expectedItems: &Schema{Type: "string"},
		},
		{
			name:         "parse scalar node",
			valNode:      yamlutil.String("value"),
			expectedType: "string",
		},
		{
			name: "parse scalar null node",
			valNode: &yaml.Node{
				Kind:  yaml.ScalarNode,
				Tag:   "!!null",
				Value: "null",
			},
			expectedType: "null",
		},
		{
			name:         "parse scalar string null node",
			valNode:      yamlutil.String("null"),
			expectedType: "string",
		},
		{
			name: "parse object node with skipProperties:true",
			valNode: yamlutil.Map(
				yamlutil.String("key"),
				yamlutil.Apply(yamlutil.Map(
					yamlutil.String("nestedKey"),
					yamlutil.String("nestedValue"),
				), yamlutil.WithLineComment("# @schema skipProperties:true")),
			),
			expectedType:  "object",
			expectedProps: map[string]*Schema{"key": {Type: "object", Properties: nil, SkipProperties: true}},
			expectedReq:   nil,
		},
		{
			name: "merge child properties with mergeProperties:true",
			valNode: yamlutil.Map(
				yamlutil.String("key"),
				yamlutil.Apply(yamlutil.Map(
					yamlutil.String("config-A"),
					yamlutil.Map(
						yamlutil.String("foo"),
						yamlutil.Bool(true),
					),
					yamlutil.String("config-B"),
					yamlutil.Map(
						yamlutil.String("bar"),
						yamlutil.Int(123),
					),
				), yamlutil.WithLineComment("# @schema mergeProperties:true")),
			),
			expectedType: "object",
			expectedProps: map[string]*Schema{
				"key": {
					Type: "object",
					AdditionalProperties: &Schema{
						Type: "object",
						Properties: map[string]*Schema{
							"foo": {Type: "boolean"},
							"bar": {Type: "integer"},
						},
					},
					MergeProperties: true,
				},
			},
			expectedReq: nil,
		},
		{
			// The shorthand goes through processComment, which parseNode is
			// the only caller of, so these cases exercise the real path.
			name: "parse shorthand default from map value",
			valNode: yamlutil.Map(
				yamlutil.String("key"),
				yamlutil.Apply(yamlutil.Map(
					yamlutil.String("x"),
					yamlutil.Int(1),
				), yamlutil.WithLineComment("# @schema default")),
			),
			expectedType: "object",
			expectedProps: map[string]*Schema{"key": {
				Type:       "object",
				Properties: map[string]*Schema{"x": {Type: "integer"}},
				Default:    map[string]any{"x": 1},
			}},
			expectedReq: nil,
		},
		{
			name: "parse shorthand default from list value",
			valNode: yamlutil.Map(
				yamlutil.String("key"),
				yamlutil.Apply(yamlutil.Seq(
					yamlutil.String("a"),
					yamlutil.String("b"),
				), yamlutil.WithLineComment("# @schema default")),
			),
			expectedType: "object",
			expectedProps: map[string]*Schema{"key": {
				Type:    "array",
				Items:   &Schema{Type: "string"},
				Default: []any{"a", "b"},
			}},
			expectedReq: nil,
		},
		{
			name: "parse shorthand const and default from one comment",
			valNode: yamlutil.Map(
				yamlutil.String("key"),
				yamlutil.String("foo", yamlutil.WithLineComment("# @schema const; default")),
			),
			expectedType:  "object",
			expectedProps: map[string]*Schema{"key": {Type: "string", Const: "foo", Default: "foo"}},
			expectedReq:   nil,
		},
		{
			// A hidden property is left out of the schema, so it must be left
			// out of the derived default too.
			name: "parse shorthand default skips hidden property",
			valNode: yamlutil.Map(
				yamlutil.String("key"),
				yamlutil.Apply(yamlutil.Map(
					yamlutil.String("keep"),
					yamlutil.String("ok"),
					yamlutil.String("drop", yamlutil.WithLineComment("# @schema hidden")),
					yamlutil.String("secret-token"),
				), yamlutil.WithLineComment("# @schema default")),
			),
			expectedType: "object",
			expectedProps: map[string]*Schema{"key": {
				Type:       "object",
				Properties: map[string]*Schema{"keep": {Type: "string"}},
				Default:    map[string]any{"keep": "ok"},
			}},
			expectedReq: nil,
		},
		{
			// skipProperties drops the properties from the schema but leaves
			// the value alone, so the derived default still carries them.
			// Annotation order in the comment must not matter.
			name: "parse shorthand default keeps the value under skipProperties",
			valNode: yamlutil.Map(
				yamlutil.String("key"),
				yamlutil.Apply(yamlutil.Map(
					yamlutil.String("x"),
					yamlutil.Int(1),
				), yamlutil.WithLineComment("# @schema skipProperties; default")),
			),
			expectedType: "object",
			expectedProps: map[string]*Schema{"key": {
				Type:           "object",
				Properties:     nil,
				SkipProperties: true,
				Default:        map[string]any{"x": 1},
			}},
			expectedReq: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			schema, err := parseNode(NewPtr(), tt.keyNode, tt.valNode, false)
			require.NoError(t, err)
			testutil.Equal(t, tt.expectedType, schema.Type, "Schema.Type")
			testutil.Equal(t, tt.expectedProps, schema.Properties, "Schema.Properties")
			testutil.Equal(t, tt.expectedItems, schema.Items, "Schema.Items")
			testutil.Equal(t, tt.expectedReq, schema.Required, "Schema.Required")
			testutil.Equal(t, tt.expectedReqByParent, schema.RequiredByParent, "Schema.RequiredByParent")
		})
	}
}

func TestParseNode_Error(t *testing.T) {
	tests := []struct {
		name        string
		keyNode     *yaml.Node
		valNode     *yaml.Node
		useHelmDocs bool
		wantErr     string
	}{
		{
			name: "invalid comment",
			valNode: yamlutil.Map(
				yamlutil.String("key", yamlutil.WithHeadComment("# @schema hidden: foo")),
				yamlutil.String("value"),
			),
			useHelmDocs: true,
			wantErr:     "/key: parse @schema comments: hidden: invalid boolean",
		},
		{
			// "default:" with a colon but no value is the explicit long form
			// missing its value, not the shorthand, so it must still error.
			name: "shorthand default with colon and no value",
			valNode: yamlutil.Map(
				yamlutil.String("key"),
				yamlutil.String("value", yamlutil.WithLineComment("# @schema default:")),
			),
			wantErr: `/key: parse @schema comments: default: parse object "": missing value`,
		},
		{
			name: "shorthand const with colon and no value",
			valNode: yamlutil.Map(
				yamlutil.String("key"),
				yamlutil.String("value", yamlutil.WithLineComment("# @schema const:")),
			),
			wantErr: `/key: parse @schema comments: const: parse object "": missing value`,
		},
		{
			name: "helm-docs map",
			valNode: yamlutil.Map(
				yamlutil.String("key", yamlutil.WithHeadComment(
					"# -- Desc\n# @schema this should not be here",
				)),
				yamlutil.String("value"),
			),
			useHelmDocs: true,
			wantErr:     "/key: parse helm-docs comment",
		},
		{
			name: "helm-docs seq",
			valNode: yamlutil.Seq(
				yamlutil.Map(
					yamlutil.String("key", yamlutil.WithHeadComment(
						"# -- Desc\n# @schema this should not be here",
					)),
					yamlutil.String("value"),
				),
			),
			useHelmDocs: true,
			wantErr:     "/key: parse helm-docs comment",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseNode(NewPtr(), tt.keyNode, tt.valNode, tt.useHelmDocs)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestParseNode_YAMLAliases(t *testing.T) {
	tests := []struct {
		name          string
		yaml          string
		expectedProps map[string]*Schema
	}{
		{
			name: "scalar alias",
			yaml: `
num: &num 3
other: *num
`,
			expectedProps: map[string]*Schema{
				"num":   {Type: "integer"},
				"other": {Type: "integer"},
			},
		},
		{
			name: "mapping alias",
			yaml: `
defaults: &defaults
  replicas: 1
copy: *defaults
`,
			expectedProps: map[string]*Schema{
				"defaults": {Type: "object", Properties: map[string]*Schema{"replicas": {Type: "integer"}}},
				"copy":     {Type: "object", Properties: map[string]*Schema{"replicas": {Type: "integer"}}},
			},
		},
		{
			name: "alias uses own comment",
			yaml: `
name: &name foo
list:
  - *name # @schema type:[string, null]
`,
			expectedProps: map[string]*Schema{
				"name": {Type: "string"},
				"list": {Type: "array", Items: &Schema{Type: []any{"string", "null"}}},
			},
		},
		{
			name: "merge key",
			yaml: `
defaults: &defaults
  replicas: 1
  name: foo
app:
  <<: *defaults
  name: 123
  port: 80
`,
			expectedProps: map[string]*Schema{
				"defaults": {Type: "object", Properties: map[string]*Schema{
					"replicas": {Type: "integer"},
					"name":     {Type: "string"},
				}},
				"app": {Type: "object", Properties: map[string]*Schema{
					"replicas": {Type: "integer"},
					"name":     {Type: "integer"},
					"port":     {Type: "integer"},
				}},
			},
		},
		{
			name: "merge key with sequence",
			yaml: `
a: &a
  x: 1
b: &b
  x: foo
  y: true
app:
  <<: [*a, *b]
`,
			expectedProps: map[string]*Schema{
				"a": {Type: "object", Properties: map[string]*Schema{"x": {Type: "integer"}}},
				"b": {Type: "object", Properties: map[string]*Schema{
					"x": {Type: "string"},
					"y": {Type: "boolean"},
				}},
				"app": {Type: "object", Properties: map[string]*Schema{
					"x": {Type: "integer"},
					"y": {Type: "boolean"},
				}},
			},
		},
		{
			name: "alias to own parent is not expanded",
			yaml: `
app: &app
  settings:
    namespace:
      - *app # @schema type:[string]
`,
			expectedProps: map[string]*Schema{
				"app": {Type: "object", Properties: map[string]*Schema{
					"settings": {Type: "object", Properties: map[string]*Schema{
						"namespace": {Type: "array", Items: &Schema{Type: "string"}},
					}},
				}},
			},
		},
		{
			name: "merge key with alias to own parent is skipped",
			yaml: `
a: &a
  b:
    <<: *a
    c: 1
`,
			expectedProps: map[string]*Schema{
				"a": {Type: "object", Properties: map[string]*Schema{
					"b": {Type: "object", Properties: map[string]*Schema{"c": {Type: "integer"}}},
				}},
			},
		},
		{
			name: "merge key keeps annotations of overridden keys",
			yaml: `
base: &base
  replicas: 1 # @schema minimum: 0; description: from base
app:
  <<: *base
  replicas: 2 # @schema maximum: 3; description: from app
`,
			expectedProps: map[string]*Schema{
				"base": {Type: "object", Properties: map[string]*Schema{
					"replicas": {Type: "integer", Minimum: float64Ptr(0), Description: "from base"},
				}},
				"app": {Type: "object", Properties: map[string]*Schema{
					"replicas": {Type: "integer", Minimum: float64Ptr(0), Maximum: float64Ptr(3), Description: "from app"},
				}},
			},
		},
		{
			name: "merge key with sequence keeps annotations in precedence order",
			yaml: `
a: &a
  x: 1 # @schema description: from a
b: &b
  x: 2 # @schema description: from b; maximum: 5
app:
  <<: [*a, *b]
`,
			expectedProps: map[string]*Schema{
				"a": {Type: "object", Properties: map[string]*Schema{
					"x": {Type: "integer", Description: "from a"},
				}},
				"b": {Type: "object", Properties: map[string]*Schema{
					"x": {Type: "integer", Description: "from b", Maximum: float64Ptr(5)},
				}},
				"app": {Type: "object", Properties: map[string]*Schema{
					"x": {Type: "integer", Description: "from a", Maximum: float64Ptr(5)},
				}},
			},
		},
		{
			name: "merge key hidden is decided by the overriding key",
			yaml: `
base: &base
  x: 1 # @schema hidden: true
  y: 1
app:
  <<: *base
  x: 2
  y: 2 # @schema hidden: true
`,
			expectedProps: map[string]*Schema{
				"base": {Type: "object", Properties: map[string]*Schema{
					"y": {Type: "integer"},
				}},
				"app": {Type: "object", Properties: map[string]*Schema{
					"x": {Type: "integer"},
				}},
			},
		},
		{
			name: "quoted merge key is a normal key",
			yaml: `
app:
  "<<": foo
`,
			expectedProps: map[string]*Schema{
				"app": {Type: "object", Properties: map[string]*Schema{"<<": {Type: "string"}}},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var doc yaml.Node
			require.NoError(t, yaml.Unmarshal([]byte(tt.yaml), &doc))
			schema, err := parseNode(NewPtr(), nil, doc.Content[0], false)
			require.NoError(t, err)
			testutil.Equal(t, tt.expectedProps, schema.Properties, "Schema.Properties")
		})
	}
}

func TestParseNode_YAMLAliasesError(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{
			name: "merge key with scalar",
			yaml: `
a:
  <<: foo
`,
			wantErr: "/a: merge key \"<<\" must be a mapping or a sequence of mappings",
		},
		{
			name: "invalid annotation on overridden merged key",
			yaml: `
a:
  <<:
    x: 1 # @schema hidden: foo
  x: 2
`,
			wantErr: "/a/x: parse @schema comments: hidden: invalid boolean",
		},
		{
			name: "nested merge key with scalar",
			yaml: `
a:
  <<:
    <<: foo
`,
			wantErr: "/a: merge key \"<<\" must be a mapping or a sequence of mappings",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var doc yaml.Node
			require.NoError(t, yaml.Unmarshal([]byte(tt.yaml), &doc))
			_, err := parseNode(NewPtr(), nil, doc.Content[0], false)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestSchemaSubschemas_order(t *testing.T) {
	tests := []struct {
		name   string
		schema *Schema
	}{
		{
			name: "items",
			schema: &Schema{
				Items:      &Schema{ID: "a"},
				Properties: map[string]*Schema{"b": {ID: "b"}, "c": {ID: "c"}},
			},
		},
		{
			name: "unevaluatedItems",
			schema: &Schema{
				AllOf:            []*Schema{{ID: "a"}, {ID: "b"}},
				UnevaluatedItems: &Schema{ID: "c"},
			},
		},
		{
			name: "additionalItems",
			schema: &Schema{
				AllOf:           []*Schema{{ID: "a"}, {ID: "b"}},
				AdditionalItems: &Schema{ID: "c"},
			},
		},
		{
			name: "propertyNames",
			schema: &Schema{
				AllOf:         []*Schema{{ID: "a"}, {ID: "b"}},
				PropertyNames: &Schema{ID: "c"},
			},
		},
		{
			name: "properties",
			schema: &Schema{
				Properties: map[string]*Schema{"a": {ID: "a"}, "b": {ID: "b"}, "c": {ID: "c"}, "d": {ID: "d"}},
			},
		},
		{
			name: "additionalProperties",
			schema: &Schema{
				Properties:           map[string]*Schema{"a": {ID: "a"}, "b": {ID: "b"}},
				AdditionalProperties: &Schema{ID: "c"},
			},
		},
		{
			name: "unevaluatedProperties",
			schema: &Schema{
				Properties:            map[string]*Schema{"a": {ID: "a"}, "b": {ID: "b"}},
				UnevaluatedProperties: &Schema{ID: "c"},
			},
		},
		{
			name: "dependentSchemas",
			schema: &Schema{
				DependentSchemas: map[string]*Schema{"a": {ID: "a"}, "b": {ID: "b"}, "c": {ID: "c"}},
			},
		},
		{
			name: "patternProperties",
			schema: &Schema{
				PatternProperties: map[string]*Schema{"a": {ID: "a"}, "b": {ID: "b"}, "c": {ID: "c"}, "d": {ID: "d"}},
			},
		},
		{
			name: "defs",
			schema: &Schema{
				Defs: map[string]*Schema{"a": {ID: "a"}, "b": {ID: "b"}, "c": {ID: "c"}, "d": {ID: "d"}},
			},
		},
		{
			name: "definitions",
			schema: &Schema{
				Definitions: map[string]*Schema{"a": {ID: "a"}, "b": {ID: "b"}, "c": {ID: "c"}, "d": {ID: "d"}},
			},
		},
		{
			name: "allOf",
			schema: &Schema{
				AllOf: []*Schema{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}},
			},
		},
		{
			name: "anyOf",
			schema: &Schema{
				AnyOf: []*Schema{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}},
			},
		},
		{
			name: "oneOf",
			schema: &Schema{
				OneOf: []*Schema{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}},
			},
		},
		{
			name: "not",
			schema: &Schema{
				OneOf: []*Schema{{ID: "a"}, {ID: "b"}},
				Not:   &Schema{ID: "c"},
			},
		},
		{
			name: "if",
			schema: &Schema{
				AllOf: []*Schema{{ID: "a"}, {ID: "b"}},
				If:    &Schema{ID: "c"},
			},
		},
		{
			name: "if-then",
			schema: &Schema{
				AllOf: []*Schema{{ID: "a"}},
				If:    &Schema{ID: "b"},
				Then:  &Schema{ID: "c"},
			},
		},
		{
			name: "if-then-else",
			schema: &Schema{
				If:   &Schema{ID: "a"},
				Then: &Schema{ID: "b"},
				Else: &Schema{ID: "c"},
			},
		},
		{
			name: "contentSchema",
			schema: &Schema{
				AllOf:         []*Schema{{ID: "a"}, {ID: "b"}},
				ContentSchema: &Schema{ID: "c"},
			},
		},
		{
			name: "contains",
			schema: &Schema{
				AllOf:    []*Schema{{ID: "a"}, {ID: "b"}},
				Contains: &Schema{ID: "c"},
			},
		},
		{
			name: "prefixItems",
			schema: &Schema{
				PrefixItems: []*Schema{{ID: "a"}, {ID: "b"}, {ID: "c"}},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Run multiple times to ensure we dont get lucky with the ordering
			for range 10 {
				var ids []string
				for _, sub := range tt.schema.Subschemas() {
					ids = append(ids, sub.ID)
					if len(ids) == 3 {
						break
					}
				}
				testutil.MustEqual(t, "abc", strings.Join(ids, ""))
			}
		})
	}
}

func TestSchemaSubschemas_pointers(t *testing.T) {
	// A comprehensive test that verifies Subschema() yields correct pointers
	// for all supported applicator keywords. This prevents copy-paste bugs
	// like the one where "oneOf" was yielding "anyOf" pointers.
	schema := &Schema{
		AllOf:                 []*Schema{{ID: "allOf-0"}, {ID: "allOf-1"}},
		AnyOf:                 []*Schema{{ID: "anyOf-0"}, {ID: "anyOf-1"}},
		OneOf:                 []*Schema{{ID: "oneOf-0"}, {ID: "oneOf-1"}},
		Not:                   &Schema{ID: "not"},
		If:                    &Schema{ID: "if"},
		Then:                  &Schema{ID: "then"},
		Else:                  &Schema{ID: "else"},
		ContentSchema:         &Schema{ID: "contentSchema"},
		Contains:              &Schema{ID: "contains"},
		PrefixItems:           []*Schema{{ID: "prefixItems-0"}, {ID: "prefixItems-1"}},
		Items:                 &Schema{ID: "items"},
		AdditionalItems:       &Schema{ID: "additionalItems"},
		UnevaluatedItems:      &Schema{ID: "unevaluatedItems"},
		PropertyNames:         &Schema{ID: "propertyNames"},
		Properties:            map[string]*Schema{"propA": {ID: "properties-propA"}, "propB": {ID: "properties-propB"}},
		PatternProperties:     map[string]*Schema{"^[a-z]+$": {ID: "patternProperties-key"}},
		AdditionalProperties:  &Schema{ID: "additionalProperties"},
		UnevaluatedProperties: &Schema{ID: "unevaluatedProperties"},
		DependentSchemas:      map[string]*Schema{"depA": {ID: "dependentSchemas-depA"}},
		Defs:                  map[string]*Schema{"defA": {ID: "$defs-defA"}},
		Definitions:           map[string]*Schema{"defB": {ID: "definitions-defB"}},
	}

	want := map[string]string{
		"/allOf/0":                    "allOf-0",
		"/allOf/1":                    "allOf-1",
		"/anyOf/0":                    "anyOf-0",
		"/anyOf/1":                    "anyOf-1",
		"/oneOf/0":                    "oneOf-0",
		"/oneOf/1":                    "oneOf-1",
		"/not":                        "not",
		"/if":                         "if",
		"/then":                       "then",
		"/else":                       "else",
		"/contentSchema":              "contentSchema",
		"/contains":                   "contains",
		"/prefixItems/0":              "prefixItems-0",
		"/prefixItems/1":              "prefixItems-1",
		"/items":                      "items",
		"/additionalItems":            "additionalItems",
		"/unevaluatedItems":           "unevaluatedItems",
		"/propertyNames":              "propertyNames",
		"/properties/propA":           "properties-propA",
		"/properties/propB":           "properties-propB",
		"/patternProperties/^[a-z]+$": "patternProperties-key",
		"/additionalProperties":       "additionalProperties",
		"/unevaluatedProperties":      "unevaluatedProperties",
		"/dependentSchemas/depA":      "dependentSchemas-depA",
		"/$defs/defA":                 "$defs-defA",
		"/definitions/defB":           "definitions-defB",
	}

	got := map[string]string{}
	for ptr, s := range schema.Subschemas() {
		got[ptr.String()] = s.ID
	}

	if len(got) != len(want) {
		t.Errorf("got %d pointers, want %d", len(got), len(want))
	}

	for path, wantID := range want {
		gotID, ok := got[path]
		if !ok {
			t.Errorf("missing pointer %q", path)
			continue
		}
		if gotID != wantID {
			t.Errorf("pointer %q: got ID %q, want %q", path, gotID, wantID)
		}
	}

	for path, gotID := range got {
		if _, ok := want[path]; !ok {
			t.Errorf("unexpected pointer %q (ID=%q)", path, gotID)
		}
	}
}

func TestSchemaParseRef(t *testing.T) {
	tests := []struct {
		name   string
		schema *Schema
		want   *url.URL
	}{
		{
			name:   "nil schema",
			schema: nil,
			want:   nil,
		},
		{
			name:   "empty schema",
			schema: &Schema{},
			want:   nil,
		},

		{
			name: "file when no referrer",
			schema: &Schema{
				Ref: "file://foo/bar",
			},
			want: mustParseURL("file://foo/bar"),
		},
		{
			name: "bare path when no referrer",
			schema: &Schema{
				Ref: "foo/bar",
			},
			want: mustParseURL("foo/bar"),
		},

		{
			name: "file when file referrer",
			schema: &Schema{
				Ref:         "file://foo/bar",
				RefReferrer: ReferrerDir("/some/abs/path/"),
			},
			want: mustParseURL("/some/abs/path/foo/bar"),
		},
		{
			name: "bare path when file referrer",
			schema: &Schema{
				Ref:         "foo/bar",
				RefReferrer: ReferrerDir("/some/abs/path/"),
			},
			want: mustParseURL("/some/abs/path/foo/bar"),
		},

		{
			name: "file when http referrer",
			schema: &Schema{
				Ref:         "file://foo/bar",
				RefReferrer: ReferrerURL(mustParseURL("http://example.com/")),
			},
			want: mustParseURL("http://example.com/foo/bar"),
		},
		{
			name: "bare path when http referrer",
			schema: &Schema{
				Ref:         "foo/bar",
				RefReferrer: ReferrerURL(mustParseURL("http://example.com/")),
			},
			want: mustParseURL("http://example.com/foo/bar"),
		},

		{
			name: "file parent when file referrer",
			schema: &Schema{
				Ref:         "file://../bar",
				RefReferrer: ReferrerDir("/some/abs/path/"),
			},
			want: mustParseURL("/some/abs/bar"),
		},
		{
			name: "bare path parent when file referrer",
			schema: &Schema{
				Ref:         "../bar",
				RefReferrer: ReferrerDir("/some/abs/path/"),
			},
			want: mustParseURL("/some/abs/bar"),
		},
		{
			name: "http parent when file referrer",
			schema: &Schema{
				Ref:         "https://example.com/../bar/schema.json",
				RefReferrer: ReferrerDir("/some/abs/path/"),
			},
			want: mustParseURL("https://example.com/../bar/schema.json"),
		},

		{
			name: "http when no referrer",
			schema: &Schema{
				Ref: "http://example.com/schema.json",
			},
			want: mustParseURL("http://example.com/schema.json"),
		},
		{
			name: "http when file referrer",
			schema: &Schema{
				Ref:         "https://example.com/schema.json",
				RefReferrer: ReferrerDir("/some/abs/path/"),
			},
			want: mustParseURL("https://example.com/schema.json"),
		},

		{
			name: "file parent when http referrer",
			schema: &Schema{
				Ref:         "file://../bar",
				RefReferrer: ReferrerURL(mustParseURL("http://example.com/a/b/c/")),
			},
			want: mustParseURL("http://example.com/a/b/bar"),
		},
		{
			name: "bare parent path when http referrer",
			schema: &Schema{
				Ref:         "../bar",
				RefReferrer: ReferrerURL(mustParseURL("http://example.com/a/b/c/")),
			},
			want: mustParseURL("http://example.com/a/b/bar"),
		},
		{
			name: "http parent when http referrer",
			schema: &Schema{
				Ref:         "http://example.com/../schema.json",
				RefReferrer: ReferrerURL(mustParseURL("http://example.com/a/b/c/")),
			},
			want: mustParseURL("http://example.com/../schema.json"),
		},
		{
			name: "http when http referrer",
			schema: &Schema{
				Ref:         "http://example.com/schema.json",
				RefReferrer: ReferrerURL(mustParseURL("http://example.com/")),
			},
			want: mustParseURL("http://example.com/schema.json"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Run("no fragment", func(t *testing.T) {
				ref, err := tt.schema.ParseRef()
				require.NoError(t, err)
				assert.Equal(t, tt.want, ref)
			})

			if tt.schema != nil && tt.want != nil {
				t.Run("preserve fragment", func(t *testing.T) {
					schema := *tt.schema
					schema.Ref += "#/my/fragment"
					want := *tt.want
					want.Fragment = "/my/fragment"

					ref, err := schema.ParseRef()
					require.NoError(t, err)
					assert.Equal(t, &want, ref)
					assert.Equal(t, want.String(), ref.String())
				})
			}
		})
	}
}

func TestSchemaParseRef_Error(t *testing.T) {
	tests := []struct {
		name    string
		schema  *Schema
		wantErr string
	}{
		{
			name: "invalid url",
			schema: &Schema{
				Ref: "::",
			},
			wantErr: "parse \"::\": missing protocol scheme",
		},
		{
			name: "query param",
			schema: &Schema{
				Ref:         "file:///foo?bar",
				RefReferrer: ReferrerDir("/some/abs/path"),
			},
			wantErr: "file query parameters not supported",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.schema.ParseRef()
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestSchemaSetReferrer(t *testing.T) {
	tests := []struct {
		name     string
		schema   *Schema
		referrer Referrer
		want     *Schema
	}{
		{
			name:   "nil schema",
			schema: nil,
			want:   nil,
		},
		{
			name:   "empty schema",
			schema: &Schema{},
			want:   &Schema{},
		},
		{
			name: "root ref",
			schema: &Schema{
				Ref: "foo",
			},
			referrer: ReferrerDir("referrer"),
			want: &Schema{
				Ref:         "foo",
				RefReferrer: ReferrerDir("referrer"),
			},
		},
		{
			name: "deeply nested ref",
			schema: &Schema{
				Items: &Schema{
					Not: &Schema{
						Ref: "foo",
					},
				},
			},
			referrer: ReferrerDir("referrer"),
			want: &Schema{
				Items: &Schema{
					Not: &Schema{
						Ref:         "foo",
						RefReferrer: ReferrerDir("referrer"),
					},
				},
			},
		},
		{
			name: "root dynamicRef",
			schema: &Schema{
				DynamicRef: "foo",
			},
			referrer: ReferrerDir("referrer"),
			want: &Schema{
				DynamicRef:         "foo",
				DynamicRefReferrer: ReferrerDir("referrer"),
			},
		},
		{
			name: "deeply nested dynamicRef",
			schema: &Schema{
				Items: &Schema{
					Not: &Schema{
						DynamicRef: "foo",
					},
				},
			},
			referrer: ReferrerDir("referrer"),
			want: &Schema{
				Items: &Schema{
					Not: &Schema{
						DynamicRef:         "foo",
						DynamicRefReferrer: ReferrerDir("referrer"),
					},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.schema.SetReferrer(tt.referrer)
			testutil.Equal(t, tt.want, tt.schema)
		})
	}
}

func TestParseRefFile(t *testing.T) {
	tests := []struct {
		name string
		ref  string
		want RefFile
	}{
		{
			name: "empty",
			ref:  "",
			want: RefFile{},
		},
		{
			name: "not file scheme",
			ref:  "http://x",
			want: RefFile{},
		},
		{
			name: "hostname",
			ref:  "foo",
			want: RefFile{"foo", ""},
		},
		{
			name: "dot hostname",
			ref:  "./foo",
			want: RefFile{"./foo", ""},
		},
		{
			name: "parent dir hostname",
			ref:  "../foo",
			want: RefFile{"../foo", ""},
		},
		{
			name: "path and fragment",
			ref:  "foo#heyo",
			want: RefFile{"foo", "heyo"},
		},
		{
			name: "only fragment",
			ref:  "#heyo",
			want: RefFile{"", "heyo"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseRefFile(tt.ref)
			require.NoError(t, err)
			testutil.Equal(t, tt.want, got)
		})
	}
}

func TestParseRefFile_Error(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		wantErr string
	}{
		{
			name:    "invalid URL",
			ref:     "::",
			wantErr: "parse \"::\"",
		},
		{
			name:    "file scheme empty",
			ref:     "file://",
			wantErr: "unexpected empty file://",
		},
		{
			name:    "query",
			ref:     "foo?heyo=mayo",
			wantErr: "file query parameters not supported",
		},
		{
			name:    "userinfo",
			ref:     "file://user:pass@foo",
			wantErr: "file URL user info not supported",
		},

		{
			name:    "no-scheme/absolute",
			ref:     "/foo",
			wantErr: "absolute paths not supported",
		},
		{
			name:    "no-scheme/dot absolute",
			ref:     "/./foo",
			wantErr: "absolute paths not supported",
		},
		{
			name:    "no-scheme/parent dir absolute",
			ref:     "/../foo",
			wantErr: "absolute paths not supported",
		},
		{
			name:    "file-scheme/absolute",
			ref:     "file:///foo",
			wantErr: "absolute paths not supported",
		},
		{
			name:    "file-scheme/dot absolute",
			ref:     "file:///./foo",
			wantErr: "absolute paths not supported",
		},
		{
			name:    "file-scheme/parent dir absolute",
			ref:     "file:///../foo",
			wantErr: "absolute paths not supported",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseRefFile(tt.ref)
			assert.ErrorContains(t, err, tt.wantErr, "ParseRefFile")
		})
	}
}

func TestRefFileString(t *testing.T) {
	tests := []struct {
		name    string
		refFile RefFile
		want    string
	}{
		{name: "zero", refFile: RefFile{}, want: ""},
		{name: "only path", refFile: RefFile{"/foo", ""}, want: "/foo"},
		{name: "only frag", refFile: RefFile{"", "/bar"}, want: "#/bar"},
		{name: "both", refFile: RefFile{"/foo", "/bar"}, want: "/foo#/bar"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.refFile.String()
			if got != tt.want {
				t.Errorf("wrong result\nwant: %q\ngot:  %q", tt.want, got)
			}
		})
	}
}
