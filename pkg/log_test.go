package pkg

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"testing"

	"github.com/losisin/helm-values-schema-json/v3/internal/clilog"
	"github.com/losisin/helm-values-schema-json/v3/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// contextWithLogBuffer returns a context with a [clilog] logger that writes
// deterministic logs to the returned buffer.
func contextWithLogBuffer(t *testing.T) (context.Context, *bytes.Buffer) {
	var buf bytes.Buffer
	logger := slog.New(clilog.NewHandler(&buf, &clilog.HandlerOptions{
		Level:       slog.LevelInfo,
		ReplaceAttr: hideKeysAndDropTook,
	}))
	ctx := ContextWithLogger(t.Context(), t)
	return clilog.WithContext(ctx, logger), &buf
}

// contextWithTestLogger returns a context with loggers that only show
// their logs for failing tests, or when running "go test -v".
func contextWithTestLogger(t *testing.T) context.Context {
	ctx := ContextWithLogger(t.Context(), t)
	return clilog.WithContext(ctx, slog.New(clilog.NewHandler(t.Output(), nil)))
}

func TestWriterLogger(t *testing.T) {
	t.Run("log", func(t *testing.T) {
		var buf bytes.Buffer
		logger := NewLogger(&buf)
		logger.Log("hello", "there")
		testutil.Equal(t, "hello there\n", buf.String())
	})

	t.Run("logf", func(t *testing.T) {
		var buf bytes.Buffer
		logger := NewLogger(&buf)
		logger.Logf("hello %q", "there")
		testutil.Equal(t, "hello \"there\"\n", buf.String())
	})

	t.Run("default logger from empty context", func(t *testing.T) {
		logger := LoggerFromContext(context.Background())
		require.IsType(t, WriterLogger{}, logger)
		assert.Same(t, os.Stderr, logger.(WriterLogger).Output)
	})

	t.Run("logger from context", func(t *testing.T) {
		ctx := ContextWithLogger(context.Background(), NewLogger(nil))
		logger := LoggerFromContext(ctx)
		require.IsType(t, WriterLogger{}, logger)
		assert.Nil(t, logger.(WriterLogger).Output)
	})
}
