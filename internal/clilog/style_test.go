package clilog

import (
	"encoding"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"testing"
	"time"

	"github.com/losisin/helm-values-schema-json/v3/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

type TextMarshalerFunc func() ([]byte, error)

func (f TextMarshalerFunc) MarshalText() ([]byte, error) { return f() }

type YAMLMarshalerFunc func() (any, error)

func (f YAMLMarshalerFunc) MarshalYAML() (any, error) { return f() }

type TextAndYAMLMarshaler struct {
	TextMarshalerFunc
	YAMLMarshalerFunc
}

var (
	_ encoding.TextMarshaler = TextMarshalerFunc(nil)
	_ encoding.TextMarshaler = TextAndYAMLMarshaler{}
	_ yaml.Marshaler         = YAMLMarshalerFunc(nil)
	_ yaml.Marshaler         = TextAndYAMLMarshaler{}
)

func TestStyledValue(t *testing.T) {
	tests := []struct {
		name  string
		style Style
		want  string
	}{
		{name: "plain", style: Plain, want: "foo"},
		{name: "muted", style: Muted, want: "\x1b[2mfoo\x1b[22m"},
		{name: "emphasis", style: Emphasis, want: "\x1b[1mfoo\x1b[22m"},
		{name: "accent", style: Accent, want: "\x1b[36mfoo\x1b[39m"},
		{name: "success", style: Success, want: "\x1b[32mfoo\x1b[39m"},
		{name: "warning", style: Warning, want: "\x1b[33mfoo\x1b[39m"},
		{name: "danger", style: Danger, want: "\x1b[31;1mfoo\x1b[0m"},
		{name: "diff add", style: DiffAdd, want: "\x1b[32mfoo\x1b[39m"},
		{name: "diff remove", style: DiffRemove, want: "\x1b[31mfoo\x1b[39m"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			const input = "foo"
			require.Equal(t, test.want, Styled(input, test.style).colorized(true).colored, "with coloring")
			require.Equal(t, input, Styled(input, test.style).colorized(false).colored, "without coloring")
		})
	}
}

func TestFormatRecord(t *testing.T) {
	tests := []struct {
		name    string
		message string
		attrs   []slog.Attr
		extra   []formattedAttribute
		want    []string
	}{
		{name: "empty", want: []string{}},
		{
			name:  "only extra",
			extra: []formattedAttribute{{colored: "foo"}, {colored: "bar"}},
			want:  []string{"foo", "bar"},
		},
		{
			name:    "message before extra",
			message: "hello",
			extra:   []formattedAttribute{{colored: "foo"}, {colored: "bar"}},
			want:    []string{"hello", "foo", "bar"},
		},
		{
			name:  "extra before attrs",
			attrs: []slog.Attr{slog.String("key", "value")},
			extra: []formattedAttribute{{colored: "foo"}, {colored: "bar"}},
			want:  []string{"foo", "bar", "key=value"},
		},
		{
			name:  "no key",
			attrs: []slog.Attr{slog.String("", "value")},
			want:  []string{"value"},
		},
		{
			name:  "duration ms",
			attrs: []slog.Attr{slog.Duration("dur", time.Second+time.Millisecond+time.Microsecond)},
			want:  []string{"dur=1.001s"},
		},
		{
			name:  "duration s",
			attrs: []slog.Attr{slog.Duration("dur", time.Minute+time.Second+time.Millisecond+time.Microsecond)},
			want:  []string{"dur=1m1s"},
		},
		{
			name:  "duration h",
			attrs: []slog.Attr{slog.Duration("dur", time.Hour+time.Minute+time.Second+time.Millisecond+time.Microsecond)},
			want:  []string{"dur=1h1m0s"},
		},
		{
			name:  "time",
			attrs: []slog.Attr{slog.Time("at", now)},
			want:  []string{"at=Dec  6 12:00:00"},
		},
		{
			name:  "styledValue",
			attrs: []slog.Attr{slog.Any("styled", Styled("foo", Plain))},
			want:  []string{"styled=foo"},
		},
		{
			name:  "error",
			attrs: []slog.Attr{slog.Any("err", errors.New("some error"))},
			want:  []string{"err=some error"},
		},
		{
			name:  "url",
			attrs: []slog.Attr{slog.Any("url", mustURL("http://user:pass@example.com/?foobar"))},
			want:  []string{"url=http://user:xxxxx@example.com/?foobar"},
		},
		{
			name:  "stringer",
			attrs: []slog.Attr{slog.Any("ip", netip.MustParseAddr("127.0.0.1"))},
			want:  []string{"ip=127.0.0.1"},
		},
		{
			name: "text marshaler ok",
			attrs: []slog.Attr{slog.Any("text", TextMarshalerFunc(func() ([]byte, error) {
				return []byte("hello"), nil
			}))},
			want: []string{"text=hello"},
		},
		{
			name: "text marshaler error",
			attrs: []slog.Attr{slog.Any("text", TextAndYAMLMarshaler{
				TextMarshalerFunc: func() ([]byte, error) {
					return []byte("hello from text"), fmt.Errorf("test error")
				},
				YAMLMarshalerFunc: func() (any, error) {
					return "hello from yaml", nil
				},
			})},
			want: []string{"text=hello from yaml"},
		},
		{
			name:  "yaml marshaler error",
			attrs: []slog.Attr{slog.Any("text", (func())(nil))},
			want:  []string{"text=<nil>"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			record := slog.NewRecord(now, slog.LevelInfo, test.message, 0)
			record.AddAttrs(test.attrs...)
			got := formatRecord(record, test.extra, &HandlerOptions{})

			gotStrs := make([]string, len(got.attrs))
			for i, attr := range got.attrs {
				gotStrs[i] = attr.colored
			}

			testutil.Equal(t, test.want, gotStrs)
		})
	}
}

func TestFormatLevel(t *testing.T) {
	tests := []struct {
		name      string
		level     slog.Level
		wantText  string
		wantStyle Style
	}{
		{name: "debug", level: slog.LevelDebug, wantText: "↓", wantStyle: Muted},
		{name: "custom above debug", level: slog.Level(-1), wantText: "↓", wantStyle: Muted},
		{name: "info", level: slog.LevelInfo, wantText: "✓", wantStyle: Success},
		{name: "custom above info", level: slog.Level(2), wantText: "✓", wantStyle: Success},
		{name: "warn", level: slog.LevelWarn, wantText: "⚠", wantStyle: Warning},
		{name: "custom above warn", level: slog.Level(5), wantText: "⚠", wantStyle: Warning},
		{name: "error", level: slog.LevelError, wantText: "✗", wantStyle: Danger},
		{name: "custom above error", level: slog.Level(30), wantText: "✗", wantStyle: Danger},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := formatLevel(test.level)
			assert.Equal(t, test.wantText, got.text)
			assert.Equal(t, test.wantStyle, got.style)
		})
	}
}

func mustURL(s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		panic(err)
	}
	return u
}
