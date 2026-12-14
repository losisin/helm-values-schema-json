package pkg

import (
	"testing"

	"github.com/losisin/helm-values-schema-json/v3/internal/omap"
	"github.com/losisin/helm-values-schema-json/v3/internal/testutil"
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
			name: "annotation flags from src",
			dest: &Schema{SkipProperties: new(true), MergeProperties: new(true), Hidden: new(true)},
			src:  &Schema{SkipProperties: new(false), MergeProperties: new(false), Hidden: new(false)},
			want: &Schema{SkipProperties: new(false), MergeProperties: new(false), Hidden: new(false)},
		},
		{
			name: "annotation flags kept when src unset",
			dest: &Schema{SkipProperties: new(true), MergeProperties: new(true), Hidden: new(true)},
			src:  &Schema{},
			want: &Schema{SkipProperties: new(true), MergeProperties: new(true), Hidden: new(true)},
		},
		{
			name: "explicit default and const replaces shorthand",
			dest: &Schema{Default: 1, DefaultShorthand: true, Const: 1, ConstShorthand: true},
			src:  &Schema{Default: 2, Const: 2},
			want: &Schema{Default: 2, Const: 2},
		},
		{
			name: "shorthand default and const kept when src unset",
			dest: &Schema{Default: 1, DefaultShorthand: true, Const: 1, ConstShorthand: true},
			src:  &Schema{},
			want: &Schema{Default: 1, DefaultShorthand: true, Const: 1, ConstShorthand: true},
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
