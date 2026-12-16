//go:build linux && !android

package linux

import "testing"

// An HDR query's roundtrip can dispatch an output change before the loop's
// turn does: the turn must still report it when its own dispatch finds none.
func TestDispatchWaylandQueuesReportsHDRChangeWithNoNewEvents(t *testing.T) {
	saved, savedServer, savedFrontmost, savedDirty := wlClient.dispatch, wlCMServer, frontmostWayland, wlCMDirty
	t.Cleanup(func() {
		wlClient.dispatch, wlCMServer, frontmostWayland, wlCMDirty = saved, savedServer, savedFrontmost, savedDirty
	})
	calls := 0
	wlClient.dispatch = func(_, _ uintptr) int32 { calls++; return 0 }
	wlCMServer, frontmostWayland, wlCMDirty = &wlColorServer{}, nil, true

	dispatchWaylandQueues()

	if calls != 1 {
		t.Fatalf("dispatch calls = %d, want 1", calls)
	}
	if wlCMDirty {
		t.Fatal("the output change was not reported")
	}
}

// Under a host's loop, which never runs (*window).run, one poll dispatches the queues.
func TestPollWaylandQueuesForHostStartsOnePollOnlyUnderAHost(t *testing.T) {
	savedAdd, savedLoop, savedDispatch := gTimeoutAdd, hostLoop, hostDispatch
	t.Cleanup(func() { gTimeoutAdd, hostLoop, hostDispatch = savedAdd, savedLoop, savedDispatch })
	adds := 0
	gTimeoutAdd = func(ms uint32, fn, _ uintptr) uint32 {
		if ms != 50 || fn != cbWaylandHostPoll {
			t.Errorf("poll = %d ms, callback %#x, want 50 ms, cbWaylandHostPoll", ms, fn)
		}
		adds++
		return 7
	}

	hostLoop, hostDispatch = false, 0
	pollWaylandQueuesForHost()
	if adds != 0 {
		t.Fatalf("the app's own loop started %d polls, want 0", adds)
	}
	hostLoop = true
	pollWaylandQueuesForHost()
	pollWaylandQueuesForHost()
	if adds != 1 {
		t.Fatalf("a host's loop started %d polls, want 1", adds)
	}

	savedClient, savedServer, savedFrontmost, savedDirty := wlClient.dispatch, wlCMServer, frontmostWayland, wlCMDirty
	t.Cleanup(func() {
		wlClient.dispatch, wlCMServer, frontmostWayland, wlCMDirty = savedClient, savedServer, savedFrontmost, savedDirty
	})
	calls := 0
	wlClient.dispatch = func(_, _ uintptr) int32 { calls++; return 0 }
	wlCMServer, frontmostWayland = &wlColorServer{}, nil
	if keep := waylandHostPollCallback(0); keep != 1 || calls != 1 {
		t.Fatalf("a tick returned %d and dispatched %d times, want 1 and 1", keep, calls)
	}
	wlCMServer = nil
	if keep := waylandHostPollCallback(0); keep != 0 || hostDispatch != 0 {
		t.Fatalf("with no queue left, a tick returned %d and left poll %d, want 0 and 0", keep, hostDispatch)
	}
}
