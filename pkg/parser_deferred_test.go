package pkg

import (
	"encoding/json/v2"
	"slices"
	"testing"

	"github.com/losisin/helm-values-schema-json/v3/internal/omap"
	"github.com/losisin/helm-values-schema-json/v3/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParserFinish_MultipleFiles(t *testing.T) {
	tests := []struct {
		name  string
		files []string
		want  string
	}{
		{
			name: "hidden in earlier file",
			files: []string{
				"foo: 1 # @schema hidden\nbar: 2",
				"foo: 3 # @schema required\nbar: 4 # @schema required",
			},
			want: `{"type":"object","required":["bar"],"properties":{"bar":{"type":"integer"}}}`,
		},
		{
			name: "hidden in later file",
			files: []string{
				"foo: 1\nbar: 2",
				"foo: 3 # @schema hidden",
			},
			want: `{"type":"object","properties":{"bar":{"type":"integer"}}}`,
		},
		{
			name: "unhidden in later file",
			files: []string{
				"foo: 1 # @schema hidden",
				"foo: 3 # @schema hidden: false",
			},
			want: `{"type":"object","properties":{"foo":{"type":"integer"}}}`,
		},
		{
			name: "nested hidden",
			files: []string{
				"foo:\n  bar: 1 # @schema hidden",
				"foo:\n  bar: 2\n  baz: 3",
			},
			want: `{"type":"object","properties":{"foo":{"type":"object","properties":{"baz":{"type":"integer"}}}}}`,
		},
		{
			name: "hidden key in list item applies to all items",
			files: []string{
				"list:\n  - foo: 1 # @schema hidden\n  - foo: 2\n    bar: 3",
			},
			want: `{"type":"object","properties":{"list":{"type":"array","items":{"type":"object","properties":{"bar":{"type":"integer"}}}}}}`,
		},
		{
			// The hidden item has no merged items schema to resolve its
			// deferred tasks against, so they are skipped.
			name: "only list item is hidden",
			files: []string{
				"list:\n  - {foo: 1} # @schema hidden; skipProperties",
			},
			want: `{"type":"object","properties":{"list":{"type":"array"}}}`,
		},
		{
			name: "skipProperties in earlier file",
			files: []string{
				"foo: # @schema skipProperties\n  bar: 1",
				"foo:\n  baz: 2",
			},
			want: `{"type":"object","properties":{"foo":{"type":"object"}}}`,
		},
		{
			name: "mergeProperties in earlier file excludes hidden properties",
			files: []string{
				"foo: # @schema mergeProperties\n  a: 1",
				"foo:\n  b: 2\n  c: x # @schema hidden",
			},
			want: `{"type":"object","properties":{"foo":{"type":"object","additionalProperties":{"type":"integer"}}}}`,
		},
		{
			name: "mergeProperties with all properties hidden",
			files: []string{
				"foo: # @schema mergeProperties\n  a: 1 # @schema hidden",
			},
			want: `{"type":"object","properties":{"foo":{"type":"object"}}}`,
		},
		{
			name: "mergeProperties key hidden in earlier file",
			files: []string{
				"foo: # @schema mergeProperties\n" +
					"  a: {x: 1} # @schema hidden",
				"foo:\n" +
					"  a: {y: 2}\n" +
					"  b: {z: 3}",
			},
			want: `{
				"type": "object",
				"properties": {
					"foo": {
						"type": "object",
						"additionalProperties": {
							"type": "object",
							"properties": {"z": {"type": "integer"}}
						}
					}
				}
			}`,
		},
		{
			name: "mergeProperties key unhidden in later file",
			files: []string{
				"foo: # @schema mergeProperties\n" +
					"  a: {x: 1} # @schema hidden",
				"foo:\n" +
					"  a: {y: 2} # @schema hidden: false",
			},
			want: `{
				"type": "object",
				"properties": {
					"foo": {
						"type": "object",
						"additionalProperties": {
							"type": "object",
							"properties": {"y": {"type": "integer"}}
						}
					}
				}
			}`,
		},
		{
			name: "mergeProperties keeps required inside merged values, but not on the merged keys",
			files: []string{
				"foo: # @schema mergeProperties\n" +
					"  a: # @schema required\n" +
					"    x: 1 # @schema required",
			},
			want: `{
				"type": "object",
				"properties": {
					"foo": {
						"type": "object",
						"additionalProperties": {
							"type": "object",
							"required": ["x"],
							"properties": {"x": {"type": "integer"}}
						}
					}
				}
			}`,
		},
		{
			name: "mergeProperties merges into annotated additionalProperties",
			files: []string{
				"foo: # @schema mergeProperties; additionalProperties: {required: [x]}\n" +
					"  a: {x: 1}",
			},
			want: `{
				"type": "object",
				"properties": {
					"foo": {
						"type": "object",
						"additionalProperties": {
							"type": "object",
							"required": ["x"],
							"properties": {"x": {"type": "integer"}}
						}
					}
				}
			}`,
		},
		{
			name: "skipProperties drops merged properties",
			files: []string{
				"foo: # @schema mergeProperties\n" +
					"  a: {x: 1}",
				"foo: # @schema skipProperties\n" +
					"  b: {y: 2}",
			},
			want: `{"type": "object", "properties": {"foo": {"type": "object"}}}`,
		},
		{
			name: "shorthand default strips hidden keys inside merged values",
			files: []string{
				"foo: # @schema mergeProperties; default\n" +
					"  a: {secret: 1, keep: 2}\n" +
					"  b: {secret: 3} # @schema hidden",
				"foo:\n" +
					"  c:\n" +
					"    secret: 4 # @schema hidden",
			},
			want: `{
				"type": "object",
				"properties": {
					"foo": {
						"type": "object",
						"default": {"a": {"keep": 2}},
						"additionalProperties": {
							"type": "object",
							"properties": {"keep": {"type": "integer"}}
						}
					}
				}
			}`,
		},
		{
			name: "shorthand default strips properties hidden in another file",
			files: []string{
				"foo:\n  secret: 1 # @schema hidden\n  list:\n    - token: x # @schema hidden",
				"foo: # @schema default\n  secret: 2\n  keep: 3\n  list:\n    - token: y\n      name: z",
			},
			want: `{"type":"object","properties":{"foo":{
				"type":"object",
				"default":{"keep":3,"list":[{"name":"z"}]},
				"properties":{
					"list":{"type":"array","items":{"type":"object","properties":{"name":{"type":"string"}}}},
					"keep":{"type":"integer"}
				}
			}}}`,
		},
		{
			name: "shorthand const strips properties hidden in another file",
			files: []string{
				"foo: # @schema const\n  secret: 1\n  keep: 3",
				"foo:\n  secret: 2 # @schema hidden",
			},
			want: `{"type":"object","properties":{"foo":{
				"type":"object",
				"const":{"keep":3},
				"properties":{"keep":{"type":"integer"}}
			}}}`,
		},
		{
			name: "shorthand default keeps property unhidden in later file",
			files: []string{
				"foo: # @schema default\n  a: 1\n  b: 2 # @schema hidden",
				"foo:\n  b: 2 # @schema hidden: false",
			},
			want: `{"type":"object","properties":{"foo":{
				"type":"object",
				"default":{"a":1,"b":2},
				"properties":{"a":{"type":"integer"},"b":{"type":"integer"}}
			}}}`,
		},
		{
			name: "explicit default is not stripped",
			files: []string{
				"foo: # @schema default\n  secret: 1 # @schema hidden",
				`foo: # @schema default: {"secret": 2}`,
			},
			want: `{"type":"object","properties":{"foo":{"type":["object","null"],"default":{"secret":2}}}}`,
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

func TestParserFinish_RunsTasksOnce(t *testing.T) {
	p := newParser(&Config{})
	require.NoError(t, p.Parse(t.Context(), "values.yaml", Referrer{}, []byte("foo: 1 # @schema hidden")))
	schema := p.Finish()
	assert.Empty(t, p.tasks)

	// Tasks are not run again, so the property stays
	schema.Properties.Set("foo", &Schema{Hidden: new(true)})
	assert.Same(t, schema, p.Finish())
	assert.True(t, schema.Properties.Has("foo"))
}

func TestCompareDeferredTasks(t *testing.T) {
	tasks := []deferredTask{
		{kind: taskRemoveHidden, ptr: nil},
		{kind: taskSkipProperties, ptr: Ptr{"properties", "a"}},
		{kind: taskRemoveHidden, ptr: Ptr{"properties", "a", "properties", "b"}},
		{kind: taskStripHiddenValues, ptr: nil},
		{kind: taskRemoveHidden, ptr: Ptr{"properties", "a"}},
		{kind: taskRemoveHidden, ptr: Ptr{"properties", "0"}},
	}
	want := []deferredTask{
		{kind: taskStripHiddenValues, ptr: nil},
		{kind: taskRemoveHidden, ptr: Ptr{"properties", "a", "properties", "b"}},
		{kind: taskRemoveHidden, ptr: Ptr{"properties", "0"}},
		{kind: taskRemoveHidden, ptr: Ptr{"properties", "a"}},
		{kind: taskSkipProperties, ptr: Ptr{"properties", "a"}},
		{kind: taskRemoveHidden, ptr: nil},
	}
	slices.SortFunc(tasks, compareDeferredTasks)
	assert.Equal(t, want, tasks)
}

func TestStripHiddenValuesRec(t *testing.T) {
	tests := []struct {
		name   string
		value  any
		schema *Schema
		want   any
	}{
		{
			name:   "nil schema",
			value:  map[string]any{"a": 1},
			schema: nil,
			want:   map[string]any{"a": 1},
		},
		{
			name:   "unknown property",
			value:  map[string]any{"a": map[string]any{"b": 1}},
			schema: &Schema{},
			want:   map[string]any{"a": map[string]any{"b": 1}},
		},
		{
			name:   "scalar",
			value:  "a",
			schema: &Schema{},
			want:   "a",
		},
		{
			name:  "hidden in list items",
			value: []any{map[string]any{"a": 1, "b": 2}},
			schema: &Schema{Items: &Schema{Properties: omap.Of(
				omap.E("a", &Schema{Hidden: new(true)}),
				omap.E("b", &Schema{Hidden: new(false)}),
			)}},
			want: []any{map[string]any{"b": 2}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stripHiddenValuesRec(tt.value, tt.schema)
			testutil.Equal(t, tt.want, tt.value)
		})
	}
}

func TestDeferredTask_RemoveHidden_NilProperty(t *testing.T) {
	schema := &Schema{Properties: omap.Of(omap.E[string, *Schema]("a", nil))}
	deferredTask{}.removeHidden(schema)
	testutil.Equal(t, omap.Of(omap.E[string, *Schema]("a", nil)), schema.Properties)
}
