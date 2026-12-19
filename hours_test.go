package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWatcher(t *testing.T) {
	path := filepath.Join(t.TempDir(), "suivi.json")
	w := openWatcher(path)
	w.pause = func(time.Duration) {}
	var far, near uint32 = 20, 2
	var lost, boxErr error
	var bytes, step uint64 = 0, 1000
	up := true
	probe := func() (uint32, error) { return far, lost }
	router := func() (uint32, error) { return near, boxErr }
	counter := func() (uint64, bool) { bytes += step; return bytes, up }
	now := time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC)
	minute := func() { now = now.Add(time.Minute); w.round(now, probe, router, counter) }
	count := func() (n int) {
		for _, r := range w.records {
			n += len(r.MS)
		}
		return
	}
	// Without a first reply, pings may be filtered: nothing is a loss.
	lost = errors.New("timeout")
	w.round(now, probe, router, counter)
	minute()
	if count() != 0 {
		t.Fatal("filtered pings recorded")
	}
	lost = nil
	for range 30 {
		minute()
	}
	if count() != 30 || w.records[0].MS[0] != 20 || w.records[0].Box[0] != 2 {
		t.Fatalf("%+v", w.records)
	}
	// A download on this PC, no network, or waking up: not the line's fault.
	step = watchBusy + 1
	minute()
	step, up = 1000, false
	minute()
	up = true
	now = now.Add(5 * time.Hour)
	minute()
	if count() != 30 {
		t.Fatal("misleading minutes recorded", count())
	}
	// A bad evening: ten slow minutes, five losses with the router alive,
	// then three minutes without Wi-Fi.
	hour := now.Add(time.Minute).Unix() / 3600
	far = 80
	for range 10 {
		minute()
	}
	lost = errors.New("timeout")
	for range 5 {
		minute()
	}
	boxErr = errNoRouter
	for range 3 {
		minute()
	}
	points := w.points()
	if len(points) != 2 || points[0].Late+points[0].Lost != 0 || points[0].Median != 20 {
		t.Fatalf("%+v", points)
	}
	if p := points[1]; p != (hourPoint{Hour: hour, Count: 18, Median: 80, Late: 10, Lost: 5 + 3, Home: 3}) {
		t.Fatalf("%+v", p)
	}
	if err := w.save(); err != nil {
		t.Fatal(err)
	}
	if again := openWatcher(path); len(again.points()) != 2 || again.points()[1] != points[1] {
		t.Fatal("not restored")
	}
	// Old hours disappear, and a clock set back does not damage the order.
	w.add(now.Add(-10*time.Hour), 5, 5)
	w.add(now.Add(watchKept*time.Hour), 21, 2)
	if len(w.records) != 1 || !validHours(w.records) {
		t.Fatalf("%+v", w.records)
	}
	for range 80 {
		w.add(now.Add(watchKept*time.Hour), 21, 2)
	}
	if len(w.records[0].MS) != 60 || !validHours(w.records) {
		t.Fatal("more than one value per minute")
	}
	d := &Desktop{s: &session{hours: w}}
	if err := d.EraseHours(); err != nil || len(d.Hours()) != 0 {
		t.Fatal("not erased", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("file kept")
	}
	if d.EraseHours() != nil {
		t.Fatal("nothing left to erase")
	}
}

func TestDamagedHours(t *testing.T) {
	path := filepath.Join(t.TempDir(), "suivi.json")
	for _, raw := range []string{"", "{", "null", `[{"h":5,"ms":[1],"box":[]}]`, `[{"h":5,"ms":[-7],"box":[1]}]`,
		`[{"h":5,"ms":[1],"box":[-9]}]`, `[{"h":5,"ms":[1],"box":[1]},{"h":5,"ms":[1],"box":[1]}]`, `[{"h":5,"ms":[99999],"box":[1]}]`, `[{"h":0,"ms":[],"box":[]}]`} {
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if w := openWatcher(path); len(w.records) != 0 || len(w.points()) != 0 {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestWatchLoop(t *testing.T) {
	s := &session{hours: &watcher{pause: func(time.Duration) {}}, exchanged: func() (uint64, bool) { return 0, true }, probe: func() (uint32, error) { return 9, nil }}
	d := &Desktop{s: s}
	count := func() (n int) {
		for _, p := range d.Hours() {
			n += p.Count
		}
		return
	}
	quit, stopped := make(chan struct{}), make(chan struct{})
	go func() { s.watchHours(time.Millisecond, quit); close(stopped) }()
	time.Sleep(20 * time.Millisecond)
	if count() != 0 {
		t.Fatal("measured without consent")
	}
	d.SetOptions(desktopOptions{Watch: true})
	for limit := time.Now().Add(5 * time.Second); count() == 0; time.Sleep(time.Millisecond) {
		if time.Now().After(limit) {
			t.Fatal("never measured")
		}
	}
	close(quit)
	<-stopped
}
