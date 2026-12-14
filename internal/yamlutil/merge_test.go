package yamlutil

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func TestMapScanner(t *testing.T) {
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
			name: "merged pairs at the position of the merge key",
			yaml: `
replicas: 2
<<: {replicas: 1, image: nginx}
image: redis
`,
			want: []string{"replicas=2", "replicas=1", "image=nginx", "image=redis"},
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
			scanner := NewMapScanner(doc.Content[0], nil)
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

func TestMapScanner_MergeKeyReferringToParent(t *testing.T) {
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
	scanner := NewMapScanner(child, []*yaml.Node{root, app})
	for scanner.Scan() {
		got = append(got, scanner.Key().Value+"="+scanner.Value().Value)
	}
	require.NoError(t, scanner.Err())
	assert.Equal(t, []string{"c=3", "b=2"}, got)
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
