package clilog

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
)

type alignContextKey struct{}

// Align returns a derived context that marks records logged with it
// as aligned. Within a section, all aligned records of the same level
// share column widths, even when other records are logged in between.
//
// The first column is left-aligned, the middle columns are right-aligned,
// and the last column is never padded. Records logged outside a section
// are never padded.
//
// Only use it inline in the log call, as all logs using the returned
// context are aligned, including logs further down the call stack:
//
//	logger.DebugContext(clilog.Align(ctx), "", "source", "cache", "size", size, "url", u)
func Align(ctx context.Context) context.Context {
	return context.WithValue(ctx, alignContextKey{}, struct{}{})
}

func isAligned(ctx context.Context) bool {
	return ctx.Value(alignContextKey{}) != nil
}

// columnWidths returns the max visible width of each column among
// the aligned records, per level. The last column of each record is
// skipped, as it is never padded.
func columnWidths(records []formattedRecord) map[slog.Level][]int {
	widths := map[slog.Level][]int{}
	for _, record := range records {
		if !record.aligned || len(record.attrs) < 2 {
			continue
		}
		levelWidths := widths[record.level]
		for i, attr := range record.attrs[:len(record.attrs)-1] {
			if i == len(levelWidths) {
				levelWidths = append(levelWidths, 0)
			}
			levelWidths[i] = max(levelWidths[i], attr.width)
		}
		widths[record.level] = levelWidths
	}
	return widths
}

// writeColumn writes the attribute padded to the given width.
// The first column is left-aligned, and the others are right-aligned.
// A width smaller than the attribute's width means no padding.
func writeColumn(buf *bytes.Buffer, attr formattedAttribute, index, width int) {
	padding := strings.Repeat(" ", max(0, width-attr.width))
	// these buf.Write* functions never returns error
	if index == 0 {
		_, _ = buf.WriteString(attr.colored)
		_, _ = buf.WriteString(padding)
		return
	}
	_, _ = buf.WriteString(padding)
	_, _ = buf.WriteString(attr.colored)
}
