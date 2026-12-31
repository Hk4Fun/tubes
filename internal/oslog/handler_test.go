package oslog

import (
	"log/slog"
	"testing"
)

func TestTypeForLevel(t *testing.T) {
	for _, tc := range []struct {
		level slog.Level
		want  logType
	}{
		{slog.LevelDebug - 4, typeDebug},
		{slog.LevelDebug, typeDebug},
		{slog.LevelInfo, typeDefault},
		{slog.LevelWarn, typeDefault},
		{slog.LevelError, typeError},
		{slog.LevelError + 4, typeError},
	} {
		if got := typeForLevel(tc.level); got != tc.want {
			t.Errorf("typeForLevel(%v) = %#x, want %#x", tc.level, got, tc.want)
		}
	}
}

type entry struct {
	category   string
	typ        logType
	msg, attrs string
}

func newTestLogger(level slog.Level) (*slog.Logger, *[]entry) {
	var got []entry
	h := newHandler(level, func(category string, typ logType, msg, attrs string) {
		got = append(got, entry{category, typ, msg, attrs})
	})
	return slog.New(h), &got
}

func TestHandler(t *testing.T) {
	for _, tc := range []struct {
		name string
		log  func(*slog.Logger)
		want entry
	}{
		{
			"no attributes",
			func(l *slog.Logger) { l.Info("hello") },
			entry{CategoryConfig, typeDefault, "hello", ""},
		},
		{
			"attributes stay out of the public message",
			func(l *slog.Logger) { l.With("host", "db.example.com").Error("dial failed", "error", "no route") },
			entry{CategoryConfig, typeError, "dial failed", `host=db.example.com error="no route"`},
		},
		{
			"component selects the category",
			func(l *slog.Logger) { l.With(ComponentKey, CategoryTunnel, "Port", 22).Warn("Closing") },
			entry{CategoryTunnel, typeDefault, "Closing", "Port=22"},
		},
		{
			"unknown component stays private",
			func(l *slog.Logger) { l.With(ComponentKey, "secret.host").Info("hello") },
			entry{CategoryConfig, typeDefault, "hello", "component=secret.host"},
		},
		{
			"grouped component is an ordinary attribute",
			func(l *slog.Logger) { l.WithGroup("g").With(ComponentKey, CategorySSH).Info("hello", "a", 1) },
			entry{CategoryConfig, typeDefault, "hello", "g.component=ssh g.a=1"},
		},
		{
			"attributes named like built-in fields survive",
			func(l *slog.Logger) { l.Info("hello", "msg", "m", "level", "l") },
			entry{CategoryConfig, typeDefault, "hello", "msg=m level=l"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l, got := newTestLogger(slog.LevelInfo)
			tc.log(l)
			if len(*got) != 1 || (*got)[0] != tc.want {
				t.Errorf("got %+v, want [%+v]", *got, tc.want)
			}
		})
	}
}

func TestHandlerRespectsLevel(t *testing.T) {
	l, got := newTestLogger(slog.LevelWarn)
	l.Info("dropped")
	l.Warn("kept")
	if len(*got) != 1 || (*got)[0].msg != "kept" {
		t.Errorf("got %+v, want only %q", *got, "kept")
	}
}

func TestDerivedHandlersDoNotAffectParent(t *testing.T) {
	l, got := newTestLogger(slog.LevelInfo)
	l.With(ComponentKey, CategorySSH, "a", 1).WithGroup("g").Info("child", "b", 2)
	l.Info("parent", "c", 3)

	want := []entry{
		{CategorySSH, typeDefault, "child", "a=1 g.b=2"},
		{CategoryConfig, typeDefault, "parent", "c=3"},
	}
	if len(*got) != 2 || (*got)[0] != want[0] || (*got)[1] != want[1] {
		t.Errorf("got %+v, want %+v", *got, want)
	}
}
