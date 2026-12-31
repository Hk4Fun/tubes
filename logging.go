package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"strings"

	"github.com/guildencrantz/tubes/internal/oslog"
)

// parseLevel maps a log level string to a slog.Level. It accepts slog's
// canonical levels plus the legacy logrus names (warning, fatal, panic) so
// existing configs don't fail to parse at startup.
func parseLevel(s string) (slog.Level, error) {
	switch strings.ToLower(s) {
	case "trace", "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error", "fatal", "panic":
		// logrus had fatal/panic above error; slog has nothing higher, so
		// these map to error. The fatal()/panicLog() helpers still log and
		// exit/panic regardless of the threshold.
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("unknown log level %q", s)
	}
}

// newLogger builds a *slog.Logger writing to w at the given level and format
// ("json" selects JSON output; anything else selects text).
func newLogger(w io.Writer, level, format string) (*slog.Logger, error) {
	lvl, err := parseLevel(level)
	if err != nil {
		return nil, err
	}
	opts := &slog.HandlerOptions{Level: lvl}
	var h slog.Handler
	if strings.EqualFold(format, "json") {
		h = slog.NewJSONHandler(w, opts)
	} else {
		h = slog.NewTextHandler(w, opts)
	}
	return slog.New(h), nil
}

// withUnifiedLog returns a logger that writes to l and, where available, to the
// macOS unified log at the same level. Elsewhere it returns l.
//
// Messages are public in the unified log, attributes are private: keep messages
// fixed and put anything dynamic in attributes.
func withUnifiedLog(l *slog.Logger, level string) (*slog.Logger, error) {
	lvl, err := parseLevel(level)
	if err != nil {
		return nil, err
	}
	h, ok := oslog.New(lvl)
	if !ok {
		return l, nil
	}
	return slog.New(fanoutHandler{l.Handler(), h}), nil
}

// stdlogWriter is an output for the stdlib log package. It logs each line as an
// attribute of a fixed message, where slog's own bridge would use the line as
// the message and so make it public in the unified log.
type stdlogWriter struct {
	logger *slog.Logger
	level  slog.Level
	msg    string
}

func (w stdlogWriter) Write(p []byte) (int, error) {
	w.logger.Log(context.Background(), w.level, w.msg, "detail", strings.TrimSpace(string(p)))
	return len(p), nil
}

// httpErrorLog returns a logger for http.Server.ErrorLog.
func httpErrorLog() *log.Logger {
	return log.New(stdlogWriter{componentLogger(oslog.CategoryHTTPProxy), slog.LevelError, "http server error"}, "", 0)
}

// componentLogger returns the default logger tagged with a component, which
// also sets the unified log category.
func componentLogger(category string) *slog.Logger {
	return slog.Default().With(oslog.ComponentKey, category)
}

// fatal logs at Error level and exits, mirroring logrus's Fatal.
func fatal(l *slog.Logger, msg string, args ...any) {
	l.Error(msg, args...)
	os.Exit(1)
}

// panicLog logs at Error level and panics, mirroring logrus's Panic.
func panicLog(l *slog.Logger, msg string, args ...any) {
	l.Error(msg, args...)
	panic(msg)
}
