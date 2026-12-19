package main

import "strings"

// hiddenFlag starts Velox near the clock, without its window.
const hiddenFlag = "--hidden"

// startup manages the entry that makes Windows open Velox at sign-in. The
// entry belongs to the current user and needs no administrator rights.
type startup struct {
	exe    string
	read   func() (string, bool) // command stored by Velox, if any
	write  func(string) error
	remove func() error
	// blocked is true when the user turned Velox off in Windows itself.
	blocked func() bool
	exists  func(string) bool
}

func startupCommand(exe string) string { return `"` + exe + `" ` + hiddenFlag }

// startupTarget extracts the program from a stored command.
func startupTarget(command string) string {
	rest, quoted := strings.CutPrefix(command, `"`)
	if !quoted {
		return ""
	}
	path, _, closed := strings.Cut(rest, `"`)
	if !closed {
		return ""
	}
	return path
}

// state is on, off or blocked. An entry left for another copy counts as on:
// Windows does open Velox.
func (s *startup) state() string {
	if _, found := s.read(); !found {
		return "off"
	}
	if s.blocked() {
		return "blocked"
	}
	return "on"
}

// repair follows Velox.exe after the user moved it. Another copy that still
// exists keeps the entry.
func (s *startup) repair() {
	command, found := s.read()
	if found && !s.exists(startupTarget(command)) {
		s.write(startupCommand(s.exe))
	}
}

// Startup tells whether Windows opens Velox at sign-in.
func (d *Desktop) Startup() string {
	if d.startup == nil {
		return "unavailable"
	}
	return d.startup.state()
}

// SetStartup adds or removes the entry, then returns the new state.
func (d *Desktop) SetStartup(on bool) (string, error) {
	if d.startup == nil {
		return "unavailable", nil
	}
	var err error
	if on {
		err = d.startup.write(startupCommand(d.startup.exe))
	} else {
		err = d.startup.remove()
	}
	return d.startup.state(), err
}
