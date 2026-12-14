package clilog

import (
	"testing"
	"time"

	"github.com/losisin/helm-values-schema-json/v3/internal/testutil"
)

func TestHumanDuration(t *testing.T) {
	tests := []struct {
		dur  time.Duration
		want string
	}{
		{dur: 0, want: "0ms"},
		{dur: 500 * time.Microsecond, want: "0ms"},
		{dur: 33*time.Millisecond + 400*time.Microsecond, want: "33ms"},
		{dur: time.Second + time.Millisecond + time.Microsecond, want: "1.001s"},
		{dur: 10 * time.Second, want: "10s"},
		{dur: time.Minute, want: "1m"},
		{dur: time.Minute + time.Second + time.Millisecond, want: "1m1s"},
		{dur: 4*time.Minute + 58*time.Second + 500*time.Millisecond, want: "4m58s"},
		{dur: time.Hour, want: "1h"},
		{dur: 2*time.Hour + 10*time.Minute, want: "2h10m"},
		{dur: 2*time.Hour + 10*time.Second, want: "2h"},
		{dur: time.Hour + time.Minute + time.Second + time.Millisecond, want: "1h1m"},
	}
	for _, tt := range tests {
		t.Run(tt.dur.String(), func(t *testing.T) {
			testutil.Equal(t, tt.want, HumanDuration(tt.dur))
		})
	}
}
