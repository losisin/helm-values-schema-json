package pkg

import (
	"cmp"
	"compress/gzip"
	"encoding/base32"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fxamacker/cbor/v2"
)

type HTTPCache interface {
	LoadCache(req *http.Request) (CachedResponse, error)
	SaveCache(req *http.Request, resp *http.Response, jsonBody []byte, writtenBy string, verbatim bool) (CachedResponse, error)
}

// NewDefaultHTTPCache returns an [HTTPMemoryCache] in front of an [HTTPFileCache].
// Create it once and share it between charts to avoid reading the same
// cached responses from disk multiple times.
func NewDefaultHTTPCache(minCacheDuration time.Duration) *HTTPMemoryCache {
	return NewHTTPMemoryCache(NewHTTPFileCache(minCacheDuration))
}

// NopHTTPCache returns a [DummyHTTPCache] that has nothing cached,
// and creates cached responses from the response headers without storing them.
func NopHTTPCache(now time.Time) DummyHTTPCache {
	return DummyHTTPCache{
		LoadCacheFunc: func(req *http.Request) (CachedResponse, error) {
			return CachedResponse{}, os.ErrNotExist
		},
		SaveCacheFunc: func(req *http.Request, resp *http.Response, jsonBody []byte, writtenBy string, verbatim bool) (CachedResponse, error) {
			return newCachedResponse(resp, jsonBody, writtenBy, verbatim, now, 0), nil
		},
	}
}

type DummyHTTPCache struct {
	LoadCacheFunc func(req *http.Request) (CachedResponse, error)
	SaveCacheFunc func(req *http.Request, resp *http.Response, jsonBody []byte, writtenBy string, verbatim bool) (CachedResponse, error)
}

var _ HTTPCache = DummyHTTPCache{}

func (d DummyHTTPCache) LoadCache(req *http.Request) (CachedResponse, error) {
	return d.LoadCacheFunc(req)
}

func (d DummyHTTPCache) SaveCache(req *http.Request, resp *http.Response, jsonBody []byte, writtenBy string, verbatim bool) (CachedResponse, error) {
	return d.SaveCacheFunc(req, resp, jsonBody, writtenBy, verbatim)
}

// NewHTTPMemoryCache returns an [HTTPMemoryCache] in front of the next [HTTPCache].
func NewHTTPMemoryCache(next HTTPCache) *HTTPMemoryCache {
	return &HTTPMemoryCache{
		next: next,
		m:    map[string]CachedResponse{},
	}
}

// HTTPMemoryCache is an [HTTPCache] that keeps cached responses in memory,
// in front of another [HTTPCache] such as [HTTPFileCache].
//
// It mirrors the underlying cache: loads that miss the memory are passed on
// to the underlying cache, and saves are written to both.
// Expired responses are kept as well, so their ETag can still be revalidated.
//
// It is safe for concurrent use, which allows sharing it between multiple
// loaders, e.g when bundling multiple charts.
// The returned [CachedResponse.JSON] is shared and must not be modified.
type HTTPMemoryCache struct {
	next HTTPCache

	// using lock+map instead of sync.Map, as sync.Map is untyped and forces heap allocations
	mu sync.RWMutex
	m  map[string]CachedResponse
}

var _ HTTPCache = &HTTPMemoryCache{}

func (h *HTTPMemoryCache) LoadCache(req *http.Request) (CachedResponse, error) {
	key := req.URL.String()
	if cached, ok := h.get(key); ok {
		return cached, nil
	}
	cached, err := h.next.LoadCache(req)
	if err != nil {
		return CachedResponse{}, err
	}
	return h.loadOrStore(key, cached), nil
}

func (h *HTTPMemoryCache) SaveCache(req *http.Request, resp *http.Response, jsonBody []byte, writtenBy string, verbatim bool) (CachedResponse, error) {
	cached, err := h.next.SaveCache(req, resp, jsonBody, writtenBy, verbatim)
	if err != nil {
		return CachedResponse{}, err
	}
	if cached.MaxAge > 0 {
		// Uncacheable responses are not saved by the underlying cache either,
		// so any previously cached response is kept to mirror it.
		h.store(req.URL.String(), cached)
	}
	return cached, nil
}

func (h *HTTPMemoryCache) get(key string) (CachedResponse, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	cached, ok := h.m[key]
	return cached, ok
}

// loadOrStore only stores the cached response if there is none already,
// so a response that was loaded from the underlying cache doesn't overwrite
// a newer response that was saved concurrently.
func (h *HTTPMemoryCache) loadOrStore(key string, cached CachedResponse) CachedResponse {
	h.mu.Lock()
	defer h.mu.Unlock()
	if existing, ok := h.m[key]; ok {
		return existing
	}
	h.m[key] = cached
	return cached
}

func (h *HTTPMemoryCache) store(key string, cached CachedResponse) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.m[key] = cached
}

// newCachedResponse returns the [CachedResponse] to save for the response,
// or an empty [CachedResponse] if the response doesn't want to be cached.
func newCachedResponse(resp *http.Response, jsonBody []byte, writtenBy string, verbatim bool, now time.Time, minCacheDuration time.Duration) CachedResponse {
	maxAge := getCacheControlMaxAge(resp.Header.Get("Cache-Control"))
	if maxAge <= 0 {
		return CachedResponse{}
	}
	return CachedResponse{
		JSON:      jsonBody,
		Verbatim:  verbatim,
		WrittenBy: writtenBy,
		CachedAt:  now.UTC(),
		MaxAge:    applyMinCacheDuration(maxAge, minCacheDuration),
		ETag:      resp.Header.Get("ETag"),
	}
}

type HTTPFileCache struct {
	cacheDirFunc func() string
	now          func() time.Time

	// MinCacheDuration, when greater than zero, raises a cacheable response's
	// effective max-age to at least this value. It lets users keep downloaded
	// schemas cached longer than the short max-age that many schema stores
	// return. Responses the server marks as uncacheable are still not cached.
	MinCacheDuration time.Duration
}

func NewHTTPFileCache(minCacheDuration time.Duration) *HTTPFileCache {
	return &HTTPFileCache{
		cacheDirFunc: sync.OnceValue(func() string {
			dir, err := os.UserCacheDir()
			if err != nil {
				// Default to /tmp if there's no user $HOME
				dir = os.TempDir()
			}
			return filepath.Join(dir, "helm-values-schema-json", "httploader")
		}),
		now:              time.Now,
		MinCacheDuration: minCacheDuration,
	}
}

var _ HTTPCache = &HTTPFileCache{}

func (h *HTTPFileCache) LoadCache(req *http.Request) (CachedResponse, error) {
	reader, closer, err := openCacheFile(filepath.Join(h.cacheDirFunc(), urlToCachePath(req.URL)))
	if reader == nil || err != nil {
		return CachedResponse{}, err
	}
	defer closeIgnoreError(closer)
	defer closeIgnoreError(reader)

	cborDecoder := cbor.NewDecoder(reader)
	var cached CachedResponse
	if err := cborDecoder.Decode(&cached); err != nil {
		return CachedResponse{}, fmt.Errorf("decode cached response: %w", err)
	}
	cached.CachedAt = cached.CachedAt.UTC()
	return cached, nil
}

func openCacheFile(path string) (io.ReadCloser, io.Closer, error) {
	file, mainErr := os.Open(path + ".cbor") // #nosec G304 -- path is known to be safe thanks to [urlToCachePath]
	if mainErr == nil {
		return file, nil, nil
	}

	if file, err := os.Open(path + ".cbor.gz"); err == nil { // #nosec G304 -- path is known to be safe thanks to [urlToCachePath]
		gzipReader, err := gzip.NewReader(file)
		if err != nil {
			_ = file.Close()
			return nil, nil, err
		}
		return gzipReader, file, nil
	}

	return nil, nil, mainErr
}

func (h *HTTPFileCache) SaveCache(req *http.Request, resp *http.Response, jsonBody []byte, writtenBy string, verbatim bool) (CachedResponse, error) {
	cached := newCachedResponse(resp, jsonBody, writtenBy, verbatim, h.now(), h.MinCacheDuration)
	if cached.MaxAge <= 0 {
		// Response doesn't want to be cached.
		return CachedResponse{}, nil
	}
	path := filepath.Join(h.cacheDirFunc(), urlToCachePath(req.URL)+".cbor")

	if err := writeCBORAtomic(path, cached); err != nil {
		return CachedResponse{}, fmt.Errorf("create cache file: %w", err)
	}

	// We previously used gzip compression, but that got removed.
	// Clean up old file, only after we know that we can write to the new file
	_ = os.Remove(path + ".gz")
	return cached, nil
}

func writeCBORAtomic(path string, content any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmpPath, err := writeCBORTemp(path, content)
	if err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return errors.Join(err, os.Remove(tmpPath))
	}
	return nil
}

func writeCBORTemp(originalPath string, content any) (string, error) {
	file, err := os.CreateTemp(filepath.Dir(originalPath), filepath.Base(originalPath)+"-*.tmp")
	if err != nil {
		return "", err
	}

	cborEncoder := cbor.NewEncoder(file)
	encodeErr := cborEncoder.Encode(content)
	closeErr := file.Close()

	if encodeErr != nil || closeErr != nil {
		return "", errors.Join(encodeErr, closeErr, os.Remove(file.Name()))
	}
	return file.Name(), nil
}

func getCacheControlMaxAge(header string) time.Duration {
	var maxAge time.Duration
	for directive := range strings.SplitSeq(header, ",") {
		key, value, _ := strings.Cut(strings.TrimSpace(directive), "=")
		// Directives are case-insensitive (RFC 9111).
		switch strings.ToLower(key) {
		case "no-cache", "no-store":
			return 0
		case "max-age":
			seconds, err := strconv.Atoi(value)
			if err != nil {
				continue
			}
			maxAge = time.Duration(seconds) * time.Second
		}
	}
	return maxAge
}

// applyMinCacheDuration raises maxAge to minDuration when minDuration is larger.
// It is only meant to be called for responses that are already cacheable
// (maxAge > 0); responses the server marked as no-store/no-cache are skipped by
// the caller and never extended.
func applyMinCacheDuration(maxAge, minDuration time.Duration) time.Duration {
	if minDuration > maxAge {
		return minDuration
	}
	return maxAge
}

// ParseCacheMinDuration parses a --bundle-cache-min value such as "24h" or
// "30m" into a [time.Duration]. An empty string means "no override" and returns
// zero. It is the single place that interprets the duration string, so any
// future support for extended units (1d/1w/1M/1y) only needs to be added here.
func ParseCacheMinDuration(s string) (time.Duration, error) {
	if s == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("parse bundle cache min duration %q: %w", s, err)
	}
	if d < 0 {
		return 0, fmt.Errorf("bundle cache min duration %q must not be negative", s)
	}
	return d, nil
}

// urlToCachePath returns a relative path that can be used as a file path
// when storing files in a cache, keyed by their URL.
//
// This function is lossy and one-way. It is not meant to be reversible.
// It has potential for collisions, but not during normal usage.
//
// The purpose is to make the file path human readable to allow the user
// to manually clearing part of the cache by deleting correct files
// from their disk.
func urlToCachePath(u *url.URL) string {
	if u == nil {
		return ""
	}
	segments := []string{}
	segments = append(segments, cmp.Or(u.Scheme, "no-scheme"))
	segments = append(segments, cmp.Or(u.Hostname(), "no-host"))
	if port := u.Port(); port != "" {
		segments = append(segments, port)
	}
	urlPath := strings.TrimPrefix(u.Path, "/")
	if urlPath != "" {
		pathSegments := strings.Split(urlPath, "/")
		for i, seg := range pathSegments {
			switch seg {
			case ".":
				pathSegments[i] = "_dot"
			case "..":
				pathSegments[i] = "_up"
			default:
				if _, err := filepath.Localize(seg); err != nil {
					// convert any invalid path segments into base32
					pathSegments[i] = base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte(seg))
				}
			}
		}
		urlPath = filepath.Clean(filepath.Join(pathSegments...))
	}
	segments = append(segments, cmp.Or(urlPath, "_index"))
	return filepath.Join(segments...)
}

type CachedResponse struct {
	CachedAt time.Time     `cbor:"cachedAt"`
	MaxAge   time.Duration `cbor:"maxAge"`
	ETag     string        `cbor:"etag"`

	// Verbatim is true when JSON is the HTTP response body as-is.
	// Otherwise it was converted (e.g from YAML), and as a different version
	// may convert it differently (e.g when it supports new schema fields),
	// the cached response must only be used by the same [CachedResponse.WrittenBy].
	Verbatim bool `cbor:"verbatim,omitempty"`

	// WrittenBy is the version of helm-values-schema-json that cached the response.
	WrittenBy string `cbor:"writtenBy,omitempty"`

	JSON []byte `cbor:"json"`
}

func (c CachedResponse) Expiry() time.Time {
	return c.CachedAt.Add(c.MaxAge)
}

func (c CachedResponse) Expired() bool {
	return time.Since(c.CachedAt) > c.MaxAge
}
