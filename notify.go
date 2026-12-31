package main

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/guildencrantz/tubes/internal/oslog"
)

// runNotify delivers a macOS notification. A var so tests can stub it.
//
// tubes is not an app bundle (it runs as a bare binary / launchd agent), so
// UNUserNotificationCenter — which requires a bundle identifier — is not an
// option; this goes through osascript instead. The notification is attributed
// to osascript/Script Editor rather than tubes, and the first one may prompt
// for notification permission.
var runNotify = func(title, message string) error {
	script := fmt.Sprintf("display notification %s with title %s",
		appleScriptString(message), appleScriptString(title))
	out, err := exec.Command("osascript", "-e", script).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// notify shows a macOS notification, best-effort: failures are logged, never
// fatal — a missing notification center shouldn't break tunnels.
func notify(title, message string) {
	if err := runNotify(title, message); err != nil {
		componentLogger(oslog.CategoryConfig).Debug("notification failed", "error", err)
	}
}

// appleScriptString quotes s as an AppleScript string literal.
func appleScriptString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	s = strings.ReplaceAll(s, "\r", `\r`)
	return `"` + s + `"`
}
