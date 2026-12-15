package clilog

import (
	"unicode/utf8"

	"golang.org/x/term"
)

// Values are not shortened below this width,
// as too little of them would remain to be recognizable.
const minShortenedWidth = 17

// TerminalWidth picks the default for [HandlerOptions.Width],
// so that long lines are shortened to fit the user's terminal.
func TerminalWidth(fd uintptr) int {
	// Returns 0 on error, e.g when not a terminal
	width, _, _ := term.GetSize(int(fd)) //nolint:gosec // file descriptors fit in an int
	return width
}

func (a formattedAttribute) shortened(maxWidth int, color bool) formattedAttribute {
	if a.value.link == "" || a.width <= maxWidth {
		return a
	}
	keyWidth := a.width - utf8.RuneCountInString(a.value.text)
	value := a.value
	value.text = shortenMiddle(value.text, max(maxWidth-keyWidth, minShortenedWidth))
	return formatKeyValue(a.key, value, color)
}

func shortenMiddle(s string, maxWidth int) string {
	runes := []rune(s)
	if len(runes) <= maxWidth {
		return s
	}
	head := (maxWidth - 1) / 2
	tail := maxWidth - 1 - head
	return string(runes[:head]) + "…" + string(runes[len(runes)-tail:])
}
