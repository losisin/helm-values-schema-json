package yamlutil

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func TestPairs(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want []string
	}{
		{
			name: "no merge keys",
			yaml: `{a: 1, b: 2}`,
			want: []string{"a=1", "b=2"},
		},
		{
			name: "empty mapping",
			yaml: `{}`,
		},
		{
			name: "merged pairs at the position of the merge key",
			yaml: `
replicas: 2
<<: {replicas: 1, image: nginx}
image: redis
`,
			want: []string{"replicas=2", "replicas=1", "image=nginx", "image=redis"},
		},
		{
			name: "sequence from lowest to highest precedence",
			yaml: `
<<: [{x: a}, {x: b, y: b}]
`,
			want: []string{"x=b", "y=b", "x=a"},
		},
		{
			name: "nested merge keys",
			yaml: `
<<:
  <<: {x: inner, y: inner}
  x: outer
z: direct
`,
			want: []string{"x=inner", "y=inner", "x=outer", "z=direct"},
		},
		{
			name: "invalid merge keys are skipped",
			yaml: `
a: 1
<<: foo
list: &list [{x: 1}]
<<: *list
<<: [{b: 2}, {<<: [foo]}]
`,
			want: []string{"a=1", "list=", "b=2"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var doc yaml.Node
			require.NoError(t, yaml.Unmarshal([]byte(tt.yaml), &doc))

			var got []string
			for key, value := range Pairs(doc.Content[0]) {
				got = append(got, key.Value+"="+value.Value)
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPairs_Break(t *testing.T) {
	var doc yaml.Node
	require.NoError(t, yaml.Unmarshal([]byte(`{a: 1, <<: [{b: 2}], c: 3}`), &doc))

	for _, want := range [][]string{{"a"}, {"a", "b"}, {"a", "b", "c"}} {
		var got []string
		for key := range Pairs(doc.Content[0]) {
			got = append(got, key.Value)
			if len(got) == len(want) {
				break
			}
		}
		assert.Equal(t, want, got)
	}
}

func TestOverriddenKeyNodes(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want []string
	}{
		{
			name: "wrong node type",
			yaml: `m: foobar`,
		},
		{
			name: "no merge keys",
			yaml: `m: {a: 1, b: 2}`,
		},
		{
			name: "merge key replaces keys before it",
			yaml: `m: {x: 1, <<: {x: 2, y: 2}}`,
			want: []string{"x=1"},
		},
		{
			name: "keys after merge key replace merged keys",
			yaml: `m: {<<: {x: 1, y: 1}, x: 2}`,
			want: []string{"x=1"},
		},
		{
			name: "earlier sources in sequence win",
			yaml: `m: {<<: [{x: a}, {x: b}]}`,
			want: []string{"x=b"},
		},
		{
			name: "same source twice is not replaced",
			yaml: `{a: &a {x: 1}, m: {<<: [*a, *a]}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var doc yaml.Node
			require.NoError(t, yaml.Unmarshal([]byte(tt.yaml), &doc))
			root := doc.Content[0]
			node := root.Content[len(root.Content)-1] // value of "m"
			replaced := OverriddenKeyNodes(node)

			var got []string
			for key, value := range Pairs(node) {
				if slices.Contains(replaced, key) {
					got = append(got, key.Value+"="+value.Value)
				}
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestIsMergeKey(t *testing.T) {
	var doc yaml.Node
	require.NoError(t, yaml.Unmarshal([]byte(`{<<: {a: 1}, "<<": b, c: d}`), &doc))
	root := doc.Content[0]
	assert.True(t, IsMergeKey(root.Content[0]), "merge key")
	assert.False(t, IsMergeKey(root.Content[2]), "quoted merge key")
	assert.False(t, IsMergeKey(root.Content[4]), "normal key")
}
