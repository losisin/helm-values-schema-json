package yamlutil

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func TestMappingScanner(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		want    []string
		wantErr string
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
			name: "merged pairs come before the direct ones",
			yaml: `
port: 80
<<: {replicas: 1, image: nginx}
replicas: 2
`,
			want: []string{"replicas=1", "image=nginx", "port=80", "replicas=2"},
		},
		{
			name: "sequence is scanned from lowest to highest precedence",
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
			name:    "merge key with scalar",
			yaml:    `{a: 1, <<: foo}`,
			wantErr: `merge key "<<" must be a mapping or a sequence of mappings`,
		},
		{
			name: "nested merge key with scalar",
			yaml: `
<<: [{a: 1}, {<<: [foo]}]
`,
			wantErr: `merge key "<<" must be a mapping or a sequence of mappings`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var doc yaml.Node
			require.NoError(t, yaml.Unmarshal([]byte(tt.yaml), &doc))

			var got []string
			scanner := NewMappingScanner(doc.Content[0], nil)
			for scanner.Scan() {
				got = append(got, scanner.Key().Value+"="+scanner.Value().Value)
			}

			if tt.wantErr != "" {
				assert.ErrorContains(t, scanner.Err(), tt.wantErr)
				assert.False(t, scanner.Scan(), "Scan after error")
				return
			}
			require.NoError(t, scanner.Err())
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestMappingScanner_MergeKeyReferringToParent(t *testing.T) {
	var doc yaml.Node
	require.NoError(t, yaml.Unmarshal([]byte(`
app: &app
  a: 1
  child:
    <<: [*app, {c: 3}]
    b: 2
`), &doc))
	root := doc.Content[0]
	app := root.Content[1]
	child := app.Content[3]

	var got []string
	scanner := NewMappingScanner(child, []*yaml.Node{root, app})
	for scanner.Scan() {
		got = append(got, scanner.Key().Value+"="+scanner.Value().Value)
	}
	require.NoError(t, scanner.Err())
	assert.Equal(t, []string{"c=3", "b=2"}, got)
}

func TestMappingKeysInOrder(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want []string
	}{
		{
			name: "no merge keys",
			yaml: `{b: 1, a: 2}`,
			want: []string{"b", "a"},
		},
		{
			name: "merged keys at the position of the merge key",
			yaml: `
port: 80
<<: [{replicas: 1, image: nginx}, {name: foo}]
replicas: 2
`,
			want: []string{"port", "replicas", "image", "name", "replicas"},
		},
		{
			name: "nested merge keys and aliases",
			yaml: `
base: &base {x: 1}
app:
  <<: {<<: *base, y: 2}
  z: 3
`,
			want: []string{"base", "app"},
		},
		{
			name: "merge key with scalar is skipped",
			yaml: `{a: 1, <<: foo}`,
			want: []string{"a"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var doc yaml.Node
			require.NoError(t, yaml.Unmarshal([]byte(tt.yaml), &doc))
			assert.Equal(t, tt.want, MappingKeysInOrder(doc.Content[0], nil))
		})
	}

	t.Run("nested mapping", func(t *testing.T) {
		var doc yaml.Node
		require.NoError(t, yaml.Unmarshal([]byte(`
base: &base {x: 1}
app:
  <<: {<<: *base, y: 2}
  z: 3
`), &doc))
		app := doc.Content[0].Content[3]
		assert.Equal(t, []string{"x", "y", "z"}, MappingKeysInOrder(app, nil))
	})

	t.Run("merge key referring to a parent", func(t *testing.T) {
		var doc yaml.Node
		require.NoError(t, yaml.Unmarshal([]byte(`
app: &app
  a: 1
  child:
    <<: *app
    b: 2
`), &doc))
		root := doc.Content[0]
		app := root.Content[1]
		child := app.Content[3]
		assert.Equal(t, []string{"b"}, MappingKeysInOrder(child, []*yaml.Node{root, app}))
	})
}

func TestResolveAlias(t *testing.T) {
	var doc yaml.Node
	require.NoError(t, yaml.Unmarshal([]byte(`
foo: &foo {x: 1}
bar: *foo
app: &app
  self: *app
`), &doc))
	root := doc.Content[0]
	foo, bar := root.Content[1], root.Content[3]
	app := root.Content[5]
	self := app.Content[1]

	assert.Same(t, foo, ResolveAlias(foo, nil), "not an alias")
	assert.Same(t, foo, ResolveAlias(bar, nil), "alias")
	assert.Same(t, self, ResolveAlias(self, []*yaml.Node{root, app}), "alias to a parent")
	assert.Same(t, app, ResolveAlias(self, nil), "alias to a node that is not a parent")

	unresolved := &yaml.Node{Kind: yaml.AliasNode}
	assert.Same(t, unresolved, ResolveAlias(unresolved, nil), "alias without target")
}

func TestIsMergeKey(t *testing.T) {
	var doc yaml.Node
	require.NoError(t, yaml.Unmarshal([]byte(`{<<: {a: 1}, "<<": b, c: d}`), &doc))
	root := doc.Content[0]
	assert.True(t, IsMergeKey(root.Content[0]), "merge key")
	assert.False(t, IsMergeKey(root.Content[2]), "quoted merge key")
	assert.False(t, IsMergeKey(root.Content[4]), "normal key")
}
