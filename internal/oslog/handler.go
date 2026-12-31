package oslog

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
)

// emitFunc writes one entry to the unified log. msg is public, attrs private.
type emitFunc func(category string, typ logType, msg, attrs string)

// handler splits each record into a public message and a private string of
// key=value attributes. It has no cgo dependency, so it is testable anywhere.
type handler struct {
	level    slog.Leveler
	emit     emitFunc
	category string
	grouped  bool // inside a WithGroup

	// text renders attributes into buf, so groups, quoting and LogValuers
	// behave as they do in the stderr output. Derived handlers share mu and buf.
	text slog.Handler
	mu   *sync.Mutex
	buf  *bytes.Buffer
}

func newHandler(level slog.Leveler, emit emitFunc) *handler {
	buf := &bytes.Buffer{}
	return &handler{
		level:    level,
		emit:     emit,
		category: CategoryConfig,
		text:     slog.NewTextHandler(buf, nil),
		mu:       &sync.Mutex{},
		buf:      buf,
	}
}

func (h *handler) Enabled(_ context.Context, l slog.Level) bool {
	return l >= h.level.Level()
}

func (h *handler) Handle(ctx context.Context, r slog.Record) error {
	attrs, err := h.render(ctx, r)
	if err != nil {
		return err
	}
	h.emit(h.category, typeForLevel(r.Level), r.Message, attrs)
	return nil
}

// emptyRecord is how TextHandler starts a record with no time or message.
const emptyRecord = `level=INFO msg=""`

// render returns the record's attributes as key=value text.
func (h *handler) render(ctx context.Context, r slog.Record) (string, error) {
	// The unified log has its own time, level and message, so render a record
	// where those are blank and strip the resulting constant prefix.
	var blank slog.Record
	r.Attrs(func(a slog.Attr) bool {
		blank.AddAttrs(a)
		return true
	})

	h.mu.Lock()
	defer h.mu.Unlock()
	h.buf.Reset()
	if err := h.text.Handle(ctx, blank); err != nil {
		return "", err
	}
	return strings.TrimSpace(strings.TrimPrefix(h.buf.String(), emptyRecord)), nil
}

func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	h2 := *h
	rest := make([]slog.Attr, 0, len(attrs))
	for _, a := range attrs {
		if !h.grouped && a.Key == ComponentKey && a.Value.Kind() == slog.KindString && isCategory(a.Value.String()) {
			h2.category = a.Value.String()
			continue
		}
		rest = append(rest, a)
	}
	h2.text = h.text.WithAttrs(rest)
	return &h2
}

func (h *handler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	h2 := *h
	h2.grouped = true
	h2.text = h.text.WithGroup(name)
	return &h2
}
