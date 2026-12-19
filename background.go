package main

import (
	"slices"
	"strings"
	"time"
)

// desktopOptions are the choices that Go must know while the window sleeps.
type desktopOptions struct {
	Tray    bool `json:"tray"`    // icon and live latency near the clock
	Keep    bool `json:"keep"`    // closing the window keeps Velox running
	Suggest bool `json:"suggest"` // offer the Focus when a known game starts
	Watch   bool `json:"watch"`   // measure one minute after the other
}

func (d *Desktop) SetOptions(o desktopOptions) {
	d.s.Lock()
	d.s.options = o
	if !o.Suggest {
		d.s.game = ""
	}
	d.s.Unlock()
}

// stays tells whether closing the window only hides it.
func (d *Desktop) stays() bool {
	if !d.s.TryLock() {
		return false
	}
	defer d.s.Unlock()
	return d.s.options.Tray && d.s.options.Keep && !d.s.closing && !d.updating
}

// GameSeen tells that the user answered the proposal.
func (d *Desktop) GameSeen() {
	d.s.Lock()
	d.s.game = ""
	d.s.Unlock()
}

func gameName(exe string) string {
	for i, game := range catalog.Games {
		if i > 0 && slices.ContainsFunc(game[1:], func(name string) bool { return strings.EqualFold(name, exe) }) {
			return game[0]
		}
	}
	return ""
}

// spotGames remembers which known games run, and proposes each new one once.
// It never starts anything.
func (s *session) spotGames(running map[string]bool) (proposed string) {
	s.Lock()
	on := s.options.Suggest
	s.Unlock()
	if !on || s.list == nil {
		clear(running)
		return ""
	}
	names, err := s.list()
	if err != nil {
		return ""
	}
	now := map[string]string{}
	for _, exe := range names {
		if gameName(exe) != "" {
			now[strings.ToLower(exe)] = exe
		}
	}
	s.Lock()
	defer s.Unlock()
	for key := range running {
		if now[key] == "" {
			delete(running, key)
		}
	}
	if s.game != "" && now[strings.ToLower(s.game)] == "" {
		s.game = ""
	}
	for key, exe := range now {
		if running[key] {
			continue
		}
		running[key] = true
		if !s.state.Active && !s.closing && proposed == "" {
			s.game, proposed = exe, exe
		}
	}
	return proposed
}

// background runs until Velox quits, whatever the state of its window.
func (s *session) background(quit <-chan struct{}, propose func(exe string)) {
	running := map[string]bool{}
	ticker := time.NewTicker(6 * time.Second)
	defer ticker.Stop()
	for {
		if exe := s.spotGames(running); exe != "" {
			propose(exe)
		}
		select {
		case <-quit:
			return
		case <-ticker.C:
		}
	}
}
