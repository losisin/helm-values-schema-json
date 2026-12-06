package pkg

import (
	"testing"

	"github.com/losisin/helm-values-schema-json/v3/internal/omap"
	"github.com/losisin/helm-values-schema-json/v3/internal/testutil"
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
			src:  &Schema{Type: TypeString},
			want: &Schema{Type: TypeString},
		},
		{
			name: "src nil",
			dest: &Schema{Type: TypeString},
			src:  nil,
			want: &Schema{Type: TypeString},
		},
		{
			name: "both non-nil same type",
			dest: &Schema{Type: TypeObject},
			src:  &Schema{Type: TypeObject},
			want: &Schema{Type: TypeObject},
		},
		{
			name: "both non-nil different type",
			dest: &Schema{Type: TypeObject},
			src:  &Schema{Type: TypeString},
			want: &Schema{Type: TypeString},
		},
		{
			name: "nested properties",
			dest: &Schema{Type: TypeObject, Properties: omap.Of(
				omap.E("foo", &Schema{Type: TypeInteger}),
			)},
			src: &Schema{Type: TypeObject, PatternProperties: omap.Of(
				omap.E("^[a-z]$", &Schema{Type: TypeInteger}),
			)},
			want: &Schema{
				Type: TypeObject, Properties: omap.Of(
					omap.E("foo", &Schema{Type: TypeInteger}),
				), PatternProperties: omap.Of(
					omap.E("^[a-z]$", &Schema{Type: TypeInteger}),
				),
			},
		},
		{
			name: "items",
			dest: &Schema{Type: TypeArray, Items: &Schema{Type: TypeString}},
			src:  &Schema{Type: TypeArray, Items: &Schema{Type: TypeString}},
			want: &Schema{Type: TypeArray, Items: &Schema{Type: TypeString}},
		},
		{
			name: "merge existing properties",
			dest: &Schema{
				Type: TypeObject,
				Properties: omap.Of(
					omap.E("shared", &Schema{Type: TypeInteger}),
				),
			},
			src: &Schema{
				Type: TypeObject,
				Properties: omap.Of(
					omap.E("shared", &Schema{Type: TypeString, MinLength: new(uint64(1))}),
				),
			},
			want: &Schema{
				Type: TypeObject,
				Properties: omap.Of(
					omap.E("shared", &Schema{Type: TypeString, MinLength: new(uint64(1))}),
				),
			},
		},
		{
			name: "merge multiple defs",
			dest: &Schema{
				Type: TypeObject,
				Defs: omap.Of(
					omap.E("file:a.json", &Schema{Type: TypeObject}),
				),
			},
			src: &Schema{
				Type: TypeObject,
				Defs: omap.Of(
					omap.E("file:b.json", &Schema{Type: TypeInteger}),
				),
			},
			want: &Schema{
				Type: TypeObject,
				Defs: omap.Of(
					omap.E("file:a.json", &Schema{Type: TypeObject}),
					omap.E("file:b.json", &Schema{Type: TypeInteger}),
				),
			},
		},
		{
			name: "merge existing defs",
			dest: &Schema{
				Type: TypeObject,
				Defs: omap.Of(
					omap.E("shared", &Schema{Type: TypeInteger}),
				),
			},
			src: &Schema{
				Type: TypeObject,
				Defs: omap.Of(
					omap.E("shared", &Schema{Type: TypeString, MinLength: new(uint64(1))}),
				),
			},
			want: &Schema{
				Type: TypeObject,
				Defs: omap.Of(
					omap.E("shared", &Schema{Type: TypeString, MinLength: new(uint64(1))}),
				),
			},
		},
		{
			name: "numeric properties",
			dest: &Schema{Type: TypeInteger, MultipleOf: new(float64(2)), Minimum: new(float64(1)), Maximum: new(float64(10))},
			src:  &Schema{Type: TypeInteger, MultipleOf: new(float64(2)), Minimum: new(float64(1)), Maximum: new(float64(10))},
			want: &Schema{Type: TypeInteger, MultipleOf: new(float64(2)), Minimum: new(float64(1)), Maximum: new(float64(10))},
		},
		{
			name: "string properties",
			dest: &Schema{Type: TypeString, Pattern: "^abc", MinLength: new(uint64(1)), MaxLength: new(uint64(10))},
			src:  &Schema{Type: TypeString, Pattern: "^abc", MinLength: new(uint64(1)), MaxLength: new(uint64(10))},
			want: &Schema{Type: TypeString, Pattern: "^abc", MinLength: new(uint64(1)), MaxLength: new(uint64(10))},
		},
		{
			name: "array properties",
			dest: &Schema{Type: TypeArray, Items: &Schema{Type: TypeString}, AdditionalItems: &Schema{Type: TypeString}, MinItems: new(uint64(1)), MaxItems: new(uint64(10)), UniqueItems: true},
			src:  &Schema{Type: TypeArray, Items: &Schema{Type: TypeString}, AdditionalItems: &Schema{Type: TypeString}, MinItems: new(uint64(1)), MaxItems: new(uint64(10)), UniqueItems: true},
			want: &Schema{Type: TypeArray, Items: &Schema{Type: TypeString}, AdditionalItems: &Schema{Type: TypeString}, MinItems: new(uint64(1)), MaxItems: new(uint64(10)), UniqueItems: true},
		},
		{
			name: "object properties",
			dest: &Schema{Type: TypeObject, MinProperties: new(uint64(1)), MaxProperties: new(uint64(10)), PatternProperties: omap.Of(omap.E("^.$", &Schema{Type: TypeString})), AdditionalProperties: SchemaFalse(), UnevaluatedProperties: SchemaFalse()},
			src:  &Schema{Type: TypeObject, MinProperties: new(uint64(1)), MaxProperties: new(uint64(10)), PatternProperties: omap.Of(omap.E("^.$", &Schema{Type: TypeString})), AdditionalProperties: SchemaFalse(), UnevaluatedProperties: SchemaFalse()},
			want: &Schema{Type: TypeObject, MinProperties: new(uint64(1)), MaxProperties: new(uint64(10)), PatternProperties: omap.Of(omap.E("^.$", &Schema{Type: TypeString})), AdditionalProperties: SchemaFalse(), UnevaluatedProperties: SchemaFalse()},
		},
		{
			name: "meta-data properties",
			dest: &Schema{Type: TypeObject, Title: "My Title", Description: "My description", ReadOnly: true, Default: "default value", Const: "const value", ID: "http://example.com/schema", Ref: "schema/product.json", Schema: "https://my-schema", Comment: "Old comment", Examples: []any{"foo", 1}},
			src:  &Schema{Type: TypeObject, Title: "My Title", Description: "My description", ReadOnly: true, Default: "default value", Const: "const value", ID: "http://example.com/schema", Ref: "schema/product.json", Schema: "https://my-schema", Comment: "New comment", Examples: []any{"bar"}},
			want: &Schema{Type: TypeObject, Title: "My Title", Description: "My description", ReadOnly: true, Default: "default value", Const: "const value", ID: "http://example.com/schema", Ref: "schema/product.json", Schema: "https://my-schema", Comment: "New comment", Examples: []any{"bar"}},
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
			dest: &Schema{Type: TypeObject},
			src:  &Schema{Type: TypeObject, AllOf: []*Schema{{Type: TypeString}}},
			want: &Schema{Type: TypeObject, AllOf: []*Schema{{Type: TypeString}}},
		},
		{
			name: "anyOf",
			dest: &Schema{Type: TypeObject},
			src:  &Schema{Type: TypeObject, AnyOf: []*Schema{{Type: TypeString}}},
			want: &Schema{Type: TypeObject, AnyOf: []*Schema{{Type: TypeString}}},
		},
		{
			name: "oneOf",
			dest: &Schema{Type: TypeObject},
			src:  &Schema{Type: TypeObject, OneOf: []*Schema{{Type: TypeString}}},
			want: &Schema{Type: TypeObject, OneOf: []*Schema{{Type: TypeString}}},
		},
		{
			name: "not",
			dest: &Schema{Type: TypeObject},
			src:  &Schema{Type: TypeObject, Not: &Schema{Type: TypeString}},
			want: &Schema{Type: TypeObject, Not: &Schema{Type: TypeString}},
		},
		{
			name: "if",
			dest: &Schema{Type: TypeObject},
			src:  &Schema{Type: TypeObject, If: &Schema{Type: TypeString}},
			want: &Schema{Type: TypeObject, If: &Schema{Type: TypeString}},
		},
		{
			name: "then",
			dest: &Schema{Type: TypeObject},
			src:  &Schema{Type: TypeObject, Then: &Schema{Type: TypeString}},
			want: &Schema{Type: TypeObject, Then: &Schema{Type: TypeString}},
		},
		{
			name: "else",
			dest: &Schema{Type: TypeObject},
			src:  &Schema{Type: TypeObject, Else: &Schema{Type: TypeString}},
			want: &Schema{Type: TypeObject, Else: &Schema{Type: TypeString}},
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
			name: "Nullable from src",
			dest: &Schema{Nullable: new(true)},
			src:  &Schema{Nullable: new(false)},
			want: &Schema{Nullable: new(false)},
		},
		{
			name: "Nullable kept when src unset",
			dest: &Schema{Nullable: new(true)},
			src:  &Schema{},
			want: &Schema{Nullable: new(true)},
		},
		{
			name: "HasNonNullValue",
			dest: &Schema{HasNonNullValue: true},
			src:  &Schema{HasNonNullValue: false},
			want: &Schema{HasNonNullValue: true},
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
			name: "override additionalProperties",
			schema: &Schema{
				Type:                 TypeObject,
				AdditionalProperties: nil,
			},
			noAdditionalProperties: true,
			want: &Schema{
				Type:                 TypeObject,
				AdditionalProperties: SchemaFalse(),

				// accidentally testing the "add default global" code here too
				Properties: omap.Of(omap.E("global", defaultGlobal())),
			},
		},

		{
			name: "keep additionalProperties when not object",
			schema: &Schema{
				Type:                 TypeArray,
				AdditionalProperties: &Schema{ID: "foo"},
			},
			noAdditionalProperties: true,
			want: &Schema{
				Type:                 TypeArray,
				AdditionalProperties: &Schema{ID: "foo"},
			},
		},

		{
			name: "keep additionalProperties when config not enabled",
			schema: &Schema{
				Type:                 TypeObject,
				AdditionalProperties: &Schema{ID: "foo"},
			},
			noAdditionalProperties: false,
			want: &Schema{
				Type:                 TypeObject,
				AdditionalProperties: &Schema{ID: "foo"},
			},
		},

		{
			name:   "unset type when allOf",
			schema: &Schema{Type: TypeObject, AllOf: []*Schema{{ID: "foo"}}},
			want:   &Schema{AllOf: []*Schema{{ID: "foo"}}},
		},
		{
			name:   "unset type when anyOf",
			schema: &Schema{Type: TypeObject, AnyOf: []*Schema{{ID: "foo"}}},
			want:   &Schema{AnyOf: []*Schema{{ID: "foo"}}},
		},
		{
			name:   "unset type when oneOf",
			schema: &Schema{Type: TypeObject, OneOf: []*Schema{{ID: "foo"}}},
			want:   &Schema{OneOf: []*Schema{{ID: "foo"}}},
		},
		{
			name:   "unset type when not",
			schema: &Schema{Type: TypeObject, Not: &Schema{ID: "foo"}},
			want:   &Schema{Not: &Schema{ID: "foo"}},
		},

		{
			name:   "keep ref with other fields when draft 2019",
			schema: &Schema{Ref: "#", Type: TypeObject},
			draft:  2019,
			want:   &Schema{Ref: "#", Type: TypeObject},
		},

		{
			// A $ref contributes properties that additionalProperties cannot see,
			// so closing the node must use unevaluatedProperties (draft 2019-09+).
			// https://github.com/losisin/helm-values-schema-json/issues/317
			name:                   "ref uses unevaluatedProperties when draft 2020",
			schema:                 &Schema{Ref: "#/$defs/x", Type: TypeObject},
			noAdditionalProperties: true,
			draft:                  2020,
			want: &Schema{
				Ref:                   "#/$defs/x",
				Type:                  TypeObject,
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
			schema:                 &Schema{Type: TypeObject, AllOf: []*Schema{{Ref: "#/$defs/x"}}},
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
			schema:                 &Schema{Ref: "#/$defs/x", Type: TypeObject},
			noAdditionalProperties: true,
			draft:                  2019,
			want: &Schema{
				Ref:                   "#/$defs/x",
				Type:                  TypeObject,
				UnevaluatedProperties: SchemaFalse(),
				Properties:            omap.Of(omap.E("global", defaultGlobal())),
			},
		},

		{
			// draft <= 7 has no "unevaluatedProperties", so the node is left open
			// instead of being closed wrongly.
			name:                   "ref stays open when draft 7",
			schema:                 &Schema{Ref: "#", Type: TypeObject},
			noAdditionalProperties: true,
			draft:                  7,
			want: &Schema{
				AllOf: []*Schema{
					{Type: TypeObject},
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
				Type: TypeObject,
				Ref:  "#/$defs/x",
				Defs: omap.Of(
					omap.E("x", &Schema{Type: TypeObject, Properties: omap.Of(omap.E("fromRef", &Schema{Type: TypeString}))}),
				),
			},
			noAdditionalProperties: true,
			draft:                  2020,
			want: &Schema{
				Type: TypeObject,
				Ref:  "#/$defs/x",
				Defs: omap.Of(
					omap.E("x", &Schema{Type: TypeObject, Properties: omap.Of(omap.E("fromRef", &Schema{Type: TypeString}))}),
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
				Type: TypeObject,
				AllOf: []*Schema{
					{Type: TypeObject, Properties: omap.Of(omap.E("fromBranch", &Schema{Type: TypeObject}))},
				},
				Properties: omap.Of(omap.E("own", &Schema{Type: TypeString})),
			},
			noAdditionalProperties: true,
			draft:                  2020,
			want: &Schema{
				AllOf: []*Schema{
					{Type: TypeObject, Properties: omap.Of(
						omap.E("fromBranch", &Schema{Type: TypeObject, AdditionalProperties: SchemaFalse()}),
					)},
				},
				Properties: omap.Of(
					omap.E("own", &Schema{Type: TypeString}),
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
				Type: TypeObject,
				DependentSchemas: omap.Of(
					omap.E("a", &Schema{Type: TypeObject, Properties: omap.Of(omap.E("b", &Schema{Type: TypeString}))}),
				),
			},
			noAdditionalProperties: true,
			draft:                  2020,
			want: &Schema{
				Type: TypeObject,
				DependentSchemas: omap.Of(
					omap.E("a", &Schema{Type: TypeObject, Properties: omap.Of(omap.E("b", &Schema{Type: TypeString}))}),
				),
				UnevaluatedProperties: SchemaFalse(),
				Properties:            omap.Of(omap.E("global", defaultGlobal())),
			},
		},

		{
			// An explicitly set additionalProperties must be respected, not migrated to unevaluatedProperties.
			name:                   "respect explicit additionalProperties on ref node",
			schema:                 &Schema{Ref: "#", Type: TypeObject, AdditionalProperties: SchemaTrue()},
			noAdditionalProperties: true,
			draft:                  2020,
			want:                   &Schema{Ref: "#", Type: TypeObject, AdditionalProperties: SchemaTrue()},
		},
		{
			name:   "keep ref without fields when draft 7",
			schema: &Schema{Ref: "#"},
			draft:  7,
			want:   &Schema{Ref: "#"},
		},
		{
			name:   "change ref with other fields to allOf when draft 7",
			schema: &Schema{Ref: "#", Type: TypeObject},
			draft:  7,
			want: &Schema{
				AllOf: []*Schema{
					{Type: TypeObject},
					{Ref: "#"},
				},
			},
		},
		{
			name: "preserve $defs at root when wrapping ref with allOf for draft 7",
			schema: &Schema{
				Ref:  "#",
				Type: TypeObject,
				Defs: omap.Of(
					omap.E("foo", &Schema{Type: TypeString}),
					omap.E("bar", &Schema{Type: TypeInteger}),
				),
			},
			draft: 7,
			want: &Schema{
				AllOf: []*Schema{
					{Type: TypeObject},
					{Ref: "#"},
				},
				Defs: omap.Of(
					omap.E("foo", &Schema{Type: TypeString}),
					omap.E("bar", &Schema{Type: TypeInteger}),
				),
			},
		},
		{
			name: "preserve definitions at root when wrapping ref with allOf for draft 7",
			schema: &Schema{
				Ref:  "foo.json",
				Type: TypeObject,
				Definitions: omap.Of(
					omap.E("myDef", &Schema{Type: TypeBoolean}),
				),
			},
			draft: 7,
			want: &Schema{
				AllOf: []*Schema{
					{Type: TypeObject},
					{Ref: "foo.json"},
				},
				Definitions: omap.Of(
					omap.E("myDef", &Schema{Type: TypeBoolean}),
				),
			},
		},
		{
			name: "preserve both $defs and definitions at root when wrapping ref with allOf for draft 7",
			schema: &Schema{
				Ref:  "bar.json",
				Type: TypeObject,
				Properties: omap.Of(
					omap.E("name", &Schema{Type: TypeString}),
				),
				Defs: omap.Of(
					omap.E("foo", &Schema{Type: TypeString}),
				),
				Definitions: omap.Of(
					omap.E("myDef", &Schema{Type: TypeBoolean}),
				),
			},
			draft: 7,
			want: &Schema{
				AllOf: []*Schema{
					{
						Type: TypeObject,
						Properties: omap.Of(
							omap.E("name", &Schema{Type: TypeString}),
						),
					},
					{Ref: "bar.json"},
				},
				Defs: omap.Of(
					omap.E("foo", &Schema{Type: TypeString}),
				),
				Definitions: omap.Of(
					omap.E("myDef", &Schema{Type: TypeBoolean}),
				),
			},
		},
		{
			name: "update internal references when wrapping for draft 7",
			schema: &Schema{
				Ref:  "external.json",
				Type: TypeObject,
				Properties: omap.Of(
					omap.E("foo", &Schema{Type: TypeString}),
					omap.E("bar", &Schema{Ref: "#/properties/foo"}),
				),
			},
			draft: 7,
			want: &Schema{
				AllOf: []*Schema{
					{
						Type: TypeObject,
						Properties: omap.Of(
							omap.E("foo", &Schema{Type: TypeString}),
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
				Type: TypeObject,
				Properties: omap.Of(
					omap.E("foo", &Schema{
						Type: TypeObject,
						Properties: omap.Of(
							omap.E("lorem", &Schema{Type: TypeString}),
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
						Type: TypeObject,
						Properties: omap.Of(
							omap.E("foo", &Schema{
								Type: TypeObject,
								Properties: omap.Of(
									omap.E("lorem", &Schema{Type: TypeString}),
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
				Type: TypeObject,
				Properties: omap.Of(
					omap.E("foo", &Schema{Ref: "#/$defs/myDef"}),
				),
				Defs: omap.Of(
					omap.E("myDef", &Schema{Type: TypeString}),
				),
			},
			draft: 7,
			want: &Schema{
				AllOf: []*Schema{
					{
						Type: TypeObject,
						Properties: omap.Of(
							omap.E("foo", &Schema{Ref: "#/$defs/myDef"}), // Should NOT be updated
						),
					},
					{Ref: "external.json"},
				},
				Defs: omap.Of(
					omap.E("myDef", &Schema{Type: TypeString}),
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
			schema: &Schema{AdditionalProperties: &Schema{Type: TypeString}},
			want: &Schema{
				AdditionalProperties: &Schema{Type: TypeString},
				Properties: omap.Of(
					omap.E("global", defaultGlobal()),
				),
			},
		},
		{
			name:   "dont add additional properties allows objects",
			schema: &Schema{AdditionalProperties: &Schema{Type: TypeString | TypeObject}},
			want:   &Schema{AdditionalProperties: &Schema{Type: TypeString | TypeObject}},
		},
		{
			name:   "dont add additional properties allows any type",
			schema: &Schema{AdditionalProperties: &Schema{Type: TypeUnset}},
			want:   &Schema{AdditionalProperties: &Schema{Type: TypeUnset}},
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
			schema: &Schema{Ref: "foobar.json", UnevaluatedProperties: &Schema{Type: TypeString | TypeObject}},
			want:   &Schema{Ref: "foobar.json", UnevaluatedProperties: &Schema{Type: TypeString | TypeObject}},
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

func nullableTestProp(schema *Schema) *Schema {
	return &Schema{Properties: omap.Of(omap.E("a", schema))}
}

func TestApplyNullable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		setting Nullable
		schema  *Schema
		want    *Schema
	}{
		{
			name:    "none keeps types",
			setting: NullableNone,
			schema:  nullableTestProp(&Schema{Type: TypeString}),
			want:    nullableTestProp(&Schema{Type: TypeString}),
		},
		{
			name:    "unset setting keeps types",
			setting: "",
			schema:  nullableTestProp(&Schema{Type: TypeString | TypeNull}),
			want:    nullableTestProp(&Schema{Type: TypeString | TypeNull}),
		},
		{
			name:    "auto adds null to properties with values",
			setting: NullableAuto,
			schema:  nullableTestProp(&Schema{Type: TypeString, HasNonNullValue: true}),
			want:    nullableTestProp(&Schema{Type: TypeString | TypeNull, HasNonNullValue: true}),
		},
		{
			name:    "auto skips properties without values",
			setting: NullableAuto,
			schema:  nullableTestProp(&Schema{Type: TypeString}),
			want:    nullableTestProp(&Schema{Type: TypeString}),
		},
		{
			name:    "auto keeps explicit nullable",
			setting: NullableAuto,
			schema:  nullableTestProp(&Schema{Type: TypeString, Nullable: new(true)}),
			want:    nullableTestProp(&Schema{Type: TypeString | TypeNull, Nullable: new(true)}),
		},
		{
			name:    "all skips root",
			setting: NullableAll,
			schema:  &Schema{Type: TypeObject, Ref: "root.json"},
			want:    &Schema{Type: TypeObject, Ref: "root.json"},
		},
		{
			name:    "all adds null to properties",
			setting: NullableAll,
			schema:  nullableTestProp(&Schema{Type: TypeString}),
			want:    nullableTestProp(&Schema{Type: TypeString | TypeNull}),
		},
		{
			name:    "all adds null to other object keys",
			setting: NullableAll,
			schema: &Schema{
				PatternProperties:     omap.Of(omap.E(".*", &Schema{Type: TypeString})),
				AdditionalProperties:  &Schema{Type: TypeString},
				UnevaluatedProperties: &Schema{Type: TypeString},
			},
			want: &Schema{
				PatternProperties:     omap.Of(omap.E(".*", &Schema{Type: TypeString | TypeNull})),
				AdditionalProperties:  &Schema{Type: TypeString | TypeNull},
				UnevaluatedProperties: &Schema{Type: TypeString | TypeNull},
			},
		},
		{
			name:    "all keeps unset type",
			setting: NullableAll,
			schema:  nullableTestProp(&Schema{Description: "any"}),
			want:    nullableTestProp(&Schema{Description: "any"}),
		},
		{
			name:    "explicit false removes null",
			setting: NullableAll,
			schema:  nullableTestProp(&Schema{Type: TypeString | TypeNull, Nullable: new(false)}),
			want:    nullableTestProp(&Schema{Type: TypeString, Nullable: new(false)}),
		},
		{
			name:    "explicit false adds all non-null",
			setting: NullableAll,
			schema:  nullableTestProp(&Schema{Type: TypeUnset, Nullable: new(false)}),
			want:    nullableTestProp(&Schema{Type: TypeArray | TypeBoolean | TypeInteger | TypeNumber | TypeObject | TypeString, Nullable: new(false)}),
		},
		{
			name:    "explicit true adds null",
			setting: NullableNone,
			schema:  nullableTestProp(&Schema{Type: TypeString, Nullable: new(true)}),
			want:    nullableTestProp(&Schema{Type: TypeString | TypeNull, Nullable: new(true)}),
		},
		{
			name:    "enum adds null",
			setting: NullableAll,
			schema: &Schema{Properties: omap.Of(
				omap.E("a", &Schema{Enum: []any{"a"}}),
				omap.E("b", &Schema{Enum: []any{"a", nil}}),
			)},
			want: &Schema{Properties: omap.Of(
				omap.E("a", &Schema{Enum: []any{"a", nil}}),
				omap.E("b", &Schema{Enum: []any{"a", nil}}),
			)},
		},
		{
			name:    "enum removes null",
			setting: NullableNone,
			schema: &Schema{Properties: omap.Of(
				omap.E("b", &Schema{Type: TypeString, Enum: []any{"a", nil}, Nullable: new(false)}),
			)},
			want: &Schema{Properties: omap.Of(
				omap.E("b", &Schema{Type: TypeString, Enum: []any{"a"}, Nullable: new(false)}),
			)},
		},
		{
			name:    "skips non-key keywords",
			setting: NullableAll,
			schema: &Schema{
				Not:              nullableTestProp(&Schema{Type: TypeString}),
				If:               nullableTestProp(&Schema{Type: TypeString}),
				Items:            nullableTestProp(&Schema{Type: TypeString}),
				PrefixItems:      []*Schema{nullableTestProp(&Schema{Type: TypeString})},
				Contains:         nullableTestProp(&Schema{Type: TypeString}),
				PropertyNames:    &Schema{Type: TypeString},
				DependentSchemas: omap.Of(omap.E("a", nullableTestProp(&Schema{Type: TypeString}))),
			},
			want: &Schema{
				Not:              nullableTestProp(&Schema{Type: TypeString}),
				If:               nullableTestProp(&Schema{Type: TypeString}),
				Items:            nullableTestProp(&Schema{Type: TypeString}),
				PrefixItems:      []*Schema{nullableTestProp(&Schema{Type: TypeString})},
				Contains:         nullableTestProp(&Schema{Type: TypeString}),
				PropertyNames:    &Schema{Type: TypeString},
				DependentSchemas: omap.Of(omap.E("a", nullableTestProp(&Schema{Type: TypeString}))),
			},
		},
		{
			name:    "array items only apply explicit nullable",
			setting: NullableAll,
			schema: &Schema{Items: &Schema{
				Type:     TypeObject,
				Nullable: new(true),
				Properties: omap.Of(
					omap.E("a", &Schema{Type: TypeString}),
					omap.E("b", &Schema{Type: TypeString | TypeNull, Nullable: new(false)}),
				),
			}},
			want: &Schema{Items: &Schema{
				Type:     TypeObject | TypeNull,
				Nullable: new(true),
				Properties: omap.Of(
					omap.E("a", &Schema{Type: TypeString}),
					omap.E("b", &Schema{Type: TypeString, Nullable: new(false)}),
				),
			}},
		},
		{
			name:    "bundled defs make properties nullable",
			setting: NullableAll,
			schema: &Schema{
				Defs:        omap.Of(omap.E("a", &Schema{Type: TypeObject, Properties: omap.Of(omap.E("b", &Schema{Type: TypeString}))})),
				Definitions: omap.Of(omap.E("a", &Schema{Type: TypeObject, Properties: omap.Of(omap.E("b", &Schema{Type: TypeString}))})),
			},
			want: &Schema{
				Defs:        omap.Of(omap.E("a", &Schema{Type: TypeObject, Properties: omap.Of(omap.E("b", &Schema{Type: TypeString | TypeNull}))})),
				Definitions: omap.Of(omap.E("a", &Schema{Type: TypeObject, Properties: omap.Of(omap.E("b", &Schema{Type: TypeString | TypeNull}))})),
			},
		},
		{
			name:    "required skips null",
			setting: NullableAll,
			schema: &Schema{Required: []string{"a"}, Properties: omap.Of(
				omap.E("a", &Schema{Type: TypeString}),
				omap.E("b", &Schema{Type: TypeString}),
				omap.E("c", &Schema{Type: TypeString, Nullable: new(true)}),
			)},
			want: &Schema{Required: []string{"a"}, Properties: omap.Of(
				omap.E("a", &Schema{Type: TypeString}),
				omap.E("b", &Schema{Type: TypeString | TypeNull}),
				omap.E("c", &Schema{Type: TypeString | TypeNull, Nullable: new(true)}),
			)},
		},
		{
			name:    "required only applies to properties",
			setting: NullableAll,
			schema:  &Schema{Required: []string{".*"}, PatternProperties: omap.Of(omap.E(".*", &Schema{Type: TypeString}))},
			want:    &Schema{Required: []string{".*"}, PatternProperties: omap.Of(omap.E(".*", &Schema{Type: TypeString | TypeNull}))},
		},
		{
			name:    "const skips null",
			setting: NullableAll,
			schema:  nullableTestProp(&Schema{Type: TypeString, Const: "x"}),
			want:    nullableTestProp(&Schema{Type: TypeString, Const: "x"}),
		},
		{
			name:    "const with explicit true wraps",
			setting: NullableAll,
			schema:  nullableTestProp(&Schema{Type: TypeString, Const: "x", Nullable: new(true)}),
			want: nullableTestProp(&Schema{
				Type:     TypeString | TypeNull,
				Nullable: new(true),
				AnyOf:    []*Schema{{Type: TypeNull}, {Type: TypeString, Const: "x"}},
			}),
		},
		{
			name:    "ref wraps",
			setting: NullableAll,
			schema:  nullableTestProp(&Schema{Ref: "foo.json", Type: TypeObject, Description: "foo"}),
			want: nullableTestProp(&Schema{
				Type:        TypeObject | TypeNull,
				Description: "foo",
				AnyOf:       []*Schema{{Type: TypeNull}, {Ref: "foo.json"}},
			}),
		},
		{
			name:    "dynamicRef wraps",
			setting: NullableAll,
			schema:  nullableTestProp(&Schema{DynamicRef: "#meta", DynamicRefReferrer: ReferrerDir("foo"), Type: TypeObject}),
			want: nullableTestProp(&Schema{
				Type:  TypeObject | TypeNull,
				AnyOf: []*Schema{{Type: TypeNull}, {DynamicRef: "#meta", DynamicRefReferrer: ReferrerDir("foo")}},
			}),
		},
		{
			name:    "recursiveRef wraps",
			setting: NullableAll,
			schema:  nullableTestProp(&Schema{RecursiveRef: "#", Type: TypeObject}),
			want: nullableTestProp(&Schema{
				Type:  TypeObject | TypeNull,
				AnyOf: []*Schema{{Type: TypeNull}, {RecursiveRef: "#"}},
			}),
		},
		{
			name:    "wrap drops null type",
			setting: NullableAll,
			schema:  nullableTestProp(&Schema{Type: TypeNull, If: &Schema{}}),
			want: nullableTestProp(&Schema{
				Type:  TypeNull,
				AnyOf: []*Schema{{Type: TypeNull}, {If: &Schema{}}},
			}),
		},
		{
			name:    "anyOf adds null branch",
			setting: NullableAll,
			schema:  nullableTestProp(&Schema{AnyOf: []*Schema{nullableTestProp(&Schema{Type: TypeString})}}),
			want: nullableTestProp(&Schema{AnyOf: []*Schema{
				nullableTestProp(&Schema{Type: TypeString | TypeNull}),
				{Type: TypeNull},
			}}),
		},
		{
			name:    "oneOf wraps",
			setting: NullableAll,
			schema:  nullableTestProp(&Schema{OneOf: []*Schema{{Type: TypeString}, nullableTestProp(&Schema{Type: TypeString})}}),
			want: nullableTestProp(&Schema{AnyOf: []*Schema{
				{Type: TypeNull},
				{OneOf: []*Schema{{Type: TypeString}, nullableTestProp(&Schema{Type: TypeString | TypeNull})}},
			}}),
		},
		{
			name:    "all applicators wrap together",
			setting: NullableAll,
			schema: nullableTestProp(&Schema{
				Ref:   "foo.json",
				AllOf: []*Schema{{Type: TypeString}},
				AnyOf: []*Schema{{Type: TypeString}},
				If:    nullableTestProp(&Schema{Type: TypeString}),
				Then:  nullableTestProp(&Schema{Type: TypeString}),
				Else:  nullableTestProp(&Schema{Type: TypeString}),
			}),
			want: nullableTestProp(&Schema{AnyOf: []*Schema{
				{Type: TypeNull},
				{
					Ref:   "foo.json",
					AllOf: []*Schema{{Type: TypeString}},
					AnyOf: []*Schema{{Type: TypeString}},
					If:    nullableTestProp(&Schema{Type: TypeString}),
					Then:  nullableTestProp(&Schema{Type: TypeString | TypeNull}),
					Else:  nullableTestProp(&Schema{Type: TypeString | TypeNull}),
				},
			}}),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			applyNullable(test.schema, test.setting)
			testutil.Equal(t, test.want, test.schema)
		})
	}
}

func TestIsAppliedInPlace(t *testing.T) {
	t.Parallel()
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
				got := isAppliedInPlace(NewSmallPtr(test.prop))
				testutil.Equal(t, test.want, got)
			})
			t.Run("prop", func(t *testing.T) {
				got := isAppliedInPlace(NewSmallPtrProp(test.prop, "things"))
				testutil.Equal(t, test.want, got)
			})
			t.Run("item", func(t *testing.T) {
				got := isAppliedInPlace(NewSmallPtrItem(test.prop, 1))
				testutil.Equal(t, test.want, got)
			})
		})
	}
}
