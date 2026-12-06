package omap

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"iter"
	"slices"
	"testing"

	"github.com/losisin/helm-values-schema-json/v3/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func init() {
	testutil.ExtraDiffAllowUnexported = append(testutil.ExtraDiffAllowUnexported, Map[string, int]{})
}

func TestOf(t *testing.T) {
	omap := Of(E("foo", 1), E("bar", 2))
	want := &Map[string, int]{
		keys:   []string{"foo", "bar"},
		values: []int{1, 2},
	}
	testutil.Equal(t, want, omap)
}

func TestNew(t *testing.T) {
	omap := New[string, int](10)
	assert.Equal(t, 10, omap.Cap(), "cap")
	assert.Equal(t, 10, cap(omap.keys), "keys cap")
	assert.Equal(t, 10, cap(omap.values), "values cap")
	assert.Equal(t, 0, omap.Len(), "len")
}

func TestCopy(t *testing.T) {
	dst := &Map[string, int]{
		keys:   []string{"foo", "bar", "baz"},
		values: []int{1, 2, 3},
	}
	src := &Map[string, int]{
		keys:   []string{"hello", "bar", "world"},
		values: []int{4, 5, 6},
	}
	Copy(dst, src)
	want := &Map[string, int]{
		keys:   []string{"foo", "bar", "baz", "hello", "world"},
		values: []int{1, 5, 3, 4, 6},
	}
	testutil.Equal(t, want, dst)
}

func TestLen(t *testing.T) {
	var emptyMap Map[string, int]
	assert.Equal(t, 0, emptyMap.Len(), "zero map len")
	assert.True(t, emptyMap.IsZero(), "zero map is zero")

	var nilMap *Map[string, int]
	assert.Equal(t, 0, nilMap.Len(), "nil map len")
	assert.True(t, nilMap.IsZero(), "nil map is zero")

	mapWithValues := &Map[string, int]{
		keys:   []string{"foo", "bar"},
		values: []int{1, 2},
	}
	assert.Equal(t, 2, mapWithValues.Len(), "map with values len")
	assert.False(t, mapWithValues.IsZero(), "map with values is zero")
}

func TestSet(t *testing.T) {
	t.Run("add to nil", func(t *testing.T) {
		assert.Panics(t, func() {
			var nilMap *Map[string, int]
			nilMap.Set("foo", 123)
		}, "nil map")
	})

	const key = "foo"
	const value = 123
	tests := []struct {
		name string
		omap Map[string, int]
		want Map[string, int]
	}{
		{
			name: "add to empty",
			omap: Map[string, int]{},
			want: Map[string, int]{
				keys:   []string{key},
				values: []int{value},
			},
		},
		{
			name: "add new key",
			omap: Map[string, int]{
				keys:   []string{"other"},
				values: []int{456},
			},
			want: Map[string, int]{
				keys:   []string{"other", key},
				values: []int{456, value},
			},
		},
		{
			name: "replace key",
			omap: Map[string, int]{
				keys:   []string{key, "other"},
				values: []int{789, 456},
			},
			want: Map[string, int]{
				keys:   []string{key, "other"},
				values: []int{value, 456},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			test.omap.Set(key, value)
			testutil.Equal(t, test.want, test.omap)
		})
	}
}

func TestGet(t *testing.T) {
	const key = "foo"
	tests := []struct {
		name      string
		omap      *Map[string, int]
		wantValue int
		wantOK    bool
	}{
		{name: "get from nil", omap: nil, wantValue: 0, wantOK: false},
		{name: "get from empty", omap: &Map[string, int]{}, wantValue: 0, wantOK: false},
		{
			name: "not found",
			omap: &Map[string, int]{
				keys:   []string{"other"},
				values: []int{456},
			},
			wantValue: 0,
			wantOK:    false,
		},
		{
			name: "found",
			omap: &Map[string, int]{
				keys:   []string{"other", "foo"},
				values: []int{456, 123},
			},
			wantValue: 123,
			wantOK:    true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := test.omap.Get(key)
			testutil.Equal(t, test.wantValue, got, "OrderedMap.Get")

			got, ok := test.omap.TryGet(key)
			testutil.Equal(t, test.wantValue, got, "OrderedMap.TryGet value")
			testutil.Equal(t, test.wantOK, ok, "OrderedMap.TryGet ok")

			ok = test.omap.Has(key)
			testutil.Equal(t, test.wantOK, ok, "OrderedMap.Has")
		})
	}
}

func TestDelete(t *testing.T) {
	t.Run("delete from nil", func(t *testing.T) {
		assert.Panics(t, func() {
			var nilMap *Map[string, int]
			nilMap.Delete("foo")
		}, "nil map")
	})

	const key = "foo"
	tests := []struct {
		name string
		omap Map[string, int]
		want Map[string, int]
	}{
		{
			name: "del from empty",
			omap: Map[string, int]{},
			want: Map[string, int]{},
		},
		{
			name: "del single key",
			omap: Map[string, int]{
				keys:   []string{key},
				values: []int{123},
			},
			want: Map[string, int]{keys: []string{}, values: []int{}},
		},
		{
			name: "del key in the middle",
			omap: Map[string, int]{
				keys:   []string{"hello", key, "other"},
				values: []int{789, 123, 456},
			},
			want: Map[string, int]{
				keys:   []string{"hello", "other"},
				values: []int{789, 456},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			test.omap.Delete(key)
			testutil.Equal(t, test.want, test.omap)
		})
	}
}

func TestDeleteFunc(t *testing.T) {
	tests := []struct {
		name      string
		omap      *Map[string, int]
		del       func(k string, v int) bool
		want      *Map[string, int]
		wantCount int
	}{
		{name: "nil", omap: nil, del: nil, want: nil, wantCount: 0},
		{
			name:      "empty",
			omap:      &Map[string, int]{},
			del:       func(k string, v int) bool { return true },
			want:      &Map[string, int]{},
			wantCount: 0,
		},
		{
			name: "delete one",
			omap: &Map[string, int]{
				keys:   []string{"foo", "bar", "moo", "baz"},
				values: []int{1, 2, 3, 4},
			},
			del: func(k string, v int) bool { return v == 3 },
			want: &Map[string, int]{
				keys:   []string{"foo", "bar", "baz"},
				values: []int{1, 2, 4},
			},
			wantCount: 1,
		},
		{
			name: "delete many",
			omap: &Map[string, int]{
				keys:   []string{"foo", "bar", "moo", "baz"},
				values: []int{1, 2, 3, 4},
			},
			del: func(k string, v int) bool { return v != 3 },
			want: &Map[string, int]{
				keys:   []string{"moo"},
				values: []int{3},
			},
			wantCount: 3,
		},
		{
			name: "delete all",
			omap: &Map[string, int]{
				keys:   []string{"foo", "bar", "moo", "baz"},
				values: []int{1, 2, 3, 4},
			},
			del: func(k string, v int) bool { return true },
			want: &Map[string, int]{
				keys:   []string{},
				values: []int{},
			},
			wantCount: 4,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			origCap := test.omap.Cap()
			test.omap.DeleteFunc(test.del)
			testutil.Equal(t, test.want, test.omap)
			assert.Equal(t, origCap, test.omap.Cap(), "capacity should not change")
		})
	}
}

func TestIndex(t *testing.T) {
	tests := []struct {
		name string
		omap *Map[string, int]
		key  string
		want int
	}{
		{name: "nil", omap: nil, key: "foo", want: -1},
		{name: "empty", omap: &Map[string, int]{}, key: "foo", want: -1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, test.omap.Index(test.key), "Map.Index")
			assert.Equal(t, test.want, test.omap.IndexFunc(func(k string, v int) bool { return k == test.key }), "Map.IndexFunc")
		})
	}
}

func TestClear(t *testing.T) {
	tests := []struct {
		name string
		omap *Map[string, int]
	}{
		{name: "nil", omap: nil},
		{name: "empty", omap: &Map[string, int]{}},
		{
			name: "with values",
			omap: &Map[string, int]{
				keys:   []string{"hello", "foo", "other"},
				values: []int{789, 123, 456},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			originalCap := test.omap.Cap()
			test.omap.Clear()
			assert.Equal(t, 0, test.omap.Len(), "len")
			assert.Equal(t, originalCap, test.omap.Cap(), "cap")
		})
	}
}

func TestClone(t *testing.T) {
	t.Run("nil", func(t *testing.T) {
		var omap *Map[string, int]
		got := omap.Clone()
		assert.Nil(t, got)
	})
	t.Run("with values", func(t *testing.T) {
		omap := Map[string, int]{
			keys:   []string{"foo"},
			values: []int{123},
		}

		got := omap.Clone()

		omap.keys[0] = "bar"
		omap.values[0] = 2

		want := &Map[string, int]{
			keys:   []string{"foo"},
			values: []int{123},
		}
		testutil.Equal(t, want, got)
	})
}

func TestIter(t *testing.T) {
	tests := []struct {
		name       string
		omap       *Map[string, int]
		wantKeys   []string
		wantValues []int
	}{
		{name: "nil", omap: nil, wantKeys: nil, wantValues: nil},
		{name: "empty", omap: &Map[string, int]{}, wantKeys: nil, wantValues: nil},
		{
			name: "single item",
			omap: &Map[string, int]{
				keys:   []string{"foo"},
				values: []int{123},
			},
			wantKeys:   []string{"foo"},
			wantValues: []int{123},
		},
		{
			name: "many items",
			omap: &Map[string, int]{
				keys:   []string{"foo", "bar", "moo"},
				values: []int{123, 456, 789},
			},
			wantKeys:   []string{"foo", "bar", "moo"},
			wantValues: []int{123, 456, 789},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Run("all", func(t *testing.T) {
				t.Run("partial", func(t *testing.T) {
					key, value, ok := iterFirst2(test.omap.All())
					assertFirst(t, test.wantKeys, key, ok)
					assertFirst(t, test.wantValues, value, ok)
				})
				t.Run("full", func(t *testing.T) {
					keys, values := iterCollect2(test.omap.All())
					testutil.Equal(t, test.wantKeys, keys)
					testutil.Equal(t, test.wantValues, values)
				})
				t.Run("set", func(t *testing.T) {
					clone := test.omap.Clone()
					for range clone.All() {
						assert.NotPanics(t, func() { clone.Set("x", 999) })
					}
				})
			})

			t.Run("keys", func(t *testing.T) {
				t.Run("partial", func(t *testing.T) {
					key, ok := iterFirst(test.omap.Keys())
					assertFirst(t, test.wantKeys, key, ok)
				})
				t.Run("full", func(t *testing.T) {
					testutil.Equal(t, test.wantKeys, slices.Collect(test.omap.Keys()))
				})
				t.Run("set", func(t *testing.T) {
					clone := test.omap.Clone()
					for range clone.Keys() {
						assert.NotPanics(t, func() { clone.Set("x", 999) })
					}
				})
			})

			t.Run("values", func(t *testing.T) {
				t.Run("partial", func(t *testing.T) {
					value, ok := iterFirst(test.omap.Values())
					assertFirst(t, test.wantValues, value, ok)
				})
				t.Run("full", func(t *testing.T) {
					testutil.Equal(t, test.wantValues, slices.Collect(test.omap.Values()))
				})
				t.Run("set", func(t *testing.T) {
					clone := test.omap.Clone()
					for range clone.Values() {
						assert.NotPanics(t, func() { clone.Set("x", 999) })
					}
				})
			})
		})
	}
}

func TestIter_Panics(t *testing.T) {
	tests := []struct {
		name string
		op   func(omap *Map[string, int])
	}{
		{name: "delete", op: func(omap *Map[string, int]) { omap.Delete("foo") }},
		{name: "deletefunc", op: func(omap *Map[string, int]) { omap.DeleteFunc(func(k string, v int) bool { return true }) }},
		{name: "clear", op: func(omap *Map[string, int]) { omap.Clear() }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Run("all", func(t *testing.T) {
				omap := Map[string, int]{keys: []string{"foo"}, values: []int{1}}
				for range omap.All() {
					assert.Panics(t, func() { test.op(&omap) })
				}
			})
			t.Run("keys", func(t *testing.T) {
				omap := Map[string, int]{keys: []string{"foo"}, values: []int{1}}
				for range omap.Keys() {
					assert.Panics(t, func() { test.op(&omap) })
				}
			})
			t.Run("values", func(t *testing.T) {
				omap := Map[string, int]{keys: []string{"foo"}, values: []int{1}}
				for range omap.Values() {
					assert.Panics(t, func() { test.op(&omap) })
				}
			})
			t.Run("deletefunc", func(t *testing.T) {
				omap := Map[string, int]{keys: []string{"foo"}, values: []int{1}}
				omap.DeleteFunc(func(k string, v int) bool {
					assert.Panics(t, func() { test.op(&omap) })
					return true
				})
			})
		})
	}
}

func iterFirst[T any](seq iter.Seq[T]) (T, bool) {
	for v := range seq {
		return v, true
	}
	var zero T
	return zero, false
}

func iterFirst2[K, V any](seq iter.Seq2[K, V]) (K, V, bool) {
	for k, v := range seq {
		return k, v, true
	}
	var zeroK K
	var zeroV V
	return zeroK, zeroV, false
}

func iterCollect2[K, V any](seq iter.Seq2[K, V]) ([]K, []V) {
	var keys []K
	var values []V
	for k, v := range seq {
		keys = append(keys, k)
		values = append(values, v)
	}
	return keys, values
}

func assertFirst[T any](t *testing.T, want []T, got T, ok bool) {
	t.Helper()
	if len(want) == 0 {
		assert.False(t, ok, "should not have iterated any")
		return
	}
	if assert.True(t, ok, "should have iterated") {
		assert.Equal(t, want[0], got)
	}
}

func TestJSONMarshal(t *testing.T) {
	omap := Map[string, int]{
		keys:   []string{"c", "b", "z", "f"},
		values: []int{1, 2, 3, 4},
	}

	b, err := json.Marshal(omap)
	require.NoError(t, err)

	dec := jsontext.NewDecoder(bytes.NewReader(b))
	var tokens []string
	for {
		tok, err := dec.ReadToken()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)

		tokens = append(tokens, tok.String())
	}

	want := []string{
		"{",
		"c", "1",
		"b", "2",
		"z", "3",
		"f", "4",
		"}",
	}
	testutil.Equal(t, want, tokens)
}

func TestJSONMarshal_Error(t *testing.T) {
	tests := []struct {
		name    string
		omap    Map[any, any]
		wantErr string
	}{
		{
			name:    "bad key",
			omap:    Map[any, any]{keys: []any{func() {}}, values: []any{123}},
			wantErr: "key: json:",
		},
		{
			name:    "bad value",
			omap:    Map[any, any]{keys: []any{"foo"}, values: []any{func() {}}},
			wantErr: "value: json:",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := json.Marshal(test.omap)
			require.ErrorContains(t, err, test.wantErr)
		})
	}
}

func TestJSONUnmarshal(t *testing.T) {
	t.Run("null", func(t *testing.T) {
		var omap Map[string, int]
		b := []byte(`null`)
		require.NoError(t, json.Unmarshal(b, &omap))
		want := Map[string, int]{}
		testutil.Equal(t, want, omap)
	})

	t.Run("map", func(t *testing.T) {
		var omap Map[string, int]
		b := []byte(`{ "c": 1, "b": 2, "z": 3, "f": 4 }`)
		require.NoError(t, json.Unmarshal(b, &omap))

		want := Map[string, int]{
			keys:   []string{"c", "b", "z", "f"},
			values: []int{1, 2, 3, 4},
		}
		testutil.Equal(t, want, omap)
	})

	t.Run("append", func(t *testing.T) {
		omap := Map[string, int]{
			keys:   []string{"g", "k"},
			values: []int{5, 6},
		}
		b := []byte(`{ "c": 1, "b": 2, "z": 3, "f": 4 }`)
		require.NoError(t, json.Unmarshal(b, &omap))

		want := Map[string, int]{
			keys:   []string{"g", "k", "c", "b", "z", "f"},
			values: []int{5, 6, 1, 2, 3, 4},
		}
		testutil.Equal(t, want, omap)
	})
}

func TestJSONUnmarshal_Error(t *testing.T) {
	tests := []struct {
		name    string
		json    string
		wantErr string
	}{
		{name: "number", json: `123`, wantErr: "unexpected JSON number"},
		{name: "boolean", json: `true`, wantErr: "unexpected JSON true"},
		{name: "string", json: `"foo"`, wantErr: "unexpected JSON string"},
		{name: "array", json: `[]`, wantErr: "unexpected JSON array"},
		{name: "array", json: `]`, wantErr: "unexpected JSON invalid"},
		{name: "bad key", json: `{"foo": 1}`, wantErr: "key: json:"},
		{name: "bad value", json: `{"1": "foo"}`, wantErr: "value: json:"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var omap Map[int, int]
			err := json.Unmarshal([]byte(test.json), &omap)
			require.ErrorContains(t, err, test.wantErr)
		})
	}
}

func TestYAMLMarshal(t *testing.T) {
	omap := Map[string, int]{
		keys:   []string{"c", "b", "z", "f"},
		values: []int{1, 2, 3, 4},
	}

	b, err := yaml.Marshal(omap)
	require.NoError(t, err)

	var doc yaml.Node
	require.NoError(t, yaml.Unmarshal(b, &doc))
	require.Equal(t, yaml.DocumentNode, doc.Kind, "root should be document node")
	require.Len(t, doc.Content, 1, "root should only contain 1 node")

	node := doc.Content[0]
	require.Equal(t, yaml.MappingNode, node.Kind, "document should be mapping node")

	var nodes []string
	for _, n := range node.Content {
		nodes = append(nodes, fmt.Sprintf("%s %s", n.ShortTag(), n.Value))
	}

	want := []string{
		"!!str c", "!!int 1",
		"!!str b", "!!int 2",
		"!!str z", "!!int 3",
		"!!str f", "!!int 4",
	}
	testutil.Equal(t, want, nodes)
}

type DummyMarshaler struct{ Err error }

var _ yaml.Marshaler = DummyMarshaler{}

func (d DummyMarshaler) MarshalYAML() (any, error) { return nil, d.Err }

func TestYAMLMarshal_Error(t *testing.T) {
	badMarshal := DummyMarshaler{Err: errors.New("bad marshaler")}
	tests := []struct {
		name    string
		omap    Map[any, any]
		wantErr string
	}{
		{
			name:    "bad key",
			omap:    Map[any, any]{keys: []any{badMarshal}, values: []any{123}},
			wantErr: "key: bad marshaler",
		},
		{
			name:    "bad value",
			omap:    Map[any, any]{keys: []any{"foo"}, values: []any{badMarshal}},
			wantErr: "value: bad marshaler",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := yaml.Marshal(test.omap)
			require.ErrorContains(t, err, test.wantErr)
		})
	}
}

func TestYAMLUnmarshal(t *testing.T) {
	t.Run("null", func(t *testing.T) {
		var omap Map[string, int]
		require.NoError(t, yaml.Unmarshal([]byte(`null`), &omap))

		want := Map[string, int]{}
		testutil.Equal(t, want, omap)
	})

	t.Run("map", func(t *testing.T) {
		var omap Map[string, int]
		b := []byte(`
c: 1
b: 2
z: 3
f: 4`)
		require.NoError(t, yaml.Unmarshal(b, &omap))

		want := Map[string, int]{
			keys:   []string{"c", "b", "z", "f"},
			values: []int{1, 2, 3, 4},
		}
		testutil.Equal(t, want, omap)
	})

	t.Run("merge", func(t *testing.T) {
		var omap Map[string, int]
		b := []byte(`
x: 0
<<: [&s {a: 1, x: 1}, {a: 2, b: 2, <<: *s}]
y: 3`)
		require.NoError(t, yaml.Unmarshal(b, &omap))

		// explicit keys and earlier merge sources take precedence,
		// and merged keys are placed where the merge key is
		want := Map[string, int]{
			keys:   []string{"x", "a", "b", "y"},
			values: []int{0, 1, 2, 3},
		}
		testutil.Equal(t, want, omap)
	})

	t.Run("null keeps existing value", func(t *testing.T) {
		omap := Of(E("a", 5))
		require.NoError(t, yaml.Unmarshal([]byte(`{a: null, b: null}`), omap))

		want := Of(E("a", 5), E("b", 0))
		testutil.Equal(t, want, omap)
	})

	t.Run("null overwrites nullable value", func(t *testing.T) {
		omap := Of(E("a", []int{1}))
		require.NoError(t, yaml.Unmarshal([]byte(`{a: null}`), omap))
		require.Nil(t, omap.Get("a"))
	})
}

func TestYAMLUnmarshal_Error(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{name: "string", yaml: `hello`, wantErr: "cannot unmarshal YAML !!str"},
		{name: "bool", yaml: `true`, wantErr: "cannot unmarshal YAML !!bool"},
		{name: "bad key", yaml: `{foo: 1}`, wantErr: "line 1: cannot unmarshal !!str `foo` into int"},
		{name: "bad value", yaml: `{1: foo}`, wantErr: "line 1: cannot unmarshal !!str `foo` into int"},
		{name: "duplicate key", yaml: "1: 1\n1: 2", wantErr: `line 2: mapping key "1" already defined at line 1`},
		{name: "merge scalar", yaml: `{<<: 1}`, wantErr: "map merge requires map or sequence of maps"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var omap Map[int, int]
			require.ErrorContains(t, yaml.Unmarshal([]byte(test.yaml), &omap), test.wantErr)
		})
	}
}
