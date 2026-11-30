package pkg

import (
	"testing"

	"github.com/losisin/helm-values-schema-json/v2/internal/omap"
	"github.com/losisin/helm-values-schema-json/v2/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMergeSchemas(t *testing.T) {
	tests := []struct {
		name string
		dest *Schema
		src  *Schema
		want *Schema
	}{
		{
			name: "dest nil",
			dest: nil,
			src:  &Schema{Type: "string"},
			want: &Schema{Type: "string"},
		},
		{
			name: "src nil",
			dest: &Schema{Type: "string"},
			src:  nil,
			want: &Schema{Type: "string"},
		},
		{
			name: "both non-nil same type",
			dest: &Schema{Type: "object"},
			src:  &Schema{Type: "object"},
			want: &Schema{Type: "object"},
		},
		{
			name: "both non-nil different type",
			dest: &Schema{Type: "object"},
			src:  &Schema{Type: "string"},
			want: &Schema{Type: "string"},
		},
		{
			name: "nested properties",
			dest: &Schema{Type: "object", Properties: omap.Of(
				omap.E("foo", &Schema{Type: "integer"}),
			)},
			src: &Schema{Type: "object", PatternProperties: omap.Of(
				omap.E("^[a-z]$", &Schema{Type: "integer"}),
			)},
			want: &Schema{
				Type: "object", Properties: omap.Of(
					omap.E("foo", &Schema{Type: "integer"}),
				), PatternProperties: omap.Of(
					omap.E("^[a-z]$", &Schema{Type: "integer"}),
				),
			},
		},
		{
			name: "items",
			dest: &Schema{Type: "array", Items: &Schema{Type: "string"}},
			src:  &Schema{Type: "array", Items: &Schema{Type: "string"}},
			want: &Schema{Type: "array", Items: &Schema{Type: "string"}},
		},
		{
			name: "merge existing properties",
			dest: &Schema{
				Type: "object",
				Properties: omap.Of(
					omap.E("shared", &Schema{Type: "integer"}),
				),
			},
			src: &Schema{
				Type: "object",
				Properties: omap.Of(
					omap.E("shared", &Schema{Type: "string", MinLength: new(uint64(1))}),
				),
			},
			want: &Schema{
				Type: "object",
				Properties: omap.Of(
					omap.E("shared", &Schema{Type: "string", MinLength: new(uint64(1))}),
				),
			},
		},
		{
			name: "merge multiple defs",
			dest: &Schema{
				Type: "object",
				Defs: omap.Of(
					omap.E("file:a.json", &Schema{Type: "object"}),
				),
			},
			src: &Schema{
				Type: "object",
				Defs: omap.Of(
					omap.E("file:b.json", &Schema{Type: "integer"}),
				),
			},
			want: &Schema{
				Type: "object",
				Defs: omap.Of(
					omap.E("file:a.json", &Schema{Type: "object"}),
					omap.E("file:b.json", &Schema{Type: "integer"}),
				),
			},
		},
		{
			name: "merge existing defs",
			dest: &Schema{
				Type: "object",
				Defs: omap.Of(
					omap.E("shared", &Schema{Type: "integer"}),
				),
			},
			src: &Schema{
				Type: "object",
				Defs: omap.Of(
					omap.E("shared", &Schema{Type: "string", MinLength: new(uint64(1))}),
				),
			},
			want: &Schema{
				Type: "object",
				Defs: omap.Of(
					omap.E("shared", &Schema{Type: "string", MinLength: new(uint64(1))}),
				),
			},
		},
		{
			name: "numeric properties",
			dest: &Schema{Type: "integer", MultipleOf: new(float64(2)), Minimum: new(float64(1)), Maximum: new(float64(10))},
			src:  &Schema{Type: "integer", MultipleOf: new(float64(2)), Minimum: new(float64(1)), Maximum: new(float64(10))},
			want: &Schema{Type: "integer", MultipleOf: new(float64(2)), Minimum: new(float64(1)), Maximum: new(float64(10))},
		},
		{
			name: "string properties",
			dest: &Schema{Type: "string", Pattern: "^abc", MinLength: new(uint64(1)), MaxLength: new(uint64(10))},
			src:  &Schema{Type: "string", Pattern: "^abc", MinLength: new(uint64(1)), MaxLength: new(uint64(10))},
			want: &Schema{Type: "string", Pattern: "^abc", MinLength: new(uint64(1)), MaxLength: new(uint64(10))},
		},
		{
			name: "array properties",
			dest: &Schema{Type: "array", Items: &Schema{Type: "string"}, AdditionalItems: &Schema{Type: "string"}, MinItems: new(uint64(1)), MaxItems: new(uint64(10)), UniqueItems: true},
			src:  &Schema{Type: "array", Items: &Schema{Type: "string"}, AdditionalItems: &Schema{Type: "string"}, MinItems: new(uint64(1)), MaxItems: new(uint64(10)), UniqueItems: true},
			want: &Schema{Type: "array", Items: &Schema{Type: "string"}, AdditionalItems: &Schema{Type: "string"}, MinItems: new(uint64(1)), MaxItems: new(uint64(10)), UniqueItems: true},
		},
		{
			name: "object properties",
			dest: &Schema{Type: "object", MinProperties: new(uint64(1)), MaxProperties: new(uint64(10)), PatternProperties: omap.Of(omap.E("^.$", &Schema{Type: "string"})), AdditionalProperties: SchemaFalse(), UnevaluatedProperties: SchemaFalse()},
			src:  &Schema{Type: "object", MinProperties: new(uint64(1)), MaxProperties: new(uint64(10)), PatternProperties: omap.Of(omap.E("^.$", &Schema{Type: "string"})), AdditionalProperties: SchemaFalse(), UnevaluatedProperties: SchemaFalse()},
			want: &Schema{Type: "object", MinProperties: new(uint64(1)), MaxProperties: new(uint64(10)), PatternProperties: omap.Of(omap.E("^.$", &Schema{Type: "string"})), AdditionalProperties: SchemaFalse(), UnevaluatedProperties: SchemaFalse()},
		},
		{
			name: "meta-data properties",
			dest: &Schema{Type: "object", Title: "My Title", Description: "My description", ReadOnly: true, Default: "default value", Const: "const value", ID: "http://example.com/schema", Ref: "schema/product.json", Schema: "https://my-schema", Comment: "Old comment", Examples: []any{"foo", 1}},
			src:  &Schema{Type: "object", Title: "My Title", Description: "My description", ReadOnly: true, Default: "default value", Const: "const value", ID: "http://example.com/schema", Ref: "schema/product.json", Schema: "https://my-schema", Comment: "New comment", Examples: []any{"bar"}},
			want: &Schema{Type: "object", Title: "My Title", Description: "My description", ReadOnly: true, Default: "default value", Const: "const value", ID: "http://example.com/schema", Ref: "schema/product.json", Schema: "https://my-schema", Comment: "New comment", Examples: []any{"bar"}},
		},
		{
			name: "vocabulary",
			dest: &Schema{Vocabulary: omap.Of(omap.E("a", true), omap.E("b", false), omap.E("c", true))},
			src:  &Schema{Vocabulary: omap.Of(omap.E("b", true), omap.E("c", false), omap.E("d", true))},
			want: &Schema{Vocabulary: omap.Of(omap.E("a", true), omap.E("b", true), omap.E("c", false), omap.E("d", true))},
		},
		{
			name: "vocabulary nil",
			dest: &Schema{Vocabulary: nil},
			src:  &Schema{Vocabulary: omap.Of(omap.E("a", true))},
			want: &Schema{Vocabulary: omap.Of(omap.E("a", true))},
		},
		{
			name: "allOf",
			dest: &Schema{Type: "object"},
			src:  &Schema{Type: "object", AllOf: []*Schema{{Type: "string"}}},
			want: &Schema{Type: "object", AllOf: []*Schema{{Type: "string"}}},
		},
		{
			name: "anyOf",
			dest: &Schema{Type: "object"},
			src:  &Schema{Type: "object", AnyOf: []*Schema{{Type: "string"}}},
			want: &Schema{Type: "object", AnyOf: []*Schema{{Type: "string"}}},
		},
		{
			name: "oneOf",
			dest: &Schema{Type: "object"},
			src:  &Schema{Type: "object", OneOf: []*Schema{{Type: "string"}}},
			want: &Schema{Type: "object", OneOf: []*Schema{{Type: "string"}}},
		},
		{
			name: "not",
			dest: &Schema{Type: "object"},
			src:  &Schema{Type: "object", Not: &Schema{Type: "string"}},
			want: &Schema{Type: "object", Not: &Schema{Type: "string"}},
		},
		{
			name: "if",
			dest: &Schema{Type: "object"},
			src:  &Schema{Type: "object", If: &Schema{Type: "string"}},
			want: &Schema{Type: "object", If: &Schema{Type: "string"}},
		},
		{
			name: "then",
			dest: &Schema{Type: "object"},
			src:  &Schema{Type: "object", Then: &Schema{Type: "string"}},
			want: &Schema{Type: "object", Then: &Schema{Type: "string"}},
		},
		{
			name: "else",
			dest: &Schema{Type: "object"},
			src:  &Schema{Type: "object", Else: &Schema{Type: "string"}},
			want: &Schema{Type: "object", Else: &Schema{Type: "string"}},
		},
		{
			name: "refReferrer",
			dest: &Schema{Ref: "foo", RefReferrer: ReferrerDir("/foo")},
			src:  &Schema{Ref: "foobar", RefReferrer: ReferrerDir("/foo/bar")},
			want: &Schema{Ref: "foobar", RefReferrer: ReferrerDir("/foo/bar")},
		},
		{
			name: "dynamicRefReferrer",
			dest: &Schema{DynamicRef: "foo", DynamicRefReferrer: ReferrerDir("/foo")},
			src:  &Schema{DynamicRef: "foobar", DynamicRefReferrer: ReferrerDir("/foo/bar")},
			want: &Schema{DynamicRef: "foobar", DynamicRefReferrer: ReferrerDir("/foo/bar")},
		},
		{
			name: "contains",
			dest: &Schema{Contains: &Schema{ID: "dest"}, MinContains: new(uint64(1)), MaxLength: new(uint64(2))},
			src:  &Schema{Contains: &Schema{ID: "src"}, MinContains: new(uint64(10)), MaxLength: new(uint64(20))},
			want: &Schema{Contains: &Schema{ID: "src"}, MinContains: new(uint64(10)), MaxLength: new(uint64(20))},
		},
		{
			name: "prefixItems",
			dest: &Schema{PrefixItems: []*Schema{{ID: "dest"}}},
			src:  &Schema{PrefixItems: []*Schema{{ID: "src"}}},
			want: &Schema{PrefixItems: []*Schema{{ID: "src"}}},
		},
		{
			name: "RequiredByParent",
			dest: &Schema{RequiredByParent: false},
			src:  &Schema{RequiredByParent: true},
			want: &Schema{RequiredByParent: true},
		},
		{
			name: "merge enum no collisions",
			dest: &Schema{Enum: []any{1, 2, 3}},
			src:  &Schema{Enum: []any{4, 5, 6}},
			want: &Schema{Enum: []any{1, 2, 3, 4, 5, 6}},
		},
		{
			name: "merge enum merge collisions",
			dest: &Schema{Enum: []any{1, 2, 3}},
			src:  &Schema{Enum: []any{2, 3, 4}},
			want: &Schema{Enum: []any{1, 2, 3, 4}},
		},
		{
			name: "merge enum maps",
			dest: &Schema{Enum: []any{
				map[string]any{"dest": 1},
				map[string]any{"foo": "bar"},
			}},
			src: &Schema{Enum: []any{
				map[string]any{"src": 1},
				map[string]any{"foo": "bar"},
			}},
			want: &Schema{Enum: []any{
				map[string]any{"dest": 1},
				map[string]any{"foo": "bar"},
				map[string]any{"src": 1},
			}},
		},
		{
			name: "merge enum slices",
			dest: &Schema{Enum: []any{
				[]any{"dest"}, []any{"foo", "bar"},
			}},
			src: &Schema{Enum: []any{
				[]any{"src"}, []any{"foo", "bar"},
			}},
			want: &Schema{Enum: []any{
				[]any{"dest"}, []any{"foo", "bar"}, []any{"src"},
			}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mergeSchemas(tt.dest, tt.src)
			testutil.Equal(t, tt.want, got)
		})
	}
}

func TestMergeHelpers(t *testing.T) {
	got := mergeMap(map[string]int{"foo": 1}, map[string]int{"bar": 2})
	testutil.Equal(t, map[string]int{"foo": 1, "bar": 2}, got)

	got = mergeMap(nil, map[string]int{"bar": 2})
	testutil.Equal(t, map[string]int{"bar": 2}, got)
}

func TestEnsureCompliant(t *testing.T) {
	tests := []struct {
		name                   string
		schema                 *Schema
		noAdditionalProperties bool
		draft                  int
		want                   *Schema
		wantErr                string
	}{
		{
			name:   "nil schema",
			schema: nil,
		},

		{
			name:   "bool schema",
			schema: SchemaTrue(),
			want:   SchemaTrue(),
		},

		{
			name:    "invalid type string",
			schema:  &Schema{Type: "foobar"},
			wantErr: "/type: invalid type \"foobar\", must be one of: array, boolean, integer, null, number, object, string",
		},
		{
			name:    "invalid type string in array",
			schema:  &Schema{Type: []any{"object", "foobar"}},
			wantErr: "/type/1: invalid type \"foobar\", must be one of: array, boolean, integer, null, number, object, string",
		},
		{
			name:    "duplicate type",
			schema:  &Schema{Type: []any{"string", "string"}},
			wantErr: "/type/1: type list must be unique, but found \"string\" multiple times",
		},
		{
			name:    "invalid type array",
			schema:  &Schema{Type: []any{[]any{}}},
			wantErr: "/type/0: type list must only contain strings",
		},
		{
			name:    "invalid type value",
			schema:  &Schema{Type: true},
			wantErr: "/type: type only be string or array of strings",
		},

		{
			name: "override additionalProperties",
			schema: &Schema{
				Type:                 "object",
				AdditionalProperties: nil,
			},
			noAdditionalProperties: true,
			want: &Schema{
				Type:                 "object",
				AdditionalProperties: SchemaFalse(),

				// accidentally testing the "add default global" code here too
				Properties: omap.Of(omap.E("global", defaultGlobal())),
			},
		},

		{
			name: "keep additionalProperties when not object",
			schema: &Schema{
				Type:                 "array",
				AdditionalProperties: &Schema{ID: "foo"},
			},
			noAdditionalProperties: true,
			want: &Schema{
				Type:                 "array",
				AdditionalProperties: &Schema{ID: "foo"},
			},
		},

		{
			name: "keep additionalProperties when config not enabled",
			schema: &Schema{
				Type:                 "object",
				AdditionalProperties: &Schema{ID: "foo"},
			},
			noAdditionalProperties: false,
			want: &Schema{
				Type:                 "object",
				AdditionalProperties: &Schema{ID: "foo"},
			},
		},

		{
			name:   "unset type when allOf",
			schema: &Schema{Type: "object", AllOf: []*Schema{{ID: "foo"}}},
			want:   &Schema{AllOf: []*Schema{{ID: "foo"}}},
		},
		{
			name:   "unset type when anyOf",
			schema: &Schema{Type: "object", AnyOf: []*Schema{{ID: "foo"}}},
			want:   &Schema{AnyOf: []*Schema{{ID: "foo"}}},
		},
		{
			name:   "unset type when oneOf",
			schema: &Schema{Type: "object", OneOf: []*Schema{{ID: "foo"}}},
			want:   &Schema{OneOf: []*Schema{{ID: "foo"}}},
		},
		{
			name:   "unset type when not",
			schema: &Schema{Type: "object", Not: &Schema{ID: "foo"}},
			want:   &Schema{Not: &Schema{ID: "foo"}},
		},

		{
			name:   "keep ref with other fields when draft 2019",
			schema: &Schema{Ref: "#", Type: "object"},
			draft:  2019,
			want:   &Schema{Ref: "#", Type: "object"},
		},

		{
			// A $ref contributes properties that additionalProperties cannot see,
			// so closing the node must use unevaluatedProperties (draft 2019-09+).
			// https://github.com/losisin/helm-values-schema-json/issues/317
			name:                   "ref uses unevaluatedProperties when draft 2020",
			schema:                 &Schema{Ref: "#/$defs/x", Type: "object"},
			noAdditionalProperties: true,
			draft:                  2020,
			want: &Schema{
				Ref:                   "#/$defs/x",
				Type:                  "object",
				UnevaluatedProperties: SchemaFalse(),

				// unevaluatedProperties closes the schema to Helm's "global" key just
				// like additionalProperties does, so it gets spelled out here too.
				Properties: omap.Of(omap.E("global", defaultGlobal())),
			},
		},

		{
			// allOf is an in-place applicator too: same class of bug as $ref.
			// https://github.com/losisin/helm-values-schema-json/issues/324
			name:                   "allOf uses unevaluatedProperties when draft 2020",
			schema:                 &Schema{Type: "object", AllOf: []*Schema{{Ref: "#/$defs/x"}}},
			noAdditionalProperties: true,
			draft:                  2020,
			want: &Schema{
				AllOf:                 []*Schema{{Ref: "#/$defs/x"}},
				UnevaluatedProperties: SchemaFalse(),
				Properties:            omap.Of(omap.E("global", defaultGlobal())),
			},
		},

		{
			name:                   "ref uses unevaluatedProperties when draft 2019",
			schema:                 &Schema{Ref: "#/$defs/x", Type: "object"},
			noAdditionalProperties: true,
			draft:                  2019,
			want: &Schema{
				Ref:                   "#/$defs/x",
				Type:                  "object",
				UnevaluatedProperties: SchemaFalse(),
				Properties:            omap.Of(omap.E("global", defaultGlobal())),
			},
		},

		{
			// draft <= 7 has no "unevaluatedProperties", so the node is left open
			// instead of being closed wrongly.
			name:                   "ref stays open when draft 7",
			schema:                 &Schema{Ref: "#", Type: "object"},
			noAdditionalProperties: true,
			draft:                  7,
			want: &Schema{
				AllOf: []*Schema{
					{Type: "object"},
					{Ref: "#"},
				},
			},
		},

		{
			// A $defs entry is only ever applied through a $ref, so it cannot see the
			// properties the referring schema contributes. Closing it would reject them;
			// the referrer closes the instance location with unevaluatedProperties.
			// https://github.com/losisin/helm-values-schema-json/issues/324
			name: "keep defs open when draft 2020",
			schema: &Schema{
				Type: "object",
				Ref:  "#/$defs/x",
				Defs: omap.Of(
					omap.E("x", &Schema{Type: "object", Properties: omap.Of(omap.E("fromRef", &Schema{Type: "string"}))}),
				),
			},
			noAdditionalProperties: true,
			draft:                  2020,
			want: &Schema{
				Type: "object",
				Ref:  "#/$defs/x",
				Defs: omap.Of(
					omap.E("x", &Schema{Type: "object", Properties: omap.Of(omap.E("fromRef", &Schema{Type: "string"}))}),
				),
				UnevaluatedProperties: SchemaFalse(),
				Properties:            omap.Of(omap.E("global", defaultGlobal())),
			},
		},

		{
			// An allOf branch is applied in place alongside its siblings, so closing it
			// would reject every property the other branches contribute. Nodes below it
			// that are reached through "properties" are still closed as usual.
			// https://github.com/losisin/helm-values-schema-json/issues/324
			name: "keep allOf branch open when draft 2020",
			schema: &Schema{
				Type: "object",
				AllOf: []*Schema{
					{Type: "object", Properties: omap.Of(omap.E("fromBranch", &Schema{Type: "object"}))},
				},
				Properties: omap.Of(omap.E("own", &Schema{Type: "string"})),
			},
			noAdditionalProperties: true,
			draft:                  2020,
			want: &Schema{
				AllOf: []*Schema{
					{Type: "object", Properties: omap.Of(
						omap.E("fromBranch", &Schema{Type: "object", AdditionalProperties: SchemaFalse()}),
					)},
				},
				Properties: omap.Of(
					omap.E("own", &Schema{Type: "string"}),
					omap.E("global", defaultGlobal()),
				),
				UnevaluatedProperties: SchemaFalse(),
			},
		},

		{
			// dependentSchemas is an in-place applicator too.
			// Bundling may inline a schema that uses it.
			name: "dependentSchemas uses unevaluatedProperties when draft 2020",
			schema: &Schema{
				Type: "object",
				DependentSchemas: omap.Of(
					omap.E("a", &Schema{Type: "object", Properties: omap.Of(omap.E("b", &Schema{Type: "string"}))}),
				),
			},
			noAdditionalProperties: true,
			draft:                  2020,
			want: &Schema{
				Type: "object",
				DependentSchemas: omap.Of(
					omap.E("a", &Schema{Type: "object", Properties: omap.Of(omap.E("b", &Schema{Type: "string"}))}),
				),
				UnevaluatedProperties: SchemaFalse(),
				Properties:            omap.Of(omap.E("global", defaultGlobal())),
			},
		},

		{
			// An explicitly set additionalProperties must be respected, not migrated to unevaluatedProperties.
			name:                   "respect explicit additionalProperties on ref node",
			schema:                 &Schema{Ref: "#", Type: "object", AdditionalProperties: SchemaTrue()},
			noAdditionalProperties: true,
			draft:                  2020,
			want:                   &Schema{Ref: "#", Type: "object", AdditionalProperties: SchemaTrue()},
		},
		{
			name:   "keep ref without fields when draft 7",
			schema: &Schema{Ref: "#"},
			draft:  7,
			want:   &Schema{Ref: "#"},
		},
		{
			name:   "change ref with other fields to allOf when draft 7",
			schema: &Schema{Ref: "#", Type: "object"},
			draft:  7,
			want: &Schema{
				AllOf: []*Schema{
					{Type: "object"},
					{Ref: "#"},
				},
			},
		},
		{
			name: "preserve $defs at root when wrapping ref with allOf for draft 7",
			schema: &Schema{
				Ref:  "#",
				Type: "object",
				Defs: omap.Of(
					omap.E("foo", &Schema{Type: "string"}),
					omap.E("bar", &Schema{Type: "integer"}),
				),
			},
			draft: 7,
			want: &Schema{
				AllOf: []*Schema{
					{Type: "object"},
					{Ref: "#"},
				},
				Defs: omap.Of(
					omap.E("foo", &Schema{Type: "string"}),
					omap.E("bar", &Schema{Type: "integer"}),
				),
			},
		},
		{
			name: "preserve definitions at root when wrapping ref with allOf for draft 7",
			schema: &Schema{
				Ref:  "foo.json",
				Type: "object",
				Definitions: omap.Of(
					omap.E("myDef", &Schema{Type: "boolean"}),
				),
			},
			draft: 7,
			want: &Schema{
				AllOf: []*Schema{
					{Type: "object"},
					{Ref: "foo.json"},
				},
				Definitions: omap.Of(
					omap.E("myDef", &Schema{Type: "boolean"}),
				),
			},
		},
		{
			name: "preserve both $defs and definitions at root when wrapping ref with allOf for draft 7",
			schema: &Schema{
				Ref:  "bar.json",
				Type: "object",
				Properties: omap.Of(
					omap.E("name", &Schema{Type: "string"}),
				),
				Defs: omap.Of(
					omap.E("foo", &Schema{Type: "string"}),
				),
				Definitions: omap.Of(
					omap.E("myDef", &Schema{Type: "boolean"}),
				),
			},
			draft: 7,
			want: &Schema{
				AllOf: []*Schema{
					{
						Type: "object",
						Properties: omap.Of(
							omap.E("name", &Schema{Type: "string"}),
						),
					},
					{Ref: "bar.json"},
				},
				Defs: omap.Of(
					omap.E("foo", &Schema{Type: "string"}),
				),
				Definitions: omap.Of(
					omap.E("myDef", &Schema{Type: "boolean"}),
				),
			},
		},
		{
			name: "update internal references when wrapping for draft 7",
			schema: &Schema{
				Ref:  "external.json",
				Type: "object",
				Properties: omap.Of(
					omap.E("foo", &Schema{Type: "string"}),
					omap.E("bar", &Schema{Ref: "#/properties/foo"}),
				),
			},
			draft: 7,
			want: &Schema{
				AllOf: []*Schema{
					{
						Type: "object",
						Properties: omap.Of(
							omap.E("foo", &Schema{Type: "string"}),
							omap.E("bar", &Schema{Ref: "#/allOf/0/properties/foo"}),
						),
					},
					{Ref: "external.json"},
				},
			},
		},
		{
			name: "update deeper nested internal references when wrapping for draft 7",
			schema: &Schema{
				Ref:  "external.json",
				Type: "object",
				Properties: omap.Of(
					omap.E("foo", &Schema{
						Type: "object",
						Properties: omap.Of(
							omap.E("lorem", &Schema{Type: "string"}),
						),
					}),
					omap.E("bar", &Schema{
						Items: &Schema{Ref: "#/properties/foo/properties/lorem"},
					}),
				),
			},
			draft: 7,
			want: &Schema{
				AllOf: []*Schema{
					{
						Type: "object",
						Properties: omap.Of(
							omap.E("foo", &Schema{
								Type: "object",
								Properties: omap.Of(
									omap.E("lorem", &Schema{Type: "string"}),
								),
							}),
							omap.E("bar", &Schema{
								Items: &Schema{Ref: "#/allOf/0/properties/foo/properties/lorem"},
							}),
						),
					},
					{Ref: "external.json"},
				},
			},
		},
		{
			name: "keep $defs references at root when wrapping for draft 7",
			schema: &Schema{
				Ref:  "external.json",
				Type: "object",
				Properties: omap.Of(
					omap.E("foo", &Schema{Ref: "#/$defs/myDef"}),
				),
				Defs: omap.Of(
					omap.E("myDef", &Schema{Type: "string"}),
				),
			},
			draft: 7,
			want: &Schema{
				AllOf: []*Schema{
					{
						Type: "object",
						Properties: omap.Of(
							omap.E("foo", &Schema{Ref: "#/$defs/myDef"}), // Should NOT be updated
						),
					},
					{Ref: "external.json"},
				},
				Defs: omap.Of(
					omap.E("myDef", &Schema{Type: "string"}),
				),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.draft == 0 {
				tt.draft = 2020
			}
			err := ensureCompliant(tt.schema, tt.noAdditionalProperties, false, tt.draft)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			testutil.Equal(t, tt.want, tt.schema)
		})
	}
}

func TestEnsureCompliant_recursive(t *testing.T) {
	recursiveSchema := &Schema{}
	recursiveSchema.Properties = omap.Of(
		omap.E("circular", recursiveSchema),
	)

	tests := []struct {
		name   string
		schema *Schema
	}{
		{
			name:   "recursive items",
			schema: &Schema{Items: recursiveSchema},
		},
		{
			name:   "recursive properties",
			schema: &Schema{Properties: omap.Of(omap.E("circular", recursiveSchema))},
		},
		{
			name:   "recursive patternProperties",
			schema: &Schema{PatternProperties: omap.Of(omap.E("circular", recursiveSchema))},
		},
		{
			name:   "recursive defs",
			schema: &Schema{Defs: omap.Of(omap.E("circular", recursiveSchema))},
		},
		{
			name:   "recursive definitions",
			schema: &Schema{Definitions: omap.Of(omap.E("circular", recursiveSchema))},
		},
		{
			name:   "recursive allOf",
			schema: &Schema{AllOf: []*Schema{recursiveSchema}},
		},
		{
			name:   "recursive anyOf",
			schema: &Schema{AnyOf: []*Schema{recursiveSchema}},
		},
		{
			name:   "recursive oneOf",
			schema: &Schema{OneOf: []*Schema{recursiveSchema}},
		},
		{
			name:   "recursive not",
			schema: &Schema{Not: recursiveSchema},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ensureCompliant(tc.schema, false, false, 2020)
			assert.Error(t, err)
		})
	}
}

func TestUpdateRefK8sAlias(t *testing.T) {
	tests := []struct {
		name        string
		schema      *Schema
		urlTemplate string
		version     string
		wantErr     string
		want        *Schema
	}{
		{
			name:   "empty schema",
			schema: &Schema{},
			want:   &Schema{},
		},
		{
			name:        "with trailing slash",
			urlTemplate: "http://example.com/{{ .K8sSchemaVersion }}/",
			version:     "v1.2.3",
			schema: &Schema{
				Items: &Schema{Ref: "$k8s/foobar.json"},
			},
			want: &Schema{
				Items: &Schema{Ref: "http://example.com/v1.2.3/foobar.json"},
			},
		},
		{
			name:        "without trailing slash",
			urlTemplate: "http://example.com/{{ .K8sSchemaVersion }}",
			version:     "v1.2.3",
			schema: &Schema{
				Items: &Schema{Ref: "$k8s/foobar.json"},
			},
			want: &Schema{
				Items: &Schema{Ref: "http://example.com/v1.2.3/foobar.json"},
			},
		},
		{
			name:        "with fragment",
			urlTemplate: "http://example.com/{{ .K8sSchemaVersion }}",
			version:     "v1.2.3",
			schema: &Schema{
				Items: &Schema{Ref: "$k8s/foobar.json#/properties/foo"},
			},
			want: &Schema{
				Items: &Schema{Ref: "http://example.com/v1.2.3/foobar.json#/properties/foo"},
			},
		},

		{
			name:        "missing version",
			urlTemplate: "http://example.com/{{ .K8sSchemaVersion }}",
			version:     "",
			schema: &Schema{
				Items: &Schema{Ref: "$k8s/foobar.json#/properties/foo"},
			},
			wantErr: "/items: must set k8sSchemaVersion config",
		},
		{
			name:        "invalid template",
			urlTemplate: "http://example.com/{{",
			version:     "v1.2.3",
			schema: &Schema{
				Items: &Schema{Ref: "$k8s/foobar.json#/properties/foo"},
			},
			wantErr: "/items: parse k8sSchemaURL template: template: :1: unclosed action",
		},
		{
			name:        "invalid variable",
			urlTemplate: "http://example.com/{{ .Foobar }}",
			version:     "v1.2.3",
			schema: &Schema{
				Items: &Schema{Ref: "$k8s/foobar.json#/properties/foo"},
			},
			wantErr: "can't evaluate field Foobar in type",
		},
		{
			name:        "invalid ref",
			urlTemplate: "http://example.com/{{ .K8sSchemaVersion }}",
			version:     "v1.2.3",
			schema: &Schema{
				Items: &Schema{Ref: "$k8s/#/properties/foo"},
			},
			wantErr: "/items: invalid $k8s schema alias: must have a path but only got \"$k8s/#/properties/foo\"",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := updateRefK8sAlias(tt.schema, tt.urlTemplate, tt.version)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			testutil.Equal(t, tt.want, tt.schema)
		})
	}
}

func TestAddMissingGlobalProperty(t *testing.T) {
	tests := []struct {
		name   string
		schema *Schema
		want   *Schema
	}{
		{name: "nil", schema: nil, want: nil},
		{name: "empty", schema: &Schema{}, want: &Schema{}},
		{name: "bool/true", schema: SchemaTrue(), want: SchemaTrue()},
		{name: "bool/false", schema: SchemaTrue(), want: SchemaTrue()},

		{
			name:   "add when no additional properties",
			schema: &Schema{AdditionalProperties: SchemaFalse()},
			want: &Schema{
				AdditionalProperties: SchemaFalse(),
				Properties: omap.Of(
					omap.E("global", defaultGlobal()),
				),
			},
		},
		{
			name:   "dont add when allowing additional properties",
			schema: &Schema{AdditionalProperties: SchemaTrue()},
			want:   &Schema{AdditionalProperties: SchemaTrue()},
		},
		{
			name:   "add when additional properties doesnt allow objects",
			schema: &Schema{AdditionalProperties: &Schema{Type: "string"}},
			want: &Schema{
				AdditionalProperties: &Schema{Type: "string"},
				Properties: omap.Of(
					omap.E("global", defaultGlobal()),
				),
			},
		},
		{
			name:   "dont add additional properties allows objects",
			schema: &Schema{AdditionalProperties: &Schema{Type: []any{"string", "object"}}},
			want:   &Schema{AdditionalProperties: &Schema{Type: []any{"string", "object"}}},
		},
		{
			name:   "dont add additional properties allows any type",
			schema: &Schema{AdditionalProperties: &Schema{Type: nil}},
			want:   &Schema{AdditionalProperties: &Schema{Type: nil}},
		},

		{
			name: "dont add when global is already set",
			schema: &Schema{
				AdditionalProperties: SchemaFalse(),
				Properties: omap.Of(
					omap.E("global", &Schema{Description: "foobar"}),
				),
			},
			want: &Schema{
				AdditionalProperties: SchemaFalse(),
				Properties: omap.Of(
					omap.E("global", &Schema{Description: "foobar"}),
				),
			},
		},

		{
			// We practically ignore $ref here. It might allow/disallow "global",
			// but that's too convoluted to check for.
			name:   "dont add even though ref might disallow additional properties",
			schema: &Schema{Ref: "foobar.json"},
			want:   &Schema{Ref: "foobar.json"},
		},
		{
			// We practically ignore $ref here. It might allow/disallow "global",
			// but that's too convoluted to check for.
			name: "add even though ref might add global property",
			schema: &Schema{
				Ref:                  "foobar.json",
				AdditionalProperties: SchemaFalse(),
			},
			want: &Schema{
				Ref:                  "foobar.json",
				AdditionalProperties: SchemaFalse(),
				Properties: omap.Of(
					omap.E("global", defaultGlobal()),
				),
			},
		},

		{
			// A node whose properties come from an in-place applicator is closed with
			// unevaluatedProperties instead, which rejects Helm's "global" key just
			// the same. https://github.com/losisin/helm-values-schema-json/issues/317
			name: "add when unevaluated properties disallows additional",
			schema: &Schema{
				Ref:                   "foobar.json",
				UnevaluatedProperties: SchemaFalse(),
			},
			want: &Schema{
				Ref:                   "foobar.json",
				UnevaluatedProperties: SchemaFalse(),
				Properties: omap.Of(
					omap.E("global", defaultGlobal()),
				),
			},
		},
		{
			name:   "dont add when unevaluated properties allows additional",
			schema: &Schema{Ref: "foobar.json", UnevaluatedProperties: SchemaTrue()},
			want:   &Schema{Ref: "foobar.json", UnevaluatedProperties: SchemaTrue()},
		},
		{
			name:   "dont add when unevaluated properties allows objects",
			schema: &Schema{Ref: "foobar.json", UnevaluatedProperties: &Schema{Type: []any{"string", "object"}}},
			want:   &Schema{Ref: "foobar.json", UnevaluatedProperties: &Schema{Type: []any{"string", "object"}}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			addMissingGlobalProperty(tt.schema)
			testutil.Equal(t, tt.want, tt.schema)
		})
	}
}

func TestApplyMarkdownDescription(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		schema  *Schema
		setting MarkdownDescription
		want    *Schema
	}{
		{
			name:    "empty schema",
			schema:  &Schema{},
			setting: MarkdownDescriptionOnly,
			want:    &Schema{},
		},
		{
			name:    "keep",
			setting: MarkdownDescriptionKeep,
			schema: &Schema{
				Description: "desc", MarkdownDescription: "md",
				Items:           &Schema{Description: "foo"},
				AdditionalItems: &Schema{MarkdownDescription: "bar"},
			},
			want: &Schema{
				Description: "desc", MarkdownDescription: "md",
				Items:           &Schema{Description: "foo"},
				AdditionalItems: &Schema{MarkdownDescription: "bar"},
			},
		},
		{
			name:    "copy",
			setting: MarkdownDescriptionCopy,
			schema: &Schema{
				Description: "desc", MarkdownDescription: "md",
				Items:           &Schema{Description: "foo"},
				AdditionalItems: &Schema{MarkdownDescription: "bar"},
			},
			want: &Schema{
				Description: "desc", MarkdownDescription: "md",
				Items: &Schema{
					Description: "foo", MarkdownDescription: "foo",
				},
				AdditionalItems: &Schema{MarkdownDescription: "bar"},
			},
		},
		{
			name:    "only",
			setting: MarkdownDescriptionOnly,
			schema: &Schema{
				Description: "desc", MarkdownDescription: "md",
				Items:           &Schema{Description: "foo"},
				AdditionalItems: &Schema{MarkdownDescription: "bar"},
			},
			want: &Schema{
				MarkdownDescription: "md",
				Items: &Schema{
					MarkdownDescription: "foo",
				},
				AdditionalItems: &Schema{MarkdownDescription: "bar"},
			},
		},
		{
			name:    "drop",
			setting: MarkdownDescriptionDrop,
			schema: &Schema{
				Description: "desc", MarkdownDescription: "md",
				Items:           &Schema{Description: "foo"},
				AdditionalItems: &Schema{MarkdownDescription: "bar"},
			},
			want: &Schema{
				Description:     "desc",
				Items:           &Schema{Description: "foo"},
				AdditionalItems: &Schema{},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			applyMarkdownDescription(test.schema, test.setting)
			testutil.Equal(t, test.want, test.schema)
		})
	}
}

func TestIsAppliedInPlace(t *testing.T) {
	t.Parallel()
	t.Run("nil ptr", func(t *testing.T) {
		got := isAppliedInPlace(nil)
		testutil.Equal(t, false, got)
	})

	tests := []struct {
		prop string
		want bool
	}{
		{"allOf", true},
		{"anyOf", true},
		{"oneOf", true},
		{"not", true},
		{"if", true},
		{"then", true},
		{"else", true},
		{"dependentSchemas", true},
		{"$defs", true},
		{"definitions", true},

		{"default", false},
		{"items", false},
		{"const", false},

		{"foobar", false},
	}

	for _, test := range tests {
		t.Run(test.prop, func(t *testing.T) {
			t.Parallel()
			t.Run("only", func(t *testing.T) {
				got := isAppliedInPlace(NewPtr(test.prop))
				testutil.Equal(t, test.want, got)
			})
			t.Run("longer path", func(t *testing.T) {
				got := isAppliedInPlace(NewPtr(test.prop, "items", "default"))
				testutil.Equal(t, test.want, got)
			})
		})
	}
}
