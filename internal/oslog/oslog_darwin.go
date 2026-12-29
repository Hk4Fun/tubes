//go:build darwin && cgo

package oslog

/*
#include <os/log.h>
#include <stdlib.h>

// os_log_with_type is a macro that needs a literal format string, so cgo can't
// call it directly.
static void tubes_os_log(os_log_t log, uint8_t type, const char *msg, const char *attrs) {
	if (attrs[0] == '\0') {
		os_log_with_type(log, (os_log_type_t)type, "%{public}s", msg);
	} else {
		os_log_with_type(log, (os_log_type_t)type, "%{public}s %{private}s", msg, attrs);
	}
}
*/
import "C"

import (
	"log/slog"
	"unsafe"
)

// New returns a handler that writes records at or above level to the unified
// log. The second result is false if the unified log is unavailable.
func New(level slog.Leveler) (slog.Handler, bool) {
	return newHandler(level, emitter()), true
}

// emitter creates one os_log_t per category up front. They live for the life
// of the process, as os_log_create intends.
func emitter() emitFunc {
	logs := map[string]C.os_log_t{}
	for _, c := range []string{CategoryConfig, CategoryTunnel, CategorySSH, CategorySOCKS5, CategoryHTTPProxy} {
		logs[c] = createLog(c)
	}
	return func(category string, typ logType, msg, attrs string) {
		cmsg := C.CString(msg)
		defer C.free(unsafe.Pointer(cmsg))
		cattrs := C.CString(attrs)
		defer C.free(unsafe.Pointer(cattrs))
		C.tubes_os_log(logs[category], C.uint8_t(typ), cmsg, cattrs)
	}
}

func createLog(category string) C.os_log_t {
	csub := C.CString(Subsystem)
	defer C.free(unsafe.Pointer(csub))
	ccat := C.CString(category)
	defer C.free(unsafe.Pointer(ccat))
	return C.os_log_create(csub, ccat)
}
