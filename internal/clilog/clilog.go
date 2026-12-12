package clilog

import (
	"bytes"
	"context"
	"io"
	"iter"
	"log/slog"
	"slices"
	"sync"

	"github.com/mattn/go-colorable"
)

var defaultWriter = colorable.NewColorableStderr()

var DefaultOptions = HandlerOptions{
	Level: slog.LevelInfo,
	Color: false,
	Group: false,
}

type contextKey struct{}

var contextValue = contextKey{}

// WithContext returns a derived context that sets the current logger.
// This logger is later retrieved using [LoggerFromContext].
func WithContext(parent context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(parent, contextValue, logger)
}

// LoggerFromContext tries to find the current logger from the context,
// and if none set then will return a new logger that uses [os.Stderr]
// with default configs.
func FromContext(ctx context.Context) *slog.Logger {
	logger := ctx.Value(contextValue)
	if logger == nil {
		return slog.New(NewHandler(defaultWriter, nil))
	}
	return logger.(*slog.Logger)
}

func WithSectionContext(parent context.Context, title string) (ctx context.Context, flush func() error) {
	logger, flush := NewSection(FromContext(parent), title)
	return WithContext(parent, logger), flush
}

func NewSection(logger *slog.Logger, title string) (section *slog.Logger, flush func() error) {
	handler, ok := logger.Handler().(*Handler)
	if !ok {
		// not our handler, we can't do proper section.
		return logger.With("section", title), func() error { return nil }
	}
	newHandler, flush := handler.Section(title)
	return slog.New(newHandler), flush
}

// NewHandler creates a [Handler] that writes to w,
// using the given options.
// If opts is nil, the default options are used.
func NewHandler(w io.Writer, opts *HandlerOptions) *Handler {
	if opts == nil {
		opts = &DefaultOptions
	}
	return &Handler{out: newSyncWriter(w), opts: *opts}
}

type HandlerOptions struct {
	Level slog.Level
	Color bool
	Group bool

	// Hyperlinks makes values with a [styledValue.Link] clickable.
	Hyperlinks bool

	// Width is the terminal width that lines are shortened to fit within,
	// by shortening a hyperlink in the last column. Zero disables shortening.
	Width int

	// ReplaceAttr is called to rewrite each non-group attribute before it is logged.
	// Similar behavior as [slog.HandlerOptions.ReplaceAttr], but without groups.
	ReplaceAttr ReplaceAttrFunc
}

// Handler is a slog handler that can batch and group sections of logs
// until the section is flushed.
//
// Example:
//
//	● charts/foo
//	  ↓ some debug log
//	  ↓ another debug log
//	  ✓ some info log
//	  ⚠ some warning
//	  ✗ some error
//
// The grouping only happens when enabled. Without it, logs are printed as:
//
//	↓ charts/foo  some debug log
//	↓ charts/foo  another debug log
//	✓ charts/foo  some info log
//	⚠ charts/foo  some warning
//	✗ charts/foo  some error
//
// Records logged with a context from [Align] are padded into columns,
// aligned with the other aligned records of the same level in the section:
//
//	● charts/foo
//	  ↓ cache    21KB    0s  https://example.com/podspec.json
//	  ⚠ some warning
//	  ↓ cache  1318KB  33ms  https://example.com/_definitions.json
type Handler struct {
	out     *syncWriter
	section *section
	opts    HandlerOptions
	attrs   []formattedAttribute
}

var _ slog.Handler = &Handler{}

func (h *Handler) Level() slog.Level         { return h.opts.Level }
func (h *Handler) SetLevel(level slog.Level) { h.opts.Level = level }

func (h *Handler) Group() bool         { return h.opts.Group }
func (h *Handler) SetGroup(group bool) { h.opts.Group = group }

func (h *Handler) Color() bool         { return h.opts.Color }
func (h *Handler) SetColor(color bool) { h.opts.Color = color }

func (h *Handler) Hyperlinks() bool              { return h.opts.Hyperlinks }
func (h *Handler) SetHyperlinks(hyperlinks bool) { h.opts.Hyperlinks = hyperlinks }

func (h *Handler) Section(title string) (handler *Handler, flush func() error) {
	if h.section != nil {
		// nested section: not supported atm, so just reuse parent as-is
		return h, func() error { return nil }
	}
	clone := *h
	clone.section = &section{title: title}
	return &clone, sync.OnceValue(clone.flushSection)
}

// Enabled implements [slog.Handler].
func (h *Handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.opts.Level <= level
}

// Handle implements [slog.Handler].
func (h *Handler) Handle(ctx context.Context, record slog.Record) error {
	formatted := formatRecord(record, h.attrs, &h.opts)
	formatted.aligned = isAligned(ctx)

	if section := h.section; section != nil {
		section.mu.Lock()
		defer section.mu.Unlock()
		// another 'if' just in case the section was flushed in-between last 'if' and the lock
		if h.section != nil {
			section.records = append(section.records, formatted)
			section.maxLevel = max(section.maxLevel, record.Level)
			return nil
		}
	}

	var buf bytes.Buffer
	writeRecord(&buf, formatted, formattedAttribute{}, false, nil, &h.opts)
	_ = buf.WriteByte('\n')
	return h.out.writeLine(buf.Bytes())
}

// WithAttrs implements [slog.Handler].
func (h *Handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	clone := *h
	clone.attrs = slices.Grow(clone.attrs, len(attrs))
	for attr := range h.opts.ReplaceAttr.Attrs(attrs) {
		clone.attrs = append(clone.attrs, formatAttr(attr, &h.opts))
	}
	return &clone
}

// WithGroup implements [slog.Handler].
func (h *Handler) WithGroup(name string) slog.Handler {
	// intentionally leaving this panic here, as we rely on sections instead of groups
	panic("unimplemented")
}

func (h *Handler) flushSection() error {
	section := h.section
	section.mu.Lock()
	defer section.mu.Unlock()
	h.section = nil

	title := Styled(section.title, Accent).colorized(h.opts.Color)
	var buf bytes.Buffer
	if h.opts.Group {
		writeGroupHeader(&buf, title.colored, Styled(" ● ", formatLevel(section.maxLevel).style).colorized(h.opts.Color).colored)
	}

	widths := columnWidths(section.records)
	for _, formatted := range section.records {
		var recordWidths []int
		if formatted.aligned {
			recordWidths = widths[formatted.level]
		}
		writeRecord(&buf, formatted, title, h.opts.Group, recordWidths, &h.opts)
		_ = buf.WriteByte('\n')
	}

	return h.out.writeSection(buf.Bytes())
}

type section struct {
	title    string
	mu       sync.Mutex
	records  []formattedRecord
	maxLevel slog.Level
}

// writeRecord writes the record as a single line, without trailing newline.
// When widths is non-nil, then the columns are padded using [writeColumn],
// except for the last column.
//
// When [HandlerOptions.Width] is non-zero, then a hyperlink in the last column is shortened
// to make the line fit within the terminal.
func writeRecord(buf *bytes.Buffer, record formattedRecord, title formattedAttribute, isGroup bool, widths []int, opts *HandlerOptions) {
	// these buf.Write* functions never returns error
	lineWidth := 0
	if isGroup {
		_, _ = buf.WriteString("  ") // indent
		lineWidth += 2
	}
	_ = buf.WriteByte(' ')
	_, _ = buf.WriteString(record.icon.colored)
	lineWidth += 1 + record.icon.width
	spacing := " "
	if !isGroup && title.width > 0 {
		_, _ = buf.WriteString(spacing)
		_, _ = buf.WriteString(title.colored)
		lineWidth += len(spacing) + title.width
		spacing = "  "
	}
	for i, attr := range record.attrs {
		_, _ = buf.WriteString(spacing)
		lineWidth += len(spacing)
		spacing = "  "
		isLast := i == len(record.attrs)-1
		if i < len(widths) && !isLast {
			writeColumn(buf, attr, i, widths[i])
			lineWidth += max(widths[i], attr.width)
			continue
		}
		if isLast && opts.Width > 0 {
			// minus 1 to leave room for the cursor, to not wrap the line
			attr = attr.shortened(opts.Width-1-lineWidth, opts.Color)
		}
		_, _ = buf.WriteString(attr.colored)
		lineWidth += attr.width
	}
}

func writeGroupHeader(buf *bytes.Buffer, title, dot string) {
	// these functions never return errors
	_, _ = buf.WriteString(dot)
	_, _ = buf.WriteString(title)
	_ = buf.WriteByte('\n')
}

type ReplaceAttrFunc func(a slog.Attr) slog.Attr

func (f ReplaceAttrFunc) RecordAttrs(record slog.Record) iter.Seq[slog.Attr] {
	return func(yield func(slog.Attr) bool) {
		record.Attrs(func(a slog.Attr) bool {
			a, ok := f.replace(a)
			if !ok {
				return true // "continue"
			}
			return yield(a)
		})
	}
}

func (f ReplaceAttrFunc) Attrs(attrs []slog.Attr) iter.Seq[slog.Attr] {
	return func(yield func(slog.Attr) bool) {
		for _, a := range attrs {
			a, ok := f.replace(a)
			if !ok {
				continue
			}
			if !yield(a) {
				break
			}
		}
	}
}

func (f ReplaceAttrFunc) replace(a slog.Attr) (slog.Attr, bool) {
	if f != nil {
		a = f(a)
		// The ReplaceAttr function may return an unresolved Attr.
		a.Value = a.Value.Resolve()
	}
	if isEmptyAttr(a) || isEmptyGroup(a) {
		return a, false
	}
	return a, true
}

// isEmptyAttr is a copy of the unexported [slog.Attr.isEmpty] method.
func isEmptyAttr(a slog.Attr) bool {
	return a.Key == "" && a.Value.Kind() == slog.KindAny && a.Value.Any() == nil
}

func isEmptyGroup(a slog.Attr) bool {
	return a.Value.Kind() == slog.KindGroup && len(a.Value.Group()) == 0
}
