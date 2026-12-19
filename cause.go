package main

import (
	"cmp"
	"slices"
	"time"
)

const (
	keptMoments = 8
	sameMoment  = 4 * time.Second // closer bad samples form one moment
)

// moment is one spike or loss, with what this PC was doing meanwhile.
type moment struct {
	At    int64  `json:"at"`
	Lasts int64  `json:"lasts"` // milliseconds between its first and last sample
	MS    int32  `json:"ms"`    // highest reply, or -1 when none came back
	Lost  int    `json:"lost"`
	Up    int64  `json:"up"` // kbit/s, or -1 when Windows did not tell
	Down  int64  `json:"down"`
	Cause string `json:"cause"`
}

// lineSpeed is what the last tests of the user measured, in kbit/s.
type lineSpeed struct{ up, down int64 }

// busy returns the rate above which this PC probably fills the line by
// itself. Without any test, cautious values apply.
func (l lineSpeed) busy() lineSpeed {
	half := func(measured, floor, unknown int64) int64 {
		if measured <= 0 {
			return unknown
		}
		return max(floor, measured/2)
	}
	return lineSpeed{half(l.up, 300, 2000), half(l.down, 1000, 10000)}
}

func (s trackSample) bad(median int32) bool { return s.ms < 0 || s.ms-median >= spikeAbove }

// around is the traffic of the second before the probe left and of the one
// that followed: a full line slows the replies down a little later.
func around(samples []trackSample, i int) (up, down int64) {
	up, down = samples[i].up, samples[i].down
	if i > 0 {
		up, down = max(up, samples[i-1].up), max(down, samples[i-1].down)
	}
	return
}

// calmRate is the usual traffic of this PC, outside of the bad moments.
func calmRate(samples []trackSample, median int32) lineSpeed {
	var up, down []int64
	for _, s := range samples {
		if !s.bad(median) && s.up >= 0 {
			up, down = append(up, s.up), append(down, s.down)
		}
	}
	if len(up) == 0 {
		return lineSpeed{}
	}
	slices.Sort(up)
	slices.Sort(down)
	return lineSpeed{up[len(up)/2], down[len(down)/2]}
}

// explain groups the bad samples into moments and names the likely cause of
// each: up or down for the traffic of this PC, home for its Wi-Fi or cable,
// line for what lies beyond the router, other when only this PC is cleared.
func explain(samples []trackSample, median int32, line lineSpeed) (moments []moment, cause string) {
	limit, calm := line.busy(), calmRate(samples, median)
	usual, reachable := usualBox(samples, median)
	own := func(up, down int64) string {
		// A steady stream does not explain a spike that comes and goes.
		overUp, overDown := up >= limit.up && up >= calm.up*3/2, down >= limit.down && down >= calm.down*3/2
		switch {
		case overUp && (!overDown || up*limit.down >= down*limit.up):
			return "up"
		case overDown:
			return "down"
		}
		return ""
	}
	total, mine, sent := 0, 0, 0
	for i := 0; i < len(samples); i++ {
		if !samples[i].bad(median) {
			continue
		}
		m := moment{At: samples[i].at.UnixMilli(), MS: -1, Up: -1, Down: -1}
		home, beyond, bad, last := 0, 0, 0, i
		for j := i; j < len(samples) && samples[j].at.Sub(samples[last].at) <= sameMoment; j++ {
			s := samples[j]
			if !s.bad(median) {
				continue
			}
			last = j
			bad++
			if s.ms < 0 {
				m.Lost++
			}
			m.MS = max(m.MS, s.ms)
			up, down := around(samples, j)
			m.Up, m.Down = max(m.Up, up), max(m.Down, down)
			if reachable && s.box != boxUnknown {
				if atHome(s.ms, median, s.box, usual) {
					home++
				} else {
					beyond++
				}
			}
		}
		m.Lasts = samples[last].at.Sub(samples[i].at).Milliseconds()
		total += bad
		switch m.Cause = own(m.Up, m.Down); {
		case m.Cause != "":
			mine += bad
			if m.Cause == "up" {
				sent += bad
			}
		case home+beyond > 0 && home > beyond:
			m.Cause = "home"
		case home+beyond > 0:
			m.Cause = "line"
		case m.Up >= 0:
			m.Cause = "other"
		}
		moments = append(moments, m)
		i = last
	}
	// The overall answer needs enough evidence, like the router diagnosis.
	if total >= 3 {
		switch {
		case mine*10 >= total*7 && sent*2 >= mine:
			cause = "up"
		case mine*10 >= total*7:
			cause = "down"
		case mine*10 <= total*3 && slices.ContainsFunc(moments, func(m moment) bool { return m.Up >= 0 }):
			cause = "other"
		}
	}
	if len(moments) > keptMoments {
		weight := func(m moment) int64 { return int64(m.Lost)*300 + int64(m.MS) }
		slices.SortStableFunc(moments, func(a, b moment) int { return cmp.Compare(weight(b), weight(a)) })
		moments = moments[:keptMoments]
		slices.SortFunc(moments, func(a, b moment) int { return cmp.Compare(a.At, b.At) })
	}
	return moments, cause
}
