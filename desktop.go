package main

import (
	"errors"
	"sync/atomic"
	"time"
)

// Desktop exposes only the operations used by the bundled interface. No
// URL, shell command, destination address or file path is accepted from JS.
type Desktop struct {
	s        *session
	save     func(string) (bool, error)
	updates  *updateService
	updating bool        // protected by s.Mutex
	language string      // file that keeps the choice of the user
	leaving  atomic.Bool // the user really wants to quit
	startup  *startup
	// asleep is true after a hidden start, until the window first appears.
	asleep func() bool
}

type applicationList struct {
	Names []string   `json:"names"`
	Plan  *focusPlan `json:"plan"`
}
type pingReply struct {
	Code int     `json:"code"`
	MS   *uint32 `json:"ms,omitempty"`
}

func (d *Desktop) Status() result {
	quiet := d.asleep != nil && d.asleep()
	d.s.Lock()
	defer d.s.Unlock()
	snapshot := d.s.state
	snapshot.OpenFocus = d.s.focusPlan != nil
	snapshot.Quiet = quiet
	if !snapshot.Active {
		snapshot.Game = d.s.game
	}
	return snapshot
}

func (d *Desktop) Start(c settings) result {
	s := d.s
	s.Lock()
	defer s.Unlock()
	if s.closing || d.updating || !c.valid() {
		return result{Error: "failed"}
	}
	if !s.state.Active {
		s.state.Error = s.start(c)
	}
	return s.state
}

func (d *Desktop) Stop() result {
	d.s.stop()
	return d.Status()
}

func (d *Desktop) Apps() (applicationList, error) {
	names, err := d.s.list()
	if err != nil {
		return applicationList{}, errors.New("liste indisponible")
	}
	return applicationList{names, d.s.focusPlan}, nil
}

func (d *Desktop) Detect() (detection, error) {
	return d.s.scan()
}

func (d *Desktop) Ping() pingReply {
	s := d.s
	if s.probe == nil {
		return pingReply{Code: 503}
	}
	s.probeLock.Lock()
	if time.Since(s.lastProbe) < 25*time.Millisecond {
		s.probeLock.Unlock()
		return pingReply{Code: 429}
	}
	s.lastProbe = time.Now()
	s.probeLock.Unlock()
	ms, err := s.probe()
	if err != nil {
		return pingReply{Code: 504}
	}
	return pingReply{Code: 200, MS: &ms}
}

func (d *Desktop) SaveCSV(data string) (bool, error) {
	if len(data) < 16 || len(data) > 128*1024 || d.save == nil {
		return false, errors.New("export invalide")
	}
	return d.save(data)
}

// Prevent new rules from being installed once the close has been accepted.
func (d *Desktop) closeRequested(confirm func() bool) bool {
	s := d.s
	if !s.TryLock() {
		return false
	}
	if s.closing {
		s.Unlock()
		return true
	}
	active := s.state.Active
	s.Unlock()
	if active && !confirm() {
		return false
	}
	s.Lock()
	defer s.Unlock()
	if !active && s.state.Active {
		return false
	}
	s.closing = true
	return true
}
