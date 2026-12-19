package main

import (
	"errors"
	"slices"
	"time"
)

// Comparing the delay of the router with the delay of Internet tells whether
// a problem lies in the home (Wi-Fi, cable) or beyond it (line, provider).
var errNoRouter = errors.New("no router")

const (
	boxLost    = int32(-1)
	boxUnknown = int32(-2)
)

// sampleBox reads the router while another probe runs. A router that was
// reachable and no longer has a route is a loss: the Wi-Fi dropped.
func sampleBox(router func() (uint32, error), known *bool) int32 {
	if router == nil {
		return boxUnknown
	}
	ms, err := router()
	switch {
	case err == nil:
		*known = true
		return int32(min(ms, 30000))
	case errors.Is(err, errNoRouter) && !*known:
		return boxUnknown
	}
	return boxLost
}

// atHome tells whether the router was as slow as Internet at a bad moment.
// Half of the rise is enough: both delays share the same Wi-Fi.
func atHome(ms, median, box, boxMedian int32) bool {
	if box < 0 {
		return true
	}
	if ms < 0 {
		return box-boxMedian >= 100
	}
	return box-boxMedian >= max(15, (ms-median)/2)
}

// usualBox is the delay of the router outside of the bad moments.
func usualBox(samples []trackSample, median int32) (usual int32, reachable bool) {
	var good []int32
	calm, answered := 0, 0
	for _, s := range samples {
		if s.bad(median) {
			continue
		}
		calm++
		if s.box >= 0 {
			answered++
			good = append(good, s.box)
		}
	}
	// Some routers ignore pings, or answer them only now and then.
	if calm == 0 || answered*10 < calm*9 {
		return 0, false
	}
	slices.Sort(good)
	return percentile(good, 50), true
}

// place is home, line, both or empty when nothing can be concluded.
func place(samples []trackSample, median int32) string {
	usual, reachable := usualBox(samples, median)
	if !reachable {
		return ""
	}
	home, line := 0, 0
	for _, s := range samples {
		if s.box == boxUnknown || !s.bad(median) {
			continue
		}
		if atHome(s.ms, median, s.box, usual) {
			home++
		} else {
			line++
		}
	}
	switch total := home + line; {
	case total < 3:
		return ""
	case home*10 >= total*7:
		return "home"
	case line*10 >= total*7:
		return "line"
	}
	return "both"
}

// Router measures the delay to the user's own router. Code 503 means that
// there is none, for example behind a VPN.
func (d *Desktop) Router() pingReply {
	s := d.s
	if s.router == nil {
		return pingReply{Code: 503}
	}
	s.probeLock.Lock()
	if time.Since(s.lastRouter) < 25*time.Millisecond {
		s.probeLock.Unlock()
		return pingReply{Code: 429}
	}
	s.lastRouter = time.Now()
	s.probeLock.Unlock()
	ms, err := s.router()
	if errors.Is(err, errNoRouter) {
		return pingReply{Code: 503}
	}
	if err != nil {
		return pingReply{Code: 504}
	}
	return pingReply{Code: 200, MS: &ms}
}
