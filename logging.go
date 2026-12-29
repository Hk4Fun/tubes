package main

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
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
