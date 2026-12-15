package clilog

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShouldColor(t *testing.T) {
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = reader.Close()
		_ = writer.Close()
	})
	notTerminal := writer.Fd()

	tests := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{name: "not a terminal", env: nil, want: false},
		{name: "NO_COLOR", env: map[string]string{"NO_COLOR": "1"}, want: false},
		{name: "FORCE_COLOR", env: map[string]string{"FORCE_COLOR": "1"}, want: true},
		{name: "NO_COLOR wins over FORCE_COLOR", env: map[string]string{"NO_COLOR": "1", "FORCE_COLOR": "1"}, want: false},
		{name: "FORCE_COLOR wins over TERM=dumb", env: map[string]string{"FORCE_COLOR": "1", "TERM": "dumb"}, want: true},
		{name: "CI=1", env: map[string]string{"CI": "1"}, want: true},
		{name: "NO_COLOR wins over CI", env: map[string]string{"CI": "1", "NO_COLOR": "1"}, want: false},
		{name: "TERM=dumb", env: map[string]string{"TERM": "dumb"}, want: false},
		{name: "empty values are ignored", env: map[string]string{"NO_COLOR": "", "FORCE_COLOR": ""}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			getenv := func(key string) string { return tt.env[key] }
			assert.Equal(t, tt.want, ShouldColor(getenv, notTerminal))
		})
	}
}
