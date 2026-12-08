package clilog

import (
	"io"
	"sync"
)

func newSyncWriter(w io.Writer) *syncWriter {
	return &syncWriter{w: w}
}

type writeKind byte

const (
	writeKindNone writeKind = iota // nothing written yet
	writeKindLine
	writeKindSection
)

type syncWriter struct {
	mu   sync.Mutex
	w    io.Writer
	last writeKind
}

func (o *syncWriter) writeSection(p []byte) error {
	if len(p) == 0 {
		return nil // fast path, before locking. Can happen with --quiet logging
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.switchKind(writeKindSection)
	_, err := o.w.Write(p)
	return err
}

func (o *syncWriter) writeLine(p []byte) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.switchKind(writeKindLine)
	_, err := o.w.Write(p)
	return err
}

func (o *syncWriter) switchKind(kind writeKind) {
	if o.last != writeKindNone && o.last != kind {
		// ignoring the error, as we track the Write error right after this anyways
		_, _ = o.w.Write([]byte{'\n'})
	}
	o.last = kind
}
