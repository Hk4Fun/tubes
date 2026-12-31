//go:build !darwin || !cgo

package oslog

import "log/slog"

// New reports that the unified log is unavailable in this build.
func New(slog.Leveler) (slog.Handler, bool) {
	return nil, false
}
