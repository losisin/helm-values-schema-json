package clilog

import (
	"bytes"
	"context"
	"log/slog"
	"testing"

	"github.com/losisin/helm-values-schema-json/v3/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAlign(t *testing.T) {
	assert.False(t, isAligned(context.Background()), "plain context")
	assert.True(t, isAligned(Align(context.Background())), "aligned context")
}

func hideKey(a slog.Attr) slog.Attr {
	a.Key = ""
	return a
}

func cols(widths ...int) []formattedAttribute {
	attrs := make([]formattedAttribute, len(widths))
	for i, w := range widths {
		attrs[i] = formattedAttribute{width: w}
	}
	return attrs
}

func TestColumnWidths(t *testing.T) {
	tests := []struct {
		name    string
		records []formattedRecord
		want    map[slog.Level][]int
	}{
		{name: "no records", want: map[slog.Level][]int{}},
		{
			name: "skips unaligned",
			records: []formattedRecord{
				{level: slog.LevelDebug, attrs: cols(5, 5, 5)},
			},
			want: map[slog.Level][]int{},
		},
		{
			name: "skips single column",
			records: []formattedRecord{
				{level: slog.LevelDebug, aligned: true, attrs: cols(5)},
			},
			want: map[slog.Level][]int{},
		},
		{
			name: "max per column, ignoring last",
			records: []formattedRecord{
				{level: slog.LevelDebug, aligned: true, attrs: cols(5, 4, 2, 80)},
				{level: slog.LevelDebug, aligned: true, attrs: cols(4, 6, 4, 100)},
			},
			want: map[slog.Level][]int{slog.LevelDebug: {5, 6, 4}},
		},
		{
			name: "differing column counts",
			records: []formattedRecord{
				{level: slog.LevelDebug, aligned: true, attrs: cols(5, 9)},
				{level: slog.LevelDebug, aligned: true, attrs: cols(4, 6, 4, 100)},
			},
			want: map[slog.Level][]int{slog.LevelDebug: {5, 6, 4}},
		},
		{
			name: "separate per level, ignoring unaligned in between",
			records: []formattedRecord{
				{level: slog.LevelDebug, aligned: true, attrs: cols(5, 4, 80)},
				{level: slog.LevelWarn, attrs: cols(30, 30, 30)},
				{level: slog.LevelInfo, aligned: true, attrs: cols(18, 5, 4)},
				{level: slog.LevelDebug, aligned: true, attrs: cols(4, 6, 100)},
			},
			want: map[slog.Level][]int{
				slog.LevelDebug: {5, 6},
				slog.LevelInfo:  {18, 5},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			testutil.Equal(t, test.want, columnWidths(test.records))
		})
	}
}

func TestWriteColumn(t *testing.T) {
	tests := []struct {
		name  string
		attr  formattedAttribute
		index int
		width int
		want  string
	}{
		{name: "first is left-aligned", attr: Unstyled("ab").colorized(false), index: 0, width: 4, want: "ab  "},
		{name: "others are right-aligned", attr: Unstyled("ab").colorized(false), index: 1, width: 4, want: "  ab"},
		{name: "exact width", attr: Unstyled("abcd").colorized(false), index: 1, width: 4, want: "abcd"},
		{name: "too narrow width", attr: Unstyled("abcdef").colorized(false), index: 1, width: 4, want: "abcdef"},
		{name: "pads outside colors", attr: Styled("ab", Muted).colorized(true), index: 1, width: 4, want: "  \x1b[2mab\x1b[22m"},
		{name: "counts runes", attr: Unstyled("…/a").colorized(false), index: 1, width: 4, want: " …/a"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var buf bytes.Buffer
			writeColumn(&buf, test.attr, test.index, test.width)
			testutil.Equal(t, test.want, buf.String())
		})
	}
}

func TestHandler_sectionAlignment(t *testing.T) {
	tests := []struct {
		name  string
		group bool
		want  string
	}{
		{
			name:  "grouped",
			group: true,
			want: "" +
				" ● charts/foo\n" +
				"   ↓ cache    21KB    0s  https://example.com/podspec.json\n" +
				"   ⚠ Error saving response cache  permission denied\n" +
				"   ↓ cache  1318KB  33ms  https://example.com/_definitions.json\n" +
				"   ↓ raw  5B  9ms  https://example.com/foo.json\n" +
				"   ↓ file     698B   1ms  bundle/simple-subschema.schema.json\n" +
				"   ✓ values.schema.json  267KB  49ms\n",
		},
		{
			name:  "flat",
			group: false,
			want: "" +
				" ↓ charts/foo  cache    21KB    0s  https://example.com/podspec.json\n" +
				" ⚠ charts/foo  Error saving response cache  permission denied\n" +
				" ↓ charts/foo  cache  1318KB  33ms  https://example.com/_definitions.json\n" +
				" ↓ charts/foo  raw  5B  9ms  https://example.com/foo.json\n" +
				" ↓ charts/foo  file     698B   1ms  bundle/simple-subschema.schema.json\n" +
				" ✓ charts/foo  values.schema.json  267KB  49ms\n",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var mockWriter MockWriter
			handler, flush := NewHandler(&mockWriter, &HandlerOptions{
				Level:       slog.LevelDebug,
				Group:       test.group,
				ReplaceAttr: hideKey,
			}).Section("charts/foo")
			logger := slog.New(handler)
			ctx := t.Context()

			logger.DebugContext(Align(ctx), "cache", "size", "21KB", "took", "0s", "url", "https://example.com/podspec.json")
			logger.WarnContext(Align(ctx), "Error saving response cache", "error", "permission denied")
			logger.DebugContext(Align(ctx), "cache", "size", "1318KB", "took", "33ms", "url", "https://example.com/_definitions.json")
			logger.DebugContext(ctx, "raw", "size", "5B", "took", "9ms", "url", "https://example.com/foo.json")
			logger.DebugContext(Align(ctx), "file", "size", "698B", "took", "1ms", "path", "bundle/simple-subschema.schema.json")
			logger.InfoContext(ctx, "values.schema.json", "size", "267KB", "took", "49ms")

			require.NoError(t, flush())
			require.NotEmpty(t, mockWriter.Writes)
			testutil.Equal(t, test.want, mockWriter.Writes[len(mockWriter.Writes)-1])
		})
	}
}

func TestHandler_alignOutsideSection(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(NewHandler(&buf, &HandlerOptions{Level: slog.LevelDebug}))

	logger.DebugContext(Align(t.Context()), "cache", "size", "21KB")

	testutil.Equal(t, " ↓ cache  size=21KB\n", buf.String())
}
