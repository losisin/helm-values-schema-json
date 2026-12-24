package pkg

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse_InferType(t *testing.T) {
	tests := []struct {
		name  string
		files []string
		ptr   string
		want  Type
	}{
		{
			name:  "no annotations",
			files: []string{"foo: 1\n"},
			ptr:   "/properties/foo",
			want:  TypeInteger,
		},
		{
			name:  "ref",
			files: []string{"foo: 1 # @schema $ref: foo.json\n"},
			ptr:   "/properties/foo",
			want:  TypeUnset,
		},
		{
			name:  "infer false",
			files: []string{"foo: 1 # @schema infer: false\n"},
			ptr:   "/properties/foo",
			want:  TypeUnset,
		},
		{
			name:  "infer false on map",
			files: []string{"foo: {bar: 1} # @schema infer: false\n"},
			ptr:   "/properties/foo",
			want:  TypeUnset,
		},
		{
			name:  "infer false on list",
			files: []string{"foo: [1] # @schema infer: false\n"},
			ptr:   "/properties/foo",
			want:  TypeUnset,
		},
		{
			name:  "infer false keeps annotated type",
			files: []string{"foo: 1 # @schema infer: false; type: string\n"},
			ptr:   "/properties/foo",
			want:  TypeString,
		},
		{
			name:  "ref with infer",
			files: []string{"foo: 1 # @schema $ref: foo.json; infer\n"},
			ptr:   "/properties/foo",
			want:  TypeInteger,
		},
		{
			name:  "itemRef",
			files: []string{"foo: [1] # @schema itemRef: foo.json\n"},
			ptr:   "/properties/foo/items",
			want:  TypeUnset,
		},
		{
			name: "ref on first list item",
			files: []string{
				"foo:\n" +
					"  - 1 # @schema $ref: foo.json\n" +
					"  - 2\n",
			},
			ptr:  "/properties/foo/items",
			want: TypeUnset,
		},
		{
			name: "ref from itemProperties",
			files: []string{
				`foo: # @schema itemProperties: {"bar": {"$ref": "foo.json"}}` + "\n" +
					"  - bar: 1\n",
			},
			ptr:  "/properties/foo/items/properties/bar",
			want: TypeUnset,
		},
		{
			name: "ref on repeated merge key",
			files: []string{
				"base: &base\n" +
					"  foo: 1 # @schema $ref: foo.json\n" +
					"merged:\n" +
					"  <<: *base\n" +
					"  foo: 2\n",
			},
			ptr:  "/properties/merged/properties/foo",
			want: TypeUnset,
		},
		{
			name: "ref in earlier file",
			files: []string{
				"foo: 1 # @schema $ref: foo.json\n",
				"foo: 2\n",
			},
			ptr:  "/properties/foo",
			want: TypeUnset,
		},
		{
			name: "infer in later file",
			files: []string{
				"foo: 1 # @schema $ref: foo.json\n",
				"foo: 2 # @schema infer\n",
			},
			ptr:  "/properties/foo",
			want: TypeInteger,
		},
		{
			name: "ref in later file is ignored",
			files: []string{
				"foo: 1\n",
				"foo: 2 # @schema $ref: foo.json\n",
			},
			ptr:  "/properties/foo",
			want: TypeInteger,
		},
		{
			name: "infer false in later file is ignored",
			files: []string{
				"foo: 1\n",
				"foo: 2 # @schema infer: false\n",
			},
			ptr:  "/properties/foo",
			want: TypeInteger,
		},
		{
			name: "ref after null value",
			files: []string{
				"foo: null\n",
				"foo: 1 # @schema $ref: foo.json\n",
			},
			ptr:  "/properties/foo",
			want: TypeUnset,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newParser(&Config{})
			for _, file := range tt.files {
				require.NoError(t, p.Parse(t.Context(), "values.yaml", Referrer{}, []byte(file)))
			}
			schema := ParsePtr(tt.ptr).ResolveExact(p.Finish())
			require.NotNil(t, schema, "schema at %s", tt.ptr)
			assert.Equal(t, tt.want, schema.Type)
		})
	}
}

func TestParse_InferProperties(t *testing.T) {
	tests := []struct {
		name  string
		files []string
		want  []string
	}{
		{
			name:  "ref",
			files: []string{"foo: {bar: 1} # @schema $ref: foo.json\n"},
			want:  nil,
		},
		{
			name:  "infer false",
			files: []string{"foo: {bar: 1} # @schema infer: false\n"},
			want:  nil,
		},
		{
			name:  "ref with infer",
			files: []string{"foo: {bar: 1} # @schema $ref: foo.json; infer\n"},
			want:  []string{"bar"},
		},
		{
			name: "ref in later file is ignored",
			files: []string{
				"foo: {bar: 1}\n",
				"foo: {baz: 2} # @schema $ref: foo.json\n",
			},
			want: []string{"bar", "baz"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newParser(&Config{})
			for _, file := range tt.files {
				require.NoError(t, p.Parse(t.Context(), "values.yaml", Referrer{}, []byte(file)))
			}
			foo := p.Finish().Properties.Get("foo")
			require.NotNil(t, foo)
			assert.Equal(t, tt.want, slices.Collect(foo.Properties.Keys()))
		})
	}
}

func TestParse_InferItems(t *testing.T) {
	tests := []struct {
		name  string
		files []string
		want  bool
	}{
		{
			name:  "ref",
			files: []string{"foo: [1] # @schema $ref: foo.json\n"},
			want:  false,
		},
		{
			name:  "infer false",
			files: []string{"foo: [1] # @schema infer: false\n"},
			want:  false,
		},
		{
			name:  "ref with infer",
			files: []string{"foo: [1] # @schema $ref: foo.json; infer\n"},
			want:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newParser(&Config{})
			for _, file := range tt.files {
				require.NoError(t, p.Parse(t.Context(), "values.yaml", Referrer{}, []byte(file)))
			}
			foo := p.Finish().Properties.Get("foo")
			require.NotNil(t, foo)
			assert.Equal(t, tt.want, foo.Items != nil, "has items")
		})
	}
}

func TestParse_InferWarnings(t *testing.T) {
	tests := []struct {
		name        string
		files       []string
		wantWarning string
	}{
		{
			name: "ref in later file",
			files: []string{
				"foo: 1\n",
				"foo: 2 # @schema $ref: foo.json\n",
			},
			wantWarning: `ignoring "$ref" for inferring the schema, as earlier values of this key were already inferred`,
		},
		{
			name: "infer false in later file",
			files: []string{
				"foo: 1\n",
				"foo: 2 # @schema infer: false\n",
			},
			wantWarning: `ignoring "infer: false", as earlier values of this key were already inferred`,
		},
		{
			name: "ref on later list item",
			files: []string{
				"foo:\n" +
					"  - 1\n" +
					"  - 2 # @schema $ref: foo.json\n",
			},
			wantWarning: `ignoring "$ref" for inferring the schema, as earlier values of this key were already inferred`,
		},
		{
			name: "annotations inside key with ref",
			files: []string{
				"foo: # @schema $ref: foo.json\n" +
					"  bar: 1 # @schema minimum: 1; maximum: 2\n",
			},
			wantWarning: `ignoring "# @schema minimum; maximum" annotations, as the schema of /foo is not inferred due to "infer: false", "$ref", or "itemRef"`,
		},
		{
			name: "infer false inside key with ref",
			files: []string{
				"foo: # @schema $ref: foo.json\n" +
					"  bar: 1 # @schema infer: false\n",
			},
			wantWarning: `ignoring "# @schema infer" annotations, as the schema of /foo is not inferred due to "infer: false", "$ref", or "itemRef"`,
		},
		{
			name: "annotations on list item inside key with ref",
			files: []string{
				"foo: # @schema $ref: foo.json\n" +
					"  - 1 # @schema minimum: 1\n",
			},
			wantWarning: `ignoring "# @schema minimum" annotations, as the schema of /foo is not inferred due to "infer: false", "$ref", or "itemRef"`,
		},
		{
			name: "annotations nested inside key with ref",
			files: []string{
				"foo: # @schema $ref: foo.json\n" +
					"  bar:\n" +
					"    baz: 1 # @schema minimum: 1\n",
			},
			wantWarning: `ignoring "# @schema minimum" annotations, as the schema of /foo is not inferred due to "infer: false", "$ref", or "itemRef"`,
		},
		{
			name: "annotations inside alias in key with ref",
			files: []string{
				"base: &base\n" +
					"  baz: 1 # @schema minimum: 1\n" +
					"foo: # @schema $ref: foo.json\n" +
					"  bar: *base\n",
			},
			wantWarning: `ignoring "# @schema minimum" annotations, as the schema of /foo is not inferred due to "infer: false", "$ref", or "itemRef"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, logs := contextWithLogBuffer(t)
			p := newParser(&Config{})
			for _, file := range tt.files {
				require.NoError(t, p.Parse(ctx, "values.yaml", Referrer{}, []byte(file)))
			}
			assert.Contains(t, logs.String(), tt.wantWarning)
		})
	}
}

func TestParse_InferNoWarnings(t *testing.T) {
	tests := []struct {
		name  string
		files []string
	}{
		{
			name: "helm-docs comment inside key with ref",
			files: []string{
				"foo: # @schema $ref: foo.json\n" +
					"  # -- Some description\n" +
					"  bar: 1\n",
			},
		},
		{
			name: "infer turned on in later file",
			files: []string{
				"foo: 1 # @schema $ref: foo.json\n",
				"foo: 2 # @schema infer\n",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, logs := contextWithLogBuffer(t)
			p := newParser(&Config{UseHelmDocs: true})
			for _, file := range tt.files {
				require.NoError(t, p.Parse(ctx, "values.yaml", Referrer{}, []byte(file)))
			}
			assert.Empty(t, logs.String())
		})
	}
}

func TestParse_InferIgnoredOnlyWarnsOnce(t *testing.T) {
	ctx, logs := contextWithLogBuffer(t)
	p := newParser(&Config{})
	file := "foo:\n" +
		"  - 1\n" +
		"  - 2 # @schema $ref: foo.json\n" +
		"  - 3\n"
	require.NoError(t, p.Parse(ctx, "values.yaml", Referrer{}, []byte(file)))
	assert.Equal(t, 1, strings.Count(logs.String(), `ignoring "$ref"`), logs.String())
}

func TestParse_HasObjectValue(t *testing.T) {
	tests := []struct {
		name  string
		files []string
		want  bool
	}{
		{
			name:  "object",
			files: []string{"foo: {bar: 1} # @schema $ref: foo.json\n"},
			want:  true,
		},
		{
			name:  "scalar",
			files: []string{"foo: 1 # @schema $ref: foo.json\n"},
			want:  false,
		},
		{
			name: "object then scalar",
			files: []string{
				"foo: {bar: 1} # @schema $ref: foo.json\n",
				"foo: 1\n",
			},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newParser(&Config{})
			for _, file := range tt.files {
				require.NoError(t, p.Parse(t.Context(), "values.yaml", Referrer{}, []byte(file)))
			}
			assert.Equal(t, tt.want, p.Finish().Properties.Get("foo").hasObjectValue)
		})
	}
}

func TestParse_InferErrors(t *testing.T) {
	tests := []struct {
		name    string
		file    string
		wantErr string
	}{
		{
			name: "infer inside key with ref",
			file: "foo: # @schema $ref: foo.json\n" +
				"  bar: 1 # @schema infer\n",
			wantErr: `/foo/bar: parse @schema comments: infer: cannot infer the schema inside /foo, as it is not inferred due to "infer: false", "$ref", or "itemRef"`,
		},
		{
			name: "infer on list item inside key with ref",
			file: "foo: # @schema $ref: foo.json\n" +
				"  - 1 # @schema infer\n",
			wantErr: "/foo/0: parse @schema comments: infer: cannot infer the schema inside /foo",
		},
		{
			name: "infer nested inside key with ref",
			file: "foo: # @schema $ref: foo.json\n" +
				"  bar:\n" +
				"    baz: 1 # @schema infer\n",
			wantErr: "/foo/bar/baz: parse @schema comments: infer: cannot infer the schema inside /foo",
		},
		{
			name: "invalid infer inside key with ref",
			file: "foo: # @schema $ref: foo.json\n" +
				"  bar: 1 # @schema infer: foo\n",
			wantErr: "/foo/bar: parse @schema comments: infer: invalid boolean",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newParser(&Config{})
			err := p.Parse(t.Context(), "values.yaml", Referrer{}, []byte(tt.file))
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}
