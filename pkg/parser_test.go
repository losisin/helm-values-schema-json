package pkg

import (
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
			expectedProps: omap.Of(omap.E("key", &Schema{HasNonNullValue: true, Type: TypeObject, Properties: nil, SkipProperties: new(true)})),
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
					AdditionalProperties: &Schema{
						Type:            TypeObject,
						HasNonNullValue: true,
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
			schema, err := p.parseNode(t.Context(), parsePtr{}, tt.keyNode, tt.valNode)
			require.NoError(t, err)
			p.runDeferredTasks(schema)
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
			_, err := (&parser{useHelmDocs: tt.useHelmDocs}).parseNode(t.Context(), parsePtr{}, tt.keyNode, tt.valNode)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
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
