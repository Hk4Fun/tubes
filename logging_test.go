package main

import (
	"bytes"
	"context"
	"errors"
	"log"
	"log/slog"
	"strings"
	"testing"
)

func textHandler(buf *bytes.Buffer, l slog.Level) slog.Handler {
	return slog.NewTextHandler(buf, &slog.HandlerOptions{Level: l})
}

// failingHandler accepts everything and always errors.
type failingHandler struct{ err error }

func (h failingHandler) Enabled(context.Context, slog.Level) bool  { return true }
func (h failingHandler) Handle(context.Context, slog.Record) error { return h.err }
func (h failingHandler) WithAttrs([]slog.Attr) slog.Handler        { return h }
func (h failingHandler) WithGroup(string) slog.Handler             { return h }

func TestFanoutChecksEachChildsLevel(t *testing.T) {
	var debug, warn bytes.Buffer
	f := fanoutHandler{textHandler(&debug, slog.LevelDebug), textHandler(&warn, slog.LevelWarn)}

	if !f.Enabled(context.Background(), slog.LevelDebug) {
		t.Error("Enabled(Debug) = false, want true: one child accepts it")
	}
	if f.Enabled(context.Background(), slog.LevelDebug-1) {
		t.Error("Enabled(below Debug) = true, want false: no child accepts it")
	}

	slog.New(f).Info("hello")
	if !strings.Contains(debug.String(), "msg=hello") {
		t.Errorf("debug child got %q, want the record", debug.String())
	}
	if warn.Len() != 0 {
		t.Errorf("warn child got %q, want nothing", warn.String())
	}
}

func TestFanoutContinuesPastFailuresAndJoinsErrors(t *testing.T) {
	err1, err2 := errors.New("one"), errors.New("two")
	var buf bytes.Buffer
	f := fanoutHandler{failingHandler{err1}, textHandler(&buf, slog.LevelInfo), failingHandler{err2}}

	var r slog.Record
	r.Message = "hello"
	err := f.Handle(context.Background(), r)
	if !errors.Is(err, err1) || !errors.Is(err, err2) {
		t.Errorf("Handle() = %v, want both child errors", err)
	}
	if !strings.Contains(buf.String(), "msg=hello") {
		t.Errorf("healthy child got %q, want the record", buf.String())
	}
}

func TestFanoutWithAttrsAndGroup(t *testing.T) {
	var a, b bytes.Buffer
	parent := slog.New(fanoutHandler{textHandler(&a, slog.LevelInfo), textHandler(&b, slog.LevelInfo)})
	parent.With("x", 1).WithGroup("g").Info("child", "y", 2)
	for _, buf := range []*bytes.Buffer{&a, &b} {
		if !strings.Contains(buf.String(), "x=1 g.y=2") {
			t.Errorf("child got %q, want x=1 g.y=2", buf.String())
		}
		buf.Reset()
	}

	parent.Info("parent")
	if strings.Contains(a.String(), "x=1") {
		t.Errorf("With changed the parent: %q", a.String())
	}
}

// Messages are public in the unified log, so text from the stdlib log package
// (which can contain addresses) must arrive as an attribute.
func TestStdlogWriterKeepsTextOutOfMessage(t *testing.T) {
	var msg, detail string
	var level slog.Level
	h := recordFunc(func(r slog.Record) {
		msg, level = r.Message, r.Level
		r.Attrs(func(a slog.Attr) bool {
			detail = a.Value.String()
			return true
		})
	})

	w := stdlogWriter{slog.New(h), slog.LevelError, "http server error"}
	log.New(w, "", 0).Printf("panic serving %s", "10.0.0.1:99")

	if msg != "http server error" || level != slog.LevelError {
		t.Errorf("got message %q at %v, want the fixed message at ERROR", msg, level)
	}
	if want := "panic serving 10.0.0.1:99"; detail != want {
		t.Errorf("detail = %q, want %q", detail, want)
	}
}

type recordFunc func(slog.Record)

func (f recordFunc) Enabled(context.Context, slog.Level) bool { return true }
func (f recordFunc) Handle(_ context.Context, r slog.Record) error {
	f(r)
	return nil
}
func (f recordFunc) WithAttrs([]slog.Attr) slog.Handler { return f }
func (f recordFunc) WithGroup(string) slog.Handler      { return f }
