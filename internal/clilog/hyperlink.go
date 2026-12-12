package clilog

import (
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mattn/go-isatty"
)

// Terminals may drop links longer than this, which is the limit used by
// e.g VTE and iTerm2.
// See https://gist.github.com/egmontkob/eb114294efbcd5adb1944c9f3cb5feda#length-limits
const maxLinkTargetLength = 2083

// Link makes the value a clickable hyperlink to the target in terminals
// that support it. This also allows the value to be shortened to fit within
// [HandlerOptions.Width], as the full target stays reachable via the link.
//
// Only use targets that are safe to show, such as [net/url.URL.Redacted],
// as terminals reveal them e.g on hover.
func (s styledValue) Link(target string) styledValue {
	if !isValidLinkTarget(target) {
		return s
	}
	s.link = target
	return s
}

// FileLink makes the value a clickable hyperlink that opens the file.
func (s styledValue) FileLink(path string) styledValue {
	return s.Link(fileURL(path))
}

func fileURL(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	// Terminals use the hostname to not open local files for links
	// printed in e.g SSH sessions. It's optional, so errors are ignored.
	host, _ := os.Hostname()
	u := url.URL{
		Scheme: "file",
		Host:   host,
		// Windows paths like C:/foo need a leading slash
		Path: "/" + strings.TrimPrefix(filepath.ToSlash(abs), "/"),
	}
	return u.String()
}

func isValidLinkTarget(target string) bool {
	if target == "" || len(target) > maxLinkTargetLength {
		return false
	}
	// Spec only allows bytes in the 32-126 range,
	// which also prevents escape code injection
	for i := range len(target) {
		if target[i] < 32 || target[i] > 126 {
			return false
		}
	}
	return true
}

// ShouldHyperlink picks the default for [HandlerOptions.Hyperlinks],
// so that hyperlinks are only written to terminals that can handle them.
func ShouldHyperlink(getenv func(string) string, w io.Writer) bool {
	// Writers wrapping the terminal, such as go-colorable on legacy Windows
	// consoles, can't pass hyperlinks through
	file, ok := w.(*os.File)
	if !ok {
		return false
	}
	if forceHyperlink := getenv("FORCE_HYPERLINK"); forceHyperlink == "0" {
		return false
	} else if forceHyperlink != "" {
		return true
	}
	if isHyperlinkUnsupported(getenv) {
		return false
	}
	return isatty.IsTerminal(file.Fd()) || isatty.IsCygwinTerminal(file.Fd())
}

// isHyperlinkUnsupported reports terminals known to garble or drop hyperlinks.
func isHyperlinkUnsupported(getenv func(string) string) bool {
	switch {
	case getenv("TERM") == "dumb",
		getenv("TERM") == "linux",       // Linux virtual console
		getenv("INSIDE_EMACS") != "",    // Emacs' built-in terminal
		getenv("STY") != "",             // GNU screen garbles long links
		getenv("KONSOLE_VERSION") != "": // links are disabled by default in the profile settings
		return true
	}
	// VTE before v0.50 garbles links, e.g GNOME Terminal
	if vte, err := strconv.Atoi(getenv("VTE_VERSION")); err == nil && vte < 5000 {
		return true
	}
	return false
}
