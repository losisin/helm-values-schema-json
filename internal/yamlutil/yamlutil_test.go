package yamlutil

import (
	"errors"
	"testing"

	"github.com/losisin/helm-values-schema-json/v3/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

type DummyMarshaler struct {
	Value any
	Err   error
}

var _ yaml.Marshaler = DummyMarshaler{}

// MarshalYAML implements [yaml.Marshaler].
func (d DummyMarshaler) MarshalYAML() (any, error) {
	return d.Value, d.Err
}

func TestNode(t *testing.T) {
	tests := []struct {
		name  string
		value any
		want  *yaml.Node
	}{
		{name: "scalar/nil", value: nil, want: Nil()},
		{name: "scalar/string", value: "foo", want: String("foo")},
		{name: "scalar/bool", value: true, want: Bool(true)},
		{name: "scalar/int", value: int(123), want: Int(123)},
		{name: "scalar/int32", value: int32(123), want: Int(123)},
		{name: "scalar/int16", value: int16(123), want: Int(123)},
		{name: "scalar/int8", value: int8(123), want: Int(123)},
		{name: "scalar/uint", value: uint(123), want: Uint(123)},
		{name: "scalar/uint32", value: uint32(123), want: Uint(123)},
		{name: "scalar/uint16", value: uint16(123), want: Uint(123)},
		{name: "scalar/uint8", value: uint8(123), want: Uint(123)},
		{name: "scalar/float32", value: float32(123), want: Float32(123)},
		{name: "scalar/float64", value: float64(123), want: Float64(123)},
		{name: "array/string", value: []string{"foo"}, want: Seq(String("foo"))},
		{name: "array/int", value: []int{123}, want: Seq(Int(123))},
		{name: "array/bool", value: []bool{true}, want: Seq(Bool(true))},
		{name: "map/string-int", value: map[string]int{"foo": 1}, want: Map(String("foo"), Int(1))},
		{name: "map/string-string", value: map[string]string{"foo": "bar"}, want: Map(String("foo"), String("bar"))},
		{name: "map/string-bool", value: map[string]bool{"foo": true}, want: Map(String("foo"), Bool(true))},
		{name: "marshaler", value: DummyMarshaler{Value: "foo"}, want: String("foo")},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := Node(test.value)
			require.NoError(t, err)
			got.Line = 0 // don't want to test line/column changes
			got.Column = 0
			testutil.Equal(t, test.want, got)
		})
	}
}

func TestNode_Error(t *testing.T) {
	badMarshal := DummyMarshaler{Err: errors.New("bad marshaler")}
	badAlias := DummyMarshaler{Value: &yaml.Node{Kind: yaml.AliasNode, Value: "missing"}}
	tests := []struct {
		name    string
		value   any
		wantErr string
	}{
		{name: "marshal/bad value", value: badMarshal, wantErr: "bad marshaler"},
		{name: "marshal/bad slice", value: []DummyMarshaler{badMarshal}, wantErr: "bad marshaler"},
		{name: "marshal/bad map key", value: map[DummyMarshaler]string{badMarshal: "foo"}, wantErr: "bad marshaler"},
		{name: "marshal/bad map value", value: map[string]DummyMarshaler{"foo": badMarshal}, wantErr: "bad marshaler"},
		{name: "unmarshal/bad value", value: badAlias, wantErr: "unknown anchor 'missing' referenced"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := Node(test.value)
			require.ErrorContains(t, err, test.wantErr)
		})
	}
}

func TestCreateNode(t *testing.T) {
	tests := []struct {
		name string
		f    func() *yaml.Node
		want any
	}{
		{
			name: "nil",
			f:    func() *yaml.Node { return Nil() },
			want: nil,
		},
		{
			name: "bool",
			f:    func() *yaml.Node { return Bool(true) },
			want: true,
		},
		{
			name: "string",
			f:    func() *yaml.Node { return String("foobar") },
			want: "foobar",
		},
		{
			name: "int",
			f:    func() *yaml.Node { return Int(123) },
			want: 123,
		},
		{
			name: "uint",
			f:    func() *yaml.Node { return Uint(123) },
			want: 123,
		},
		{
			name: "float32",
			f:    func() *yaml.Node { return Float32(12.5) },
			want: 12.5,
		},
		{
			name: "float64",
			f:    func() *yaml.Node { return Float64(12.5) },
			want: 12.5,
		},
		{
			name: "map",
			f: func() *yaml.Node {
				return Map(
					String("foo"), String("bar"),
					String("moo"), Int(123),
				)
			},
			want: map[string]any{
				"foo": "bar",
				"moo": 123,
			},
		},
		{
			name: "seq",
			f: func() *yaml.Node {
				return Seq(
					String("foo"),
					String("bar"),
					Int(123),
				)
			},
			want: []any{"foo", "bar", 123},
		},
		{
			name: "merge key",
			f: func() *yaml.Node {
				return Map(
					MergeKey(), Map(
						String("foo"), Int(123),
					),
				)
			},
			want: map[string]any{"foo": 123},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			node := tt.f()
			var decoded any
			require.NoError(t, node.Decode(&decoded))
			assert.Equal(t, tt.want, decoded)
		})
	}
}

func TestApply(t *testing.T) {
	tests := []struct {
		name string
		opt  Option
		want string
	}{
		{
			name: "line comment",
			opt:  WithLineComment("some line comment"),
			want: "foobar # some line comment\n",
		},
		{
			name: "head comment",
			opt:  WithHeadComment("some line comment"),
			want: "# some line comment\nfoobar\n",
		},
		{
			name: "foot comment",
			opt:  WithFootComment("some line comment"),
			want: "foobar\n# some line comment\n",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			node := &yaml.Node{
				Kind:  yaml.ScalarNode,
				Value: "foobar",
			}
			node = Apply(node, test.opt)

			b, err := yaml.Marshal(node)
			require.NoError(t, err)

			assert.Equal(t, test.want, string(b))
		})
	}
}
