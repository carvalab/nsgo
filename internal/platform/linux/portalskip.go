//go:build linux && !android

package linux

import (
	"os"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
)

// portalDesktop is the desktop portal's bus name.
const portalDesktop = "org.freedesktop.portal.Desktop"

// The bindings portalOwned calls, bound by bindPortalSkip alone so the check
// needs no other part of the backend to have started.
var (
	psBusGetSync  func(busType int32, cancellable uintptr, err *uintptr) uintptr
	psCallSync    func(conn uintptr, name, path, iface, method *byte, params, replyType uintptr, flags uint32, timeout int32, cancellable uintptr, err *uintptr) uintptr
	psNewString   func(s *byte) uintptr
	psNewTuple    func(children *uintptr, n uintptr) uintptr
	psTakeRef     func(v uintptr) uintptr
	psUnref       func(v uintptr)
	psNChildren   func(v uintptr) uintptr
	psGetChild    func(v uintptr, i uintptr) uintptr
	psGetBool     func(v uintptr) int32
	psErrorFree   func(err uintptr)
	psBusOnce     sync.Once
	psBus         uintptr
	psDisableOnce sync.Once
	psDisable     func() uintptr
)

// bindPortalSkip binds the calls that skipIdlePortal makes, and GTK's
// gtk_disable_portals (GTK 4.18's) where the library has it.
func bindPortalSkip() {
	psDisableOnce.Do(func() {
		_ = tryBindSyscall(&psDisable, gtkLib, "gtk_disable_portals")
	})
	if psBusGetSync != nil {
		return
	}
	purego.RegisterLibFunc(&psBusGetSync, gioLib, "g_bus_get_sync")
	purego.RegisterLibFunc(&psCallSync, gioLib, "g_dbus_connection_call_sync")
	purego.RegisterLibFunc(&psNewString, glibLib, "g_variant_new_string")
	purego.RegisterLibFunc(&psNewTuple, glibLib, "g_variant_new_tuple")
	purego.RegisterLibFunc(&psTakeRef, glibLib, "g_variant_take_ref")
	purego.RegisterLibFunc(&psUnref, glibLib, "g_variant_unref")
	purego.RegisterLibFunc(&psNChildren, glibLib, "g_variant_n_children")
	purego.RegisterLibFunc(&psGetChild, glibLib, "g_variant_get_child_value")
	purego.RegisterLibFunc(&psGetBool, glibLib, "g_variant_get_boolean")
	purego.RegisterLibFunc(&psErrorFree, glibLib, "g_error_free")
}

// skipIdlePortal keeps GTK off the desktop portal for the run when none runs
// at start, as NSH does (crates/nsh-platform-linux/src/app.rs, skip_idle_portal):
// GTK asks the portal synchronously while it starts, for its settings and the
// application ID it registers with, and where the portal is only activatable
// each ask waits for the bus to start it (about 70 ms of gtk_init in the
// benchmark's session, which has no portal). Turning off single interfaces is
// not enough: the application ID registration asks whichever portal GTK uses
// first.
//
// Where the portal runs, GTK keeps it, its file dialogs and URI opening
// among them; a sandbox always reaches the portal through the sandbox's bus
// and keeps it. GDK_DEBUG decides for GTK when it names the portals.
func skipIdlePortal() {
	if psDisable == nil {
		// Before GTK 4.18 there is nothing to turn off.
		return
	}
	if _, err := os.Stat("/.flatpak-info"); err == nil {
		return
	}
	if strings.Contains(os.Getenv("GDK_DEBUG"), "portals") {
		return
	}
	bus := psSessionBus()
	if bus == 0 || portalOwned(bus, portalDesktop) {
		return
	}
	psDisable()
}

// portalBus is the session bus, 0 without one.
func psSessionBus() uintptr {
	psBusOnce.Do(func() {
		const busSession = 2
		var err uintptr
		psBus = psBusGetSync(busSession, 0, &err)
		if err != 0 {
			psErrorFree(err)
			psBus = 0
		}
	})
	return psBus
}

// portalOwned reports whether the bus has an owner for name, so a call to it
// needs no activation. A bus that cannot say keeps the portal.
func portalOwned(bus uintptr, name string) bool {
	arg := psNewString(cstr(name))
	if arg == 0 {
		return true
	}
	arg = psTakeRef(arg)
	defer psUnref(arg)
	params := psNewTuple(&arg, 1)
	if params == 0 {
		return true
	}
	var err uintptr
	// The call takes params, as g_dbus_connection_call_sync does.
	reply := psCallSync(bus, cstr(globalShortcutName), cstr("/org/freedesktop/DBus"), cstr("org.freedesktop.DBus"),
		cstr("NameHasOwner"), params, 0, 0, 1000, 0, &err)
	if reply == 0 {
		if err != 0 {
			psErrorFree(err)
		}
		return true
	}
	defer psUnref(reply)
	if psNChildren(reply) < 1 {
		return true
	}
	owned := psGetChild(reply, 0)
	if owned == 0 {
		return true
	}
	defer psUnref(owned)
	return psGetBool(owned) != 0
}
