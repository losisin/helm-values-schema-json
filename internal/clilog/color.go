package clilog

import "github.com/mattn/go-isatty"

// ShouldColor picks the default for [HandlerOptions.Color], so that
// log output respects the user's terminal and environment preferences.
func ShouldColor(getenv func(string) string, fd uintptr) bool {
	switch {
	case getenv("NO_COLOR") != "": // https://no-color.org/
		return false
	case getenv("FORCE_COLOR") != "": // https://force-color.org/
		return true
	case getenv("CI") != "": // enable colors in e.g GitHub Actions
		return true
	case getenv("TERM") == "dumb":
		return false
	default:
		return isatty.IsTerminal(fd) || isatty.IsCygwinTerminal(fd)
	}
}
