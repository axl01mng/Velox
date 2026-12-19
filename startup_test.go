package main

import (
	"encoding/binary"
	"errors"
	"testing"
)

func TestStartup(t *testing.T) {
	command, blocked, present := "", false, map[string]bool{`C:\Jeux\Velox.exe`: true}
	s := &startup{exe: `C:\Jeux\Velox.exe`,
		read:    func() (string, bool) { return command, command != "" },
		write:   func(c string) error { command = c; return nil },
		remove:  func() error { command = ""; return nil },
		blocked: func() bool { return blocked },
		exists:  func(path string) bool { return present[path] }}
	d := &Desktop{s: &session{}}
	if d.Startup() != "unavailable" {
		t.Fatal("state without Windows")
	}
	d.startup = s
	s.repair()
	if command != "" || d.Startup() != "off" {
		t.Fatal("repair must not turn the option on")
	}
	if state, err := d.SetStartup(true); state != "on" || err != nil || command != `"C:\Jeux\Velox.exe" --hidden` {
		t.Fatal(state, err, command)
	}
	if blocked = true; d.Startup() != "blocked" {
		t.Fatal("Windows has the last word")
	}
	blocked = false
	// A test copy must not steal the entry of a program that still exists.
	s.exe = `D:\Essai\Velox.exe`
	if s.repair(); startupTarget(command) != `C:\Jeux\Velox.exe` {
		t.Fatal(command)
	}
	delete(present, `C:\Jeux\Velox.exe`)
	if s.repair(); startupTarget(command) != `D:\Essai\Velox.exe` {
		t.Fatal(command)
	}
	if state, _ := d.SetStartup(false); state != "off" {
		t.Fatal(state)
	}
	s.write = func(string) error { return errors.New("refused") }
	if state, err := d.SetStartup(true); state != "off" || err == nil {
		t.Fatal(state, err)
	}
	for _, c := range []string{"", "Velox.exe --hidden", `"C:\Velox.exe`} {
		if startupTarget(c) != "" {
			t.Fatal(c)
		}
	}
}

func TestQuietStart(t *testing.T) {
	d := &Desktop{s: &session{}}
	if d.Status().Quiet {
		t.Fatal("normal start")
	}
	hidden := true
	d.asleep = func() bool { return hidden }
	if !d.Status().Quiet {
		t.Fatal("hidden start")
	}
	if hidden = false; d.Status().Quiet {
		t.Fatal("opened window")
	}
}

func TestWifi(t *testing.T) {
	raw := make([]byte, 24+2*272)
	put := func(at int, v uint32) { binary.LittleEndian.PutUint32(raw[at:], v) }
	put(4, 74)
	put(20, 2)
	weak, strong := int32(-81), int32(-52)
	put(24+4, 2437)
	put(24+12, uint32(weak))
	put(24+272+4, 5955000) // in kHz, as the documentation says
	put(24+272+12, uint32(strong))
	if w, ok := readQuality(raw); !ok || w != (wifiInfo{State: "ok", Signal: 74, Band: "6"}) {
		t.Fatal(w, ok)
	}
	put(20, 1)
	if w, _ := readQuality(raw[:24+16]); w.Band != "2.4" {
		t.Fatal(w)
	}
	if _, ok := readQuality(raw[:30]); ok {
		t.Fatal("short answer accepted")
	}
	for _, c := range []struct {
		channel uint32
		six     bool
		band    string
	}{{6, true, "2.4"}, {5, true, ""}, {5, false, "2.4"}, {36, true, "5"}, {149, true, ""}, {149, false, "5"}, {20, false, ""}, {0, false, ""}} {
		if got := bandOfChannel(c.channel, c.six); got != c.band {
			t.Fatal(c, got)
		}
	}
	if signalOf(-100) != 0 || signalOf(-75) != 50 || signalOf(-30) != 100 || signalOf(-120) != 0 {
		t.Fatal("signal scale")
	}
	link := linkInfo{Kind: "ethernet", Mbps: 1000}
	s := &session{link: func() linkInfo { return link }, wifi: func() wifiInfo { return wifiInfo{State: "ok", Signal: 40, Band: "2.4"} }}
	d := &Desktop{s: s}
	if d.Wifi().State != "none" {
		t.Fatal("cable")
	}
	link = linkInfo{Kind: "wifi", Mbps: 72}
	if w := d.Wifi(); w.Signal != 40 || w.Mbps != 72 {
		t.Fatal(w)
	}
}
