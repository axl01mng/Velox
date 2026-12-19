package main

import (
	"net/netip"
	"testing"
	"time"
)

// The icon needs a taskbar. Without one, only the drawing part is checked.
func TestWindowsTray(t *testing.T) {
	for _, ms := range []int32{boxLost, 0, 23, 999} {
		h := delayIcon(ms)
		if h == 0 {
			t.Fatal("icon refused by Windows", ms)
		}
		user32.NewProc("DestroyIcon").Call(h)
	}
	icon, err := openTray()
	if err != nil {
		t.Fatal(err)
	}
	if icon.visible() {
		t.Fatal("shown before being asked")
	}
	wait := func(want bool) bool {
		for range 100 {
			if icon.visible() == want {
				return true
			}
			time.Sleep(20 * time.Millisecond)
		}
		return false
	}
	state := trayState{MS: 23, Active: true, Focus: "cs2.exe", Until: time.Now().Add(time.Hour)}
	icon.set(state, state.tip(time.Now()), true)
	if !wait(true) {
		icon.close()
		t.Skip("no taskbar on this machine")
	}
	for ms := range int32(50) {
		state.MS = ms
		icon.set(state, state.tip(time.Now()), true)
	}
	icon.notify("Velox", "Test")
	// Windows reports clicks on the icon and on its notifications this way.
	for event, want := range map[uintptr]string{ninSelect: "open", ninKeySelect: "open", ninBalloonOpen: "notice"} {
		user32.NewProc("PostMessageW").Call(icon.wnd, wmTrayEvent, 0, event|1<<16)
		select {
		case got := <-icon.events:
			if got != want {
				t.Fatal(got)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("click ignored")
		}
	}
	icon.set(state, "", false)
	if !wait(false) {
		t.Fatal("icon not removed")
	}
	icon.set(state, "Velox", true)
	if !wait(true) {
		t.Fatal("icon not restored")
	}
	icon.close()
	if !wait(false) {
		t.Fatal("icon left behind")
	}
}

func TestWindowsNetwork(t *testing.T) {
	if n, ok := exchanged(); !ok || n == 0 {
		t.Log("traffic counters unavailable", n, ok)
	} else {
		t.Log("bytes exchanged:", n)
	}
	ms, err := routerPing()
	t.Log("router:", ms, err)
	ms, err = echoPing()
	t.Log("test server:", ms, err)
	if _, err = hostPing(netip.MustParseAddr("192.168.1.1")); err == nil {
		t.Fatal("the home network is not a game server")
	}
	t.Log("language:", systemLanguage())
}
