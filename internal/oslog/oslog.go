// Package oslog provides a slog.Handler that writes to the macOS unified log
// (os_log). On platforms without os_log, or when built without cgo, New
// reports that the handler is unavailable.
//
// Privacy: the record's message is logged as public, so it must be a fixed
// string. Attributes are logged as private and render as <private> in
// Console.app and `log show`.
package oslog

import "log/slog"

// Subsystem identifies tubes in the unified log.
const Subsystem = "cc.guildencrantz.tubes"

// ComponentKey is the attribute that selects a record's unified log category.
// It only takes effect when attached with Logger.With, outside any group, and
// set to one of the Category constants. Anything else is treated as an
// ordinary (private) attribute, because category names are public.
const ComponentKey = "component"

// Unified log categories, one per component.
const (
	CategoryConfig    = "config" // also the default
	CategoryTunnel    = "tunnel"
	CategorySSH       = "ssh"
	CategorySOCKS5    = "socks5"
	CategoryHTTPProxy = "httproxy"
)

func isCategory(s string) bool {
	switch s {
	case CategoryConfig, CategoryTunnel, CategorySSH, CategorySOCKS5, CategoryHTTPProxy:
		return true
	}
	return false
}

// logType mirrors os_log_type_t. The values are fixed by the macOS ABI.
type logType uint8

const (
	typeDefault logType = 0x00
	typeDebug   logType = 0x02
	typeError   logType = 0x10
)

// typeForLevel maps a slog level to an os_log type. Info maps to DEFAULT, not
// OS_LOG_TYPE_INFO, because macOS doesn't persist INFO entries by default and
// Console.app hides them.
func typeForLevel(l slog.Level) logType {
	switch {
	case l >= slog.LevelError:
		return typeError
	case l >= slog.LevelInfo:
		return typeDefault
	default:
		return typeDebug
	}
}
