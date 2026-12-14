package pkg

import (
	"context"
	"fmt"
	"log/slog"
	"sync/atomic"

	"github.com/losisin/helm-values-schema-json/v3/internal/clilog"
)

// loaderStats counts the schemas loaded while bundling,
// so they can be summarized after generating a schema.
type loaderStats struct {
	loaded  atomic.Int32
	fetched atomic.Int32
}

type loadStatsContextKey struct{}

func contextWithLoadStats(parent context.Context) (context.Context, *loaderStats) {
	stats := &loaderStats{}
	return context.WithValue(parent, loadStatsContextKey{}, stats), stats
}

func loadStatsFromContext(ctx context.Context) *loaderStats {
	stats, _ := ctx.Value(loadStatsContextKey{}).(*loaderStats)
	return stats
}

// record counts a loaded schema. Safe to call on a nil collector.
func (s *loaderStats) record(fetched bool) {
	if s == nil {
		return
	}
	s.loaded.Add(1)
	if fetched {
		s.fetched.Add(1)
	}
}

// attr summarizes the stats for a log record,
// or returns an empty attribute when no schemas were loaded.
func (s *loaderStats) attr() slog.Attr {
	loaded := s.loaded.Load()
	if loaded == 0 {
		return slog.Attr{}
	}
	text := "1 ref"
	if loaded > 1 {
		text = fmt.Sprintf("%d refs", loaded)
	}
	if fetched := s.fetched.Load(); fetched > 0 {
		text += fmt.Sprintf(" (%d fetched)", fetched)
	}
	return slog.Any("refs", clilog.Styled(text, clilog.Muted))
}
