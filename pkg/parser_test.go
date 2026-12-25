package pkg

import (
	"encoding/json/v2"
	"slices"
	"strings"
	"testing"

	"github.com/losisin/helm-values-schema-json/v3/internal/omap"
	"github.com/losisin/helm-values-schema-json/v3/internal/testutil"
	"github.com/losisin/helm-values-schema-json/v3/internal/yamlutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func TestParseNode(t *testing.T) {
	tests := []struct {
		name                string
		keyNode             *yaml.Node
		valNode             *yaml.Node
		expectedType        Type
		expectedProps       *omap.Map[string, *Schema]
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
			expectedType:  TypeObject,
			expectedProps: omap.Of(omap.E("key", &Schema{HasNonNullValue: true, Type: TypeString})),
			expectedReq:   nil,
		},
		{
			name: "parse array node",
			valNode: yamlutil.Seq(
				yamlutil.String("value"),
			),
			expectedType:  TypeArray,
			expectedItems: &Schema{HasNonNullValue: true, Type: TypeString},
		},
		{
			name:         "parse scalar node",
			valNode:      yamlutil.String("value"),
			expectedType: TypeString,
		},
		{
			name: "parse scalar null node",
			valNode: &yaml.Node{
				Kind:  yaml.ScalarNode,
				Tag:   "!!null",
				Value: "null",
			},
			expectedType: TypeUnset,
		},
		{
			name:         "parse scalar string null node",
			valNode:      yamlutil.String("null"),
			expectedType: TypeString,
		},
		{
			name: "parse object node with null value",
			valNode: yamlutil.Map(
				yamlutil.String("key"),
				&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"},
			),
			expectedType:  TypeObject,
			expectedProps: omap.Of(omap.E("key", &Schema{Type: TypeUnset})),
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
			expectedType:  TypeObject,
			expectedProps: omap.Of(omap.E("key", &Schema{HasNonNullValue: true, hasObjectValue: true, Type: TypeObject, Properties: nil, SkipProperties: new(true)})),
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
			expectedType: TypeObject,
			expectedProps: omap.Of(
				omap.E("key", &Schema{
					Type:            TypeObject,
					HasNonNullValue: true,
					hasObjectValue:  true,
					AdditionalProperties: &Schema{
						Type:            TypeObject,
						HasNonNullValue: true,
						hasObjectValue:  true,
						Properties: omap.Of(
							omap.E("foo", &Schema{HasNonNullValue: true, Type: TypeBoolean}),
							omap.E("bar", &Schema{HasNonNullValue: true, Type: TypeInteger}),
						),
					},
					MergeProperties: new(true),
				}),
			),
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
			expectedType: TypeObject,
			expectedProps: omap.Of(omap.E("key", &Schema{
				Type:             TypeObject,
				HasNonNullValue:  true,
				hasObjectValue:   true,
				Properties:       omap.Of(omap.E("x", &Schema{HasNonNullValue: true, Type: TypeInteger})),
				Default:          map[string]any{"x": 1},
				DefaultShorthand: true,
			})),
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
			expectedType: TypeObject,
			expectedProps: omap.Of(omap.E("key", &Schema{
				Type:             TypeArray,
				HasNonNullValue:  true,
				Items:            &Schema{HasNonNullValue: true, Type: TypeString},
				Default:          []any{"a", "b"},
				DefaultShorthand: true,
			})),
			expectedReq: nil,
		},
		{
			name: "parse shorthand const and default from one comment",
			valNode: yamlutil.Map(
				yamlutil.String("key"),
				yamlutil.String("foo", yamlutil.WithLineComment("# @schema const; default")),
			),
			expectedType:  TypeObject,
			expectedProps: omap.Of(omap.E("key", &Schema{HasNonNullValue: true, Type: TypeString, Const: "foo", ConstShorthand: true, Default: "foo", DefaultShorthand: true})),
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
			expectedType: TypeObject,
			expectedProps: omap.Of(omap.E("key", &Schema{
				Type:             TypeObject,
				HasNonNullValue:  true,
				hasObjectValue:   true,
				Properties:       omap.Of(omap.E("keep", &Schema{HasNonNullValue: true, Type: TypeString})),
				Default:          map[string]any{"keep": "ok"},
				DefaultShorthand: true,
			})),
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
			expectedType: TypeObject,
			expectedProps: omap.Of(omap.E("key", &Schema{
				Type:             TypeObject,
				HasNonNullValue:  true,
				hasObjectValue:   true,
				Properties:       nil,
				SkipProperties:   new(true),
				Default:          map[string]any{"x": 1},
				DefaultShorthand: true,
			})),
			expectedReq: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &parser{}
			schema, err := p.parseNode(t.Context(), parsePtr{}, tt.keyNode, tt.valNode, nil)
			require.NoError(t, err)
			p.finishSchema(schema)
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
			name:    "invalid comment on list item",
			valNode: yamlutil.Seq(yamlutil.String("value", yamlutil.WithLineComment("# @schema hidden: foo"))),
			wantErr: "/0: parse @schema comments: hidden: invalid boolean",
		},
		{
			name: "invalid comment inside hidden list item",
			valNode: yamlutil.Seq(
				yamlutil.Apply(yamlutil.Map(
					yamlutil.String("key"),
					yamlutil.String("value", yamlutil.WithLineComment("# @schema hidden: foo")),
				), yamlutil.WithLineComment("# @schema hidden")),
			),
			wantErr: "/0/key: parse @schema comments: hidden: invalid boolean",
		},
		{
			name: "invalid hidden on merged key",
			valNode: yamlutil.Map(
				yamlutil.String("key"),
				yamlutil.Apply(yamlutil.Map(
					yamlutil.String("a"),
					yamlutil.String("value", yamlutil.WithLineComment("# @schema hidden: foo")),
				), yamlutil.WithLineComment("# @schema mergeProperties")),
			),
			wantErr: "/key/a: parse @schema comments: hidden: invalid boolean",
		},
		{
			name: "invalid comment on merged key",
			valNode: yamlutil.Map(
				yamlutil.String("key"),
				yamlutil.Apply(yamlutil.Map(
					yamlutil.String("a"),
					yamlutil.String("value", yamlutil.WithLineComment("# @schema default:")),
				), yamlutil.WithLineComment("# @schema mergeProperties")),
			),
			wantErr: `/key/a: parse @schema comments: default: parse object "": missing value`,
		},
		{
			name: "invalid comment inside hidden merged key",
			valNode: yamlutil.Map(
				yamlutil.String("key"),
				yamlutil.Apply(yamlutil.Map(
					yamlutil.String("a"),
					yamlutil.Apply(yamlutil.Map(
						yamlutil.String("b"),
						yamlutil.String("value", yamlutil.WithLineComment("# @schema hidden: foo")),
					), yamlutil.WithLineComment("# @schema hidden")),
				), yamlutil.WithLineComment("# @schema mergeProperties")),
			),
			wantErr: "/key/a/b: parse @schema comments: hidden: invalid boolean",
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
			_, err := (&parser{useHelmDocs: tt.useHelmDocs}).parseNode(t.Context(), parsePtr{}, tt.keyNode, tt.valNode, nil)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestParseNode_YAMLAliases(t *testing.T) {
	tests := []struct {
		name          string
		yaml          string
		expectedProps string
	}{
		{
			name: "scalar alias",
			yaml: `
num: &num 3
other: *num
`,
			expectedProps: `{
				"num":   {"type": "integer"},
				"other": {"type": "integer"}
			}`,
		},
		{
			name: "mapping alias",
			yaml: `
defaults: &defaults
  replicas: 1
copy: *defaults
`,
			expectedProps: `{
				"defaults": {"type": "object", "properties": {"replicas": {"type": "integer"}}},
				"copy":     {"type": "object", "properties": {"replicas": {"type": "integer"}}}
			}`,
		},
		{
			name: "alias uses own comment",
			yaml: `
name: &name foo
list:
  - *name # @schema type:[string, null]
`,
			expectedProps: `{
				"name": {"type": "string"},
				"list": {"type": "array", "items": {"type": ["string", "null"]}}
			}`,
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
			expectedProps: `{
				"defaults": {"type": "object", "properties": {
					"replicas": {"type": "integer"},
					"name":     {"type": "string"}
				}},
				"app": {"type": "object", "properties": {
					"replicas": {"type": "integer"},
					"name":     {"type": "integer"},
					"port":     {"type": "integer"}
				}}
			}`,
		},
		{
			// Helm keeps "name: foo", as yaml/v2 lets a merge key override
			// the keys written before it, unlike the YAML merge key spec.
			name: "merge key overrides keys written before it",
			yaml: `
defaults: &defaults
  name: foo # @schema minLength: 1
app:
  name: 123
  <<: *defaults
`,
			expectedProps: `{
				"defaults": {"type": "object", "properties": {
					"name": {"type": "string", "minLength": 1}
				}},
				"app": {"type": "object", "properties": {
					"name": {"type": "string", "minLength": 1}
				}}
			}`,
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
			expectedProps: `{
				"a": {"type": "object", "properties": {"x": {"type": "integer"}}},
				"b": {"type": "object", "properties": {
					"x": {"type": "string"},
					"y": {"type": "boolean"}
				}},
				"app": {"type": "object", "properties": {
					"x": {"type": "integer"},
					"y": {"type": "boolean"}
				}}
			}`,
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
			expectedProps: `{
				"base": {"type": "object", "properties": {
					"replicas": {"type": "integer", "minimum": 0, "description": "from base"}
				}},
				"app": {"type": "object", "properties": {
					"replicas": {"type": "integer", "minimum": 0, "maximum": 3, "description": "from app"}
				}}
			}`,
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
			expectedProps: `{
				"a": {"type": "object", "properties": {
					"x": {"type": "integer", "description": "from a"}
				}},
				"b": {"type": "object", "properties": {
					"x": {"type": "integer", "description": "from b", "maximum": 5}
				}},
				"app": {"type": "object", "properties": {
					"x": {"type": "integer", "description": "from a", "maximum": 5}
				}}
			}`,
		},
		{
			name: "merge key keeps hidden of overridden keys",
			yaml: `
base: &base
  x: 1 # @schema hidden: true
  y: 1
app:
  <<: *base
  x: 2
`,
			expectedProps: `{
				"base": {"type": "object", "properties": {
					"y": {"type": "integer"}
				}},
				"app": {"type": "object", "properties": {
					"y": {"type": "integer"}
				}}
			}`,
		},
		{
			name: "merge key does not repeat required keys",
			yaml: `
base: &base
  replicas: 1 # @schema required
app:
  <<: *base
  replicas: 2
`,
			expectedProps: `{
				"base": {"type": "object", "required": ["replicas"], "properties": {
					"replicas": {"type": "integer"}
				}},
				"app": {"type": "object", "required": ["replicas"], "properties": {
					"replicas": {"type": "integer"}
				}}
			}`,
		},
		{
			name: "quoted merge key is a normal key",
			yaml: `
app:
  "<<": foo
`,
			expectedProps: `{
				"app": {"type": "object", "properties": {"<<": {"type": "string"}}}
			}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, err := yamlutil.ParseHelmValues([]byte(tt.yaml))
			require.NoError(t, err)
			p := &parser{}
			schema, err := p.parseNode(t.Context(), parsePtr{}, nil, root, nil)
			require.NoError(t, err)
			p.finishSchema(schema)
			got, err := json.Marshal(schema.Properties)
			require.NoError(t, err)
			assert.JSONEq(t, tt.expectedProps, string(got))
		})
	}
}

func TestParse(t *testing.T) {
	tests := []struct {
		name  string
		files []string
		want  string
	}{
		{
			name: "item annotations merge with inferred items",
			files: []string{
				"list: # @schema itemProperties: {\"name\": {\"type\": \"string\"}}\n" +
					"  - name: a\n" +
					"    port: 1",
			},
			want: `{
				"type": "object",
				"properties": {
					"list": {
						"type": "array",
						"items": {
							"type": "object",
							"properties": {
								"name": {"type": "string"},
								"port": {"type": "integer"}
							}
						}
					}
				}
			}`,
		},
		{
			name: "required in order of the properties",
			files: []string{
				"x: 1\n" +
					"y: 2",
				"y: 3 # @schema required\n" +
					"x: 4 # @schema required",
			},
			want: `{
				"type": "object",
				"required": ["x", "y"],
				"properties": {
					"x": {"type": "integer"},
					"y": {"type": "integer"}
				}
			}`,
		},
		{
			name: "later file overrides annotations",
			files: []string{
				"a: info # @schema enum: [debug, info]; required; deprecated; readOnly\n" +
					"b: [1] # @schema uniqueItems; maxItems: 3",
				"a: warn # @schema enum: [warn, error]; required: false; deprecated: false; readOnly: false\n" +
					"b: [2] # @schema uniqueItems: false; maxItems: null",
			},
			want: `{
				"type": "object",
				"properties": {
					"a": {"type": "string", "enum": ["warn", "error"]},
					"b": {"type": "array", "items": {"type": "integer"}}
				}
			}`,
		},
		{
			name: "annotated type wins over later inferred type",
			files: []string{
				"size: 1 # @schema type: [integer, string]\n" +
					"list: [] # @schema item: string",
				"size: 2\n" +
					"list: [1]",
			},
			want: `{
				"type": "object",
				"properties": {
					"size": {"type": ["integer", "string"]},
					"list": {"type": "array", "items": {"type": "string"}}
				}
			}`,
		},
		{
			name: "explicit default replaces shorthand",
			files: []string{
				"a: 1 # @schema default",
				"a: 2 # @schema default: 3",
			},
			want: `{
				"type": "object",
				"properties": {
					"a": {"type": "integer", "default": 3}
				}
			}`,
		},
		{
			name: "explicit const replaces shorthand",
			files: []string{
				"a: 1 # @schema const",
				"a: 2 # @schema const: 3",
			},
			want: `{
				"type": "object",
				"properties": {
					"a": {"type": "integer", "const": 3}
				}
			}`,
		},
		{
			name: "map annotations replace per key",
			files: []string{
				"a: {} # @schema patternProperties: {\"^x\": {\"type\": \"string\"}, \"^y\": {\"type\": \"string\"}}",
				"a: {} # @schema patternProperties: {\"^y\": {\"type\": \"integer\"}}",
				"a: {} # @schema patternProperties: null",
			},
			want: `{
				"type": "object",
				"properties": {
					"a": {
						"type": "object",
						"patternProperties": {
							"^x": {"type": "string"},
							"^y": {"type": "integer"}
						}
					}
				}
			}`,
		},
		{
			name: "explicit required lists keep names that are not properties",
			files: []string{
				"list: # @schema itemRequired: [z, c, b]; itemProperties: {\"c\": {}}\n" +
					"  - b: 1\n" +
					"    a: 2 # @schema required",
			},
			want: `{
				"type": "object",
				"properties": {
					"list": {
						"type": "array",
						"items": {
							"type": "object",
							"required": ["z", "c", "b", "a"],
							"properties": {
								"c": {},
								"b": {"type": "integer"},
								"a": {"type": "integer"}
							}
						}
					}
				}
			}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newParser(&Config{})
			for _, file := range tt.files {
				require.NoError(t, p.Parse(t.Context(), "values.yaml", Referrer{}, []byte(file)))
			}
			b, err := json.Marshal(p.Finish())
			require.NoError(t, err)
			assert.JSONEq(t, tt.want, string(b))
		})
	}
}

func TestParse_RefReferrerOfOwnFile(t *testing.T) {
	p := newParser(&Config{})
	require.NoError(t, p.Parse(t.Context(), "a/values.yaml", ReferrerDir("a"), []byte("foo: 1 # @schema $ref: foo.json")))
	require.NoError(t, p.Parse(t.Context(), "b/values.yaml", ReferrerDir("b"), []byte("foo: 2\nbar: 3 # @schema $ref: bar.json")))
	schema := p.Finish()
	assert.Equal(t, ReferrerDir("a"), schema.Properties.Get("foo").RefReferrer)
	assert.Equal(t, ReferrerDir("b"), schema.Properties.Get("bar").RefReferrer)
}

func TestParse_RefReferrerOfAnnotatedSchemas(t *testing.T) {
	const ref = `{"$ref": "x.json"}`
	values := "foo: [] # @schema " + strings.Join([]string{
		"itemRef: x.json",
		"itemProperties: {\"a\": " + ref + "}",
		"itemAdditionalProperties: " + ref,
		"patternProperties: {\"^a\": " + ref + "}",
		"additionalProperties: " + ref,
		"unevaluatedProperties: " + ref,
		"allOf: [" + ref + "]",
		"anyOf: [" + ref + "]",
		"oneOf: [" + ref + "]",
		"not: " + ref,
	}, "; ")
	p := newParser(&Config{})
	require.NoError(t, p.Parse(t.Context(), "a/values.yaml", ReferrerDir("a"), []byte(values)))
	foo := p.Finish().Properties.Get("foo")
	for name, schema := range map[string]*Schema{
		"itemRef":                  foo.Items,
		"itemProperties":           foo.Items.Properties.Get("a"),
		"itemAdditionalProperties": foo.Items.AdditionalProperties,
		"patternProperties":        foo.PatternProperties.Get("^a"),
		"additionalProperties":     foo.AdditionalProperties,
		"unevaluatedProperties":    foo.UnevaluatedProperties,
		"allOf":                    foo.AllOf[0],
		"anyOf":                    foo.AnyOf[0],
		"oneOf":                    foo.OneOf[0],
		"not":                      foo.Not,
	} {
		assert.Equal(t, ReferrerDir("a"), schema.RefReferrer, name)
	}
}

func TestParse_Warnings(t *testing.T) {
	tests := []struct {
		name        string
		files       []*yaml.Node
		wantWarning string
	}{
		{
			name: "late merge",
			files: []*yaml.Node{
				yamlutil.Map(
					yamlutil.String("merge"),
					yamlutil.Map(yamlutil.String("foo"), yamlutil.Bool(true)),
				),
				yamlutil.Map(
					yamlutil.String("merge", yamlutil.WithHeadComment("# @schema mergeProperties")),
					yamlutil.Map(yamlutil.String("bar"), yamlutil.Bool(true)),
				),
			},
			wantWarning: `ignoring "mergeProperties", as earlier values of this key were not merged; add it where the key first appears`,
		},
		{
			name: "disable once enabled",
			files: []*yaml.Node{
				yamlutil.Map(
					yamlutil.String("merge", yamlutil.WithHeadComment("# @schema mergeProperties")),
					yamlutil.Map(),
				),
				yamlutil.Map(
					yamlutil.String("merge", yamlutil.WithHeadComment("# @schema mergeProperties: false")),
					yamlutil.Map(),
				),
			},
			wantWarning: `ignoring "mergeProperties: false", as earlier values of this key were already merged`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, logs := contextWithLogBuffer(t)
			p := newParser(&Config{})

			for _, file := range test.files {
				b, err := yaml.Marshal(file)
				require.NoError(t, err)
				t.Logf("File:\n%s", b)
				require.NoError(t, p.Parse(ctx, "file.yaml", Referrer{}, b))
			}

			_ = p.Finish()

			assert.Contains(t, logs.String(), test.wantWarning)
		})
	}
}

func TestParse_EmptyFileKeepsSchemaRoot(t *testing.T) {
	p := newParser(&Config{
		SchemaRoot:       SchemaRoot{Title: "Values", Ref: "$k8s/foo.json"},
		K8sSchemaURL:     "https://example.com/{{ .K8sSchemaVersion }}/",
		K8sSchemaVersion: "v1.33.1",
	})
	require.NoError(t, p.Parse(t.Context(), "values.yaml", Referrer{}, []byte("# only a comment\n")))
	b, err := json.Marshal(p.Finish())
	require.NoError(t, err)
	assert.JSONEq(t, `{"type":"object","title":"Values","$ref":"https://example.com/v1.33.1/foo.json"}`, string(b))
}

func TestParse_MergeKeyDoesNotRepeatRequiredKeys(t *testing.T) {
	p := newParser(&Config{})
	values := "_base: &base\n  replicas: 1 # @schema required\n<<: *base\nreplicas: 2\n"
	require.NoError(t, p.Parse(t.Context(), "values.yaml", Referrer{}, []byte(values)))
	assert.Equal(t, []string{"replicas"}, p.Finish().Required)
}

func TestParseNode_YAMLMergeKeyOrder(t *testing.T) {
	const values = `
port: 80
<<: [{replicas: 1, image: nginx}, {name: foo, replicas: 3}]
image: redis
<<: {tag: latest}
`
	root, err := yamlutil.ParseHelmValues([]byte(values))
	require.NoError(t, err)
	schema, err := (&parser{}).parseNode(t.Context(), parsePtr{}, nil, root, nil)
	require.NoError(t, err)
	// Keys are listed in the order Helm applies them, which is the written
	// order, except that a sequence of merged mappings is applied last to first
	assert.Equal(t, []string{"port", "name", "replicas", "image", "tag"}, slices.Collect(schema.Properties.Keys()))
}

func TestParseNode_YAMLAliasesError(t *testing.T) {
	root, err := yamlutil.ParseHelmValues([]byte(`
a:
  <<:
    x: 1 # @schema hidden: foo
  x: 2
`))
	require.NoError(t, err)
	_, err = (&parser{}).parseNode(t.Context(), parsePtr{}, nil, root, nil)
	assert.ErrorContains(t, err, "/a/x: parse @schema comments: hidden: invalid boolean")
}

func TestParseNode_YAMLAliasesReplacedValueError(t *testing.T) {
	root, err := yamlutil.ParseHelmValues([]byte(`
a:
  x:
    y: 1 # @schema hidden: foo
  <<: {x: 2}
`))
	require.NoError(t, err)
	_, err = (&parser{}).parseNode(t.Context(), parsePtr{}, nil, root, nil)
	assert.ErrorContains(t, err, "/a/x/y: parse @schema comments: hidden: invalid boolean")
}

// Helm loads values files as YAML 1.1, so "yes" and "off" are booleans there
func TestParse_YAML11Booleans(t *testing.T) {
	p := newParser(&Config{})
	values := `
plain: yes
quoted: "yes"
tagged: !!str yes
list: [on, off]
yes: key
default: off # @schema default
const: {a: n} # @schema const
`
	require.NoError(t, p.Parse(t.Context(), "values.yaml", Referrer{}, []byte(values)))
	schema := p.Finish()

	assert.Equal(t, TypeBoolean, schema.Properties.Get("plain").Type)
	assert.Equal(t, TypeString, schema.Properties.Get("quoted").Type)
	assert.Equal(t, TypeString, schema.Properties.Get("tagged").Type)
	assert.Equal(t, TypeBoolean, schema.Properties.Get("list").Items.Type)
	assert.True(t, schema.Properties.Has("yes"), "keys are kept as written")
	assert.Equal(t, false, schema.Properties.Get("default").Default)
	assert.Equal(t, map[string]any{"a": false}, schema.Properties.Get("const").Const)
}

func TestParse_CombinedTypes(t *testing.T) {
	tests := []struct {
		name  string
		files []string
		ptr   string
		want  Type
	}{
		{
			name:  "across files",
			files: []string{"foo: bar\n", "foo: true\n"},
			ptr:   "/properties/foo",
			want:  TypeString | TypeBoolean,
		},
		{
			name:  "across list items",
			files: []string{"foo: [bar, true]\n"},
			ptr:   "/properties/foo/items",
			want:  TypeString | TypeBoolean,
		},
		{
			name:  "object then array",
			files: []string{"foo: {a: 1}\n", "foo: [1]\n"},
			ptr:   "/properties/foo",
			want:  TypeObject | TypeArray,
		},
		{
			name:  "array then object",
			files: []string{"foo: [1]\n", "foo: {a: 1}\n"},
			ptr:   "/properties/foo",
			want:  TypeObject | TypeArray,
		},
		{
			name:  "number includes integer",
			files: []string{"foo: [2.5, 1]\n"},
			ptr:   "/properties/foo/items",
			want:  TypeNumber,
		},
		{
			name:  "number includes integer among other types",
			files: []string{"foo: [1, bar, 2.5]\n"},
			ptr:   "/properties/foo/items",
			want:  TypeNumber | TypeString,
		},
		{
			name:  "null in list items",
			files: []string{"foo: [auto, false, null]\n"},
			ptr:   "/properties/foo/items",
			want:  TypeString | TypeBoolean | TypeNull,
		},
		{
			name:  "null across files",
			files: []string{"foo: null\n", "foo: 1\n"},
			ptr:   "/properties/foo",
			want:  TypeInteger | TypeNull,
		},
		{
			name:  "only null allows any type",
			files: []string{"foo: [null, ~]\n"},
			ptr:   "/properties/foo/items",
			want:  TypeUnset,
		},
		{
			name:  "annotated integer is kept",
			files: []string{"foo: 2.5 # @schema type: [integer, number]\n"},
			ptr:   "/properties/foo",
			want:  TypeInteger | TypeNumber,
		},
		{
			name: "value replaced by merge key",
			files: []string{
				"base: &base {foo: bar}\n" +
					"app: {foo: 1, <<: *base}\n",
			},
			ptr:  "/properties/app/properties/foo",
			want: TypeString,
		},
		{
			name: "merged value replaced by later key",
			files: []string{
				"base: &base {foo: bar}\n" +
					"app: {<<: *base, foo: 1}\n",
			},
			ptr:  "/properties/app/properties/foo",
			want: TypeInteger,
		},
		{
			name: "merged value replaced by later key with mergeProperties",
			files: []string{
				"base: &base {foo: bar}\n" +
					"app: # @schema mergeProperties\n" +
					"  <<: *base\n" +
					"  foo: 1\n",
			},
			ptr:  "/properties/app/additionalProperties",
			want: TypeInteger,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newParser(&Config{})
			for _, file := range tt.files {
				require.NoError(t, p.Parse(t.Context(), "values.yaml", Referrer{}, []byte(file)))
			}
			schema := ParsePtr(tt.ptr).ResolveExact(p.Finish())
			require.NotNil(t, schema)
			assert.Equal(t, tt.want, schema.Type)
		})
	}
}

func TestParse_MergeKeyReplacedValueAddsNoProperties(t *testing.T) {
	p := newParser(&Config{})
	values := "base: &base\n" +
		"  res: {cpu: 1}\n" +
		"app:\n" +
		"  <<: *base\n" +
		"  res: {mem: 2}\n"
	require.NoError(t, p.Parse(t.Context(), "values.yaml", Referrer{}, []byte(values)))
	res := ParsePtr("/properties/app/properties/res").ResolveExact(p.Finish())
	require.NotNil(t, res)
	assert.Equal(t, []string{"mem"}, slices.Collect(res.Properties.Keys()))
}

func TestParsePtrType(t *testing.T) {
	tests := []struct {
		name       string
		path       parsePtr
		wantValues Ptr
		wantSchema Ptr
	}{
		{
			name:       "root",
			path:       parsePtr{},
			wantValues: nil,
			wantSchema: nil,
		},
		{
			name:       "prop",
			path:       parsePtr{}.prop("records"),
			wantValues: Ptr{"records"},
			wantSchema: Ptr{"properties", "records"},
		},
		{
			name:       "nested",
			path:       parsePtr{}.prop("records").item(2).prop("name"),
			wantValues: Ptr{"records", "2", "name"},
			wantSchema: Ptr{"properties", "records", "items", "properties", "name"},
		},
		{
			name:       "nested list",
			path:       parsePtr{}.prop("matrix").item(0).item(1),
			wantValues: Ptr{"matrix", "0", "1"},
			wantSchema: Ptr{"properties", "matrix", "items", "items"},
		},
		{
			// Keys named like schema keywords must not collide with them.
			name:       "keyword-like keys",
			path:       parsePtr{}.prop("items").prop("0"),
			wantValues: Ptr{"items", "0"},
			wantSchema: Ptr{"properties", "items", "properties", "0"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.Equal(t, tt.wantValues, tt.path.values, "parsePtr.values")
			testutil.Equal(t, tt.wantSchema, tt.path.schema, "parsePtr.schema")
		})
	}
}
