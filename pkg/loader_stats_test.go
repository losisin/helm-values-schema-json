package pkg

import (
	"log/slog"
	"testing"

	"github.com/losisin/helm-values-schema-json/v3/internal/clilog"
	"github.com/stretchr/testify/assert"
)

func TestLoadStatsFromContext(t *testing.T) {
	assert.Nil(t, loadStatsFromContext(t.Context()), "without stats")

	ctx, stats := contextWithLoadStats(t.Context())
	assert.Same(t, stats, loadStatsFromContext(ctx), "with stats")
}

func TestLoadStats_RecordNil(t *testing.T) {
	var stats *loaderStats
	stats.record(true) // must not panic
}

func TestLoadStats_Attr(t *testing.T) {
	tests := []struct {
		name    string
		loaded  int
		fetched int
		want    slog.Attr
	}{
		{name: "none", want: slog.Attr{}},
		{name: "single", loaded: 1, want: slog.Any("refs", clilog.Styled("1 ref", clilog.Muted))},
		{name: "single fetched", fetched: 1, want: slog.Any("refs", clilog.Styled("1 ref (1 fetched)", clilog.Muted))},
		{name: "multiple", loaded: 3, want: slog.Any("refs", clilog.Styled("3 refs", clilog.Muted))},
		{name: "multiple fetched", loaded: 2, fetched: 1, want: slog.Any("refs", clilog.Styled("3 refs (1 fetched)", clilog.Muted))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stats loaderStats
			for range tt.loaded {
				stats.record(false)
			}
			for range tt.fetched {
				stats.record(true)
			}
			assert.Equal(t, tt.want, stats.attr())
		})
	}
}
