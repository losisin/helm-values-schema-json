package pkg

import (
	"slices"
	"testing"

	"github.com/losisin/helm-values-schema-json/v3/internal/omap"
	"github.com/losisin/helm-values-schema-json/v3/internal/testutil"
)

func TestPtr(t *testing.T) {
	tests := []struct {
		name string
		ptr  Ptr
		want string
	}{
		{
			name: "empty",
			ptr:  Ptr{},
			want: "/",
		},

		{
			name: "single prop",
			ptr:  Ptr{}.Prop("foo"),
			want: "/foo",
		},
		{
			name: "multiple props in different calls",
			ptr:  Ptr{}.Prop("foo").Prop("bar"),
			want: "/foo/bar",
		},
		{
			name: "multiple props in the same call",
			ptr:  Ptr{}.Prop("foo", "bar"),
			want: "/foo/bar",
		},

		{
			name: "single item",
			ptr:  Ptr{}.Item(1),
			want: "/1",
		},
		{
			name: "multiple items in different calls",
			ptr:  Ptr{}.Item(1).Item(2),
			want: "/1/2",
		},
		{
			name: "multiple items in the same call",
			ptr:  Ptr{}.Item(1, 2),
			want: "/1/2",
		},

		{
			name: "adding other pointers",
			ptr:  Ptr{"foo", "bar"}.Add(Ptr{"moo", "doo"}),
			want: "/foo/bar/moo/doo",
		},

		{
			name: "escapes slash",
			ptr:  Ptr{}.Prop("foo/bar"),
			want: "/foo~1bar",
		},
		{
			name: "escapes tilde",
			ptr:  Ptr{}.Prop("foo~bar"),
			want: "/foo~0bar",
		},
		{
			name: "escapes both",
			ptr:  Ptr{}.Prop("foo/bar~moo/doo"),
			want: "/foo~1bar~0moo~1doo",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.ptr.String()
			if got != tt.want {
				t.Fatalf("wrong result\nwant: %q\ngot:  %q", tt.want, got)
			}
		})
	}
}

func TestParsePtr(t *testing.T) {
	tests := []struct {
		name string
		path string
		want Ptr
	}{
		{
			name: "empty",
			path: "",
			want: nil,
		},

		{
			name: "single prop",
			path: "/foo",
			want: Ptr{"foo"},
		},
		{
			name: "multiple props",
			path: "/foo/bar/12/lorem",
			want: Ptr{"foo", "bar"}.Item(12).Prop("lorem"),
		},
		{
			name: "special chars",
			path: "/foo~1bar/moo~0doo",
			want: Ptr{"foo/bar", "moo~doo"},
		},
		{
			name: "invalid syntax",
			path: "/foo~bar",
			want: Ptr{"foo~bar"},
		},
		{
			name: "with pound prefix",
			path: "#/foo",
			want: Ptr{"foo"},
		},
		{
			name: "without slash prefix",
			path: "foo/bar",
			want: Ptr{"foo", "bar"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParsePtr(tt.path)
			testutil.Equal(t, tt.want, got)
		})
	}
}

func TestPtr_HasPrefix(t *testing.T) {
	tests := []struct {
		name      string
		ptr       Ptr
		prefix    Ptr
		want      bool
		wantAfter Ptr
	}{
		{
			name:      "empty both",
			ptr:       nil,
			prefix:    nil,
			want:      true,
			wantAfter: nil,
		},
		{
			name:      "empty prefix",
			ptr:       Ptr{"foo"},
			prefix:    nil,
			want:      true,
			wantAfter: Ptr{"foo"},
		},
		{
			name:      "empty ptr",
			ptr:       nil,
			prefix:    Ptr{"foo"},
			want:      false,
			wantAfter: nil,
		},
		{
			name:      "longer prefix than ptr",
			ptr:       Ptr{"foo"},
			prefix:    Ptr{"foo", "bar"},
			want:      false,
			wantAfter: Ptr{"foo"},
		},
		{
			name:      "match",
			ptr:       Ptr{"foo", "bar"},
			prefix:    Ptr{"foo"},
			want:      true,
			wantAfter: Ptr{"bar"},
		},
		{
			name:      "match plain",
			ptr:       Ptr{"foo", "bar"},
			prefix:    Ptr{"foo"},
			want:      true,
			wantAfter: Ptr{"bar"},
		},
		{
			name:      "match with special chars",
			ptr:       Ptr{"foo/bar"},
			prefix:    Ptr{"foo/bar"},
			want:      true,
			wantAfter: nil,
		},
		{
			name:      "no match because of special chars in ptr",
			ptr:       Ptr{"foo/bar"},
			prefix:    Ptr{"foo"},
			want:      false,
			wantAfter: Ptr{"foo/bar"},
		},
		{
			name:      "no match because of special chars in prefix",
			ptr:       Ptr{"foo", "bar"},
			prefix:    Ptr{"foo/bar"},
			want:      false,
			wantAfter: Ptr{"foo", "bar"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.ptr.HasPrefix(tt.prefix)
			if got != tt.want {
				t.Errorf("wrong HasPrefix result\nptr:    %q\nprefix: %q\nwant:   %t\ngot:    %t",
					tt.ptr, tt.prefix, tt.want, got)
			}
			gotAfter, _ := tt.ptr.CutPrefix(tt.prefix)
			if !slices.Equal(gotAfter, tt.wantAfter) {
				t.Errorf("wrong CutPrefix result\nptr:    %q\nprefix: %q\nwant after: %[3]q (%#[3]v)\ngot after:  %[4]q (%#[4]v)",
					tt.ptr, tt.prefix, tt.wantAfter, gotAfter)
			}
		})
	}
}

func TestPtr_Equals(t *testing.T) {
	tests := []struct {
		name  string
		ptr   Ptr
		other Ptr
		want  bool
	}{
		{
			name:  "nil both",
			ptr:   nil,
			other: nil,
			want:  true,
		},
		{
			name:  "empty both",
			ptr:   Ptr{},
			other: Ptr{},
			want:  true,
		},
		{
			name:  "nil lhs",
			ptr:   nil,
			other: Ptr{},
			want:  true,
		},
		{
			name:  "nil rhs",
			ptr:   Ptr{},
			other: nil,
			want:  true,
		},
		{
			name:  "value and nil",
			ptr:   Ptr{"foo"},
			other: nil,
			want:  false,
		},
		{
			name:  "nil and value",
			ptr:   nil,
			other: Ptr{"foo"},
			want:  false,
		},
		{
			name:  "longer other than ptr",
			ptr:   Ptr{"foo"},
			other: Ptr{"foo", "bar"},
			want:  false,
		},
		{
			name:  "match with special chars",
			ptr:   Ptr{"foo/bar"},
			other: Ptr{"foo/bar"},
			want:  true,
		},
		{
			name:  "no match because of special chars in ptr",
			ptr:   Ptr{"foo/bar"},
			other: Ptr{"foo", "bar"},
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.ptr.Equals(tt.other)
			if got != tt.want {
				t.Fatalf("wrong result\nptr:   %q\nother: %q\nwant:  %t\ngot:   %t",
					tt.ptr, tt.other, tt.want, got)
			}
		})
	}
}

func TestPtr_Resolve(t *testing.T) {
	tests := []struct {
		name   string
		schema *Schema
		ptr    Ptr
		want   func(schema *Schema) []ResolvedSchema
	}{
		{
			name:   "nil ptr is same as root",
			schema: &Schema{ID: "root"},
			ptr:    nil,
			want: func(schema *Schema) []ResolvedSchema {
				return []ResolvedSchema{{nil, schema}}
			},
		},
		{
			name:   "root ptr",
			schema: &Schema{ID: "root"},
			ptr:    Ptr{},
			want: func(schema *Schema) []ResolvedSchema {
				return []ResolvedSchema{{Ptr{}, schema}}
			},
		},
		{
			name: "find in defs",
			schema: &Schema{
				Defs: omap.Of(
					omap.E("foo.json", &Schema{ID: "foo.json"}),
				),
			},
			ptr: Ptr{"$defs", "foo.json"},
			want: func(schema *Schema) []ResolvedSchema {
				return []ResolvedSchema{
					{Ptr{}, schema},
					{Ptr{"$defs", "foo.json"}, schema.Defs.Get("foo.json")},
				}
			},
		},
		{
			name: "find in definitions",
			schema: &Schema{
				Definitions: omap.Of(
					omap.E("foo.json", &Schema{ID: "foo.json"}),
				),
			},
			ptr: Ptr{"definitions", "foo.json"},
			want: func(schema *Schema) []ResolvedSchema {
				return []ResolvedSchema{
					{Ptr{}, schema},
					{Ptr{"definitions", "foo.json"}, schema.Definitions.Get("foo.json")},
				}
			},
		},
		{
			name: "find in patternProperties",
			schema: &Schema{PatternProperties: omap.Of(
				omap.E("foo", &Schema{ID: "foo"}),
			)},
			ptr: Ptr{"patternProperties", "foo"},
			want: func(schema *Schema) []ResolvedSchema {
				return []ResolvedSchema{
					{Ptr{}, schema},
					{Ptr{"patternProperties", "foo"}, schema.PatternProperties.Get("foo")},
				}
			},
		},
		{
			name: "find in properties",
			schema: &Schema{Properties: omap.Of(
				omap.E("foo", &Schema{ID: "foo"}),
			)},
			ptr: Ptr{"properties", "foo"},
			want: func(schema *Schema) []ResolvedSchema {
				return []ResolvedSchema{
					{Ptr{}, schema},
					{Ptr{"properties", "foo"}, schema.Properties.Get("foo")},
				}
			},
		},
		{
			name: "find in properties with special chars",
			schema: &Schema{Properties: omap.Of(
				omap.E("app.kubernetes.io/name", &Schema{ID: "foo"}),
			)},
			ptr: ParsePtr("/properties/app.kubernetes.io~1name"),
			want: func(schema *Schema) []ResolvedSchema {
				return []ResolvedSchema{
					{Ptr{}, schema},
					{Ptr{"properties", "app.kubernetes.io/name"}, schema.Properties.Get("app.kubernetes.io/name")},
				}
			},
		},

		{
			name:   "find in allOf",
			schema: &Schema{AllOf: []*Schema{{ID: "foo"}}},
			ptr:    Ptr{"allOf", "0"},
			want: func(schema *Schema) []ResolvedSchema {
				return []ResolvedSchema{
					{Ptr{}, schema},
					{Ptr{"allOf", "0"}, schema.AllOf[0]},
				}
			},
		},
		{
			name:   "find in anyOf",
			schema: &Schema{AnyOf: []*Schema{{ID: "foo"}}},
			ptr:    Ptr{"anyOf", "0"},
			want: func(schema *Schema) []ResolvedSchema {
				return []ResolvedSchema{
					{Ptr{}, schema},
					{Ptr{"anyOf", "0"}, schema.AnyOf[0]},
				}
			},
		},
		{
			name:   "find in oneOf",
			schema: &Schema{OneOf: []*Schema{{ID: "foo"}}},
			ptr:    Ptr{"oneOf", "0"},
			want: func(schema *Schema) []ResolvedSchema {
				return []ResolvedSchema{
					{Ptr{}, schema},
					{Ptr{"oneOf", "0"}, schema.OneOf[0]},
				}
			},
		},

		{
			name: "find nested",
			schema: &Schema{
				Defs: omap.Of(
					omap.E("foo.json", &Schema{
						ID: "foo.json",
						Definitions: omap.Of(
							omap.E("bar.json", &Schema{ID: "bar.json"}),
						),
					}),
				),
			},
			ptr: Ptr{"$defs", "foo.json", "definitions", "bar.json"},
			want: func(schema *Schema) []ResolvedSchema {
				return []ResolvedSchema{
					{Ptr{}, schema},
					{Ptr{"$defs", "foo.json"}, schema.Defs.Get("foo.json")},
					{Ptr{"$defs", "foo.json", "definitions", "bar.json"}, schema.Defs.Get("foo.json").Definitions.Get("bar.json")},
				}
			},
		},

		{
			name:   "find additionalItems",
			schema: &Schema{AdditionalItems: &Schema{ID: "additionalItems"}},
			ptr:    Ptr{"additionalItems"},
			want: func(schema *Schema) []ResolvedSchema {
				return []ResolvedSchema{
					{Ptr{}, schema},
					{Ptr{"additionalItems"}, schema.AdditionalItems},
				}
			},
		},
		{
			name:   "find additionalProperties",
			schema: &Schema{AdditionalProperties: &Schema{ID: "additionalProperties"}},
			ptr:    Ptr{"additionalProperties"},
			want: func(schema *Schema) []ResolvedSchema {
				return []ResolvedSchema{
					{Ptr{}, schema},
					{Ptr{"additionalProperties"}, schema.AdditionalProperties},
				}
			},
		},
		{
			name:   "find items",
			schema: &Schema{Items: &Schema{ID: "items"}},
			ptr:    Ptr{"items"},
			want: func(schema *Schema) []ResolvedSchema {
				return []ResolvedSchema{
					{Ptr{}, schema},
					{Ptr{"items"}, schema.Items},
				}
			},
		},
		{
			name: "find nested items",
			schema: &Schema{
				Defs: omap.Of(
					omap.E("foo", &Schema{Items: &Schema{ID: "items"}}),
				),
			},
			ptr: Ptr{"$defs", "foo", "items"},
			want: func(schema *Schema) []ResolvedSchema {
				return []ResolvedSchema{
					{Ptr{}, schema},
					{Ptr{"$defs", "foo"}, schema.Defs.Get("foo")},
					{Ptr{"$defs", "foo", "items"}, schema.Defs.Get("foo").Items},
				}
			},
		},
		{
			name:   "find not",
			schema: &Schema{Not: &Schema{ID: "not"}},
			ptr:    Ptr{"not"},
			want: func(schema *Schema) []ResolvedSchema {
				return []ResolvedSchema{
					{Ptr{}, schema},
					{Ptr{"not"}, schema.Not},
				}
			},
		},

		{
			name: "unknown property",
			schema: &Schema{
				Defs: omap.Of(omap.E("foo.json", &Schema{ID: "foo.json"})),
			},
			ptr: Ptr{"foobar", "moodoo"},
			want: func(schema *Schema) []ResolvedSchema {
				return []ResolvedSchema{{Ptr{}, schema}}
			},
		},
		{
			name: "unknown array",
			schema: &Schema{
				Defs: omap.Of(omap.E("foo.json", &Schema{ID: "foo.json"})),
			},
			ptr: Ptr{"foobar", "0"},
			want: func(schema *Schema) []ResolvedSchema {
				return []ResolvedSchema{{Ptr{}, schema}}
			},
		},
		{
			name: "unknown nested",
			schema: &Schema{
				Defs: omap.Of(
					omap.E("foo.json", &Schema{
						ID: "foo.json",
						Definitions: omap.Of(
							omap.E("bar.json", &Schema{ID: "bar.json"}),
						),
					}),
				),
			},
			ptr: Ptr{"$defs", "foo.json", "definitions", "moo.json"},
			want: func(schema *Schema) []ResolvedSchema {
				return []ResolvedSchema{
					{Ptr{}, schema},
					{Ptr{"$defs", "foo.json"}, schema.Defs.Get("foo.json")},
				}
			},
		},
		{
			name:   "nil schema",
			schema: nil,
			ptr:    Ptr{"foo"},
			want: func(schema *Schema) []ResolvedSchema {
				return nil
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolved := tt.ptr.Resolve(tt.schema)
			testutil.Equal(t, tt.want(tt.schema), resolved)
		})
	}
}

func TestPtr_ResolveExact(t *testing.T) {
	foo := &Schema{ID: "foo"}
	schema := &Schema{Properties: omap.Of(omap.E("foo", foo))}

	tests := []struct {
		name   string
		schema *Schema
		ptr    Ptr
		want   *Schema
	}{
		{name: "root", schema: schema, ptr: nil, want: schema},
		{name: "found", schema: schema, ptr: Ptr{"properties", "foo"}, want: foo},
		{name: "partial match", schema: schema, ptr: Ptr{"properties", "foo", "items"}, want: nil},
		{name: "not found", schema: schema, ptr: Ptr{"properties", "bar"}, want: nil},
		{name: "nil schema", schema: nil, ptr: nil, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.Equal(t, tt.want, tt.ptr.ResolveExact(tt.schema))
		})
	}
}

func TestPtr_resolveSeq_Break(t *testing.T) {
	schema := &Schema{Properties: omap.Of(omap.E("foo", &Schema{}))}
	var count int
	for range (Ptr{"properties", "foo"}).resolveSeq(schema) {
		count++
		break
	}
	testutil.Equal(t, 1, count)
}
