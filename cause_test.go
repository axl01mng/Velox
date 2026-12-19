package main

import (
	"testing"
	"time"
)

// recorded builds one sample per second. Each step describes some seconds.
type step struct {
	seconds  int
	ms, box  int32
	up, down int64
}

func recorded(steps ...step) []trackSample {
	var out []trackSample
	at := time.UnixMilli(1_700_000_000_000)
	for _, s := range steps {
		for range s.seconds {
			out = append(out, trackSample{at: at, ms: s.ms, box: s.box, up: s.up, down: s.down})
			at = at.Add(time.Second)
		}
	}
	return out
}

func TestExplain(t *testing.T) {
	line := lineSpeed{up: 20000, down: 300000}
	calm := step{60, 20, 3, 100, 400}
	for name, c := range map[string]struct {
		steps  []step
		line   lineSpeed
		moment string
		cause  string
	}{
		"upload of this PC":         {[]step{calm, {5, 140, 3, 18000, 500}, calm}, line, "up", "up"},
		"download of this PC":       {[]step{calm, {5, 90, 3, 900, 280000}, calm}, line, "down", "down"},
		"both, upload fuller":       {[]step{calm, {5, 90, 3, 19000, 160000}, calm}, line, "up", "up"},
		"upload through slow Wi-Fi": {[]step{calm, {5, 140, 120, 18000, 500}, calm}, line, "up", "up"},
		"another device":            {[]step{calm, {5, 140, 3, 100, 400}, calm}, line, "line", "other"},
		"weak Wi-Fi":                {[]step{calm, {5, 140, 120, 100, 400}, calm}, line, "home", "other"},
		"silent router":             {[]step{{60, 20, boxUnknown, 100, 400}, {5, 140, boxUnknown, 100, 400}}, line, "other", "other"},
		"outage":                    {[]step{calm, {5, -1, 3, 0, 0}, calm}, line, "line", "other"},
		"steady stream":             {[]step{{60, 20, 3, 12000, 400}, {5, 140, 3, 12000, 400}, {60, 20, 3, 12000, 400}}, line, "line", "other"},
		"no counters":               {[]step{{60, 20, 3, -1, -1}, {5, 140, 3, -1, -1}}, line, "line", ""},
		"nothing known":             {[]step{{60, 20, boxUnknown, -1, -1}, {5, 140, boxUnknown, -1, -1}}, line, "", ""},
		"no test, small upload":     {[]step{calm, {5, 140, 3, 900, 400}, calm}, lineSpeed{}, "line", "other"},
		"no test, large upload":     {[]step{calm, {5, 140, 3, 4000, 400}, calm}, lineSpeed{}, "up", "up"},
		"slow line, small upload":   {[]step{calm, {5, 140, 3, 600, 400}, calm}, lineSpeed{up: 800, down: 8000}, "up", "up"},
	} {
		moments, cause := explain(recorded(c.steps...), 20, c.line)
		if len(moments) != 1 || moments[0].Cause != c.moment || cause != c.cause {
			t.Errorf("%s: %+v %q", name, moments, cause)
		}
	}
	// One short spike is named, but it proves nothing about the session.
	moments, cause := explain(recorded(calm, step{1, 95, 3, 100, 400}, calm), 20, line)
	if len(moments) != 1 || moments[0].Cause != "line" || moments[0].Lasts != 0 || moments[0].MS != 95 || cause != "" {
		t.Error(moments, cause)
	}
	// The traffic that starts just before the spike is the one that counts.
	samples := recorded(calm, step{1, 20, 3, 19000, 0}, step{1, 150, 3, 200, 0}, calm)
	if moments, _ = explain(samples, 20, line); moments[0].Cause != "up" || moments[0].Up != 19000 {
		t.Error(moments)
	}
}

func TestMomentList(t *testing.T) {
	steps := []step{}
	for i := range 12 {
		steps = append(steps, step{30, 20, 3, 100, 400}, step{2, int32(60 + i*10), 3, 100, 400}, step{1, 20, 3, 100, 400}, step{1, -1, 3, 100, 400})
	}
	moments, _ := explain(recorded(steps...), 20, lineSpeed{})
	if len(moments) != keptMoments {
		t.Fatal(len(moments))
	}
	for i, m := range moments {
		// The four mildest are left out, the others stay in order.
		if m.MS != int32(100+i*10) || m.Lost != 1 || m.Lasts != 3000 {
			t.Fatal(i, m)
		}
	}
}

func TestTrackerTraffic(t *testing.T) {
	var in, out uint64 = 5000, 1000
	valid := true
	tr := &tracker{quit: make(chan struct{}), bytes: func() (uint64, uint64, bool) { in += 40000; out += 4000; return in, out, valid }}
	go tr.run(func() (uint32, error) { return 12, nil }, nil, 20*time.Millisecond)
	time.Sleep(170 * time.Millisecond)
	close(tr.quit)
	tr.mu.Lock()
	defer tr.mu.Unlock()
	n := len(tr.samples)
	if n < 4 || tr.samples[n-1].up != -1 {
		t.Fatal(n, tr.samples)
	}
	for _, s := range tr.samples[:n-1] {
		if s.up <= 0 || s.down < s.up*9 || s.down > s.up*11 {
			t.Fatal(s)
		}
	}
}
