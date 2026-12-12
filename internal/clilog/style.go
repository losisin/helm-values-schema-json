package clilog

import (
	"encoding"
	"fmt"
	"log/slog"
	"net/url"
	"time"
	"unicode/utf8"

	"github.com/losisin/helm-values-schema-json/v3/internal/yamlutil"
)

type Style uint16

const (
	Plain    Style = (1 << iota) >> 0
	Muted          // faint
	Emphasis       // bold
	Accent         // cyan
	Success        // green
	Warning        // yellow
	Danger         // red+bold

	DiffAdd    // green
	DiffRemove // red
)

func (s Style) Colorize(str string) string {
	switch s {
	case Muted:
		return fmt.Sprintf("\x1b[2m%s\x1b[22m", str)
	case Emphasis:
		return fmt.Sprintf("\x1b[1m%s\x1b[22m", str)
	case Accent:
		return fmt.Sprintf("\x1b[36m%s\x1b[39m", str)
	case Success, DiffAdd:
		return fmt.Sprintf("\x1b[32m%s\x1b[39m", str)
	case Warning:
		return fmt.Sprintf("\x1b[33m%s\x1b[39m", str)
	case Danger:
		return fmt.Sprintf("\x1b[31;1m%s\x1b[0m", str)
	case DiffRemove:
		return fmt.Sprintf("\x1b[31m%s\x1b[39m", str)
	default:
		return str
	}
}

type styledValue struct {
	text  string
	style Style
	link  string // hyperlink target, see [styledValue.Link]
}

func (s styledValue) colorized(color bool) formattedAttribute {
	attr := formattedAttribute{colored: s.text, width: utf8.RuneCountInString(s.text), value: s}
	if color {
		attr.colored = s.style.Colorize(s.text)
	}
	if s.link != "" {
		attr.colored = "\x1b]8;;" + s.link + "\x1b\\" + attr.colored + "\x1b]8;;\x1b\\"
	}
	return attr
}

func Styled(value string, style Style) styledValue {
	return styledValue{
		text:  value,
		style: style,
	}
}

func Unstyled(value string) styledValue {
	return styledValue{
		text:  value,
		style: Plain,
	}
}

func formatRecord(record slog.Record, extraAttrs []formattedAttribute, opts *HandlerOptions) formattedRecord {
	attrs := make([]formattedAttribute, 0, 1+len(extraAttrs)+record.NumAttrs())
	if record.Message != "" {
		attrs = append(attrs, Unstyled(record.Message).colorized(opts.Color))
	}
	attrs = append(attrs, extraAttrs...)

	for a := range opts.ReplaceAttr.RecordAttrs(record) {
		attrs = append(attrs, formatAttr(a, opts))
	}

	return formattedRecord{
		icon:  formatLevel(record.Level).colorized(opts.Color),
		level: record.Level,
		attrs: attrs,
	}
}

func formatAttr(attr slog.Attr, opts *HandlerOptions) formattedAttribute {
	value := formatAttrValue(attr.Value)
	if !opts.Hyperlinks {
		value.link = ""
	}
	return formatKeyValue(attr.Key, value, opts.Color)
}

func formatKeyValue(key string, value styledValue, color bool) formattedAttribute {
	attr := value.colorized(color)
	if key != "" {
		coloredKey := Styled(key+"=", Muted).colorized(color)
		attr.colored = coloredKey.colored + attr.colored
		attr.width += coloredKey.width
		attr.key = key
	}
	return attr
}

func formatAttrValue(val slog.Value) styledValue {
	switch val.Kind() {
	case
		slog.KindBool,
		slog.KindFloat64,
		slog.KindInt64,
		slog.KindString,
		slog.KindUint64:
		return Unstyled(val.String())
	case slog.KindDuration:
		dur := val.Duration().Truncate(time.Millisecond)
		if dur > time.Minute {
			dur = dur.Truncate(time.Second)
		}
		if dur > time.Hour {
			dur = dur.Truncate(time.Minute)
		}
		return Styled(dur.String(), Muted)
	case slog.KindTime:
		return Styled(val.Time().Truncate(time.Second).Format(time.Stamp), Muted)
	default:
		value := val.Any()
		switch value := value.(type) {
		case styledValue:
			return value
		case *url.URL:
			return Styled(value.Redacted(), Muted).Link(value.Redacted())
		case error:
			return Styled(value.Error(), Warning)
		case fmt.Stringer:
			return Unstyled(value.String())
		case encoding.TextMarshaler:
			if b, err := value.MarshalText(); err == nil {
				return Unstyled(string(b))
			}
		}
		if b, err := yamlutil.MarshalFlow(value); err == nil {
			return Unstyled(string(b))
		}
		return Unstyled(fmt.Sprint(value))
	}
}

type formattedRecord struct {
	icon    formattedAttribute // level icon
	level   slog.Level
	attrs   []formattedAttribute
	aligned bool // opted in to column alignment via [Align]
}

type formattedAttribute struct {
	colored string // text with ANSI coloring and hyperlinks
	width   int    // visible width

	// The parts that colored is rendered from,
	// so the attribute can be rendered again when shortened
	key   string
	value styledValue // value.link is only set when rendered as a hyperlink
}

func formatLevel(level slog.Level) styledValue {
	switch {
	case level >= slog.LevelError:
		return Styled("✗", Danger)
	case level >= slog.LevelWarn:
		return Styled("⚠", Warning)
	case level >= slog.LevelInfo:
		return Styled("✓", Success)
	default:
		return Styled("↓", Muted)
	}
}
