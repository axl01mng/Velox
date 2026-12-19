package main

import (
	"fmt"
	"strings"
	"time"
)

// trayState is everything that the icon near the clock can show.
type trayState struct {
	MS     int32  // latest delay, boxLost, or boxUnknown before the first one
	Active bool   // a boost or a Focus is running
	Focus  string // its target, if any
	Until  time.Time
}

// tip is the text shown when hovering the icon. Windows keeps 127 characters.
func (t trayState) tip(now time.Time) string {
	text := "Velox"
	switch {
	case t.MS >= 0:
		text += fmt.Sprintf(" · %d ms", t.MS)
	case t.MS == boxLost:
		text += say(" · Pas de réponse", " · No reply")
	}
	if t.Active {
		name := t.name()
		left := max(1, int(t.Until.Sub(now).Minutes()+.99))
		text += "\n" + name + say(fmt.Sprintf(" · encore %d min", left), fmt.Sprintf(" · %d min left", left))
	}
	if r := []rune(text); len(r) > 120 {
		text = string(r[:119]) + "…"
	}
	return text
}
func (t trayState) name() string {
	if t.Focus == "" {
		return "Boost"
	}
	name := t.Focus
	if game := gameName(name); game != "" {
		name = game
	}
	if len(name) > 4 && strings.EqualFold(name[len(name)-4:], ".exe") {
		name = name[:len(name)-4]
	}
	return "Focus " + name
}

// Seven-segment digits stay sharp at any size. Bits: top, top right, bottom
// right, bottom, bottom left, top left, middle.
var segments = [10]uint8{0b0111111, 0b0000110, 0b1011011, 0b1001111, 0b1100110, 0b1101101, 0b1111101, 0b0000111, 0b1111111, 0b1101111}

type rgb struct{ r, g, b uint8 }

// drawDelay paints a delay on a dark square, readable on any taskbar. The
// result is a top-down image of size × size pixels in BGRA order.
func drawDelay(ms int32, size int) []byte {
	img := make([]byte, size*size*4)
	fill := func(x0, y0, x1, y1 int, c rgb) {
		for y := max(0, y0); y < min(size, y1); y++ {
			for x := max(0, x0); x < min(size, x1); x++ {
				copy(img[(y*size+x)*4:], []byte{c.b, c.g, c.r, 255})
			}
		}
	}
	// A square with its four corners cut.
	corner := max(1, size/10)
	for y := range size {
		cut := max(0, corner-min(y, size-1-y))
		fill(cut, y, size-cut, y+1, rgb{13, 19, 33})
	}
	ink := rgb{74, 226, 170}
	switch {
	case ms < 0:
		ink = rgb{255, 123, 120}
	case ms >= 120:
		ink = rgb{255, 123, 120}
	case ms >= 60:
		ink = rgb{255, 190, 92}
	}
	if ms < 0 {
		thick := max(2, size/8)
		fill(size/4, (size-thick)/2, size-size/4, (size-thick)/2+thick, ink)
		return img
	}
	text := fmt.Sprint(min(ms, 999))
	gap := max(1, size/16)
	thick := max(1, size/8)
	if len(text) == 3 {
		thick = max(1, size/11)
	}
	wide := min((size-2*gap-(len(text)-1)*gap)/len(text), size*7/16)
	tall := size * 3 / 4
	x, y := (size-len(text)*wide-(len(text)-1)*gap)/2, (size-tall)/2
	half := (tall - thick) / 2
	for _, d := range text {
		on := segments[d-'0']
		right, bottom := x+wide, y+tall
		for i, r := range [7][4]int{
			{x, y, right, y + thick}, {right - thick, y, right, y + half + thick}, {right - thick, y + half, right, bottom},
			{x, bottom - thick, right, bottom}, {x, y + half, x + thick, bottom}, {x, y, x + thick, y + half + thick},
			{x, y + half, right, y + half + thick},
		} {
			if on>>i&1 == 1 {
				fill(r[0], r[1], r[2], r[3], ink)
			}
		}
		x = right + gap
	}
	return img
}

// traySnapshot reuses the probe of a running session instead of adding one.
func (s *session) traySnapshot(previous int32, due bool) (trayState, bool) {
	s.Lock()
	on, tracker := s.options.Tray && !s.closing, s.tracker
	t := trayState{MS: previous, Active: s.state.Active, Focus: s.state.Config.Focus, Until: time.UnixMilli(s.state.Until)}
	s.Unlock()
	switch {
	case !on:
		t.MS = boxUnknown
	case tracker != nil:
		t.MS = tracker.last()
	case due && s.probe != nil:
		ms, err := s.probe()
		t.MS = boxLost
		if err == nil {
			t.MS = int32(min(ms, 9999))
		}
	}
	return t, on
}

// endOfSession describes a finished session for a Windows notification.
func (r *sessionReport) summary() string {
	if r.Spikes == 0 && r.Outage == 0 && r.Lost*100 < r.Count {
		return fmt.Sprintf(say("%d ms de médiane, connexion stable.", "Median %d ms, steady connection."), r.Median)
	}
	return fmt.Sprintf(say("%d ms de médiane, %d pics, %s %% de pertes.", "Median %d ms, %d spikes, %s%% lost."), r.Median, r.Spikes, decimal(float64(r.Lost)*100/float64(r.Count)))
}
func decimal(v float64) string {
	text := fmt.Sprintf("%.1f", v)
	if strings.HasSuffix(text, ".0") {
		text = text[:len(text)-2]
	}
	return strings.Replace(text, ".", say(",", "."), 1)
}
