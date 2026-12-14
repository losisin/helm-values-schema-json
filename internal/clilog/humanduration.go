package clilog

import (
	"strings"
	"time"
)

func HumanDuration(dur time.Duration) string {
	dur = dur.Truncate(time.Millisecond)
	if dur > time.Minute {
		dur = dur.Truncate(time.Second)
	}
	if dur > time.Hour {
		dur = dur.Truncate(time.Minute)
	}
	if dur == 0 {
		return "0ms"
	}
	s := dur.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}
