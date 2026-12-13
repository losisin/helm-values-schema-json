package pkg

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/losisin/helm-values-schema-json/v3/internal/omap"
	"github.com/losisin/helm-values-schema-json/v3/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func TestBundleWithLoader_RemoveIDsError(t *testing.T) {
	var (
		loader = DummyLoader{
			LoadFunc: func(context.Context, *url.URL) (*Schema, error) {
				// Intentionally not load anything
				return nil, nil
			},
		}
		schema = &Schema{
			Ref: "foo.json",
		}
		absOutputDir = ""
		withoutIDs   = true
	)

	ctx := contextWithTestLogger(t)
	err := bundleWithLoader(ctx, loader, schema, absOutputDir, withoutIDs)
	assert.ErrorContains(t, err, "remove bundled $id: /$ref: no $defs found that matches $ref=\"foo.json\"")
}

// Regression test for when relative $refs inside cached remote schemas
// were resolved as local files, instead of relative to the schema's URL.
func TestBundleWithLoader_RelativeRefInCachedHTTPSchema(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		requests = append(requests, req.URL.Path)
		w.Header().Set("Cache-Control", "max-age=300")
		w.Header().Set("Content-Type", "application/json")
		switch req.URL.Path {
		case "/v1/deployment.json":
			_, _ = w.Write([]byte(`{"$ref": "_definitions.json#/definitions/Deployment"}`))
		case "/v1/_definitions.json":
			_, _ = w.Write([]byte(`{"definitions": {"Deployment": {"type": "object"}}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)

	dir := testutil.CreateTempDir(t, "schema-bundle-*")
	root, err := os.OpenRoot(dir)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, root.Close()) })

	// Shared between runs, same as the file cache is shared between CLI invocations
	httpCache := NewHTTPMemoryCache(NopHTTPCache(time.Now()))

	for _, run := range []string{"first run", "second run, using cache"} {
		httpLoader := NewHTTPLoader(server.Client(), httpCache)
		loader := NewCacheLoader(URLSchemeLoader{
			"http": httpLoader,
			"":     NewFileLoader((*RootFS)(root), dir),
		})
		schema := &Schema{Properties: omap.Of(
			omap.E("deploy", &Schema{Ref: server.URL + "/v1/deployment.json"}),
		)}

		ctx := contextWithTestLogger(t)
		require.NoError(t, bundleWithLoader(ctx, loader, schema, dir, false), run)
		assert.Equal(t, 2, schema.Defs.Len(), run)
	}

	// The second run must have used the cache
	testutil.Equal(t, []string{"/v1/deployment.json", "/v1/_definitions.json"}, requests, "requests")
}

func TestRefRelativeToNearestID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		ptr    Ptr
		schema *Schema
		want   string
		wantOk bool
	}{
		{
			name:   "nil schema",
			ptr:    Ptr{},
			schema: nil,
			want:   "",
			wantOk: false,
		},
		{
			name:   "empty ptr",
			ptr:    Ptr{},
			schema: &Schema{},
			want:   "",
			wantOk: false,
		},
		{
			name: "invalid path",
			ptr:  Ptr{"foo", "bar"},
			schema: &Schema{
				Defs: omap.Of(
					omap.E("foo.json", &Schema{ID: "hello"}),
				),
			},
			want:   "",
			wantOk: false,
		},
		{
			name: "no schemas with id",
			ptr:  Ptr{"$defs", "foo.json"},
			schema: &Schema{
				Defs: omap.Of(
					omap.E("foo.json", &Schema{}),
				),
			},
			want:   "",
			wantOk: false,
		},
		{
			name: "match by id, but remaining no fragment",
			ptr:  Ptr{"$defs", "foo.json"},
			schema: &Schema{
				Defs: omap.Of(
					omap.E("foo.json", &Schema{ID: "hello"}),
				),
			},
			want:   "hello",
			wantOk: true,
		},
		{
			name: "match by id and keep fragment",
			ptr:  Ptr{"$defs", "foo.json", "items"},
			schema: &Schema{
				Defs: omap.Of(
					omap.E("foo.json", &Schema{ID: "hello", Items: &Schema{}}),
				),
			},
			want:   "hello#/items",
			wantOk: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := refRelativeToNearestID(tt.ptr, tt.schema)
			if ok != tt.wantOk || got != tt.want {
				t.Errorf("wrong result\nptr: %[1]q (%#[1]v)\nwant: ok=%t, $ref=%q\ngot:  ok=%t, $ref=%q", tt.ptr, tt.wantOk, tt.want, ok, got)
			}
		})
	}
}

func TestRefRelativeToBasePath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		ref            *url.URL
		basePathForIDs string
		want           *url.URL
	}{
		{
			name: "ignore http",
			ref:  mustParseURL("http://example.com"),
			basePathForIDs: testutil.PerGOOS{
				Default: `/home/user`,
				Windows: `C:\User`,
			}.String(),
			want: mustParseURL("http://example.com"),
		},
		{
			name: "ignore already relative",
			ref:  mustParseURL("foo/bar"),
			basePathForIDs: testutil.PerGOOS{
				Default: `/home/user`,
				Windows: `C:\User`,
			}.String(),
			want: mustParseURL("foo/bar"),
		},
		{
			name: "ignore when cant make relative path",
			ref: mustParseURL(testutil.PerGOOS{
				Default: `/foo/bar`,
				Windows: `file://C:/User`,
			}.String()),
			basePathForIDs: testutil.PerGOOS{
				Default: `home/user`,
				Windows: `User`,
			}.String(),
			want: mustParseURL(testutil.PerGOOS{
				Default: `/foo/bar`,
				Windows: `file://C:/User`,
			}.String()),
		},
		{
			name: "change to subdir",
			ref: mustParseURL(testutil.PerGOOS{
				Default: `/home/user/foo/bar`,
				Windows: `file://C:/User/foo/bar`,
			}.String()),
			basePathForIDs: testutil.PerGOOS{
				Default: `/home/user`,
				Windows: `C:\User`,
			}.String(),
			want: mustParseURL(`foo/bar`),
		},
		{
			name: "change to parent dir",
			ref: mustParseURL(testutil.PerGOOS{
				Default: `/home/foo`,
				Windows: `file://C:/foo`,
			}.String()),
			basePathForIDs: testutil.PerGOOS{
				Default: `/home/user`,
				Windows: `C:\User`,
			}.String(),
			want: mustParseURL("../foo"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := refRelativeToBasePath(tt.ref, tt.basePathForIDs)
			testutil.Equal(t, tt.want, got)
		})
	}
}

func TestTrimFragment(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		ref  string
		want string
	}{
		{
			name: "empty id",
			ref:  "",
			want: "",
		},
		{
			name: "valid",
			ref:  "https://localhost/foo/bar",
			want: "https://localhost/foo/bar",
		},
		{
			name: "keeps userinfo",
			ref:  "https://user:pass@localhost/foo/bar",
			want: "https://user:pass@localhost/foo/bar",
		},
		{
			name: "removes fragment",
			ref:  "https://localhost/foo/bar#mayo",
			want: "https://localhost/foo/bar",
		},
		{
			name: "invalid URL",
			ref:  "::",
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := trimFragment(tt.ref)
			if got != tt.want {
				t.Fatalf("wrong result\nwant: %q\ngot:  %q", tt.want, got)
			}
		})
	}
}

func TestGenerateBundledName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		id   string
		defs *omap.Map[string, *Schema]
		want string
	}{
		{
			name: "empty id",
			id:   "",
			defs: new(omap.Map[string, *Schema]),
			want: "",
		},
		{
			name: "new item",
			id:   "foo.json",
			defs: new(omap.Map[string, *Schema]),
			want: "foo.json",
		},
		{
			name: "colliding item",
			id:   "some/path/foo.json",
			defs: omap.Of(
				omap.E("foo.json", &Schema{
					ID: "some/other/path/foo.json",
				}),
			),
			want: "foo.json_2",
		},
		{
			name: "existing item",
			id:   "foo.json",
			defs: omap.Of(
				omap.E("foo.json", &Schema{
					ID: "foo.json",
				}),
			),
			want: "foo.json",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := generateBundledName(tt.id, tt.defs)
			testutil.Equal(t, tt.want, got)
		})
	}
}

func TestBundle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		schema *Schema
		loader Loader
		want   *Schema
	}{
		{
			name:   "empty schema",
			schema: &Schema{},
			loader: DummyLoader{},
			want:   &Schema{},
		},

		{
			name: "sets $id",
			schema: &Schema{
				Properties: omap.Of(
					omap.E("foo", &Schema{Ref: "../some/file.json"}),
				),
			},
			loader: DummyLoader{
				LoadFunc: func(ctx context.Context, ref *url.URL) (*Schema, error) {
					return &Schema{}, nil
				},
			},
			want: &Schema{
				Properties: omap.Of(
					omap.E("foo", &Schema{Ref: "../some/file.json"}),
				),
				Defs: omap.Of(
					omap.E("file.json", &Schema{ID: "../some/file.json"}),
				),
			},
		},

		{
			name: "sets context ID",
			schema: &Schema{
				Properties: omap.Of(
					omap.E("foo", &Schema{
						ID:  "some-schema-id",
						Ref: "../some/file.json",
					}),
				),
			},
			loader: DummyLoader{
				LoadFunc: func(ctx context.Context, ref *url.URL) (*Schema, error) {
					var referrer string
					if v, ok := ctx.Value(loaderContextReferrer).(string); ok {
						referrer = v
					}
					return &Schema{Comment: "Referred by: " + referrer}, nil
				},
			},
			want: &Schema{
				Properties: omap.Of(
					omap.E("foo", &Schema{
						ID:  "some-schema-id",
						Ref: "../some/file.json",
					}),
				),
				Defs: omap.Of(
					omap.E("file.json", &Schema{
						ID:      "../some/file.json",
						Comment: "Referred by: some-schema-id",
					}),
				),
			},
		},

		{
			name: "only bundle once",
			schema: &Schema{
				Properties: omap.Of(
					omap.E("foo", &Schema{Ref: "../some/file.json"}),
					omap.E("bar", &Schema{Ref: "../some/file.json"}),
					omap.E("moo", &Schema{Ref: "../some/file.json"}),
				),
			},
			loader: DummyLoader{
				LoadFunc: func(ctx context.Context, ref *url.URL) (*Schema, error) {
					return &Schema{}, nil
				},
			},
			want: &Schema{
				Properties: omap.Of(
					omap.E("foo", &Schema{Ref: "../some/file.json"}),
					omap.E("bar", &Schema{Ref: "../some/file.json"}),
					omap.E("moo", &Schema{Ref: "../some/file.json"}),
				),
				Defs: omap.Of(
					omap.E("file.json", &Schema{ID: "../some/file.json"}),
				),
			},
		},

		{
			name: "already bundled self",
			schema: &Schema{
				Defs: omap.Of(
					omap.E("file.json", &Schema{
						ID: "../some/file.json",
						Properties: omap.Of(
							omap.E("foo", &Schema{Ref: "../some/file.json"}),
						),
					}),
				),
			},
			loader: DummyLoader{
				LoadFunc: func(ctx context.Context, ref *url.URL) (*Schema, error) {
					return &Schema{}, nil
				},
			},
			want: &Schema{
				Defs: omap.Of(
					omap.E("file.json", &Schema{
						ID: "../some/file.json",
						Properties: omap.Of(
							omap.E("foo", &Schema{Ref: "../some/file.json"}),
						),
					}),
				),
			},
		},

		{
			name: "subschema is bundled using id",
			schema: &Schema{
				Items: &Schema{Ref: "foo.json"},
			},
			loader: DummyLoader{
				func(ctx context.Context, ref *url.URL) (*Schema, error) {
					switch ref.String() {
					case "foo.json":
						return &Schema{
							Properties: omap.Of(
								omap.E("num", &Schema{Ref: "bar.json"}),
							),
							Defs: omap.Of(
								omap.E("bar.json", &Schema{
									ID:   "bar.json",
									Type: TypeNumber,
								}),
							),
						}, nil
					default:
						return nil, fmt.Errorf("undefined test schema: %s", ref)
					}
				},
			},
			want: &Schema{
				Items: &Schema{Ref: "foo.json"},
				Defs: omap.Of(
					omap.E("bar.json", &Schema{
						ID:   "bar.json",
						Type: TypeNumber,
					}),
					omap.E("foo.json", &Schema{
						ID: "foo.json",
						Properties: omap.Of(
							omap.E("num", &Schema{Ref: "bar.json"}),
						),
					}),
				),
			},
		},

		{
			name: "moved def with id is bundled while iterating root defs",
			schema: &Schema{
				Defs: omap.Of(omap.E("local", &Schema{Ref: "foo.json"})),
			},
			loader: DummyLoader{
				func(ctx context.Context, ref *url.URL) (*Schema, error) {
					switch ref.String() {
					case "foo.json":
						return &Schema{
							Defs: omap.Of(omap.E("bar.json", &Schema{
								ID:  "bar.json",
								Ref: "baz.json",
							})),
						}, nil
					case "baz.json":
						return &Schema{Type: TypeNumber}, nil
					default:
						return nil, fmt.Errorf("undefined test schema: %s", ref)
					}
				},
			},
			want: &Schema{
				Defs: omap.Of(
					omap.E("local", &Schema{Ref: "foo.json"}),
					omap.E("bar.json", &Schema{ID: "bar.json", Ref: "baz.json"}),
					omap.E("foo.json", &Schema{ID: "foo.json"}),
					omap.E("baz.json", &Schema{ID: "baz.json", Type: TypeNumber}),
				),
			},
		},

		{
			name: "subschema is bundled without id",
			schema: &Schema{
				Items: &Schema{Ref: "foo.json"},
			},
			loader: DummyLoader{
				func(ctx context.Context, ref *url.URL) (*Schema, error) {
					switch ref.String() {
					case "foo.json":
						return &Schema{
							Properties: omap.Of(omap.E("num", &Schema{Ref: "#/$defs/bar.json"})),
							Defs:       omap.Of(omap.E("bar.json", &Schema{Type: TypeNumber})),
						}, nil
					default:
						return nil, fmt.Errorf("undefined test schema: %s", ref)
					}
				},
			},
			want: &Schema{
				Items: &Schema{Ref: "foo.json"},
				Defs: omap.Of(omap.E("foo.json", &Schema{
					ID:         "foo.json",
					Properties: omap.Of(omap.E("num", &Schema{Ref: "#/$defs/bar.json"})),
					Defs:       omap.Of(omap.E("bar.json", &Schema{Type: TypeNumber})),
				})),
			},
		},

		{
			name:   "additionalProperties false",
			schema: &Schema{AdditionalProperties: SchemaFalse()},
			loader: DummyLoader{},
			want:   &Schema{AdditionalProperties: SchemaFalse()},
		},
		{
			name: "additionalProperties schema",
			schema: &Schema{
				AdditionalProperties: &Schema{Ref: "foo.json"},
			},
			loader: DummyLoader{
				LoadFunc: func(ctx context.Context, ref *url.URL) (*Schema, error) {
					return &Schema{Type: TypeString}, nil
				},
			},
			want: &Schema{
				AdditionalProperties: &Schema{Ref: "foo.json"},
				Defs: omap.Of(
					omap.E("foo.json", &Schema{
						ID:   "foo.json",
						Type: TypeString,
					}),
				),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := contextWithTestLogger(t)
			err := BundleSchema(ctx, tt.loader, tt.schema, "/")
			require.NoError(t, err)
			testutil.Equal(t, tt.want, tt.schema)

			want, err := yaml.Marshal(tt.want)
			require.NoError(t, err)
			t.Logf("Want:\n%s", string(want))

			got, err := yaml.Marshal(tt.schema)
			require.NoError(t, err)
			t.Logf("Got:\n%s", string(got))
		})
	}
}

func TestBundle_Errors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		schema  *Schema
		loader  Loader
		wantErr string
	}{
		{
			name:    "nil loader",
			schema:  &Schema{},
			loader:  nil,
			wantErr: "nil loader",
		},
		{
			name:    "nil schema",
			schema:  nil,
			loader:  DummyLoader{},
			wantErr: "nil schema",
		},
		{
			name: "invalid URL",
			schema: &Schema{
				Properties: omap.Of(
					omap.E("foo", &Schema{
						Ref: "::",
					}),
				),
			},
			loader:  DummyLoader{},
			wantErr: `/properties/foo/$ref: parse "::": missing protocol scheme`,
		},
		{
			name: "error in loaded schema",
			schema: &Schema{
				Properties: omap.Of(omap.E("foo", &Schema{Ref: "foo.json"})),
			},
			loader: DummyLoader{
				func(ctx context.Context, ref *url.URL) (*Schema, error) {
					switch ref.String() {
					case "foo.json":
						return &Schema{
							Properties: omap.Of(omap.E("bar", &Schema{Ref: "bar.json"})),
						}, nil
					default:
						return nil, fmt.Errorf("undefined test schema: %s", ref)
					}
				},
			},
			wantErr: `/properties/foo/properties/bar/$ref: undefined test schema: bar.json`,
		},
		{
			name: "error in moved def",
			schema: &Schema{
				Properties: omap.Of(omap.E("foo", &Schema{Ref: "foo.json"})),
			},
			loader: DummyLoader{
				func(ctx context.Context, ref *url.URL) (*Schema, error) {
					switch ref.String() {
					case "foo.json":
						return &Schema{
							Defs: omap.Of(omap.E("bar.json", &Schema{
								ID:  "bar.json",
								Ref: "baz.json",
							})),
						}, nil
					default:
						return nil, fmt.Errorf("undefined test schema: %s", ref)
					}
				},
			},
			wantErr: `/$defs/bar.json/$ref: undefined test schema: baz.json`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := contextWithTestLogger(t)
			err := BundleSchema(ctx, tt.loader, tt.schema, "/")
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}

func TestBundleRemoveIDs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		schema *Schema
		want   *Schema
	}{
		{
			name:   "empty schema",
			schema: &Schema{},
			want:   &Schema{},
		},

		{
			name: "single subschema has inline ref",
			schema: &Schema{
				Defs: omap.Of(
					omap.E("foo", &Schema{
						ID:    "foo.json",
						Items: &Schema{Ref: "#/$defs/items"},
						Defs: omap.Of(
							omap.E("items", &Schema{Type: TypeNumber}),
						),
					}),
				),
			},
			want: &Schema{
				Defs: omap.Of(
					omap.E("foo", &Schema{
						Items: &Schema{Ref: "#/$defs/foo/$defs/items"},
						Defs: omap.Of(
							omap.E("items", &Schema{Type: TypeNumber}),
						),
					}),
				),
			},
		},

		{
			name: "sub-subschema has inline ref",
			schema: &Schema{
				Defs: omap.Of(
					omap.E("foo", &Schema{
						ID:    "foo.json",
						Items: &Schema{Ref: "#/$defs/items"},
						Defs: omap.Of(
							omap.E("items", &Schema{Ref: "bar.json"}),
						),
					}),
					omap.E("bar", &Schema{
						ID:    "bar.json",
						Items: &Schema{Ref: "#/$defs/items"},
						Defs: omap.Of(
							omap.E("items", &Schema{Type: TypeNumber}),
						),
					}),
				),
			},
			want: &Schema{
				Defs: omap.Of(
					omap.E("foo", &Schema{
						Items: &Schema{Ref: "#/$defs/foo/$defs/items"},
						Defs: omap.Of(
							omap.E("items", &Schema{Ref: "#/$defs/bar"}),
						),
					}),
					omap.E("bar", &Schema{
						Items: &Schema{Ref: "#/$defs/bar/$defs/items"},
						Defs: omap.Of(
							omap.E("items", &Schema{Type: TypeNumber}),
						),
					}),
				),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := BundleRemoveIDs(tt.schema)
			require.NoError(t, err)
			testutil.Equal(t, tt.want, tt.schema)

			want, err := yaml.Marshal(tt.want)
			require.NoError(t, err)
			t.Logf("Want:\n%s", string(want))

			got, err := yaml.Marshal(tt.schema)
			require.NoError(t, err)
			t.Logf("Got:\n%s", string(got))
		})
	}
}

func TestBundleRemoveIDs_Errors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		schema  *Schema
		wantErr string
	}{
		{
			name:    "nil schema",
			schema:  nil,
			wantErr: "nil schema",
		},
		{
			name: "invalid URL",
			schema: &Schema{
				Properties: omap.Of(
					omap.E("foo", &Schema{
						Ref: "::",
					}),
				),
			},
			wantErr: `/properties/foo/$ref: parse $ref as URL: parse "::": missing protocol scheme`,
		},
		{
			name: "invalid ref",
			schema: &Schema{
				Properties: omap.Of(
					omap.E("foo", &Schema{
						Ref: "./no/$defs/with/this/ref",
					}),
				),
			},
			wantErr: `/properties/foo/$ref: no $defs found that matches $ref="./no/$defs/with/this/ref"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := BundleRemoveIDs(tt.schema)
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}

func TestRemoveUnusedDefs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		schema *Schema
		want   *Schema
	}{
		{
			name:   "empty schema",
			schema: &Schema{},
			want:   &Schema{},
		},

		{
			name: "remove single def",
			schema: &Schema{
				Defs: omap.Of(
					omap.E("foo.json", &Schema{ID: "foo.json"}),
				),
			},
			want: &Schema{},
		},

		{
			name: "keep single def",
			schema: &Schema{
				Items: &Schema{Ref: "foo.json"},
				Defs: omap.Of(
					omap.E("foo.json", &Schema{ID: "foo.json"}),
				),
			},
			want: &Schema{
				Items: &Schema{Ref: "foo.json"},
				Defs: omap.Of(
					omap.E("foo.json", &Schema{ID: "foo.json"}),
				),
			},
		},

		{
			name: "keep some remove some",
			schema: &Schema{
				Items: &Schema{Ref: "foo.json"},
				Defs: omap.Of(
					omap.E("foo.json", &Schema{ID: "foo.json"}),
					omap.E("bar.json", &Schema{ID: "bar.json"}),
					omap.E("moo.json", &Schema{ID: "moo.json"}),
				),
			},
			want: &Schema{
				Items: &Schema{Ref: "foo.json"},
				Defs: omap.Of(
					omap.E("foo.json", &Schema{ID: "foo.json"}),
				),
			},
		},

		{
			name: "remove double-referenced",
			schema: &Schema{
				Defs: omap.Of(
					omap.E("foo.json", &Schema{
						ID:    "foo.json",
						Items: &Schema{Ref: "bar.json"},
					}),
					omap.E("bar.json", &Schema{ID: "bar.json"}),
				),
			},
			want: &Schema{},
		},

		{
			name: "keep double referenced",
			schema: &Schema{
				Items: &Schema{Ref: "foo.json"},
				Defs: omap.Of(
					omap.E("foo.json", &Schema{
						ID:    "foo.json",
						Items: &Schema{Ref: "bar.json"},
					}),
					omap.E("bar.json", &Schema{ID: "bar.json"}),
				),
			},
			want: &Schema{
				Items: &Schema{Ref: "foo.json"},
				Defs: omap.Of(
					omap.E("foo.json", &Schema{
						ID:    "foo.json",
						Items: &Schema{Ref: "bar.json"},
					}),
					omap.E("bar.json", &Schema{ID: "bar.json"}),
				),
			},
		},

		{
			name: "remove some nested inline reference",
			schema: &Schema{
				Items: &Schema{Ref: "#/$defs/foo.json"},
				Defs: omap.Of(
					omap.E("foo.json", &Schema{
						Items: &Schema{Ref: "#/$defs/foo.json/definitions/bar.json"},
						Definitions: omap.Of(
							omap.E("bar.json", &Schema{Type: TypeString}),
							omap.E("moo.json", &Schema{Type: TypeString}),
							omap.E("doo.json", &Schema{Type: TypeString}),
						),
					}),
				),
			},
			want: &Schema{
				Items: &Schema{Ref: "#/$defs/foo.json"},
				Defs: omap.Of(
					omap.E("foo.json", &Schema{
						Items: &Schema{Ref: "#/$defs/foo.json/definitions/bar.json"},
						Definitions: omap.Of(
							omap.E("bar.json", &Schema{Type: TypeString}),
						),
					}),
				),
			},
		},

		{
			name: "inline ref through $id resolves relative to that $id",
			schema: &Schema{
				Items: &Schema{Ref: "#/properties/x/$defs/y"},
				Properties: omap.Of(
					omap.E("x", &Schema{
						ID: "x.json",
						Defs: omap.Of(
							omap.E("y", &Schema{Items: &Schema{Ref: "#/$defs/z"}}),
							omap.E("z", &Schema{Type: TypeString}),
							omap.E("w", &Schema{Type: TypeString}),
						),
					}),
				),
			},
			want: &Schema{
				Items: &Schema{Ref: "#/properties/x/$defs/y"},
				Properties: omap.Of(
					omap.E("x", &Schema{
						ID: "x.json",
						Defs: omap.Of(
							omap.E("y", &Schema{Items: &Schema{Ref: "#/$defs/z"}}),
							omap.E("z", &Schema{Type: TypeString}),
						),
					}),
				),
			},
		},

		{
			name: "ignore ref to missing def",
			schema: &Schema{
				Items: &Schema{Ref: "bar.json"},
				Defs: omap.Of(
					omap.E("foo.json", &Schema{ID: "foo.json"}),
				),
			},
			want: &Schema{
				Items: &Schema{Ref: "bar.json"},
			},
		},

		{
			name: "keep nested def referenced by $id with fragment",
			schema: &Schema{
				Items: &Schema{Ref: "foo.json#/definitions/bar"},
				Defs: omap.Of(
					omap.E("foo.json", &Schema{
						ID: "foo.json",
						Definitions: omap.Of(
							omap.E("bar", &Schema{Type: TypeString}),
							omap.E("moo", &Schema{Type: TypeString}),
						),
					}),
				),
			},
			want: &Schema{
				Items: &Schema{Ref: "foo.json#/definitions/bar"},
				Defs: omap.Of(
					omap.E("foo.json", &Schema{
						ID: "foo.json",
						Definitions: omap.Of(
							omap.E("bar", &Schema{Type: TypeString}),
						),
					}),
				),
			},
		},

		{
			name: "keep nested def referenced inline from within $id",
			schema: &Schema{
				Items: &Schema{Ref: "foo.json"},
				Defs: omap.Of(
					omap.E("foo.json", &Schema{
						ID:    "foo.json",
						Items: &Schema{Ref: "#/definitions/bar"},
						Definitions: omap.Of(
							omap.E("bar", &Schema{Type: TypeString}),
							omap.E("moo", &Schema{Type: TypeString}),
						),
					}),
				),
			},
			want: &Schema{
				Items: &Schema{Ref: "foo.json"},
				Defs: omap.Of(
					omap.E("foo.json", &Schema{
						ID:    "foo.json",
						Items: &Schema{Ref: "#/definitions/bar"},
						Definitions: omap.Of(
							omap.E("bar", &Schema{Type: TypeString}),
						),
					}),
				),
			},
		},

		{
			name: "ignore invalid refs",
			schema: &Schema{
				Items: &Schema{Ref: "#/foo.json"},
			},
			want: &Schema{
				Items: &Schema{Ref: "#/foo.json"},
			},
		},
		{
			name: "ignore invalid url",
			schema: &Schema{
				Items: &Schema{Ref: "::"},
			},
			want: &Schema{
				Items: &Schema{Ref: "::"},
			},
		},

		{
			name: "reference field in def",
			schema: &Schema{
				Items: &Schema{Ref: "#/$defs/foo.json/properties/moo"},
				Defs: omap.Of(
					omap.E("foo.json", &Schema{
						Properties: omap.Of(
							omap.E("moo", &Schema{Type: TypeString}),
						),
					}),
				),
			},
			want: &Schema{
				Items: &Schema{Ref: "#/$defs/foo.json/properties/moo"},
				Defs: omap.Of(
					omap.E("foo.json", &Schema{
						Properties: omap.Of(
							omap.E("moo", &Schema{Type: TypeString}),
						),
					}),
				),
			},
		},

		{
			name: "remove self-referential",
			schema: &Schema{
				Defs: omap.Of(
					omap.E("foo.json", &Schema{
						Properties: omap.Of(
							omap.E("moo", &Schema{Ref: "#/$defs/foo.json"}),
						),
					}),
				),
			},
			want: &Schema{},
		},

		{
			name: "remove referenced only from within itself",
			schema: &Schema{
				Defs: omap.Of(
					omap.E("foo.json", &Schema{
						Properties: omap.Of(
							omap.E("moo", &Schema{Ref: "#/$defs/foo.json/properties/doo"}),
							omap.E("doo", &Schema{Type: TypeString}),
						),
					}),
				),
			},
			want: &Schema{},
		},

		{
			name: "remove unreferenced cycle",
			schema: &Schema{
				Defs: omap.Of(
					omap.E("foo.json", &Schema{Items: &Schema{Ref: "#/$defs/bar.json"}}),
					omap.E("bar.json", &Schema{Items: &Schema{Ref: "#/$defs/foo.json"}}),
				),
			},
			want: &Schema{},
		},

		{
			name: "keep referenced cycle",
			schema: &Schema{
				Items: &Schema{Ref: "#/$defs/foo.json"},
				Defs: omap.Of(
					omap.E("foo.json", &Schema{Items: &Schema{Ref: "#/$defs/bar.json"}}),
					omap.E("bar.json", &Schema{Items: &Schema{Ref: "#/$defs/foo.json"}}),
					omap.E("moo.json", &Schema{Type: TypeString}),
				),
			},
			want: &Schema{
				Items: &Schema{Ref: "#/$defs/foo.json"},
				Defs: omap.Of(
					omap.E("foo.json", &Schema{Items: &Schema{Ref: "#/$defs/bar.json"}}),
					omap.E("bar.json", &Schema{Items: &Schema{Ref: "#/$defs/foo.json"}}),
				),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			RemoveUnusedDefs(tt.schema)
			testutil.Equal(t, tt.want, tt.schema)

			want, err := yaml.Marshal(tt.want)
			require.NoError(t, err)
			t.Logf("Want:\n%s", string(want))

			got, err := yaml.Marshal(tt.schema)
			require.NoError(t, err)
			t.Logf("Got:\n%s", string(got))
		})
	}
}

func TestK8sAliasLoader(t *testing.T) {
	t.Parallel()

	const (
		urlTemplate = "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/{{ .K8sSchemaVersion }}/"
		version     = "v1.33.1"
	)

	t.Run("expands $k8s alias in loaded schema", func(t *testing.T) {
		t.Parallel()
		inner := DummyLoader{
			LoadFunc: func(_ context.Context, _ *url.URL) (*Schema, error) {
				return &Schema{
					Properties: omap.Of(
						omap.E("probe", &Schema{Ref: "$k8s/io.k8s.api.core.v1.Probe.json"}),
					),
				}, nil
			},
		}
		loader := k8sAliasLoader{inner: inner, urlTemplate: urlTemplate, version: version}

		ref, _ := url.Parse("local.json")
		schema, err := loader.Load(t.Context(), ref)
		require.NoError(t, err)
		assert.Equal(t,
			"https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/v1.33.1/io.k8s.api.core.v1.Probe.json",
			schema.Properties.Get("probe").Ref,
		)
	})

	t.Run("propagates loader error", func(t *testing.T) {
		t.Parallel()
		inner := DummyLoader{
			LoadFunc: func(_ context.Context, _ *url.URL) (*Schema, error) {
				return nil, fmt.Errorf("load failed")
			},
		}
		loader := k8sAliasLoader{inner: inner, urlTemplate: urlTemplate, version: version}

		ref, _ := url.Parse("local.json")
		_, err := loader.Load(t.Context(), ref)
		assert.ErrorContains(t, err, "load failed")
	})

	t.Run("returns nil schema as-is", func(t *testing.T) {
		t.Parallel()
		inner := DummyLoader{
			LoadFunc: func(_ context.Context, _ *url.URL) (*Schema, error) {
				return nil, nil
			},
		}
		loader := k8sAliasLoader{inner: inner, urlTemplate: urlTemplate, version: version}

		ref, _ := url.Parse("local.json")
		schema, err := loader.Load(t.Context(), ref)
		require.NoError(t, err)
		assert.Nil(t, schema)
	})

	t.Run("expands $k8s alias in external schema loaded during bundling", func(t *testing.T) {
		t.Parallel()
		// Simulate: values.yaml has @schema $ref: local.json
		// local.json contains $ref: $k8s/io.k8s.api.core.v1.Probe.json
		// After bundling with k8sAliasLoader, the k8s schema should be loaded and bundled.
		k8sSchemaURL := "https://example.com/k8s/v1.33.1/io.k8s.api.core.v1.Probe.json"
		inner := DummyLoader{
			LoadFunc: func(_ context.Context, ref *url.URL) (*Schema, error) {
				switch ref.String() {
				case "local.json":
					// Local schema contains a $k8s/ ref — simulates the bug scenario
					return &Schema{Ref: "$k8s/io.k8s.api.core.v1.Probe.json"}, nil
				case k8sSchemaURL:
					return &Schema{Type: TypeObject}, nil
				default:
					return nil, fmt.Errorf("unexpected ref: %s", ref)
				}
			},
		}
		loader := k8sAliasLoader{
			inner:       inner,
			urlTemplate: "https://example.com/k8s/{{ .K8sSchemaVersion }}/",
			version:     version,
		}

		root := &Schema{
			Properties: omap.Of(
				omap.E("probe", &Schema{
					Ref:         "local.json",
					RefReferrer: ReferrerDir("."),
				}),
			),
		}

		ctx := contextWithTestLogger(t)
		require.NoError(t, bundleWithLoader(ctx, loader, root, "/", false))
		// Both local.json and the k8s schema should have been loaded and bundled.
		assert.NotNil(t, root.Defs)
	})
}

func TestBundleStripSchemas(t *testing.T) {
	const (
		stripTestDraft7    = "http://json-schema.org/draft-07/schema#"
		stripTestDraft2020 = "https://json-schema.org/draft/2020-12/schema"
	)

	tests := []struct {
		mode                  BundleStripSchema
		wantRoot              string
		wantSame              string
		wantSameNoID          string
		wantOther             string
		wantOtherSameAsParent string
		wantOtherSameAsRoot   string
		wantNoID              string
		wantInheritsItems     string
	}{
		{
			mode:                  BundleStripSchemaKeep,
			wantRoot:              stripTestDraft2020,
			wantSame:              stripTestDraft2020,
			wantSameNoID:          stripTestDraft2020,
			wantOther:             stripTestDraft7,
			wantOtherSameAsParent: stripTestDraft7,
			wantOtherSameAsRoot:   stripTestDraft2020,
			wantNoID:              stripTestDraft7,
			wantInheritsItems:     stripTestDraft2020,
		},
		{
			mode:                BundleStripSchemaAuto,
			wantRoot:            stripTestDraft2020,
			wantOther:           stripTestDraft7,
			wantOtherSameAsRoot: stripTestDraft2020,
		},
		{
			mode:     BundleStripSchemaDrop,
			wantRoot: stripTestDraft2020,
		},
	}

	for _, tt := range tests {
		t.Run(string(tt.mode), func(t *testing.T) {
			schema := &Schema{
				Schema: stripTestDraft2020,
				Defs: omap.Of(omap.E("same.json",
					&Schema{
						Schema: stripTestDraft2020,
						ID:     "same.json",
						Definitions: omap.Of(
							omap.E("noID", &Schema{Schema: stripTestDraft2020}),
						),
					}),
					omap.E("other.json",
						&Schema{
							Schema: stripTestDraft7,
							ID:     "other.json",
							Definitions: omap.Of(
								omap.E("sameAsParent", &Schema{Schema: stripTestDraft7, ID: "nested.json"}),
								omap.E("sameAsRoot", &Schema{Schema: stripTestDraft2020, ID: "nested2.json"}),
							),
						}),
					omap.E("noID.json", &Schema{Schema: stripTestDraft7}),
					omap.E("inherits.json", &Schema{
						ID:    "inherits.json",
						Items: &Schema{Schema: stripTestDraft2020, ID: "items.json"},
					}),
				),
			}

			BundleStripSchemas(schema, tt.mode)

			other := schema.Defs.Get("other.json")
			assert.Equal(t, tt.wantRoot, schema.Schema, "root")
			assert.Equal(t, tt.wantSame, schema.Defs.Get("same.json").Schema, "same")
			assert.Equal(t, tt.wantSameNoID, schema.Defs.Get("same.json").Definitions.Get("noID").Schema, "sameNoID")
			assert.Equal(t, tt.wantOther, other.Schema, "other")
			assert.Equal(t, tt.wantOtherSameAsParent, other.Definitions.Get("sameAsParent").Schema, "otherSameAsParent")
			assert.Equal(t, tt.wantOtherSameAsRoot, other.Definitions.Get("sameAsRoot").Schema, "otherSameAsRoot")
			assert.Equal(t, tt.wantNoID, schema.Defs.Get("noID.json").Schema, "noID")
			assert.Equal(t, tt.wantInheritsItems, schema.Defs.Get("inherits.json").Items.Schema, "inheritsItems")
		})
	}
}

func TestBundleStripSchemas_Nil(t *testing.T) {
	require.NotPanics(t, func() {
		BundleStripSchemas(nil, BundleStripSchemaAuto)
	})
}

func TestSameSchemaDialect(t *testing.T) {
	tests := []struct {
		name string
		a, b string
		want bool
	}{
		{"exact match", "https://json-schema.org/draft/2020-12/schema", "https://json-schema.org/draft/2020-12/schema", true},
		{"ignore fragment", "http://json-schema.org/draft-07/schema#", "http://json-schema.org/draft-07/schema", true},
		{"ignore scheme", "http://json-schema.org/draft-07/schema#", "https://json-schema.org/draft-07/schema#", true},
		{"different draft", "https://json-schema.org/draft-07/schema#", "https://json-schema.org/draft/2020-12/schema#", false},
		{"empty", "", "https://json-schema.org/draft/2020-12/schema", false},
	}
	for _, tt := range tests {
		t.Run(tt.a+" "+tt.b, func(t *testing.T) {
			assert.Equal(t, tt.want, sameSchemaDialect(tt.a, tt.b))
		})
	}
}
