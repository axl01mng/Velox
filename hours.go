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
	watchEvery  = time.Minute
	watchPings  = 5
	watchGap    = 150 * time.Millisecond
	watchKept   = 14 * 24          // hours kept on disk
	watchBusy   = 300_000          // bytes: above this the PC itself uses the line
	watchAsleep = 3 * time.Minute  // a longer gap means that the PC was asleep
	watchSave   = 10 * time.Minute // at most this much is lost on a crash
)

// hourRecord holds one value per measured minute, up to 60. MS is -1 when
// Internet did not answer. Box follows the same order, with boxUnknown.
type hourRecord struct {
	Hour int64   `json:"h"`
	MS   []int16 `json:"ms"`
	Box  []int16 `json:"box"`
}

// hourPoint is what the interface draws. Late and Lost count the minutes
// that were slow or unanswered, Home those that the router also suffered.
type hourPoint struct {
	Hour   int64 `json:"h"`
	Count  int   `json:"n"`
	Median int   `json:"median"`
	Late   int   `json:"late"`
	Lost   int   `json:"lost"`
	Home   int   `json:"home"`
}

// watcher follows the connection minute by minute while Velox is open.
type watcher struct {
	mu      sync.Mutex
	path    string
	records []hourRecord
	last    time.Time // previous round, to notice that the PC was asleep
	saved   time.Time
	seen    bool // without any reply yet, the network may filter pings
	box     bool
	pause   func(time.Duration)
}

func validHours(list []hourRecord) bool {
	if len(list) > watchKept {
		return false
	}
	for i, r := range list {
		if len(r.MS) == 0 || len(r.MS) > 60 || len(r.Box) != len(r.MS) || r.Hour <= 0 || (i > 0 && r.Hour <= list[i-1].Hour) {
			return false
		}
		if slices.ContainsFunc(r.MS, func(v int16) bool { return v < -1 }) || slices.ContainsFunc(r.Box, func(v int16) bool { return v < int16(boxUnknown) }) {
			return false
		}
	}
	return true
}
func openWatcher(path string) *watcher {
	w := &watcher{path: path, pause: time.Sleep}
	raw, err := os.ReadFile(path)
	var list []hourRecord
	if err == nil && len(raw) < 4<<20 && json.Unmarshal(raw, &list) == nil && validHours(list) {
		w.records = list
	}
	return w
}

// save replaces the file in one step, so that a crash leaves the old one.
func (w *watcher) save() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.path == "" || w.saved.Equal(w.last) {
		return nil
	}
	raw, err := json.Marshal(w.records)
	if err != nil {
		return err
	}
	if err = os.WriteFile(w.path+".tmp", raw, 0600); err != nil {
		return err
	}
	w.saved = w.last
	return os.Rename(w.path+".tmp", w.path)
}
func (w *watcher) add(at time.Time, ms, box int32) {
	w.mu.Lock()
	defer w.mu.Unlock()
	hour := at.Unix() / 3600
	n := len(w.records)
	// The clock may have been set back: wait until it catches up.
	if n > 0 && hour < w.records[n-1].Hour {
		return
	}
	if n == 0 || w.records[n-1].Hour != hour {
		w.records = append(w.records, hourRecord{Hour: hour})
		n++
	}
	if r := &w.records[n-1]; len(r.MS) < 60 {
		r.MS, r.Box = append(r.MS, int16(min(ms, 30000))), append(r.Box, int16(min(box, 30000)))
	}
	w.records = slices.DeleteFunc(w.records, func(r hourRecord) bool { return r.Hour <= hour-watchKept })
}

// round measures one minute. It records nothing when the result would not
// describe the line: PC just woken, no network, or traffic from this PC.
func (w *watcher) round(now time.Time, probe, router func() (uint32, error), exchanged func() (uint64, bool)) {
	w.mu.Lock()
	awake := !w.last.IsZero() && now.Sub(w.last) < watchAsleep && now.After(w.last)
	w.last = now
	w.mu.Unlock()
	if !awake {
		return
	}
	before, up := exchanged()
	if !up {
		return
	}
	var far, near []int32
	noBox := false
	for i := range watchPings {
		if i > 0 {
			w.pause(watchGap)
		}
		box := make(chan int32, 1)
		go func() { box <- sampleBox(router, &w.box) }()
		if ms, err := probe(); err == nil {
			far = append(far, int32(min(ms, 30000)))
		}
		switch v := <-box; v {
		case boxUnknown:
			noBox = true
		case boxLost:
		default:
			near = append(near, v)
		}
	}
	after, up := exchanged()
	if !up || after < before || after-before > watchBusy {
		return
	}
	w.seen = w.seen || len(far) > 0
	if !w.seen {
		return
	}
	middle := func(values []int32) int32 {
		if len(values)*2 < watchPings {
			return -1
		}
		slices.Sort(values)
		return percentile(values, 50)
	}
	box := middle(near)
	if noBox {
		box = boxUnknown
	}
	w.add(now, middle(far), box)
}

// points compares every minute with the usual delay of this connection: the
// best fifth of all minutes, which no busy evening can raise.
func (w *watcher) points() []hourPoint {
	w.mu.Lock()
	defer w.mu.Unlock()
	var far, near []int32
	for _, r := range w.records {
		for i, v := range r.MS {
			if v >= 0 {
				far = append(far, int32(v))
			}
			if r.Box[i] >= 0 {
				near = append(near, int32(r.Box[i]))
			}
		}
	}
	out := []hourPoint{}
	if len(far) == 0 {
		return out
	}
	slices.Sort(far)
	slices.Sort(near)
	usual, box := percentile(far, 20), int32(0)
	if len(near) > 0 {
		box = percentile(near, 50)
	}
	for _, r := range w.records {
		p := hourPoint{Hour: r.Hour, Count: len(r.MS), Median: -1}
		var values []int32
		for i, v := range r.MS {
			ms := int32(v)
			if ms >= 0 {
				values = append(values, ms)
			}
			if ms >= 0 && ms-usual < spikeAbove {
				continue
			}
			if ms < 0 {
				p.Lost++
			} else {
				p.Late++
			}
			if b := int32(r.Box[i]); len(near) > 0 && b != boxUnknown && atHome(ms, usual, b, box) {
				p.Home++
			}
		}
		if len(values) > 0 {
			slices.Sort(values)
			p.Median = int(percentile(values, 50))
		}
		out = append(out, p)
	}
	return out
}

func (s *session) watchHours(every time.Duration, quit <-chan struct{}) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		s.Lock()
		on := s.options.Watch
		s.Unlock()
		if on && s.probe != nil && s.exchanged != nil {
			s.hours.round(time.Now(), s.probe, s.router, s.exchanged)
			if time.Since(s.hours.savedAt()) > watchSave {
				s.hours.save()
			}
		}
		select {
		case <-quit:
			return
		case <-ticker.C:
		}
	}
}
func (w *watcher) savedAt() time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.saved
}

// Hours returns the measured hours, oldest first.
func (d *Desktop) Hours() []hourPoint {
	if d.s.hours == nil {
		return []hourPoint{}
	}
	return d.s.hours.points()
}

// EraseHours forgets every measure, on disk included.
func (d *Desktop) EraseHours() error {
	w := d.s.hours
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.records = nil
	if err := os.Remove(w.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
