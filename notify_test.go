package main

import (
	"errors"
	"strings"
	"testing"
)

// stubNotify replaces runNotify with a recorder and returns the recorded
// "title|message" calls. Tests run sequentially in this package, so swapping
// the package var is safe.
func stubNotify(t *testing.T) *[]string {
	t.Helper()
	var calls []string
	orig := runNotify
	runNotify = func(title, message string) error {
		calls = append(calls, title+"|"+message)
		return nil
	}
	t.Cleanup(func() { runNotify = orig })
	return &calls
}

func TestAppleScriptString(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{`plain`, `"plain"`},
		{`say "hi"`, `"say \"hi\""`},
		{`back\slash`, `"back\\slash"`},
		{"line\nbreak", `"line\nbreak"`},
		{"cr\rreturn", `"cr\rreturn"`},
	}
	for _, tt := range tests {
		if got := appleScriptString(tt.in); got != tt.want {
			t.Errorf("appleScriptString(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestNotifyFailureIsNotFatal(t *testing.T) {
	orig := runNotify
	runNotify = func(string, string) error { return errors.New("no notification center") }
	t.Cleanup(func() { runNotify = orig })

	notify("title", "message") // must not panic; the error is logged
}

func TestMenuErrorNotifies(t *testing.T) {
	calls := stubNotify(t)

	s := &SSH{Name: "alice@example.com"}
	s.menuError(errors.New("knownhosts: key mismatch"))

	if len(*calls) != 1 {
		t.Fatalf("got %d notifications, want 1: %v", len(*calls), *calls)
	}
	call := (*calls)[0]
	if !strings.HasPrefix(call, "tubes: connection failed|") {
		t.Errorf("title = %q, want connection failed", call)
	}
	if !strings.Contains(call, "alice@example.com") || !strings.Contains(call, "key mismatch") {
		t.Errorf("message = %q, want host and error", call)
	}
}
