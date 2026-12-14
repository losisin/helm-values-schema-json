package pkg

import (
	"compress/gzip"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/fxamacker/cbor/v2"
	"github.com/losisin/helm-values-schema-json/v3/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHTTPCache_CacheDir(t *testing.T) {
	testutil.ResetEnvAfterTest(t)
	os.Clearenv()
	require.NoError(t, os.Setenv("HOME", "/foo/bar"))

	cache := NewHTTPFileCache()

	dir := cache.cacheDirFunc()
	require.Contains(t, dir, filepath.FromSlash("/helm-values-schema-json/httploader"))
}

func TestHTTPCache_CacheDir_Error(t *testing.T) {
	testutil.ResetEnvAfterTest(t)
	// Remove $HOME and $XDG_CONFIG_DIR, which makes [os.UserCacheDir] fail
	os.Clearenv()

	cache := NewHTTPFileCache()
	dir := cache.cacheDirFunc()
	require.Contains(t, dir, filepath.FromSlash("/helm-values-schema-json/httploader"))
}

func TestLoadCache(t *testing.T) {
	tests := []struct {
		name      string
		url       string
		setup     func(t *testing.T, dir string)
		want      CachedResponse
		wantErr   string
		wantErrIs error
	}{
		{
			name:      "empty url",
			url:       "",
			setup:     func(t *testing.T, dir string) {},
			wantErrIs: os.ErrNotExist,
		},
		{
			name:      "file not found",
			url:       "http://example.com/file.txt",
			setup:     func(t *testing.T, dir string) {},
			wantErrIs: os.ErrNotExist,
		},
		{
			name: "dir.cbor",
			url:  "http://example.com/file.txt",
			setup: func(t *testing.T, dir string) {
				require.NoError(t, os.MkdirAll(filepath.Join(dir, "http", "example.com", "file.txt.cbor"), 0o755))
			},
			wantErr: testutil.PerGOOS{
				Default: "file.txt.cbor: is a directory",
				Windows: "file.txt.cbor: Incorrect function.",
			}.String(),
		},
		{
			name: "dir.cbor.gz",
			url:  "http://example.com/file.txt",
			setup: func(t *testing.T, dir string) {
				require.NoError(t, os.MkdirAll(filepath.Join(dir, "http", "example.com", "file.txt.cbor.gz"), 0o755))
			},
			wantErr: testutil.PerGOOS{
				Default: "file.txt.cbor.gz: is a directory",
				Windows: "file.txt.cbor.gz: Incorrect function.",
			}.String(),
		},
		{
			name: "invalid gzip",
			url:  "http://example.com/file.txt",
			setup: func(t *testing.T, dir string) {
				subdir := filepath.Join(dir, "http", "example.com")
				require.NoError(t, os.MkdirAll(subdir, 0o755))
				require.NoError(t, os.WriteFile(filepath.Join(subdir, "file.txt.cbor.gz"), []byte("this is invalid gzip"), 0o644))
			},
			wantErr: "gzip: invalid header",
		},
		{
			name: "invalid cbor",
			url:  "http://example.com/file.txt",
			setup: func(t *testing.T, dir string) {
				subdir := filepath.Join(dir, "http", "example.com")

				require.NoError(t, os.MkdirAll(subdir, 0o755))
				file, err := os.Create(filepath.Join(subdir, "file.txt.cbor"))
				require.NoError(t, err)
				defer func() { assert.NoError(t, file.Close()) }()

				w := gzip.NewWriter(file)
				defer func() { assert.NoError(t, w.Close()) }()

				_, err = io.WriteString(w, "this is invalid cbor")
				require.NoError(t, err)
			},
			wantErr: "decode cached response: ",
		},
		{
			name: "valid gzipped",
			url:  "http://example.com/file.txt",
			setup: func(t *testing.T, dir string) {
				subdir := filepath.Join(dir, "http", "example.com")

				require.NoError(t, os.MkdirAll(subdir, 0o755))
				file, err := os.Create(filepath.Join(subdir, "file.txt.cbor.gz"))
				require.NoError(t, err)
				defer func() { assert.NoError(t, file.Close()) }()

				w := gzip.NewWriter(file)
				defer func() { assert.NoError(t, w.Close()) }()

				// Copy the type here, so that we can detect regressions in case the real struct is changed
				type CachedResponse struct {
					CachedAt time.Time
					MaxAge   time.Duration
					ETag     string
					JSON     []byte
				}

				enc := cbor.NewEncoder(w)
				require.NoError(t, enc.Encode(CachedResponse{
					CachedAt: time.Date(2025, 6, 8, 12, 0, 0, 0, time.UTC),
					MaxAge:   time.Hour,
					ETag:     "lorem ipsum",
					JSON:     []byte(`{"foo":"bar"}`),
				}))
			},
			want: CachedResponse{
				CachedAt: time.Date(2025, 6, 8, 12, 0, 0, 0, time.UTC),
				MaxAge:   time.Hour,
				ETag:     "lorem ipsum",
				JSON:     []byte(`{"foo":"bar"}`),
			},
		},
		{
			name: "valid uncompressed",
			url:  "http://example.com/file.txt",
			setup: func(t *testing.T, dir string) {
				subdir := filepath.Join(dir, "http", "example.com")

				require.NoError(t, os.MkdirAll(subdir, 0o755))
				file, err := os.Create(filepath.Join(subdir, "file.txt.cbor"))
				require.NoError(t, err)
				defer func() { assert.NoError(t, file.Close()) }()

				// Copy the type here, so that we can detect regressions in case the real struct is changed
				type CachedResponse struct {
					CachedAt time.Time
					MaxAge   time.Duration
					ETag     string
					JSON     []byte
				}

				enc := cbor.NewEncoder(file)
				require.NoError(t, enc.Encode(CachedResponse{
					CachedAt: time.Date(2025, 6, 8, 12, 0, 0, 0, time.UTC),
					MaxAge:   time.Hour,
					ETag:     "lorem ipsum",
					JSON:     []byte(`{"foo":"bar"}`),
				}))
			},
			want: CachedResponse{
				CachedAt: time.Date(2025, 6, 8, 12, 0, 0, 0, time.UTC),
				MaxAge:   time.Hour,
				ETag:     "lorem ipsum",
				JSON:     []byte(`{"foo":"bar"}`),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cache := NewHTTPFileCache()
			dir, err := os.MkdirTemp("", "schema-httpcache-*")
			require.NoError(t, err)
			t.Cleanup(func() {
				assert.NoError(t, os.RemoveAll(dir))
			})
			cache.cacheDirFunc = func() string { return dir }

			req, err := http.NewRequest(http.MethodGet, tt.url, nil)
			require.NoError(t, err)

			tt.setup(t, dir)

			cached, err := cache.LoadCache(req)
			switch {
			case tt.wantErrIs != nil:
				require.ErrorIs(t, err, tt.wantErrIs)
			case tt.wantErr != "":
				assert.ErrorContains(t, err, tt.wantErr)
			default:
				require.NoError(t, err)
			}
			testutil.Equal(t, tt.want, cached)
		})
	}
}

func TestSaveCache(t *testing.T) {
	now := time.Date(2025, 6, 9, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		url       string
		resp      *http.Response
		body      []byte
		writtenBy string
		verbatim  bool
		want      CachedResponse
	}{
		{
			name: "no cache control",
			url:  "http://example.com",
			resp: &http.Response{
				Header: http.Header{
					http.CanonicalHeaderKey("ETag"): []string{"myETag"},
				},
			},
			body: []byte("foo"),
			want: CachedResponse{},
		},
		{
			name: "no max age in cache control",
			url:  "http://example.com",
			resp: &http.Response{
				Header: http.Header{
					http.CanonicalHeaderKey("Cache-Control"): []string{"foobar"},
					http.CanonicalHeaderKey("ETag"):          []string{"myETag"},
				},
			},
			body: []byte("foo"),
			want: CachedResponse{},
		},
		{
			name: "no etag",
			url:  "http://example.com",
			resp: &http.Response{
				Header: http.Header{
					http.CanonicalHeaderKey("Cache-Control"): []string{"max-age=100"},
				},
			},
			body: []byte(`{"foo":"bar"}`),
			want: CachedResponse{
				CachedAt: now,
				MaxAge:   100 * time.Second,
				JSON:     []byte(`{"foo":"bar"}`),
			},
		},
		{
			name: "full save",
			url:  "http://example.com",
			resp: &http.Response{
				Header: http.Header{
					http.CanonicalHeaderKey("Cache-Control"): []string{"max-age=100"},
					http.CanonicalHeaderKey("ETag"):          []string{"myETag"},
				},
			},
			body: []byte(`{"foo":"bar"}`),
			want: CachedResponse{
				CachedAt: now,
				MaxAge:   100 * time.Second,
				JSON:     []byte(`{"foo":"bar"}`),
				ETag:     "myETag",
			},
		},
		{
			name: "written by and verbatim",
			url:  "http://example.com",
			resp: &http.Response{
				Header: http.Header{
					http.CanonicalHeaderKey("Cache-Control"): []string{"max-age=100"},
				},
			},
			body:      []byte(`{"foo":"bar"}`),
			writtenBy: "v1.2.3",
			verbatim:  true,
			want: CachedResponse{
				CachedAt:  now,
				MaxAge:    100 * time.Second,
				JSON:      []byte(`{"foo":"bar"}`),
				WrittenBy: "v1.2.3",
				Verbatim:  true,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cache := NewHTTPFileCache()
			dir := testutil.CreateTempDir(t, "schema-httpcache-*")
			cache.cacheDirFunc = func() string { return dir }
			cache.now = func() time.Time { return now }

			req, err := http.NewRequest(http.MethodGet, tt.url, nil)
			require.NoError(t, err)

			cached, err := cache.SaveCache(req, tt.resp, tt.body, tt.writtenBy, tt.verbatim, 0)
			require.NoError(t, err)
			testutil.Equal(t, tt.want, cached)

			loaded, err := cache.LoadCache(req)
			if !os.IsNotExist(err) {
				require.NoError(t, err)
			}
			testutil.Equal(t, tt.want, loaded)
		})
	}
}

func TestSaveCache_Error(t *testing.T) {
	t.Run("mkdir", func(t *testing.T) {
		cache := NewHTTPFileCache()
		file := testutil.CreateTempFile(t, "schema-httpcache-*")
		cache.cacheDirFunc = func() string { return file.Name() }

		req, err := http.NewRequest(http.MethodGet, "http://example.com", nil)
		require.NoError(t, err)

		_, err = cache.SaveCache(req, &http.Response{
			Header: http.Header{
				http.CanonicalHeaderKey("Cache-Control"): []string{"max-age=100"},
				http.CanonicalHeaderKey("ETag"):          []string{"myETag"},
			},
		}, nil, "", false, 0)
		assert.ErrorContains(t, err, "create cache file: mkdir ")
	})

	t.Run("create file", func(t *testing.T) {
		cache := NewHTTPFileCache()
		dir := testutil.CreateTempDir(t, "schema-httpcache-*")
		cache.cacheDirFunc = func() string { return dir }

		require.NoError(t, os.MkdirAll(filepath.Join(dir, "http", "example.com", "schema.json.cbor"), 0o755))

		req, err := http.NewRequest(http.MethodGet, "http://example.com/schema.json", nil)
		require.NoError(t, err)

		_, err = cache.SaveCache(req, &http.Response{
			Header: http.Header{
				http.CanonicalHeaderKey("Cache-Control"): []string{"max-age=100"},
				http.CanonicalHeaderKey("ETag"):          []string{"myETag"},
			},
		}, nil, "", false, 0)
		assert.ErrorContains(t, err, "create cache file:")
	})
}

func TestSaveCache_MinCacheDuration(t *testing.T) {
	now := time.Date(2025, 6, 9, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name        string
		minDuration time.Duration
		cacheCtrl   string
		want        CachedResponse
	}{
		{
			name:        "raises short max-age to the minimum",
			minDuration: 24 * time.Hour,
			cacheCtrl:   "max-age=300",
			want: CachedResponse{
				CachedAt: now,
				MaxAge:   24 * time.Hour,
				JSON:     []byte(`{"foo":"bar"}`),
			},
		},
		{
			name:        "keeps longer max-age untouched",
			minDuration: time.Hour,
			cacheCtrl:   "max-age=7200",
			want: CachedResponse{
				CachedAt: now,
				MaxAge:   2 * time.Hour,
				JSON:     []byte(`{"foo":"bar"}`),
			},
		},
		{
			name:        "does not cache no-store responses",
			minDuration: 24 * time.Hour,
			cacheCtrl:   "no-store",
			want:        CachedResponse{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := &http.Response{
				Header: http.Header{
					http.CanonicalHeaderKey("Cache-Control"): []string{tt.cacheCtrl},
				},
			}
			req, err := http.NewRequest(http.MethodGet, "http://example.com", nil)
			require.NoError(t, err)

			dir := testutil.CreateTempDir(t, "schema-httpcache-*")
			cache := NewHTTPFileCache()
			cache.cacheDirFunc = func() string { return dir }
			cache.now = func() time.Time { return now }

			cached, err := cache.SaveCache(req, resp, []byte(`{"foo":"bar"}`), "", false, tt.minDuration)
			require.NoError(t, err)
			testutil.Equal(t, tt.want, cached)
		})
	}
}

func TestHTTPMemoryCache_LoadCache(t *testing.T) {
	req := mustNewGetRequest(t, "http://example.com/schema.json")

	t.Run("memoizes response from next cache", func(t *testing.T) {
		calls := 0
		cache := NewHTTPMemoryCache(DummyHTTPCache{
			LoadCacheFunc: func(req *http.Request) (CachedResponse, error) {
				calls++
				return CachedResponse{ETag: "from next"}, nil
			},
		})

		for range 2 {
			cached, err := cache.LoadCache(req)
			require.NoError(t, err)
			testutil.Equal(t, CachedResponse{ETag: "from next"}, cached)
		}
		assert.Equal(t, 1, calls)
	})

	t.Run("does not memoize errors", func(t *testing.T) {
		calls := 0
		cache := NewHTTPMemoryCache(DummyHTTPCache{
			LoadCacheFunc: func(req *http.Request) (CachedResponse, error) {
				calls++
				return CachedResponse{}, os.ErrNotExist
			},
		})

		for range 2 {
			_, err := cache.LoadCache(req)
			require.ErrorIs(t, err, os.ErrNotExist)
		}
		assert.Equal(t, 2, calls)
	})

	t.Run("keeps response saved while loading", func(t *testing.T) {
		saved := CachedResponse{ETag: "saved", MaxAge: time.Minute}
		var cache *HTTPMemoryCache
		cache = NewHTTPMemoryCache(DummyHTTPCache{
			LoadCacheFunc: func(req *http.Request) (CachedResponse, error) {
				// Simulates another goroutine saving a newer response
				// while this one is loading an older response.
				_, err := cache.SaveCache(req, &http.Response{}, nil, "", false, 0)
				require.NoError(t, err)
				return CachedResponse{ETag: "loaded"}, nil
			},
			SaveCacheFunc: func(req *http.Request, resp *http.Response, jsonBody []byte, writtenBy string, verbatim bool, minCacheDuration time.Duration) (CachedResponse, error) {
				return saved, nil
			},
		})

		cached, err := cache.LoadCache(req)
		require.NoError(t, err)
		testutil.Equal(t, saved, cached)
	})
}

func TestHTTPMemoryCache_SaveCache(t *testing.T) {
	req := mustNewGetRequest(t, "http://example.com/schema.json")

	t.Run("stores saved response", func(t *testing.T) {
		saved := CachedResponse{ETag: "saved", MaxAge: time.Minute, JSON: []byte("{}")}
		cache := NewHTTPMemoryCache(DummyHTTPCache{
			LoadCacheFunc: func(req *http.Request) (CachedResponse, error) {
				t.Error("should not load from next cache")
				return CachedResponse{}, nil
			},
			SaveCacheFunc: func(req *http.Request, resp *http.Response, jsonBody []byte, writtenBy string, verbatim bool, minCacheDuration time.Duration) (CachedResponse, error) {
				return saved, nil
			},
		})

		cached, err := cache.SaveCache(req, &http.Response{}, nil, "", false, 0)
		require.NoError(t, err)
		testutil.Equal(t, saved, cached)

		loaded, err := cache.LoadCache(req)
		require.NoError(t, err)
		testutil.Equal(t, saved, loaded)
	})

	t.Run("keeps previous response when uncacheable", func(t *testing.T) {
		previous := CachedResponse{ETag: "previous", MaxAge: time.Minute}
		next := DummyHTTPCache{
			LoadCacheFunc: func(req *http.Request) (CachedResponse, error) {
				return previous, nil
			},
			SaveCacheFunc: func(req *http.Request, resp *http.Response, jsonBody []byte, writtenBy string, verbatim bool, minCacheDuration time.Duration) (CachedResponse, error) {
				return CachedResponse{}, nil
			},
		}
		cache := NewHTTPMemoryCache(next)
		_, err := cache.LoadCache(req)
		require.NoError(t, err)

		cached, err := cache.SaveCache(req, &http.Response{}, nil, "", false, 0)
		require.NoError(t, err)
		testutil.Equal(t, CachedResponse{}, cached)

		loaded, err := cache.LoadCache(req)
		require.NoError(t, err)
		testutil.Equal(t, previous, loaded)
	})

	t.Run("does not store on error", func(t *testing.T) {
		loadCalls := 0
		cache := NewHTTPMemoryCache(DummyHTTPCache{
			LoadCacheFunc: func(req *http.Request) (CachedResponse, error) {
				loadCalls++
				return CachedResponse{}, os.ErrNotExist
			},
			SaveCacheFunc: func(req *http.Request, resp *http.Response, jsonBody []byte, writtenBy string, verbatim bool, minCacheDuration time.Duration) (CachedResponse, error) {
				return CachedResponse{}, errors.New("dummy error")
			},
		})

		_, err := cache.SaveCache(req, &http.Response{}, nil, "", false, 0)
		require.ErrorContains(t, err, "dummy error")

		_, err = cache.LoadCache(req)
		require.ErrorIs(t, err, os.ErrNotExist)
		assert.Equal(t, 1, loadCalls)
	})
}

// Meant to be run with "go test -race"
func TestHTTPMemoryCache_Concurrent(t *testing.T) {
	cache := NewHTTPMemoryCache(DummyHTTPCache{
		LoadCacheFunc: func(req *http.Request) (CachedResponse, error) {
			return CachedResponse{ETag: "loaded", MaxAge: time.Minute}, nil
		},
		SaveCacheFunc: func(req *http.Request, resp *http.Response, jsonBody []byte, writtenBy string, verbatim bool, minCacheDuration time.Duration) (CachedResponse, error) {
			return CachedResponse{ETag: "saved", MaxAge: time.Minute}, nil
		},
	})
	requests := []*http.Request{
		mustNewGetRequest(t, "http://example.com/a.json"),
		mustNewGetRequest(t, "http://example.com/b.json"),
	}

	var wg sync.WaitGroup
	for i := range 100 {
		req := requests[i%len(requests)]
		wg.Go(func() {
			if i%3 == 0 {
				_, err := cache.SaveCache(req, &http.Response{}, nil, "", false, 0)
				assert.NoError(t, err)
				return
			}
			cached, err := cache.LoadCache(req)
			assert.NoError(t, err)
			assert.NotEmpty(t, cached.ETag)
		})
	}
	wg.Wait()
}

func mustNewGetRequest(t *testing.T, url string) *http.Request {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	require.NoError(t, err)
	return req
}

func TestWriteCBORAtomic(t *testing.T) {
	dir := t.TempDir()

	content := struct {
		Foo string `cbor:"foo"`
		Bar uint64 `cbor:"bar"`
	}{
		Foo: "hello",
		Bar: 1337,
	}

	path := filepath.Join(dir, "my-file.cbor")
	require.NoError(t, writeCBORAtomic(path, content))
	require.FileExists(t, path)

	dirEntries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, dirEntries, 1)

	b, err := os.ReadFile(path)
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, cbor.Unmarshal(b, &got))

	want := map[string]any{
		"foo": "hello",
		"bar": uint64(1337),
	}
	testutil.Equal(t, want, got)
}

func TestWriteCBORAtomic_CleanupOnEncodeError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "my-file.cbor")

	require.Error(t, writeCBORAtomic(path, func() {}))

	require.NoFileExists(t, path)
	dirEntries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Empty(t, dirEntries, "should have been cleaned up")
}

func TestWriteCBORAtomic_CleanupOnRenameError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "my-file.cbor")

	// there's a dir where we want to rename a file to
	require.NoError(t, os.Mkdir(path, 0o755))

	require.Error(t, writeCBORAtomic(path, "some content"))

	dirEntries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, dirEntries, 1, "should only be the dir entry")
	assert.Equal(t, "my-file.cbor", dirEntries[0].Name())
	assert.True(t, dirEntries[0].IsDir(), "should be the original dir we created")
}

func TestWriteCBORAtomic_Error(t *testing.T) {
	dir := t.TempDir()
	err := writeCBORAtomic(filepath.Join(dir, "bad\000name.cbor"), "some content")
	require.ErrorIs(t, err, syscall.EINVAL)
}

func TestApplyMinCacheDuration(t *testing.T) {
	tests := []struct {
		name        string
		maxAge      time.Duration
		minDuration time.Duration
		want        time.Duration
	}{
		{name: "min larger than max-age", maxAge: 5 * time.Minute, minDuration: time.Hour, want: time.Hour},
		{name: "min smaller than max-age", maxAge: 2 * time.Hour, minDuration: time.Hour, want: 2 * time.Hour},
		{name: "min equal to max-age", maxAge: time.Hour, minDuration: time.Hour, want: time.Hour},
		{name: "min disabled (zero)", maxAge: 5 * time.Minute, minDuration: 0, want: 5 * time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, applyMinCacheDuration(tt.maxAge, tt.minDuration))
		})
	}
}

func TestParseCacheMinDuration(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    time.Duration
		wantErr string
	}{
		{name: "empty is no override", input: "", want: 0},
		{name: "hours", input: "24h", want: 24 * time.Hour},
		{name: "minutes", input: "30m", want: 30 * time.Minute},
		{name: "combined", input: "1h30m", want: 90 * time.Minute},
		{name: "invalid", input: "tomorrow", wantErr: "parse bundle cache min duration"},
		{name: "negative", input: "-1h", wantErr: "must not be negative"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseCacheMinDuration(tt.input)
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestGetCacheControlMaxAge(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   time.Duration
	}{
		{
			name:   "empty",
			header: "",
			want:   0,
		},
		{
			name:   "only max-age",
			header: "max-age=123",
			want:   123 * time.Second,
		},
		{
			name:   "mixed-case max-age",
			header: "Max-Age=123",
			want:   123 * time.Second,
		},
		{
			name:   "weird-case max-age",
			header: "mAx-AgE=123",
			want:   123 * time.Second,
		},
		{
			name:   "mixed-case no-cache",
			header: "No-Cache, Max-Age=123",
			want:   0,
		},
		{
			name:   "only no max-age value",
			header: "max-age",
			want:   0,
		},
		{
			name:   "only invalid max-age value",
			header: "max-age=foo",
			want:   0,
		},
		{
			name:   "valid max-age and max-age with no value",
			header: "max-age=123, max-age",
			want:   123 * time.Second,
		},
		{
			name:   "valid max-age and invalid max-age value",
			header: "max-age=123, max-age=foo",
			want:   123 * time.Second,
		},
		{
			name:   "max-age with other settings",
			header: "foo, bar, moo, max-age=123, doo, lorem",
			want:   123 * time.Second,
		},
		{
			name:   "max-age before no-cache",
			header: "max-age=123, no-cache",
			want:   0,
		},
		{
			name:   "max-age after no-cache",
			header: "no-cache, max-age=123",
			want:   0,
		},
		{
			name:   "no-cache with value",
			header: "no-cache=lorem, max-age=123",
			want:   0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := getCacheControlMaxAge(tt.header)
			if tt.want != got {
				t.Errorf("wrong result\nwant: %s\ngot:  %s", tt.want, got)
			}
		})
	}
}

func TestURLToCachePath(t *testing.T) {
	urlWithInvalidPath := mustParseURL("https://example.com/")
	// This is contrived on Linux, as Linux only invalidates null byte
	// But on Windows there are way more ways of making invalid paths
	urlWithInvalidPath.Path = "\x00"

	tests := []struct {
		name string
		url  *url.URL
		want string
	}{
		{
			name: "nil",
			url:  nil,
			want: "",
		},
		{
			name: "with invalid path characters",
			url:  urlWithInvalidPath,
			want: "https/example.com/AA",
		},
		{
			name: "no scheme",
			url:  mustParseURL("//example.com"),
			want: "no-scheme/example.com/_index",
		},
		{
			name: "port",
			url:  mustParseURL("https://example.com:80"),
			want: "https/example.com/80/_index",
		},
		{
			name: "example.com no path",
			url:  mustParseURL("https://example.com/"),
			want: "https/example.com/_index",
		},
		{
			name: "example.com with path",
			url:  mustParseURL("https://example.com/index.html"),
			want: "https/example.com/index.html",
		},
		{
			name: "remove userinfo",
			url:  mustParseURL("https://foo:bar@example.com/index.html"),
			want: "https/example.com/index.html",
		},
		{
			name: "remove fragment",
			url:  mustParseURL("https://example.com/index.html#foobar"),
			want: "https/example.com/index.html",
		},
		{
			name: "remove query",
			url:  mustParseURL("https://example.com/index.html?foo=bar"),
			want: "https/example.com/index.html",
		},
		{
			name: "multiple slashes",
			url:  mustParseURL("https://example.com//subdir///index.html"),
			want: "https/example.com/subdir/index.html",
		},
		{
			name: "dots",
			url:  mustParseURL("https://example.com/."),
			want: "https/example.com/_dot",
		},
		{
			name: "folder escape",
			url:  mustParseURL("https://example.com/../../foo/../../index.html"),
			want: "https/example.com/_up/_up/foo/_up/_up/index.html",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := urlToCachePath(tt.url)

			want := filepath.FromSlash(tt.want)
			if want != got {
				t.Errorf("wrong result\nurl:  %q\nwant: %q\ngot:  %q", tt.url, want, got)
			}
		})
	}
}

func TestCachedSchema_Expiry(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name   string
		time   time.Time
		maxAge time.Duration
		want   bool
	}{
		{
			name:   "zero time zero max age",
			time:   time.Time{},
			maxAge: 0,
			want:   true,
		},
		{
			name:   "too old",
			time:   now.Add(-1 * time.Hour),
			maxAge: 5 * time.Minute,
			want:   true,
		},
		{
			name:   "not expired",
			time:   now.Add(-1 * time.Minute),
			maxAge: 5 * time.Hour,
			want:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cached := CachedResponse{CachedAt: tt.time, MaxAge: tt.maxAge}
			testutil.Equal(t, tt.want, cached.Expired())
			assert.WithinDuration(t, tt.time.Add(tt.maxAge), cached.Expiry(), time.Second)
		})
	}
}
