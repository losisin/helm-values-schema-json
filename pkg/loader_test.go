package pkg

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/losisin/helm-values-schema-json/v3/internal/clilog"
	"github.com/losisin/helm-values-schema-json/v3/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad_Errors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		loader  Loader
		ref     *url.URL
		wantErr string
	}{
		{
			name:    "nil loader",
			loader:  nil,
			ref:     mustParseURL(""),
			wantErr: "nil loader",
		},
		{
			name:    "nil ref",
			loader:  DummyLoader{},
			ref:     nil,
			wantErr: "cannot load empty $ref",
		},
		{
			name:    "empty ref",
			loader:  DummyLoader{},
			ref:     mustParseURL(""),
			wantErr: "cannot load empty $ref",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := contextWithTestLogger(t)
			_, err := Load(ctx, tt.loader, tt.ref, "/")
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}

func TestFileLoader_Error(t *testing.T) {
	cwd, err := os.Getwd()
	require.NoError(t, err)

	tests := []struct {
		name       string
		url        *url.URL
		fsRootPath string
		wantErr    string
		wantErrIs  error
	}{
		{
			name:       "invalid scheme",
			url:        mustParseURL("ftp:///foo"),
			fsRootPath: cwd,
			wantErr:    `file url in $ref="ftp:///foo" must start with "file://", "./", or "/"`,
		},
		{
			name:       "empty path",
			url:        mustParseURL(""),
			fsRootPath: cwd,
			wantErr:    `file url in $ref="" must contain a path`,
		},
		{
			name:       "invalid path",
			url:        mustParseURL("file://"),
			fsRootPath: cwd,
			wantErr:    `parse file url: unexpected empty file://`,
		},
		{
			name: "path escapes parent",
			url: mustParseURL(testutil.PerGOOS{
				Default: "file:///file/that/does/not/exist",
				Windows: "file://D:/file/that/does/not/exist",
			}.String()),
			fsRootPath: cwd,
			wantErr:    "path escapes from parent",
		},
		{
			name:       "path not found",
			url:        mustParseURL("./local/file/that/does/not/exist"),
			fsRootPath: cwd,
			wantErrIs:  os.ErrNotExist,
		},
		{
			name:       "invalid JSON",
			url:        mustParseURL("./invalid-schema.json"),
			fsRootPath: cwd,
			wantErr:    `parse JSON file: jsontext: invalid character 'h' in literal true`,
		},
		{
			name:       "invalid YAML",
			url:        mustParseURL("./invalid-schema.yaml"),
			fsRootPath: cwd,
			wantErr:    `parse YAML file: yaml: did not find expected key`,
		},
		{
			name: "fail to get relative path from fsRootPath",
			url: mustParseURL(testutil.PerGOOS{
				Default: "/foo/bar",
				Windows: "file://C:/foo/bar",
			}.String()),
			fsRootPath: filepath.FromSlash("some/relative/path"),
			wantErr: testutil.PerGOOS{
				Default: `get relative path from bundle root: Rel: can't make /foo/bar relative to some/relative/path`,
				Windows: `get relative path from bundle root: Rel: can't make C:\foo\bar relative to some\relative\path`,
			}.String(),
		},
	}

	root, err := os.OpenRoot(filepath.FromSlash("../testdata/bundle"))
	require.NoError(t, err)
	defer func() {
		require.NoError(t, root.Close())
	}()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loader := NewFileLoader((*RootFS)(root), tt.fsRootPath)
			ctx := contextWithTestLogger(t)
			_, err := loader.Load(ctx, tt.url)

			if tt.wantErrIs != nil {
				assert.ErrorIs(t, err, tt.wantErrIs)
			} else {
				assert.ErrorContains(t, err, tt.wantErr)
			}
		})
	}
}

type DummyFS struct {
	OpenFunc func(name string) (fs.File, error)
}

var _ fs.FS = DummyFS{}

// Open implements [fs.FS].
func (d DummyFS) Open(name string) (fs.File, error) {
	return d.OpenFunc(name)
}

type DummyFile struct {
	StatFunc  func() (fs.FileInfo, error)
	ReadFunc  func([]byte) (int, error)
	CloseFunc func() error
}

var _ fs.File = DummyFile{}

// Close implements [fs.File].
func (d DummyFile) Close() error {
	return d.CloseFunc()
}

// Read implements [fs.File].
func (d DummyFile) Read(b []byte) (int, error) {
	return d.ReadFunc(b)
}

// Stat implements [fs.File].
func (d DummyFile) Stat() (fs.FileInfo, error) {
	return d.StatFunc()
}

func TestFileLoader_TestFSError(t *testing.T) {
	root := DummyFS{
		OpenFunc: func(name string) (fs.File, error) {
			return DummyFile{
				CloseFunc: func() error { return nil },
				ReadFunc: func([]byte) (int, error) {
					return 0, fmt.Errorf("dummy error")
				},
			}, nil
		},
	}

	loader := NewFileLoader(root, "")
	ctx := contextWithTestLogger(t)
	_, err := loader.Load(ctx, mustParseURL("./some-fake-file.txt"))
	assert.ErrorContains(t, err, "dummy error")
}

func TestURLSchemeLoader_Error(t *testing.T) {
	tests := []struct {
		name    string
		url     *url.URL
		loader  URLSchemeLoader
		wantErr string
	}{
		{
			name: "invalid scheme",
			url:  mustParseURL("bar:///foo"),
			loader: URLSchemeLoader{
				"foo": DummyLoader{},
			},
			wantErr: `unsupported operation: cannot load schema from $ref="bar:///foo", supported schemes: foo`,
		},
		{
			name: "loader returns error",
			url:  mustParseURL("foo://"),
			loader: URLSchemeLoader{
				"foo": DummyLoader{
					LoadFunc: func(ctx context.Context, ref *url.URL) (*Schema, error) {
						return nil, fmt.Errorf("test error")
					},
				},
			},
			wantErr: `test error`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := contextWithTestLogger(t)
			_, err := tt.loader.Load(ctx, tt.url)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestCacheLoader(t *testing.T) {
	counter := 0
	loader := NewCacheLoader(DummyLoader{
		LoadFunc: func(ctx context.Context, ref *url.URL) (*Schema, error) {
			counter++
			return &Schema{
				Enum: []any{counter},
			}, nil
		},
	})

	ctx := contextWithTestLogger(t)
	schema1, err := loader.Load(ctx, mustParseURL("foo://"))
	require.NoError(t, err)
	schema2, err := loader.Load(ctx, mustParseURL("foo://"))
	require.NoError(t, err)
	schema3, err := loader.Load(ctx, mustParseURL("foo://"))
	require.NoError(t, err)

	assert.Same(t, schema1, schema2)
	assert.Same(t, schema2, schema3)
	assert.Same(t, schema3, schema1)
	testutil.Equal(t, 1, schema1.Enum[0], "schema1")
	testutil.Equal(t, 1, schema2.Enum[0], "schema2")
	testutil.Equal(t, 1, schema3.Enum[0], "schema3")
}

func TestHTTPLoader(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		response     string
		responseType string
		want         *Schema
		wantFunc     func(serverURL string) *Schema
	}{
		{
			name:     "empty object",
			response: `{"$comment": "hello"}`,
			want:     &Schema{Comment: "hello"},
		},
		{
			name:         "JSON content",
			response:     `{"$comment": "hello"}`,
			responseType: "application/json",
			want:         &Schema{Comment: "hello"},
		},
		{
			name:         "charset",
			response:     `{"$comment": "hello"}`,
			responseType: "application/json; charset=utf8",
			want:         &Schema{Comment: "hello"},
		},
		{
			name:         "JSON with YAML content type",
			response:     `{"$comment": "hello"}`,
			responseType: "application/yaml",
			want:         &Schema{Comment: "hello"},
		},
		{
			name:         "YAML content",
			response:     `$comment: hello`,
			responseType: "application/yaml",
			want:         &Schema{Comment: "hello"},
		},
		{
			name:     "with ref",
			response: `{"$ref": "foo.json"}`,
			wantFunc: func(serverURL string) *Schema {
				return &Schema{
					Ref:         "foo.json",
					RefReferrer: ReferrerURL(mustParseURL(serverURL)),
				}
			},
		},
		{
			name:     "with ref subdir",
			response: `{"$ref": "subdir/foo.json"}`,
			wantFunc: func(serverURL string) *Schema {
				return &Schema{
					Ref:         "subdir/foo.json",
					RefReferrer: ReferrerURL(mustParseURL(serverURL)),
				}
			},
		},
		{
			name:     "with ref subdir fragment",
			response: `{"$ref": "subdir/foo.json#/properties/foo"}`,
			wantFunc: func(serverURL string) *Schema {
				return &Schema{
					Ref:         "subdir/foo.json#/properties/foo",
					RefReferrer: ReferrerURL(mustParseURL(serverURL)),
				}
			},
		},
		{
			name:     "invalid ref isnt checked here",
			response: `{"$ref": "::"}`,
			wantFunc: func(serverURL string) *Schema {
				return &Schema{
					Ref:         "::",
					RefReferrer: ReferrerURL(mustParseURL(serverURL)),
				}
			},
		},
	}

	responseTypes := []struct {
		name  string
		write func(t *testing.T, w http.ResponseWriter, msg, contentType string)
	}{
		{
			name: "uncompressed",
			write: func(t *testing.T, w http.ResponseWriter, msg, contentType string) {
				if contentType != "" {
					w.Header().Add("Content-Type", contentType)
				}
				w.WriteHeader(http.StatusOK)
				_, err := w.Write([]byte(msg))
				require.NoError(t, err)
			},
		},
		{
			name: "gzip",
			write: func(t *testing.T, w http.ResponseWriter, msg, contentType string) {
				if contentType != "" {
					w.Header().Add("Content-Type", contentType)
				}
				w.Header().Add("Content-Encoding", "gzip")
				w.WriteHeader(http.StatusOK)
				gzipper := gzip.NewWriter(w)
				defer func() {
					assert.NoError(t, gzipper.Close())
				}()
				_, err := gzipper.Write([]byte(msg))
				require.NoError(t, err)
			},
		},
	}

	for _, tt := range tests {
		for _, writer := range responseTypes {
			t.Run(tt.name+"/"+writer.name, func(t *testing.T) {
				t.Parallel()
				var gotUserAgent string
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
					gotUserAgent = req.Header.Get("User-Agent")
					writer.write(t, w, tt.response, tt.responseType)
				}))
				defer server.Close()

				ctx := contextWithTestLogger(t)

				loader := NewHTTPLoader(server.Client(), nil)
				loader.UserAgent = "test/" + t.Name()
				schema, err := loader.Load(ctx, mustParseURL(server.URL))
				require.NoError(t, err)

				want := tt.want
				if tt.wantFunc != nil {
					want = tt.wantFunc(server.URL)
				}

				testutil.Equal(t, want, schema, "Schema")
				testutil.Equal(t, "test/"+t.Name(), gotUserAgent, "UserAgent")
			})
		}

		t.Run(tt.name+"/link", func(t *testing.T) {
			t.Parallel()
			var linkHeader string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				linkHeader = req.Header.Get("Link")
				if tt.responseType != "" {
					w.Header().Add("Content-Type", tt.responseType)
				}
				w.WriteHeader(http.StatusOK)
				_, err := w.Write([]byte(tt.response))
				require.NoError(t, err)
			}))
			defer server.Close()

			ctx := contextWithTestLogger(t)
			ctx = ContextWithLoaderReferrer(ctx, "http://some-referrerer")

			loader := NewHTTPLoader(server.Client(), nil)
			_, err := loader.Load(ctx, mustParseURL(server.URL))
			require.NoError(t, err)
			testutil.Equal(t, `<http://some-referrerer>; rel="describedby"`, linkHeader, "Link header")
		})
	}
}

func TestHTTPLoader_Cache(t *testing.T) {
	t.Parallel()
	now := time.Date(2025, 6, 9, 12, 0, 0, 0, time.UTC)

	setup := func(t *testing.T, handle func(w http.ResponseWriter, req *http.Request) []byte) (*httptest.Server, *HTTPMemoryCache, HTTPLoader) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if data := handle(w, req); data != nil {
				w.WriteHeader(http.StatusOK)
				_, err := w.Write(data)
				require.NoError(t, err)
			}
		}))
		t.Cleanup(server.Close)

		cache := NewHTTPMemoryCache(NopHTTPCache(now))
		loader := NewHTTPLoader(server.Client(), cache)
		loader.Version = "v1.2.3"

		return server, cache, loader
	}

	t.Run("no cache", func(t *testing.T) {
		server, cache, loader := setup(t, func(w http.ResponseWriter, req *http.Request) []byte {
			w.Header().Set("Cache-Control", "no-cache")
			return []byte("{}")
		})
		ctx := contextWithTestLogger(t)
		_, err := loader.Load(ctx, mustParseURL(server.URL))
		require.NoError(t, err)

		assert.Empty(t, cache.m)
	})

	t.Run("save cache", func(t *testing.T) {
		server, cache, loader := setup(t, func(w http.ResponseWriter, req *http.Request) []byte {
			w.Header().Set("Cache-Control", "max-age=100")
			return []byte("{}")
		})
		ctx := contextWithTestLogger(t)
		_, err := loader.Load(ctx, mustParseURL(server.URL))
		require.NoError(t, err)

		require.Len(t, cache.m, 1)
		cached := cache.m[server.URL]
		want := CachedResponse{
			MaxAge:    100 * time.Second,
			CachedAt:  now,
			JSON:      []byte("{}"),
			Verbatim:  true,
			WrittenBy: "v1.2.3",
		}
		testutil.Equal(t, want, cached)
	})

	t.Run("save cache with min cache duration", func(t *testing.T) {
		server, cache, loader := setup(t, func(w http.ResponseWriter, req *http.Request) []byte {
			w.Header().Set("Cache-Control", "max-age=100")
			return []byte("{}")
		})
		loader.MinCacheDuration = time.Hour
		ctx := contextWithTestLogger(t)
		_, err := loader.Load(ctx, mustParseURL(server.URL))
		require.NoError(t, err)

		testutil.Equal(t, time.Hour, cache.m[server.URL].MaxAge)
	})

	t.Run("save cache converted from yaml", func(t *testing.T) {
		server, cache, loader := setup(t, func(w http.ResponseWriter, req *http.Request) []byte {
			w.Header().Set("Cache-Control", "max-age=100")
			w.Header().Set("Content-Type", "application/yaml")
			return []byte("$comment: from server\n")
		})
		ctx := contextWithTestLogger(t)
		_, err := loader.Load(ctx, mustParseURL(server.URL))
		require.NoError(t, err)

		require.Len(t, cache.m, 1)
		cached := cache.m[server.URL]
		want := CachedResponse{
			MaxAge:    100 * time.Second,
			CachedAt:  now,
			JSON:      []byte(`{"$comment":"from server"}`),
			WrittenBy: "v1.2.3",
		}
		testutil.Equal(t, want, cached)
	})

	t.Run("load converted cache written by same version", func(t *testing.T) {
		server, cache, loader := setup(t, func(w http.ResponseWriter, req *http.Request) []byte {
			t.Error("should not send request, as it's cached")
			return nil
		})
		cache.m[server.URL] = CachedResponse{
			MaxAge:    200 * time.Second,
			CachedAt:  time.Now(),
			JSON:      []byte(`{"$comment": "Already cached"}`),
			WrittenBy: "v1.2.3",
		}

		ctx := contextWithTestLogger(t)
		schema, err := loader.Load(ctx, mustParseURL(server.URL))
		require.NoError(t, err)

		testutil.Equal(t, "Already cached", schema.Comment)
	})

	t.Run("load cache ignores fragment", func(t *testing.T) {
		server, cache, loader := setup(t, func(w http.ResponseWriter, req *http.Request) []byte {
			t.Error("should not send request, as it's cached")
			return nil
		})
		cache.m[server.URL+"/schema.json"] = CachedResponse{
			MaxAge:   200 * time.Second,
			CachedAt: time.Now(),
			JSON:     []byte(`{"$comment": "Already cached"}`),
			Verbatim: true,
		}

		ctx := contextWithTestLogger(t)
		schema, err := loader.Load(ctx, mustParseURL(server.URL+"/schema.json#/properties/foo"))
		require.NoError(t, err)

		testutil.Equal(t, "Already cached", schema.Comment)
	})

	t.Run("load converted cache written by other version", func(t *testing.T) {
		var etagsReceived []string
		server, cache, loader := setup(t, func(w http.ResponseWriter, req *http.Request) []byte {
			etagsReceived = append(etagsReceived, req.Header.Get("If-None-Match"))
			if req.Header.Get("If-None-Match") == "myETag" {
				// Would only renew the cache converted by the other version
				w.WriteHeader(http.StatusNotModified)
				return nil
			}
			w.Header().Set("Cache-Control", "max-age=100")
			w.Header().Set("Content-Type", "application/yaml")
			return []byte("$comment: from server\n")
		})
		otherVersionCached := CachedResponse{
			MaxAge:    200 * time.Second,
			CachedAt:  time.Now(),
			ETag:      "myETag",
			JSON:      []byte(`{"$comment": "Already cached"}`),
			WrittenBy: "v0.0.1",
		}
		require.False(t, otherVersionCached.Expired()) // sanity check
		cache.m[server.URL] = otherVersionCached

		ctx := contextWithTestLogger(t)
		schema, err := loader.Load(ctx, mustParseURL(server.URL))
		require.NoError(t, err)

		testutil.Equal(t, "from server", schema.Comment)
		// Must not revalidate the other version's cache item using its ETag
		testutil.Equal(t, []string{""}, etagsReceived, "If-None-Match headers received")
		testutil.Equal(t, CachedResponse{
			MaxAge:    100 * time.Second,
			CachedAt:  now,
			JSON:      []byte(`{"$comment":"from server"}`),
			WrittenBy: "v1.2.3",
		}, cache.m[server.URL], "replaced cache")
	})

	t.Run("load verbatim cache written by other version", func(t *testing.T) {
		server, cache, loader := setup(t, func(w http.ResponseWriter, req *http.Request) []byte {
			t.Error("should not send request, as it's cached")
			return nil
		})
		cache.m[server.URL] = CachedResponse{
			MaxAge:    200 * time.Second,
			CachedAt:  time.Now(),
			JSON:      []byte(`{"$comment": "Already cached"}`),
			Verbatim:  true,
			WrittenBy: "v0.0.1",
		}

		ctx := contextWithTestLogger(t)
		schema, err := loader.Load(ctx, mustParseURL(server.URL))
		require.NoError(t, err)

		testutil.Equal(t, "Already cached", schema.Comment)
	})

	t.Run("load cache", func(t *testing.T) {
		server, cache, loader := setup(t, func(w http.ResponseWriter, req *http.Request) []byte {
			w.Header().Set("Cache-Control", "max-age=100")
			return []byte("{}")
		})
		alreadyCached := CachedResponse{
			MaxAge:   200 * time.Second,
			CachedAt: time.Now(),
			JSON:     []byte(`{"$comment": "Already cached"}`),
			Verbatim: true,
		}
		cache.m[server.URL] = alreadyCached

		ctx := contextWithTestLogger(t)
		schema, err := loader.Load(ctx, mustParseURL(server.URL))
		require.NoError(t, err)

		testutil.Equal(t, "Already cached", schema.Comment)
		require.Len(t, cache.m, 1)
		cached := cache.m[server.URL]
		testutil.Equal(t, alreadyCached, cached)
	})

	t.Run("load cache sets referrer", func(t *testing.T) {
		server, cache, loader := setup(t, func(w http.ResponseWriter, req *http.Request) []byte {
			t.Error("should not send request, as it's cached")
			return nil
		})
		cache.m[server.URL+"/schemas/a.json"] = CachedResponse{
			MaxAge:   200 * time.Second,
			CachedAt: time.Now(),
			JSON:     []byte(`{"$ref": "b.json"}`),
			Verbatim: true,
		}

		ctx := contextWithTestLogger(t)
		schema, err := loader.Load(ctx, mustParseURL(server.URL+"/schemas/a.json"))
		require.NoError(t, err)

		testutil.Equal(t, ReferrerURL(mustParseURL(server.URL+"/schemas")), schema.RefReferrer, "referrer")
	})

	t.Run("renew with etag sets referrer", func(t *testing.T) {
		server, cache, loader := setup(t, func(w http.ResponseWriter, req *http.Request) []byte {
			w.Header().Set("Cache-Control", "max-age=100")
			w.WriteHeader(http.StatusNotModified)
			return nil
		})
		cache.m[server.URL+"/schemas/a.json"] = CachedResponse{
			MaxAge:   10 * time.Second,
			CachedAt: time.Now().Add(-1 * time.Hour), // expired
			JSON:     []byte(`{"$ref": "b.json"}`),
			Verbatim: true,
			ETag:     "myETag",
		}

		ctx := contextWithTestLogger(t)
		schema, err := loader.Load(ctx, mustParseURL(server.URL+"/schemas/a.json"))
		require.NoError(t, err)

		testutil.Equal(t, "b.json", schema.Ref, "ref")
		testutil.Equal(t, ReferrerURL(mustParseURL(server.URL+"/schemas")), schema.RefReferrer, "referrer")
	})

	t.Run("load invalid cache", func(t *testing.T) {
		server, cache, loader := setup(t, func(w http.ResponseWriter, req *http.Request) []byte {
			return []byte(`{"$comment":"from server"}`)
		})
		alreadyCached := CachedResponse{
			MaxAge:   200 * time.Second,
			CachedAt: time.Now(),
			JSON:     []byte(`{`), // invalid JSON
			Verbatim: true,
		}
		require.False(t, alreadyCached.Expired()) // sanity check
		cache.m[server.URL] = alreadyCached

		ctx := contextWithTestLogger(t)
		schema, err := loader.Load(ctx, mustParseURL(server.URL))
		require.NoError(t, err)
		testutil.Equal(t, "from server", schema.Comment)
	})

	// Cache files written by older versions stored YAML in a "data" field,
	// which decodes into a [CachedResponse] without any JSON.
	t.Run("load old cache format", func(t *testing.T) {
		var etagsReceived []string
		server, cache, loader := setup(t, func(w http.ResponseWriter, req *http.Request) []byte {
			etagsReceived = append(etagsReceived, req.Header.Get("If-None-Match"))
			if req.Header.Get("If-None-Match") == "myETag" {
				// Would leave us without any data, as the old cache item has no JSON
				w.WriteHeader(http.StatusNotModified)
				return nil
			}
			w.Header().Set("Cache-Control", "max-age=100")
			return []byte(`{"$comment":"from server"}`)
		})
		oldCached := CachedResponse{
			MaxAge:   10 * time.Second,
			CachedAt: time.Now().Add(-1 * time.Hour), // expired
			ETag:     "myETag",
			JSON:     nil, // old format
		}
		require.True(t, oldCached.Expired()) // sanity check
		cache.m[server.URL] = oldCached

		ctx := contextWithTestLogger(t)
		schema, err := loader.Load(ctx, mustParseURL(server.URL))
		require.NoError(t, err)

		testutil.Equal(t, "from server", schema.Comment)
		// Must not revalidate the old cache item using its ETag
		testutil.Equal(t, []string{""}, etagsReceived, "If-None-Match headers received")
		testutil.Equal(t, CachedResponse{
			MaxAge:    100 * time.Second,
			CachedAt:  now,
			JSON:      []byte(`{"$comment":"from server"}`),
			Verbatim:  true,
			WrittenBy: "v1.2.3",
		}, cache.m[server.URL], "replaced cache")
	})

	t.Run("cache errors", func(t *testing.T) {
		server, _, loader := setup(t, func(w http.ResponseWriter, req *http.Request) []byte {
			return []byte("{}")
		})
		loader.cache = DummyHTTPCache{
			LoadCacheFunc: func(req *http.Request) (CachedResponse, error) {
				return CachedResponse{}, fmt.Errorf("dummy load error")
			},
			SaveCacheFunc: func(req *http.Request, resp *http.Response, body []byte, writtenBy string, verbatim bool, minCacheDuration time.Duration) (CachedResponse, error) {
				return CachedResponse{}, fmt.Errorf("dummy save error")
			},
		}

		ctx := contextWithTestLogger(t)
		_, err := loader.Load(ctx, mustParseURL(server.URL))

		// No error. Should still just work even though the cache isn't.
		require.NoError(t, err)
	})

	t.Run("renew with etag", func(t *testing.T) {
		var etagsReceived []string
		server, cache, loader := setup(t, func(w http.ResponseWriter, req *http.Request) []byte {
			etagsReceived = append(etagsReceived, req.Header.Get("If-None-Match"))
			w.Header().Set("Cache-Control", "max-age=100")
			w.Header().Set("ETag", "myETag")
			w.WriteHeader(http.StatusNotModified)
			return nil
		})
		alreadyCached := CachedResponse{
			MaxAge:    10 * time.Second,
			CachedAt:  time.Now().Add(-1 * time.Hour), // expired
			JSON:      []byte(`{"$comment": "Already cached"}`),
			ETag:      "myETag",
			Verbatim:  true,
			WrittenBy: "v0.0.1",
		}
		cache.m[server.URL] = alreadyCached
		require.True(t, alreadyCached.Expired()) // sanity check

		ctx := contextWithTestLogger(t)
		schema, err := loader.Load(ctx, mustParseURL(server.URL))
		require.NoError(t, err)

		testutil.Equal(t, []string{"myETag"}, etagsReceived)
		testutil.Equal(t, "Already cached", schema.Comment)
		testutil.Equal(t, CachedResponse{
			MaxAge:    100 * time.Second,
			CachedAt:  now,
			JSON:      []byte(`{"$comment": "Already cached"}`),
			ETag:      "myETag",
			Verbatim:  true,
			WrittenBy: "v1.2.3",
		}, cache.m[server.URL], "renewed cache")
	})

	t.Run("renew converted cache with etag", func(t *testing.T) {
		server, cache, loader := setup(t, func(w http.ResponseWriter, req *http.Request) []byte {
			w.Header().Set("Cache-Control", "max-age=100")
			w.WriteHeader(http.StatusNotModified)
			return nil
		})
		alreadyCached := CachedResponse{
			MaxAge:    10 * time.Second,
			CachedAt:  time.Now().Add(-1 * time.Hour), // expired
			JSON:      []byte(`{"$comment": "Already cached"}`),
			ETag:      "myETag",
			WrittenBy: "v1.2.3",
		}
		cache.m[server.URL] = alreadyCached
		require.True(t, alreadyCached.Expired()) // sanity check

		ctx := contextWithTestLogger(t)
		schema, err := loader.Load(ctx, mustParseURL(server.URL))
		require.NoError(t, err)

		testutil.Equal(t, "Already cached", schema.Comment)
		testutil.Equal(t, CachedResponse{
			MaxAge:    100 * time.Second,
			CachedAt:  now,
			JSON:      []byte(`{"$comment": "Already cached"}`),
			ETag:      "myETag",
			WrittenBy: "v1.2.3",
		}, cache.m[server.URL], "renewed cache")
	})

	// Regression test for when the 304 response without a max-age
	// resulted in an empty schema instead of the cached schema.
	t.Run("etag not modified without max-age", func(t *testing.T) {
		var etagsReceived []string
		server, cache, loader := setup(t, func(w http.ResponseWriter, req *http.Request) []byte {
			etagsReceived = append(etagsReceived, req.Header.Get("If-None-Match"))
			w.WriteHeader(http.StatusNotModified)
			return nil
		})
		alreadyCached := CachedResponse{
			MaxAge:   10 * time.Second,
			CachedAt: time.Now().Add(-1 * time.Hour), // expired
			JSON:     []byte(`{"$comment": "Already cached"}`),
			ETag:     "myETag",
			Verbatim: true,
		}
		cache.m[server.URL] = alreadyCached
		require.True(t, alreadyCached.Expired()) // sanity check

		ctx := contextWithTestLogger(t)
		schema, err := loader.Load(ctx, mustParseURL(server.URL))
		require.NoError(t, err)

		testutil.Equal(t, []string{"myETag"}, etagsReceived)
		testutil.Equal(t, "Already cached", schema.Comment)
		// Not renewed, as the response didn't say for how long
		testutil.Equal(t, alreadyCached, cache.m[server.URL], "cache")
	})

	t.Run("sends new request if etag save fails", func(t *testing.T) {
		var requestsReceived int
		server, _, loader := setup(t, func(w http.ResponseWriter, req *http.Request) []byte {
			requestsReceived++
			if req.Header.Get("If-None-Match") == "myETag" {
				w.WriteHeader(http.StatusNotModified)
				return nil
			}
			return []byte("{}")
		})
		alreadyCached := CachedResponse{
			MaxAge:   10 * time.Second,
			CachedAt: time.Now().Add(-1 * time.Hour), // expired
			JSON:     []byte(`{"$comment": "Already cached"}`),
			ETag:     "myETag",
			Verbatim: true,
		}
		require.True(t, alreadyCached.Expired()) // sanity check

		loader.cache = DummyHTTPCache{
			LoadCacheFunc: func(req *http.Request) (CachedResponse, error) {
				return alreadyCached, nil
			},
			SaveCacheFunc: func(req *http.Request, resp *http.Response, body []byte, writtenBy string, verbatim bool, minCacheDuration time.Duration) (CachedResponse, error) {
				return CachedResponse{}, fmt.Errorf("dummy error")
			},
		}

		ctx := contextWithTestLogger(t)
		schema, err := loader.Load(ctx, mustParseURL(server.URL))
		require.NoError(t, err)

		testutil.Equal(t, 2, requestsReceived)
		assert.NotEqual(t, "Already cached", schema.Comment)
	})

	t.Run("second request after etag fails", func(t *testing.T) {
		var requestsReceived int
		server, _, loader := setup(t, func(w http.ResponseWriter, req *http.Request) []byte {
			requestsReceived++
			if req.Header.Get("If-None-Match") == "myETag" {
				w.WriteHeader(http.StatusNotModified)
				return nil
			}
			return []byte("{}") // shouldn't be reached
		})
		alreadyCached := CachedResponse{
			MaxAge:   10 * time.Second,
			CachedAt: time.Now().Add(-1 * time.Hour), // expired
			JSON:     []byte(`{"$comment": "Already cached"}`),
			ETag:     "myETag",
			Verbatim: true,
		}
		require.True(t, alreadyCached.Expired()) // sanity check

		loader.cache = DummyHTTPCache{
			LoadCacheFunc: func(req *http.Request) (CachedResponse, error) {
				return alreadyCached, nil
			},
			SaveCacheFunc: func(req *http.Request, resp *http.Response, body []byte, writtenBy string, verbatim bool, minCacheDuration time.Duration) (CachedResponse, error) {
				// Close it while the HTTPLoader is busy saving
				server.Close()
				return CachedResponse{}, fmt.Errorf("dummy error")
			},
		}

		ctx := contextWithTestLogger(t)
		_, err := loader.Load(ctx, mustParseURL(server.URL))
		require.ErrorContains(t, err, "request $ref over HTTP:")
		testutil.Equal(t, 1, requestsReceived)
	})
}

func TestIsCacheUsable(t *testing.T) {
	tests := []struct {
		name   string
		cached CachedResponse
		want   bool
	}{
		{
			name:   "old cache format without JSON",
			cached: CachedResponse{},
			want:   false,
		},
		{
			name:   "verbatim written by same version",
			cached: CachedResponse{JSON: []byte("{}"), Verbatim: true, WrittenBy: "v1.2.3"},
			want:   true,
		},
		{
			name:   "verbatim written by other version",
			cached: CachedResponse{JSON: []byte("{}"), Verbatim: true, WrittenBy: "v0.0.1"},
			want:   true,
		},
		{
			name:   "converted written by same version",
			cached: CachedResponse{JSON: []byte("{}"), WrittenBy: "v1.2.3"},
			want:   true,
		},
		{
			name:   "converted written by other version",
			cached: CachedResponse{JSON: []byte("{}"), WrittenBy: "v0.0.1"},
			want:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isCacheUsable(tt.cached, "v1.2.3")
			testutil.Equal(t, tt.want, got)
		})
	}
}

func TestReadJSONBody(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		yaml       bool
		wantSchema *Schema
		wantBody   string
	}{
		{
			name:       "simple JSON schema",
			body:       `{"$comment":"hello world"}`,
			yaml:       false,
			wantSchema: &Schema{Comment: "hello world"},
			wantBody:   `{"$comment":"hello world"}`,
		},
		{
			name:       "simple YAML schema",
			body:       `{$comment: hello world}`,
			yaml:       true,
			wantSchema: &Schema{Comment: "hello world"},
			wantBody:   `{"$comment":"hello world"}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			gotBytes, gotSchema, err := readJSONBody(strings.NewReader(test.body), test.yaml)
			require.NoError(t, err)
			testutil.Equal(t, test.wantSchema, gotSchema)
			testutil.Equal(t, test.wantBody, string(gotBytes))
		})
	}
}

func TestReadJSONBody_Error(t *testing.T) {
	t.Run("fail to convert YAML to JSON", func(t *testing.T) {
		_, _, err := readJSONBody(strings.NewReader(`{default: .nan}`), true)
		require.ErrorContains(t, err, "convert YAML to JSON: ")
	})
}

func TestHTTPReferrer(t *testing.T) {
	tests := []struct {
		name string
		ref  string
		want string
	}{
		{name: "file in dir", ref: "https://example.com/schemas/a.json", want: "https://example.com/schemas"},
		{name: "file in root", ref: "https://example.com/a.json", want: "https://example.com/"},
		{name: "no path", ref: "https://example.com", want: "https://example.com"},
		{name: "fragment is removed", ref: "https://example.com/schemas/a.json#/properties/foo", want: "https://example.com/schemas"},
		{name: "query is kept", ref: "https://example.com/schemas/a.json?ref=main", want: "https://example.com/schemas?ref=main"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.Equal(t, ReferrerURL(mustParseURL(tt.want)), httpReferrer(mustParseURL(tt.ref)))
		})
	}
}

func TestHTTPLoader_SaveCacheETag(t *testing.T) {
	t.Run("nil cache", func(t *testing.T) {
		loader := NewHTTPLoader(nil, nil)

		req, err := http.NewRequest(http.MethodGet, "http://example.com", nil)
		require.NoError(t, err)

		cached, schema, err := loader.SaveCacheETag(req, &http.Response{}, CachedResponse{JSON: []byte("{}")})
		require.NoError(t, err)

		assert.Nil(t, schema)
		testutil.Equal(t, CachedResponse{}, cached)
	})

	t.Run("invalid json", func(t *testing.T) {
		cache := NewHTTPMemoryCache(NopHTTPCache(time.Now()))
		loader := NewHTTPLoader(nil, cache)

		req, err := http.NewRequest(http.MethodGet, "http://example.com", nil)
		require.NoError(t, err)

		cached, schema, err := loader.SaveCacheETag(req,
			&http.Response{
				Header: http.Header{http.CanonicalHeaderKey("Cache-Control"): []string{"max-age=100"}},
			},
			CachedResponse{JSON: []byte("{")})
		require.ErrorContains(t, err, "parse cached JSON:")

		assert.Nil(t, schema)
		testutil.Equal(t, CachedResponse{}, cached)
	})

	t.Run("response without max-age", func(t *testing.T) {
		cache := NewHTTPMemoryCache(NopHTTPCache(time.Now()))
		loader := NewHTTPLoader(nil, cache)

		req, err := http.NewRequest(http.MethodGet, "http://example.com", nil)
		require.NoError(t, err)

		cached, schema, err := loader.SaveCacheETag(req, &http.Response{}, CachedResponse{JSON: []byte(`{"$comment": "from cache"}`)})
		require.NoError(t, err)

		testutil.Equal(t, &Schema{Comment: "from cache"}, schema)
		testutil.Equal(t, CachedResponse{}, cached, "not renewed")
		assert.Empty(t, cache.m)
	})
}

func TestAddFallbackETag(t *testing.T) {
	tests := []struct {
		name   string
		header http.Header
		etag   string
		want   http.Header
	}{
		{name: "no fallback", header: nil, etag: "", want: nil},
		{name: "nil header", header: nil, etag: "fallback", want: http.Header{"Etag": {"fallback"}}},
		{
			name:   "add fallback",
			header: http.Header{"Cache-Control": {"max-age=100"}},
			etag:   "fallback",
			want:   http.Header{"Cache-Control": {"max-age=100"}, "Etag": {"fallback"}},
		},
		{
			name:   "keep original",
			header: http.Header{"Etag": {"fromResponse"}},
			etag:   "fallback",
			want:   http.Header{"Etag": {"fromResponse"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := &http.Response{Header: tt.header}
			addFallbackETag(resp, tt.etag)
			testutil.Equal(t, tt.want, resp.Header)
		})
	}
}

func TestHTTPLoader_Error(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		response     string
		responseType string
		responseCode int
		wantErr      string
	}{
		{
			name:         "invalid undefined content",
			response:     `foobar`,
			responseType: "",
			responseCode: http.StatusOK,
			wantErr:      "JSON: jsontext: invalid character 'o'",
		},
		{
			name:         "invalid JSON content",
			response:     `foobar`,
			responseType: "application/json",
			responseCode: http.StatusOK,
			wantErr:      "JSON: jsontext: invalid character 'o'",
		},
		{
			name: "valid JSON but invalid YAML content",
			// YAML doesn't allow tabs
			response:     "\t{\"$comment\":\"hello\"}",
			responseType: "application/yaml",
			responseCode: http.StatusOK,
			wantErr:      "YAML: yaml: found character that cannot start any token",
		},
		{
			name:         "invalid YAML content",
			response:     `: foo:`,
			responseType: "application/yaml",
			responseCode: http.StatusOK,
			wantErr:      "YAML: yaml: did not find expected key",
		},
		{
			name:         "invalid charset",
			response:     "{\"$comment\":\"hello\"}",
			responseType: "application/json; charset=iso-whatever-123456",
			responseCode: http.StatusOK,
			wantErr:      "unsupported response charset",
		},
		{
			name:         "invalid response code",
			response:     `{}`,
			responseCode: http.StatusGone,
			wantErr:      "got non-2xx status code: 410 Gone",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if tt.responseType != "" {
					w.Header().Add("Content-Type", tt.responseType)
				}
				w.WriteHeader(tt.responseCode)
				_, err := w.Write([]byte(tt.response))
				require.NoError(t, err)
			}))
			defer server.Close()

			ctx := contextWithTestLogger(t)

			loader := NewHTTPLoader(server.Client(), nil)
			_, err := loader.Load(ctx, mustParseURL(server.URL))
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}

	t.Run("invalid encoding", func(t *testing.T) {
		t.Parallel()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			w.Header().Add("Content-Encoding", "foobar")
			w.WriteHeader(http.StatusOK)
			_, err := w.Write([]byte("{}"))
			require.NoError(t, err)
		}))
		defer server.Close()

		ctx := contextWithTestLogger(t)

		loader := NewHTTPLoader(server.Client(), nil)
		_, err := loader.Load(ctx, mustParseURL(server.URL))
		assert.ErrorContains(t, err, `unsupported content encoding: "foobar"`)
	})

	t.Run("size limit", func(t *testing.T) {
		t.Parallel()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, err := w.Write(bytes.Repeat([]byte(" "), 1000))
			require.NoError(t, err)
		}))
		defer server.Close()

		ctx := contextWithTestLogger(t)

		loader := NewHTTPLoader(server.Client(), nil)
		loader.SizeLimit = 20
		_, err := loader.Load(ctx, mustParseURL(server.URL))
		assert.ErrorContains(t, err, `aborted request after reading more than 20B`)
	})

	t.Run("shutdown server", func(t *testing.T) {
		t.Parallel()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			w.Header().Add("Content-Encoding", "foobar")
			w.WriteHeader(http.StatusOK)
			_, err := w.Write([]byte("{}"))
			require.NoError(t, err)
		}))
		server.Close() // close now already

		ctx := contextWithTestLogger(t)

		loader := NewHTTPLoader(server.Client(), nil)
		_, err := loader.Load(ctx, mustParseURL(server.URL))
		assert.ErrorContains(t, err, testutil.PerGOOS{
			Default: `connect: connection refused`,
			Windows: `connectex: No connection could be made because the target machine actively refused it.`,
		}.String())
	})

	t.Run("invalid gzip", func(t *testing.T) {
		t.Parallel()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			w.Header().Add("Content-Encoding", "gzip")
			w.WriteHeader(http.StatusOK)
			_, err := w.Write([]byte("{}"))
			require.NoError(t, err)
		}))
		defer server.Close()

		ctx := contextWithTestLogger(t)

		loader := NewHTTPLoader(server.Client(), nil)
		_, err := loader.Load(ctx, mustParseURL(server.URL))
		assert.ErrorContains(t, err, `create gzip reader: unexpected EOF`)
	})
}

func TestHTTPLoader_NewRequestError(t *testing.T) {
	failHTTPLoaderNewRequest = true
	defer func() { failHTTPLoaderNewRequest = false }()
	loader := NewHTTPLoader(http.DefaultClient, nil)
	ctx := contextWithTestLogger(t)
	_, err := loader.Load(ctx, mustParseURL("file://localhost"))
	assert.ErrorContains(t, err, `create request: `)
}

func TestReportLoadedFile(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(clilog.NewHandler(&buf, &clilog.HandlerOptions{
		Level:       slog.LevelDebug,
		Hyperlinks:  true,
		ReplaceAttr: hideKeys,
	}))
	ctx, stats := contextWithLoadStats(clilog.WithContext(t.Context(), logger))

	path := filepath.Join("bundle", "schema.json")
	pathAbs := filepath.Join(t.TempDir(), path)
	reportLoadedFile(ctx, 1500, time.Millisecond, path, pathAbs)

	linkTarget := (&url.URL{Path: filepath.ToSlash(pathAbs)}).EscapedPath()
	assert.Regexp(t, "^"+regexp.QuoteMeta(" ↓ file  1500B  1ms  \x1b]8;;file://")+
		`[^\x1b]*`+regexp.QuoteMeta(linkTarget+"\x1b\\"+path+"\x1b]8;;\x1b\\\n")+"$",
		buf.String(), "links to the absolute path")
	assert.Equal(t, int32(1), stats.loaded.Load(), "loaded")
	assert.Equal(t, int32(0), stats.fetched.Load(), "fetched")
}

func TestReportLoadedURL(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(clilog.NewHandler(&buf, &clilog.HandlerOptions{
		Level:       slog.LevelDebug,
		Hyperlinks:  true,
		ReplaceAttr: hideKeys,
	}))
	ctx, stats := contextWithLoadStats(clilog.WithContext(t.Context(), logger))

	reportLoadedURL(ctx, "fetched", 1500, time.Second, 5*time.Minute, mustParseURL("https://user:pass@example.com/schema.json"))
	reportLoadedURL(ctx, "renewed", 1500, time.Second, 5*time.Minute, mustParseURL("https://example.com/other.json"))

	testutil.Equal(t, ""+
		" ↓ fetched  1500B  1s  expires in 5m  "+hyperlink("https://user:xxxxx@example.com/schema.json")+"\n"+
		" ↓ renewed  1500B  1s  expires in 5m  "+hyperlink("https://example.com/other.json")+"\n",
		buf.String())
	assert.Equal(t, int32(2), stats.loaded.Load(), "loaded")
	assert.Equal(t, int32(1), stats.fetched.Load(), "fetched")
}

// hyperlink returns the URL as an OSC 8 terminal hyperlink to itself.
func hyperlink(url string) string {
	return "\x1b]8;;" + url + "\x1b\\" + url + "\x1b]8;;\x1b\\"
}

func TestFormatSizeBytes(t *testing.T) {
	tests := []struct {
		name    string
		size    int
		want    string
		wantNeg string
	}{
		{size: 0, want: "0B", wantNeg: "0B"},
		{size: 1000, want: "1000B", wantNeg: "-1000B"},
		{size: 1999, want: "1999B", wantNeg: "-1999B"},
		{size: 2000, want: "2KB", wantNeg: "-2KB"},
		{size: 10_000, want: "10KB", wantNeg: "-10KB"},
		{size: 1_000_000, want: "1000KB", wantNeg: "-1000KB"},
		{size: 1_999_999, want: "1999KB", wantNeg: "-1999KB"},
		{size: 2_000_000, want: "2MB", wantNeg: "-2MB"},
		{size: 10_000_000, want: "10MB", wantNeg: "-10MB"},
		{size: 3_000_000_000_000, want: "3000000MB", wantNeg: "-3000000MB"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			got := formatSizeBytes(tt.size)
			if got != tt.want {
				t.Errorf("wrong result\nwant: %q\ngot:  %q", tt.want, got)
			}
			negative := formatSizeBytes(-tt.size)
			if negative != tt.wantNeg {
				t.Errorf("wrong negative result\nwant: %q\ngot:  %q", tt.wantNeg, negative)
			}
		})
	}
}

func TestFormatCacheExpiry(t *testing.T) {
	tests := []struct {
		expiresIn time.Duration
		want      string
	}{
		{expiresIn: -time.Second, want: "no cache"},
		{expiresIn: 0, want: "no cache"},
		{expiresIn: 5 * time.Minute, want: "expires in 5m"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			testutil.Equal(t, tt.want, formatCacheExpiry(tt.expiresIn))
		})
	}
}
