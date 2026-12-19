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
	// Programs that the user treats as games, and known games to leave alone.
	Games []string `json:"games"`
	Skip  []string `json:"skip"`
	// Best speeds that the tests measured, in kbit/s, or 0.
	Up   int64 `json:"up"`
	Down int64 `json:"down"`
}

const maxGames = 64

func anyName(list []string, exe string) bool {
	return slices.ContainsFunc(list, func(name string) bool { return strings.EqualFold(name, exe) })
}

func (d *Desktop) SetOptions(o desktopOptions) {
	refused := func(name string) bool { return !focusName(name) }
	o.Games, o.Skip = slices.DeleteFunc(o.Games, refused), slices.DeleteFunc(o.Skip, refused)
	o.Games, o.Skip = o.Games[:min(maxGames, len(o.Games))], o.Skip[:min(maxGames, len(o.Skip))]
	o.Up, o.Down = max(0, o.Up), max(0, o.Down)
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

// gameTitle also names the games that the user added.
func gameTitle(exe string) string {
	if name := gameName(exe); name != "" {
		return name
	}
	return trimExe(exe)
}
func trimExe(name string) string {
	if n := len(name) - 4; n > 0 && strings.EqualFold(name[n:], ".exe") {
		return name[:n]
	}
	return name
}

// plays tells whether a program is a game, for the catalog or for the user.
func (s *session) plays(exe string) bool {
	s.Lock()
	defer s.Unlock()
	return gameName(exe) != "" || anyName(s.options.Games, exe)
}

// spotGames remembers which programs run, and proposes each new game once. A
// program already open when the user adds it waits for its next start.
// It never starts anything.
func (s *session) spotGames(running map[string]bool) (proposed string) {
	s.Lock()
	on, games, skip := s.options.Suggest, s.options.Games, s.options.Skip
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
		now[strings.ToLower(exe)] = exe
	}
	wanted := func(exe string) bool {
		return (gameName(exe) != "" || anyName(games, exe)) && !anyName(skip, exe)
	}
	s.Lock()
	defer s.Unlock()
	for key := range running {
		if now[key] == "" {
			delete(running, key)
		}
	}
	if s.game != "" && (now[strings.ToLower(s.game)] == "" || !wanted(s.game)) {
		s.game = ""
	}
	for key, exe := range now {
		if running[key] {
			continue
		}
		running[key] = true
		if wanted(exe) && !s.state.Active && !s.closing && proposed == "" {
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
