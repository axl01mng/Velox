package main

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"sync"
	"time"
)

const (
	trackEvery   = time.Second
	trackMinimum = 60  // samples below which a session is too short to report
	trackBuckets = 120 // points kept for the chart
	spikeAbove   = 30  // ms over the session median, as in the test advice
)

// sessionReport summarises the latency measured while a priority was active.
// Values are milliseconds and dates are Unix milliseconds. A bucket of -1
// means that no reply was received during that part of the session.
type sessionReport struct {
	ID     int64   `json:"id"`
	End    int64   `json:"end"`
	Target string  `json:"target"`
	Count  int     `json:"count"`
	Lost   int     `json:"lost"`
	Median int32   `json:"median"`
	P95    int32   `json:"p95"`
	Max    int32   `json:"max"`
	Spikes int     `json:"spikes"`
	Worst  int64   `json:"worst"`
	Outage int64   `json:"outage"`
	Series []int32 `json:"series"`
	Losses []int   `json:"losses"`
	// Place is home or line when the router explains the bad moments.
	Place string `json:"place,omitempty"`
	// Cause is up, down, other or empty, over all the bad moments.
	Cause   string   `json:"cause,omitempty"`
	Moments []moment `json:"moments,omitempty"`
}

type trackSample struct {
	at time.Time
	ms int32 // -1 when the probe was lost
	// Delay of the router at the same instant, or boxLost, or boxUnknown.
	box int32
	// Traffic of this PC until the next sample, in kbit/s, or -1.
	up, down int64
}

// tracker runs in Go because the window stops its own timers once reduced.
type tracker struct {
	mu      sync.Mutex
	target  string
	samples []trackSample
	quit    chan struct{}
	line    lineSpeed
	// bytes counts what the adapter received and sent since it started.
	bytes func() (in, out uint64, ok bool)
}

func (t *tracker) add(at time.Time, ms, box int32) {
	t.mu.Lock()
	t.samples = append(t.samples, trackSample{at: at, ms: ms, box: box, up: -1, down: -1})
	t.mu.Unlock()
}

// carried completes the newest sample once the traffic that followed is known.
func (t *tracker) carried(in, out uint64, during time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if n, ms := len(t.samples), during.Milliseconds(); n > 0 && ms > 0 {
		t.samples[n-1].down, t.samples[n-1].up = int64(in)*8/ms, int64(out)*8/ms
	}
}

// last returns the newest delay, or boxUnknown before the first one.
func (t *tracker) last() int32 {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.samples) == 0 {
		return boxUnknown
	}
	return t.samples[len(t.samples)-1].ms
}

func (t *tracker) run(probe, router func() (uint32, error), every time.Duration) {
	known := false
	var in, out uint64
	var counted time.Time
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		at := time.Now()
		if t.bytes != nil {
			nowIn, nowOut, ok := t.bytes()
			// Another adapter, or a reset, makes the counters go back.
			if ok && !counted.IsZero() && nowIn >= in && nowOut >= out {
				t.carried(nowIn-in, nowOut-out, at.Sub(counted))
			}
			if in, out, counted = nowIn, nowOut, at; !ok {
				counted = time.Time{}
			}
		}
		// Both probes leave together, or they would not see the same moment.
		box := make(chan int32, 1)
		go func() { box <- sampleBox(router, &known) }()
		ms := int32(-1)
		if v, err := probe(); err == nil {
			ms = int32(min(v, 60000))
		}
		near := <-box
		select {
		case <-t.quit:
			return
		default:
			t.add(at, ms, near)
		}
		select {
		case <-t.quit:
			return
		case <-ticker.C:
		}
	}
}

// percentile expects sorted values and uses the nearest rank.
func percentile(sorted []int32, p int) int32 {
	return sorted[max(0, (len(sorted)*p+99)/100-1)]
}

func (t *tracker) report() *sessionReport {
	t.mu.Lock()
	samples := slices.Clone(t.samples)
	t.mu.Unlock()
	var values []int32
	for _, s := range samples {
		if s.ms >= 0 {
			values = append(values, s.ms)
		}
	}
	// Without any reply the network filters ICMP: that is not a 100 % loss.
	if len(samples) < trackMinimum || len(values) == 0 {
		return nil
	}
	slices.Sort(values)
	first, last := samples[0].at, samples[len(samples)-1].at
	r := &sessionReport{
		ID: first.UnixMilli(), End: last.UnixMilli(), Target: t.target,
		Count: len(samples), Lost: len(samples) - len(values),
		Median: percentile(values, 50), P95: percentile(values, 95), Max: values[len(values)-1],
	}
	spike, run := false, 0
	var runStart time.Time
	for _, s := range samples {
		if s.ms == r.Max && r.Worst == 0 {
			r.Worst = s.at.UnixMilli()
		}
		if s.ms < 0 {
			if run == 0 {
				runStart = s.at
			}
			run++
			// Three missed replies in a row are felt as a disconnection.
			if gap := s.at.Sub(runStart).Milliseconds(); run >= 3 && gap > r.Outage {
				r.Outage = gap
				r.Worst = runStart.UnixMilli()
			}
			continue
		}
		run = 0
		high := s.bad(r.Median)
		if high && !spike {
			r.Spikes++
		}
		spike = high
	}
	r.Place = place(samples, r.Median)
	r.Moments, r.Cause = explain(samples, r.Median, t.line)
	n := min(trackBuckets, len(samples))
	r.Series, r.Losses = make([]int32, n), make([]int, n)
	for i := range r.Series {
		r.Series[i] = -1
	}
	for i, s := range samples {
		b := i * n / len(samples)
		r.Series[b] = max(r.Series[b], s.ms)
		if s.ms < 0 {
			r.Losses[b]++
		}
	}
	return r
}

// Both are called with the session lock held.
func (s *session) track(target string) {
	if s.untracked || s.probe == nil {
		return
	}
	s.tracker = &tracker{target: target, quit: make(chan struct{}), bytes: s.carried, line: lineSpeed{s.options.Up, s.options.Down}}
	go s.tracker.run(s.probe, s.router, trackEvery)
}
func (s *session) untrack() {
	if s.tracker == nil {
		return
	}
	close(s.tracker.quit)
	if r := s.tracker.report(); r != nil {
		s.report = r
	}
	s.tracker = nil
}

func (d *Desktop) SetTracking(on bool) {
	d.s.Lock()
	d.s.untracked = !on
	d.s.Unlock()
}

// Report returns the last finished session, with a zero ID when there is none.
func (d *Desktop) Report() sessionReport {
	d.s.Lock()
	defer d.s.Unlock()
	if d.s.report == nil {
		return sessionReport{}
	}
	return *d.s.report
}

// ReportSaved confirms that the interface stored this report.
func (d *Desktop) ReportSaved(id int64) {
	d.s.Lock()
	defer d.s.Unlock()
	if d.s.report != nil && d.s.report.ID == id {
		d.s.report = nil
	}
}

// A session stopped by closing the window is shown at the next launch.
func (s *session) keepReport(path string) error {
	s.Lock()
	defer s.Unlock()
	if s.report == nil {
		return nil
	}
	raw, err := json.Marshal(s.report)
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0600)
}
func (s *session) restoreReport(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	os.Remove(path)
	var r sessionReport
	if len(raw) > 16384 || json.Unmarshal(raw, &r) != nil || r.ID <= 0 || r.Count < trackMinimum || len(r.Series) > trackBuckets || len(r.Losses) != len(r.Series) || len(r.Moments) > keptMoments {
		return errors.New("rapport invalide")
	}
	s.Lock()
	s.report = &r
	s.Unlock()
	return nil
}
