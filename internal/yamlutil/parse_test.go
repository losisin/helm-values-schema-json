package yamlutil

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func TestResolveAlias(t *testing.T) {
	var doc yaml.Node
	require.NoError(t, yaml.Unmarshal([]byte("foo: &foo {x: 1}\nbar: *foo\n"), &doc))
	root := doc.Content[0]
	foo, bar := root.Content[1], root.Content[3]

	assert.Same(t, foo, ResolveAlias(foo), "not an alias")
	assert.Same(t, foo, ResolveAlias(bar), "alias")

	unresolved := &yaml.Node{Kind: yaml.AliasNode}
	assert.Same(t, unresolved, ResolveAlias(unresolved), "alias without target")
}

func TestParseHelmValues(t *testing.T) {
	tests := []struct {
		name     string
		yaml     string
		wantKind yaml.Kind
		wantErr  string
	}{
		{
			name: "valid merge keys",
			yaml: `
base: &base {x: 1}
a: {<<: *base}
b: {<<: [*base, {y: 2}, *base]}
c: &c {d: {<<: *base, e: *base}}
`,
			wantKind: yaml.MappingNode,
		},
		{
			name:    "alias to a value containing it",
			yaml:    "app: &app\n  settings:\n    namespace:\n      - *app\n",
			wantErr: `line 4: alias "*app" must not refer to a value containing it`,
		},
		{
			name:    "merge key referring to own mapping",
			yaml:    "a: &a\n  <<: *a\n",
			wantErr: `line 2: alias "*a" must not refer to a value containing it`,
		},
		{
			name:    "merge key referring to parent mapping",
			yaml:    "a: &a\n  b:\n    <<: [{c: 1}, *a]\n",
			wantErr: `line 3: alias "*a" must not refer to a value containing it`,
		},
		{
			name: "empty file",
			yaml: "# only a comment\n",
		},
		{
			name:    "invalid YAML",
			yaml:    "a: [",
			wantErr: "yaml: line 1: did not find expected node content",
		},
		{
			name:    "scalar",
			yaml:    "a: 1\n<<: foo\n",
			wantErr: `line 2: merge key "<<" must be a mapping or a sequence of mappings`,
		},
		{
			name:    "sequence with scalar",
			yaml:    "a:\n  b:\n    <<: [{x: 1}, foo]\n",
			wantErr: `line 3: merge key "<<" must be a mapping or a sequence of mappings`,
		},
		{
			name:    "alias to sequence",
			yaml:    "list: &list [{x: 1}]\na:\n  <<: *list\n",
			wantErr: `line 3: merge key "<<" must be a mapping or a sequence of mappings`,
		},
		{
			name:    "in sequence item",
			yaml:    "- {<<: foo}\n",
			wantErr: `line 1: merge key "<<" must be a mapping or a sequence of mappings`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, err := ParseHelmValues([]byte(tt.yaml))
			if tt.wantErr != "" {
				assert.EqualError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			if tt.wantKind == 0 {
				assert.Nil(t, root)
				return
			}
			assert.Equal(t, tt.wantKind, root.Kind)
		})
	}
}

func TestParseHelmValues_Booleans(t *testing.T) {
	root, err := ParseHelmValues([]byte("[y, Y, yes, Yes, YES, on, On, ON, n, N, no, No, NO, off, Off, OFF, yEs, \"no\", 'on', !!str off]"))
	require.NoError(t, err)
	var got []any
	require.NoError(t, root.Decode(&got))
	assert.Equal(t, []any{
		true, true, true, true, true, true, true, true,
		false, false, false, false, false, false, false, false,
		"yEs", "no", "on", "off",
	}, got)
}
