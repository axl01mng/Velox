package main

import (
	"errors"
	"testing"
	"time"
)

func TestPlace(t *testing.T) {
	calm := func(n int) (out []trackSample) {
		for range n {
			out = append(out, trackSample{ms: 20, box: 2})
		}
		return
	}
	for _, c := range []struct {
		name, want string
		bad        []trackSample
		box        int32
	}{
		{"rises together", "home", []trackSample{{ms: 90, box: 60}, {ms: 120, box: 70}, {ms: 80, box: 40}}, 2},
		{"router stays fast", "line", []trackSample{{ms: 90, box: 3}, {ms: 220, box: 2}, {ms: 80, box: 12}}, 2},
		{"Wi-Fi drops", "home", []trackSample{{ms: -1, box: -1}, {ms: -1, box: -1}, {ms: -1, box: -1}}, 2},
		{"provider drops", "line", []trackSample{{ms: -1, box: 2}, {ms: -1, box: 1}, {ms: -1, box: 3}}, 2},
		{"mixed", "both", []trackSample{{ms: -1, box: 2}, {ms: -1, box: 1}, {ms: 90, box: 70}, {ms: -1, box: -1}}, 2},
		{"too few", "", []trackSample{{ms: 300, box: 2}, {ms: 300, box: 2}}, 2},
		{"silent router", "", []trackSample{{ms: 300, box: -1}, {ms: 300, box: -1}, {ms: 300, box: -1}}, -1},
		{"no router", "", []trackSample{{ms: 300, box: -2}, {ms: 300, box: -2}, {ms: 300, box: -2}}, -2},
	} {
		samples := calm(100)
		for i := range samples {
			samples[i].box = c.box
		}
		if got := place(append(samples, c.bad...), 20); got != c.want {
			t.Errorf("%s: %q instead of %q", c.name, got, c.want)
		}
	}
}

func TestSampleBox(t *testing.T) {
	var ms uint32
	var err error
	router := func() (uint32, error) { return ms, err }
	known := false
	if sampleBox(nil, &known) != boxUnknown {
		t.Fatal("missing router")
	}
	if err = errNoRouter; sampleBox(router, &known) != boxUnknown {
		t.Fatal("VPN seen as a loss")
	}
	if err = errors.New("timeout"); sampleBox(router, &known) != boxLost || known {
		t.Fatal("timeout")
	}
	if ms, err = 4, nil; sampleBox(router, &known) != 4 || !known {
		t.Fatal("reply")
	}
	// The route disappears with the Wi-Fi.
	if err = errNoRouter; sampleBox(router, &known) != boxLost {
		t.Fatal("dropped Wi-Fi ignored")
	}
}

func TestRouterEndpoint(t *testing.T) {
	s := &session{}
	d := &Desktop{s: s}
	if d.Router().Code != 503 {
		t.Fatal("unsupported")
	}
	var err error
	s.router = func() (uint32, error) { return 3, err }
	if r := d.Router(); r.Code != 200 || *r.MS != 3 {
		t.Fatal(r)
	}
	if d.Router().Code != 429 {
		t.Fatal("missing rate limit")
	}
	for want, failure := range map[int]error{503: errNoRouter, 504: errors.New("timeout")} {
		s.lastRouter, err = time.Time{}, failure
		if r := d.Router(); r.Code != want || r.MS != nil {
			t.Fatal(want, r)
		}
	}
}
