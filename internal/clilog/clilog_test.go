package clilog

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/losisin/helm-values-schema-json/v3/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type WriterFunc func(p []byte) (n int, err error)

func (w WriterFunc) Write(p []byte) (n int, err error) { return w(p) }

type MockWriter struct {
	Writes []string
}

func (w *MockWriter) Write(p []byte) (n int, err error) {
	w.Writes = append(w.Writes, string(p))
	return len(p), nil
}

var (
	now            = time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	errWriterError = errors.New("test write error")
	errWriter      = WriterFunc(func(p []byte) (n int, err error) { return 0, errWriterError })
)

func TestContextHelpers(t *testing.T) {
	logger1 := FromContext(context.Background())
	logger2 := FromContext(context.Background())
	require.NotSame(t, logger1, logger2)
	require.IsType(t, &Handler{}, logger1.Handler())
	require.Nil(t, logger1.Handler().(*Handler).section)
	require.IsType(t, &Handler{}, logger2.Handler())
	require.Nil(t, logger2.Handler().(*Handler).section)

	ctx := WithContext(context.Background(), logger1)
	got := FromContext(ctx)
	require.Same(t, logger1, got)
	require.IsType(t, &Handler{}, got.Handler())
	require.Nil(t, got.Handler().(*Handler).section)
}

func TestSectionContextHelpers(t *testing.T) {
	t.Run("brand new with section", func(t *testing.T) {
		logger := slog.New(NewHandler(errWriter, nil))
		got, flush := NewSection(logger, "foobar")
		require.IsType(t, &Handler{}, got.Handler())
		require.NotNil(t, got.Handler().(*Handler).section)
		got.Info("hello")
		require.ErrorIs(t, flush(), errWriterError)
	})

	t.Run("add attr to other handler", func(t *testing.T) {
		logger := slog.New(slog.NewTextHandler(errWriter, nil))
		got, flush := NewSection(logger, "foobar")
		require.IsType(t, &slog.TextHandler{}, got.Handler())
		require.NoError(t, flush())
	})

	t.Run("with section context", func(t *testing.T) {
		logger := slog.New(NewHandler(errWriter, nil))
		ctx := WithContext(context.Background(), logger)
		gotCtx, flush := WithSectionContext(ctx, "foobar")
		got := FromContext(gotCtx)
		require.IsType(t, &Handler{}, got.Handler())
		require.NotNil(t, got.Handler().(*Handler).section)
		got.Info("hello")
		require.ErrorIs(t, flush(), errWriterError)
	})
}

func TestHandler_Enabled(t *testing.T) {
	tests := []struct {
		name  string
		opt   slog.Level
		level slog.Level
		want  bool
	}{
		{name: "same enabled", opt: slog.LevelInfo, level: slog.LevelInfo, want: true},
		{name: "higher", opt: slog.LevelInfo, level: slog.LevelWarn, want: true},
		{name: "too low", opt: slog.LevelWarn, level: slog.LevelInfo, want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := NewHandler(nil, &HandlerOptions{Level: test.opt})
			require.Equal(t, test.want, handler.Enabled(t.Context(), test.level))
		})
	}
}

func TestHandler_Section(t *testing.T) {
	t.Run("section from handler", func(t *testing.T) {
		handler := NewHandler(errWriter, nil)
		got, flush := handler.Section("foobar")
		require.NotSame(t, handler, got)
		require.NotNil(t, got.section)
		slog.New(got).Info("hello")
		require.ErrorIs(t, flush(), errWriterError)
	})

	t.Run("nested section", func(t *testing.T) {
		handler := NewHandler(errWriter, nil)
		parentSection, flush := handler.Section("foobar")
		require.NotSame(t, handler, parentSection)
		require.NotNil(t, parentSection.section)

		childSection, childFlush := parentSection.Section("child")
		require.Same(t, parentSection, childSection)
		require.NotNil(t, parentSection.section)

		slog.New(childSection).Info("hello")
		require.ErrorIs(t, flush(), errWriterError)
		require.NoError(t, childFlush())
	})
}

func TestHandler_Handle(t *testing.T) {
	t.Run("write immediately to writer", func(t *testing.T) {
		var buf bytes.Buffer
		handler := NewHandler(&buf, nil)
		err := handler.Handle(t.Context(), slog.NewRecord(now, slog.LevelInfo, "foobar", 0))
		require.NoError(t, err)

		assert.NotZero(t, buf.String())
		want := " ✓ foobar\n"
		testutil.Equal(t, want, buf.String())
	})

	t.Run("write to section", func(t *testing.T) {
		var buf bytes.Buffer
		handler := NewHandler(&buf, nil)
		handler.section = &section{}
		err := handler.Handle(t.Context(), slog.NewRecord(now, slog.LevelInfo, "foobar", 0))
		require.NoError(t, err)

		assert.Zero(t, buf.String())
		assert.Len(t, handler.section.records, 1)
	})
}

func TestHandler_WithAttrs(t *testing.T) {
	handler := NewHandler(errWriter, nil)
	got := handler.WithAttrs([]slog.Attr{slog.Bool("foo", true), slog.String("hello", "world")})
	require.NotNil(t, got)
	require.IsType(t, &Handler{}, got)
	require.NotSame(t, got.(*Handler), handler)
	require.NotEqual(t, len(handler.attrs), len(got.(*Handler).attrs))
}

func TestHandler_WithGroup(t *testing.T) {
	handler := NewHandler(errWriter, nil)
	require.Panics(t, func() {
		handler.WithGroup("foo")
	})
}

func TestHandler_noSectionWritesImmediately(t *testing.T) {
	var mockWriter MockWriter
	handler := NewHandler(&mockWriter, &HandlerOptions{Group: false})
	logger := slog.New(handler)

	logger.Info("hello")
	logger.Info("world")
	logger.Info("foo")

	want := []string{
		" ✓ hello\n",
		" ✓ world\n",
		" ✓ foo\n",
	}
	testutil.Equal(t, want, mockWriter.Writes)
}

func TestHandler_sectionWritesOnce(t *testing.T) {
	mockWriter := MockWriter{}
	handler, flush := NewHandler(&mockWriter, &HandlerOptions{Group: false}).Section("mySection")
	logger := slog.New(handler)

	logger.Info("hello")
	logger.Info("world")
	logger.Info("foo")

	require.NoError(t, flush())

	want := []string{
		// only 1 write containing the 3 logs
		" ✓ mySection  hello\n ✓ mySection  world\n ✓ mySection  foo\n",
	}
	testutil.Equal(t, want, mockWriter.Writes)
}

func TestHandler_sectionGrouping(t *testing.T) {
	mockWriter := MockWriter{}
	handler, flush := NewHandler(&mockWriter, &HandlerOptions{Group: true}).Section("mySection")
	logger := slog.New(handler)

	logger.Info("hello")
	logger.Info("world")
	logger.Info("foo")

	require.NoError(t, flush())

	want := []string{
		// only 1 write containing the 3 logs,
		// and only mention section title in header
		" ● mySection\n   ✓ hello\n   ✓ world\n   ✓ foo\n",
	}
	testutil.Equal(t, want, mockWriter.Writes)
}

func TestIsEmptyAttr(t *testing.T) {
	tests := []struct {
		name string
		attr slog.Attr
		want bool
	}{
		{name: "zero attr", attr: slog.Attr{}, want: true},
		{name: "any nil", attr: slog.Any("", nil), want: true},
		{name: "zero int", attr: slog.Int("", 0), want: false},
		{name: "empty string", attr: slog.String("", ""), want: false},
		{name: "typed nil pointer", attr: slog.Any("", (*int)(nil)), want: false},
		{name: "uncomparable slice", attr: slog.Any("", []int{1}), want: false},
		{name: "with key", attr: slog.Any("foo", nil), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, isEmptyAttr(tt.attr))
		})
	}
}

func TestIsEmptyGroup(t *testing.T) {
	tests := []struct {
		name string
		attr slog.Attr
		want bool
	}{
		{name: "empty group", attr: slog.Group(""), want: true},
		{name: "empty group with key", attr: slog.Group("foo"), want: true},
		{name: "non-empty group", attr: slog.Group("foo", "bar", 1), want: false},
		{name: "not a group", attr: slog.String("foo", ""), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, isEmptyGroup(tt.attr))
		})
	}
}

func TestReplaceAttrFunc_replace(t *testing.T) {
	toEmptyGroup := ReplaceAttrFunc(func(a slog.Attr) slog.Attr { return slog.Group("foo") })
	tests := []struct {
		name   string
		f      ReplaceAttrFunc
		attr   slog.Attr
		wantOK bool
	}{
		{name: "nil func keeps attr", attr: slog.String("foo", "bar"), wantOK: true},
		{name: "nil func skips empty attr", attr: slog.Attr{}, wantOK: false},
		{name: "nil func skips empty group", attr: slog.Group("foo"), wantOK: false},
		{name: "func returns empty group", f: toEmptyGroup, attr: slog.String("foo", "bar"), wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, ok := tt.f.replace(tt.attr)
			assert.Equal(t, tt.wantOK, ok)
		})
	}
}

func TestReplaceAttrFunc_RecordAttrs(t *testing.T) {
	record := slog.NewRecord(now, slog.LevelInfo, "msg", 0)
	record.AddAttrs(slog.String("a", "1"), slog.Attr{}, slog.String("b", "2"), slog.String("c", "3"))

	var keys []string
	for a := range ReplaceAttrFunc(nil).RecordAttrs(record) {
		keys = append(keys, a.Key)
		if a.Key == "b" {
			break
		}
	}
	assert.Equal(t, []string{"a", "b"}, keys)
}

func TestReplaceAttrFunc_Attrs(t *testing.T) {
	attrs := []slog.Attr{slog.String("a", "1"), slog.Group("empty"), slog.String("b", "2"), slog.String("c", "3")}

	var keys []string
	for a := range ReplaceAttrFunc(nil).Attrs(attrs) {
		keys = append(keys, a.Key)
		if a.Key == "b" {
			break
		}
	}
	assert.Equal(t, []string{"a", "b"}, keys)
}

func TestHandler_SetLevel(t *testing.T) {
	handler := NewHandler(errWriter, &HandlerOptions{Level: slog.LevelInfo})
	require.Equal(t, slog.LevelInfo, handler.Level())
	handler.SetLevel(slog.LevelDebug)
	assert.True(t, handler.Enabled(t.Context(), slog.LevelDebug))
	assert.Equal(t, slog.LevelDebug, handler.Level())
}

func TestHandler_SetGroup(t *testing.T) {
	handler := NewHandler(errWriter, &HandlerOptions{Group: false})
	require.False(t, handler.Group())
	handler.SetGroup(true)
	assert.True(t, handler.opts.Group)
	assert.True(t, handler.Group())
}

func TestHandler_SetColor(t *testing.T) {
	var buf bytes.Buffer
	handler := NewHandler(&buf, &HandlerOptions{Color: false})
	require.False(t, handler.Color())
	handler.SetColor(true)
	assert.True(t, handler.Color())

	slog.New(handler).Info("", "x", Styled("hi", Accent))
	assert.Equal(t, " \x1b[32m✓\x1b[39m \x1b[2mx=\x1b[22m\x1b[36mhi\x1b[39m\n", buf.String())
}

func TestHandler_SetHyperlinks(t *testing.T) {
	handler := NewHandler(nil, &HandlerOptions{Hyperlinks: false})
	require.False(t, handler.Hyperlinks())
	handler.SetHyperlinks(true)
	assert.True(t, handler.Hyperlinks())
}

func TestHandler_AccentsSectionTitle(t *testing.T) {
	tests := []struct {
		name  string
		group bool
		want  string
	}{
		{name: "grouped", group: true, want: "\x1b[32m ● \x1b[39m\x1b[36ma\x1b[39m\n   \x1b[32m✓\x1b[39m one\n"},
		{name: "flat", want: " \x1b[32m✓\x1b[39m \x1b[36ma\x1b[39m  one\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			section, flush := NewSection(slog.New(NewHandler(&buf, &HandlerOptions{Color: true, Group: tt.group})), "a")
			section.Info("one")
			require.NoError(t, flush())
			testutil.Equal(t, tt.want, buf.String())
		})
	}
}

func TestHandler_blankLineBetweenKinds(t *testing.T) {
	var mockWriter MockWriter
	handler := NewHandler(&mockWriter, nil)
	logger := slog.New(handler)

	section1, flush1 := NewSection(logger, "a")
	section1.Info("one")
	require.NoError(t, flush1())

	section2, flush2 := NewSection(logger, "b")
	section2.Info("two")
	require.NoError(t, flush2())

	logger.Info("summary")
	logger.Info("more")

	want := []string{
		" ✓ a  one\n",
		" ✓ b  two\n",
		"\n",
		" ✓ summary\n",
		" ✓ more\n",
	}
	testutil.Equal(t, want, mockWriter.Writes)
}

func TestHandler_emptySectionWritesNothing(t *testing.T) {
	_, flush := NewHandler(errWriter, nil).Section("empty")
	require.NoError(t, flush())
}
