package main

import (
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func sampled(values ...int32) *tracker {
	t := &tracker{target: "cs2.exe", quit: make(chan struct{})}
	start := time.UnixMilli(1_800_000_000_000)
	for i, v := range values {
		t.add(start.Add(time.Duration(i)*time.Second), v, boxUnknown)
	}
	return t
}
func series(n int, value int32) []int32 {
	out := make([]int32, n)
	for i := range out {
		out[i] = value
	}
	return out
}

func TestReport(t *testing.T) {
	v := series(300, 20)
	// One spike of three samples, a second one, a lost reply and an outage.
	v[50], v[51], v[52] = 90, 120, 80
	v[100] = 50
	v[150] = -1
	v[200], v[201], v[202], v[203] = -1, -1, -1, -1
	r := sampled(v...).report()
	if r == nil || r.Target != "cs2.exe" || r.Count != 300 || r.Lost != 5 || r.Median != 20 || r.P95 != 20 || r.Max != 120 || r.Spikes != 2 {
		t.Fatalf("%+v", r)
	}
	if r.End-r.ID != 299_000 || r.Outage != 3000 || r.Worst != r.ID+200_000 {
		t.Fatalf("dates: %+v", r)
	}
	if len(r.Series) != trackBuckets || len(r.Losses) != trackBuckets || r.Series[20] != 120 {
		t.Fatalf("series: %v", r.Series)
	}
	lost := 0
	for _, n := range r.Losses {
		lost += n
	}
	if lost != 5 {
		t.Fatal("losses", lost)
	}
	// Without an outage, the worst moment is the highest reply.
	v = series(70, 10)
	v[33] = 44
	if r = sampled(v...).report(); r.Worst != r.ID+33_000 || r.Spikes != 1 || r.Outage != 0 || len(r.Series) != 70 {
		t.Fatalf("%+v", r)
	}
	if sampled(series(trackMinimum-1, 10)...).report() != nil {
		t.Fatal("report on a short session")
	}
	if sampled(series(90, -1)...).report() != nil {
		t.Fatal("blocked ICMP reported as losses")
	}
}

func TestTracking(t *testing.T) {
	s := mockSession(func(string) bool { return true })
	var probes atomic.Int32
	s.probe = func() (uint32, error) {
		if probes.Add(1)%2 == 0 {
			return 0, errors.New("timeout")
		}
		return 12, nil
	}
	d := &Desktop{s: s}
	d.SetTracking(false)
	if !d.Start(cfg).Active || s.tracker != nil {
		t.Fatal("tracked without consent")
	}
	d.Stop()
	d.SetTracking(true)
	if !d.Start(cfg).Active {
		t.Fatal("start")
	}
	s.Lock()
	current := s.tracker
	s.Unlock()
	if current == nil {
		t.Fatal("not tracked")
	}
	for range trackMinimum {
		current.add(time.Now(), 15, boxUnknown)
	}
	d.Stop()
	r := d.Report()
	if r.ID == 0 || r.Count < trackMinimum || s.tracker != nil {
		t.Fatalf("%+v", r)
	}
	path := filepath.Join(t.TempDir(), "rapport.json")
	if err := s.keepReport(path); err != nil {
		t.Fatal(err)
	}
	d.ReportSaved(r.ID + 1)
	if d.Report().ID != r.ID {
		t.Fatal("wrong acknowledgement")
	}
	d.ReportSaved(r.ID)
	if d.Report().ID != 0 {
		t.Fatal("report kept")
	}
	if err := s.restoreReport(path); err != nil || d.Report().ID != r.ID {
		t.Fatal("not restored", err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("file kept")
	}
	d.ReportSaved(r.ID)
	for _, bad := range []string{"{}", "x", `{"id":1,"count":90,"series":[1],"losses":[]}`} {
		os.WriteFile(path, []byte(bad), 0600)
		if s.restoreReport(path) == nil || d.Report().ID != 0 {
			t.Fatal("accepted", bad)
		}
	}
}

func TestTrackerStops(t *testing.T) {
	var probes atomic.Int32
	tr := &tracker{quit: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		tr.run(func() (uint32, error) { probes.Add(1); return 5, nil }, nil, time.Millisecond)
		close(done)
	}()
	for probes.Load() < 5 {
		time.Sleep(time.Millisecond)
	}
	close(tr.quit)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("tracker still running")
	}
}
