package clilog

import (
	"bytes"
	"log/slog"
	"os"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTerminalWidth(t *testing.T) {
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = reader.Close()
		_ = writer.Close()
	})
	assert.Equal(t, 0, TerminalWidth(writer.Fd()), "not a terminal")
}

func TestShortenMiddle(t *testing.T) {
	tests := []struct {
		name     string
		s        string
		maxWidth int
		want     string
	}{
		{name: "shorter", s: "abc", maxWidth: 10, want: "abc"},
		{name: "exact", s: "abcdefghij", maxWidth: 10, want: "abcdefghij"},
		{name: "even width", s: "abcdefghijklmnop", maxWidth: 10, want: "abcd…lmnop"},
		{name: "odd width", s: "abcdefghijklmnop", maxWidth: 11, want: "abcde…lmnop"},
		{name: "counts runes", s: "åäöåäöåäöåäöåäö", maxWidth: 10, want: "åäöå…äöåäö"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, shortenMiddle(tt.s, tt.maxWidth))
		})
	}
}

func TestFormattedAttribute_Shortened(t *testing.T) {
	opts := &HandlerOptions{Hyperlinks: true}
	link := formatAttr(slog.Any("", Unstyled("https://example.com/foo/bar").Link("https://x")), opts)
	keyedLink := formatAttr(slog.Any("url", Unstyled("https://example.com/foo/bar").Link("https://x")), opts)
	plain := formatAttr(slog.String("", "https://example.com/foo/bar"), opts)

	tests := []struct {
		name      string
		attr      formattedAttribute
		maxWidth  int
		wantText  string
		wantWidth int
	}{
		{name: "fits", attr: link, maxWidth: 27, wantText: "https://example.com/foo/bar", wantWidth: 27},
		{name: "shortened", attr: link, maxWidth: 15, wantText: "https://…/foo/bar", wantWidth: 17},
		{name: "shortened after key", attr: keyedLink, maxWidth: 15, wantText: "url=https://…/foo/bar", wantWidth: 21},
		{name: "keeps minimum width", attr: link, maxWidth: 3, wantText: "https://…/foo/bar", wantWidth: 17},
		{name: "not a hyperlink", attr: plain, maxWidth: 15, wantText: "https://example.com/foo/bar", wantWidth: 27},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.attr.shortened(tt.maxWidth, false)
			assert.Equal(t, tt.wantText, stripHyperlinks(got.colored))
			assert.Equal(t, tt.wantWidth, got.width)
		})
	}
}

func TestHandler_ShortensHyperlinks(t *testing.T) {
	url := mustURL("https://example.com/some/very/long/path/to/schema.json")
	// wide enough to not hit minShortenedWidth, but too narrow for the URL
	const width = 60
	tests := []struct {
		name  string
		group bool
	}{
		{name: "grouped", group: true},
		{name: "flat"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			handler := NewHandler(&buf, &HandlerOptions{
				Level:      slog.LevelDebug,
				Hyperlinks: true,
				Group:      tt.group,
				Width:      width,
			})
			section, flush := handler.Section("charts/foo")
			sectionLogger := slog.New(section)
			ctx := Align(t.Context())
			sectionLogger.DebugContext(ctx, "cache", "size", "21KB", "url", url)
			sectionLogger.DebugContext(ctx, "fetched", "size", "1.3MB", "url", url)
			sectionLogger.Warn("not a hyperlink", "url", url.String())
			require.NoError(t, flush())
			slog.New(handler).Info("outside section", "url", url)

			output := stripHyperlinks(buf.String())
			var got []string
			for _, match := range urlRegexp.FindAllString(output, -1) {
				got = append(got, classifyURL(match, url.String()))
			}
			assert.Equal(t, []string{"shortened", "shortened", "full", "shortened"}, got)

			for line := range strings.Lines(output) {
				if strings.Contains(line, "…") {
					line = strings.TrimSuffix(line, "\n")
					assert.Equal(t, width-1, utf8.RuneCountInString(line), "fills the width: %q", line)
				}
			}
			assert.Equal(t, 3, strings.Count(buf.String(), "\x1b]8;;"+url.String()+"\x1b\\"), "links to full URL")
			assert.NotContains(t, buf.String(), "\x1b[", "no coloring when disabled")
		})
	}
}

var urlRegexp = regexp.MustCompile(`https:\S*`)

// classifyURL describes how the URL was rendered,
// or returns it as-is when it isn't the full URL nor shortened from it.
func classifyURL(got, full string) string {
	if got == full {
		return "full"
	}
	head, tail, ok := strings.Cut(got, "…")
	if ok && strings.HasPrefix(full, head) && strings.HasSuffix(full, tail) {
		return "shortened"
	}
	return got
}

func TestHandler_ShortensOnlyHyperlinks(t *testing.T) {
	url := mustURL("https://example.com/some/very/long/path/to/schema.json")
	var buf bytes.Buffer
	slog.New(NewHandler(&buf, &HandlerOptions{Width: 20})).Info("msg", "url", url)
	assert.Contains(t, buf.String(), url.String(), "not shortened")
}

var hyperlinkRegexp = regexp.MustCompile(`\x1b\]8;;[^\x1b]*\x1b\\`)

func stripHyperlinks(s string) string {
	return hyperlinkRegexp.ReplaceAllString(s, "")
}
