package pkg

import (
	"bytes"
	"context"
	"log/slog"
	"net/url"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/losisin/helm-values-schema-json/v3/internal/clilog"
	"github.com/losisin/helm-values-schema-json/v3/internal/omap"
	"github.com/losisin/helm-values-schema-json/v3/internal/testutil"
	"github.com/stretchr/testify/assert"
)

func init() {
	testutil.ExtraDiffAllowUnexported = append(testutil.ExtraDiffAllowUnexported,
		Schema{},
		Referrer{},
		omap.Map[string, bool]{},
		omap.Map[string, *Schema]{},
	)
	testutil.ExtraOptions = append(testutil.ExtraOptions, cmp.Transformer("Type", func(t Type) []string {
		return slices.Collect(t.Strings())
	}))
}

// contextWithLogBuffer returns a context with a [clilog] logger that writes
// deterministic logs to the returned buffer.
func contextWithLogBuffer(t *testing.T) (context.Context, *bytes.Buffer) {
	var buf bytes.Buffer
	logger := slog.New(clilog.NewHandler(&buf, &clilog.HandlerOptions{
		Level:       slog.LevelInfo,
		ReplaceAttr: hideKeysAndDropTook,
	}))
	return clilog.WithContext(t.Context(), logger), &buf
}

// contextWithTestLogger returns a context with a logger that only shows
// its logs for failing tests, or when running "go test -v".
func contextWithTestLogger(t *testing.T) context.Context {
	return clilog.WithContext(t.Context(), slog.New(clilog.NewHandler(t.Output(), nil)))
}

func TestMustParseURL(t *testing.T) {
	want := &url.URL{
		Scheme: "http",
		Host:   "example.com",
	}
	assert.Equal(t, want, mustParseURL("http://example.com"))
	assert.Panics(t, func() { mustParseURL("::") })
}

func TestComparePointer(t *testing.T) {
	tests := []struct {
		name string
		a, b *bool
		want bool
	}{
		{name: "a false b false", a: new(false), b: new(false), want: true},
		{name: "a false b nil", a: new(false), b: nil, want: false},
		{name: "a false b true", a: new(false), b: new(true), want: false},
		{name: "a nil b false", a: nil, b: new(false), want: false},
		{name: "a nil b nil", a: nil, b: nil, want: true},
		{name: "a nil b true", a: nil, b: new(true), want: false},
		{name: "a true b false", a: new(true), b: new(false), want: false},
		{name: "a true b nil", a: new(true), b: nil, want: false},
		{name: "a true b true", a: new(true), b: new(true), want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.a != nil {
				t.Logf("a: (*bool)(%t)", *tt.a)
			} else {
				t.Logf("a: (*bool)(nil)")
			}
			if tt.b != nil {
				t.Logf("b: (*bool)(%t)", *tt.b)
			} else {
				t.Logf("b: (*bool)(nil)")
			}
			t.Logf("want: %t", tt.want)

			got := comparePointer(tt.a, tt.b)
			if got != tt.want {
				t.Errorf("got:  %t", got)
			}
		})
	}
}

func TestCountOccurrencesSlice(t *testing.T) {
	tests := []struct {
		name  string
		slice []int
		item  int
		want  int
	}{
		{name: "nil", slice: nil, item: 5, want: 0},
		{name: "no matches", slice: []int{1, 2, 3, 4, 6, 7, 8, 9}, item: 5, want: 0},
		{name: "all matches", slice: []int{5, 5, 5, 5, 5, 5, 5, 5}, item: 5, want: 8},
		{name: "some matches", slice: []int{5, 2, 3, 4, 5, 6, 5, 8, 5}, item: 5, want: 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := countOccurrencesSlice(tt.slice[:], tt.item)
			if got != tt.want {
				t.Errorf("wrong result\nwant: %d\ngot:  %d", tt.want, got)
			}
		})
	}
}

func TestTryIndex(t *testing.T) {
	var (
		a = new(uint64(1))
		b = new(uint64(2))
		c = new(uint64(3))
	)
	tests := []struct {
		name  string
		slice []*uint64
		index int
		want  *uint64
	}{
		{name: "nil 0", slice: nil, index: 0, want: nil},
		{name: "nil out-of-bound", slice: nil, index: 10, want: nil},
		{name: "empty 0", slice: []*uint64{}, index: 0, want: nil},
		{name: "empty out-of-bound", slice: []*uint64{}, index: 10, want: nil},
		{name: "in-bounds", slice: []*uint64{a, b, c}, index: 1, want: b},
		{name: "too high", slice: []*uint64{a, b, c}, index: 10, want: nil},
		{name: "too low", slice: []*uint64{a, b, c}, index: -10, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tryIndex(tt.slice, tt.index)
			if got != tt.want {
				t.Errorf("wrong result\nslice: %#v\nwant: %#v\ngot:  %#v", tt.slice, tt.want, got)
			}
		})
	}
}
