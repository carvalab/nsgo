//go:build linux && !android

package linux

import (
	"maps"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Each extension uses a private queue on GTK's Wayland connection, so a registry roundtrip cannot dispatch GTK callbacks inside an environment read. These are the public libwayland wire descriptors, built without C stubs.
type wlInterface struct {
	name                 *byte
	version, methodCount int32
	methods              *wlMessage
	eventCount           int32
	events               *wlMessage
}

type wlMessage struct {
	name, signature *byte
	types           **wlInterface
}

var wlClient struct {
	lib                 uintptr
	getDisplayType      func() uintptr
	getDisplay          func(uintptr) uintptr
	createQueue         func(uintptr) uintptr
	destroyQueue        func(uintptr)
	setQueue            func(uintptr, uintptr)
	roundtrip, dispatch func(uintptr, uintptr) int32
	flush               func(uintptr) int32
	destroy             func(uintptr)
	addListener         func(uintptr, *uintptr, uintptr) int32
	marshal             func(uintptr, uint32, *wlInterface, uint32, uint32, *uintptr) uintptr
	registry            *wlInterface
	pin                 runtime.Pinner
}

var (
	bindWaylandClientOnce sync.Once
	bindWaylandClientVal  bool
)

func bindWaylandClient() bool {
	bindWaylandClientOnce.Do(func() {
		bindWaylandClientVal = func() bool {
			lib, err := purego.Dlopen("libwayland-client.so.0", purego.RTLD_NOW|purego.RTLD_LOCAL)
			if err != nil {
				return false
			}
			wlClient.lib = lib
			for name, fn := range map[string]any{
				"gdk_wayland_display_get_type":       &wlClient.getDisplayType,
				"gdk_wayland_display_get_wl_display": &wlClient.getDisplay,
			} {
				symbol, err := purego.Dlsym(gtkLib, name)
				if err != nil {
					return false
				}
				purego.RegisterFunc(fn, symbol)
			}
			for name, fn := range map[string]any{
				"wl_display_create_queue":           &wlClient.createQueue,
				"wl_event_queue_destroy":            &wlClient.destroyQueue,
				"wl_proxy_set_queue":                &wlClient.setQueue,
				"wl_display_roundtrip_queue":        &wlClient.roundtrip,
				"wl_display_dispatch_queue_pending": &wlClient.dispatch,
				"wl_display_flush":                  &wlClient.flush,
				"wl_proxy_destroy":                  &wlClient.destroy,
				"wl_proxy_add_listener":             &wlClient.addListener,
				"wl_proxy_marshal_array_flags":      &wlClient.marshal,
			} {
				symbol, err := purego.Dlsym(lib, name)
				if err != nil {
					return false
				}
				purego.RegisterFunc(fn, symbol)
			}
			address, err := purego.Dlsym(lib, "wl_registry_interface")
			if err != nil {
				return false
			}
			wlClient.registry = (*wlInterface)(cPointer(address))
			return true
		}()
	})
	return bindWaylandClientVal
}

func pinnedWLString(s string) *byte {
	p := cstr(s)
	wlClient.pin.Pin(p)
	return p
}

func newWLMessage(name, signature string, types ...*wlInterface) wlMessage {
	m := wlMessage{name: pinnedWLString(name), signature: pinnedWLString(signature), types: unsafe.SliceData(types)}
	if m.types != nil {
		wlClient.pin.Pin(m.types)
	}
	return m
}

func newWLInterface(name string, version int32, methods, events []wlMessage) *wlInterface {
	i := &wlInterface{name: pinnedWLString(name), version: version, methodCount: int32(len(methods)), methods: unsafe.SliceData(methods), eventCount: int32(len(events)), events: unsafe.SliceData(events)}
	wlClient.pin.Pin(i)
	if i.methods != nil {
		wlClient.pin.Pin(i.methods)
	}
	if i.events != nil {
		wlClient.pin.Pin(i.events)
	}
	return i
}

var (
	wlProbeMu         sync.Mutex
	wlProbedGlobals   = map[uintptr]map[string]uint32{}
	wlProbeRegistries = map[uintptr]map[string]uint32{}
	wlProbeEventsOnce sync.Once
	wlProbeEvents     [2]uintptr
)

// probeWaylandGlobals performs a read-only registry roundtrip on a private
// Wayland event queue for the active GdkWaylandDisplay and returns a cloned
// map of advertised global interface names to their maximum advertised
// versions. Returns nil on X11, headless sessions, or when libwayland is
// unavailable. Must be called on the GTK main thread.
func probeWaylandGlobals() map[string]uint32 {
	gdk := gdkDisplayGetDefault()
	if gdk == 0 || !bindWaylandClient() || gTypeIsA(gdk, wlClient.getDisplayType()) == 0 {
		return nil
	}
	wlProbeMu.Lock()
	if cached, ok := wlProbedGlobals[gdk]; ok {
		out := maps.Clone(cached)
		wlProbeMu.Unlock()
		return out
	}
	wlProbeMu.Unlock()

	display := wlClient.getDisplay(gdk)
	if display == 0 {
		return nil
	}
	queue := wlClient.createQueue(display)
	if queue == 0 {
		return nil
	}
	defer wlClient.destroyQueue(queue)

	registry := wlClient.marshal(display, 1, wlClient.registry, 1, 0, unsafe.SliceData([]uintptr{0}))
	if registry == 0 {
		return nil
	}
	defer wlClient.destroy(registry)

	wlClient.setQueue(registry, queue)
	wlProbeEventsOnce.Do(func() {
		wlProbeEvents = [2]uintptr{newCallback(wlProbeGlobal), newCallback(wlProbeGlobalRemoved)}
	})

	globals := map[string]uint32{}
	wlProbeMu.Lock()
	wlProbeRegistries[registry] = globals
	wlProbeMu.Unlock()
	defer func() {
		wlProbeMu.Lock()
		delete(wlProbeRegistries, registry)
		wlProbeMu.Unlock()
	}()

	if wlClient.addListener(registry, &wlProbeEvents[0], 0) != 0 || wlClient.roundtrip(display, queue) < 0 {
		return nil
	}
	wlProbeMu.Lock()
	wlProbedGlobals[gdk] = globals
	out := maps.Clone(globals)
	wlProbeMu.Unlock()
	return out
}

// dispatchWaylandQueues dispatches events GDK read onto the private queues.
// It runs after each main-loop turn, so events read outside the main loop's
// poll still reach the app, without a timer or a source of its own.
func dispatchWaylandQueues() {
	dispatchWaylandFrontmost()
	dispatchWaylandColor()
}

// hostLoop is set by NewView: a host never runs (*window).run, so
// hostDispatch polls the private queues instead.
var (
	hostLoop     bool
	hostDispatch uint32
)

// pollWaylandQueuesForHost starts the 50 ms poll of the private queues under a
// host's loop, once a queue exists; it runs while a queue exists.
func pollWaylandQueuesForHost() {
	if hostLoop && hostDispatch == 0 {
		hostDispatch = gTimeoutAdd(50, cbWaylandHostPoll, 0)
	}
}

// waylandHostPollCallback is the host poll's tick. It stops once no private
// queue is left, and the next server starts it again.
func waylandHostPollCallback(uintptr) int32 {
	if frontmostWayland == nil && wlCMServer == nil {
		hostDispatch = 0
		return 0
	}
	dispatchWaylandQueues()
	return 1
}

// waylandGlobalVersion returns the advertised Wayland registry version for
// iface on the active Wayland display, or 0 when absent or not on Wayland.
func waylandGlobalVersion(iface string) uint32 {
	globals := probeWaylandGlobals()
	if globals == nil {
		return 0
	}
	return globals[iface]
}

func wlProbeGlobal(_, registry uintptr, _ uint32, iface *byte, version uint32) {
	if iface == nil {
		return
	}
	name := goString(uintptr(unsafe.Pointer(iface)))
	if name == "" {
		return
	}
	wlProbeMu.Lock()
	if globals := wlProbeRegistries[registry]; globals != nil && version > globals[name] {
		globals[name] = version
	}
	wlProbeMu.Unlock()
}

func wlProbeGlobalRemoved(_, _ uintptr, _ uint32) {}
