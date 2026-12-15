package clilog

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLink(t *testing.T) {
	tests := []struct {
		name   string
		target string
		want   string
	}{
		{name: "valid", target: "https://example.com/a?b=c#d", want: "https://example.com/a?b=c#d"},
		{name: "empty", target: "", want: ""},
		{name: "escape code", target: "https://example.com/\x1b]8;;", want: ""},
		{name: "non-ASCII", target: "https://example.com/å", want: ""},
		{name: "DEL", target: "https://example.com/\x7f", want: ""},
		{name: "too long", target: "https://example.com/" + strings.Repeat("a", maxLinkTargetLength), want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, Unstyled("foo").Link(tt.target).link)
		})
	}
}

func TestColorized_Link(t *testing.T) {
	value := Styled("ab", Muted).Link("https://example.com")

	got := value.colorized(true)
	assert.Equal(t, "\x1b]8;;https://example.com\x1b\\\x1b[2mab\x1b[22m\x1b]8;;\x1b\\", got.colored)
	assert.Equal(t, 2, got.width)

	assert.Equal(t, "\x1b]8;;https://example.com\x1b\\ab\x1b]8;;\x1b\\", value.colorized(false).colored, "without coloring")
}

func TestShouldHyperlink(t *testing.T) {
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = reader.Close()
		_ = writer.Close()
	})

	tests := []struct {
		name   string
		writer io.Writer
		env    map[string]string
		want   bool
	}{
		{name: "not a terminal", writer: writer, want: false},
		{name: "FORCE_HYPERLINK", writer: writer, env: map[string]string{"FORCE_HYPERLINK": "1"}, want: true},
		{name: "FORCE_HYPERLINK=0", writer: writer, env: map[string]string{"FORCE_HYPERLINK": "0"}, want: false},
		{name: "FORCE_HYPERLINK wins over unsupported terminal", writer: writer, env: map[string]string{"FORCE_HYPERLINK": "1", "TERM": "dumb"}, want: true},
		{name: "unsupported terminal", writer: writer, env: map[string]string{"TERM": "dumb"}, want: false},
		{name: "not a file", writer: &bytes.Buffer{}, env: map[string]string{"FORCE_HYPERLINK": "1"}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			getenv := func(key string) string { return tt.env[key] }
			assert.Equal(t, tt.want, ShouldHyperlink(getenv, tt.writer))
		})
	}
}

func TestIsHyperlinkUnsupported(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{name: "unknown terminal", env: map[string]string{"TERM": "xterm-256color"}, want: false},
		{name: "TERM=dumb", env: map[string]string{"TERM": "dumb"}, want: true},
		{name: "Linux console", env: map[string]string{"TERM": "linux"}, want: true},
		{name: "Emacs", env: map[string]string{"INSIDE_EMACS": "29.1,comint"}, want: true},
		{name: "GNU screen", env: map[string]string{"STY": "1234.pts-0.host"}, want: true},
		{name: "Konsole", env: map[string]string{"KONSOLE_VERSION": "261200"}, want: true},
		{name: "old VTE", env: map[string]string{"VTE_VERSION": "4801"}, want: true},
		{name: "new VTE", env: map[string]string{"VTE_VERSION": "7600"}, want: false},
		{name: "invalid VTE", env: map[string]string{"VTE_VERSION": "foo"}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			getenv := func(key string) string { return tt.env[key] }
			assert.Equal(t, tt.want, isHyperlinkUnsupported(getenv))
		})
	}
}

func TestFileLink(t *testing.T) {
	path := filepath.Join(t.TempDir(), "foo.json")
	assert.Equal(t, fileURL(path), Unstyled("foo.json").FileLink(path).link)
}

func TestFileURL(t *testing.T) {
	host, err := os.Hostname()
	require.NoError(t, err)

	if runtime.GOOS == "windows" {
		assert.Equal(t, "file://"+host+"/C:/a%20b/%C3%A4.json", fileURL(`C:\a b\ä.json`))
	} else {
		assert.Equal(t, "file://"+host+"/a%20b/%C3%A4.json", fileURL("/a b/ä.json"))
	}
}

func TestFileURL_Relative(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	assert.Equal(t, fileURL(filepath.Join(dir, "foo.json")), fileURL("foo.json"))
}

func TestFileURL_Unresolvable(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux allows removing the working directory")
	}
	dir := filepath.Join(t.TempDir(), "removed")
	require.NoError(t, os.Mkdir(dir, 0o700))
	t.Chdir(dir)
	require.NoError(t, os.Remove(dir))

	got := fileURL("foo.json")
	assert.Empty(t, got)
	assert.Empty(t, Unstyled("foo.json").Link(got).link, "link is ignored")
}
