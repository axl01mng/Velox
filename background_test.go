package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGameProposal(t *testing.T) {
	names := []string{"Discord.exe"}
	s := &session{list: func() ([]string, error) { return names, nil }}
	d, running := &Desktop{s: s}, map[string]bool{}
	names = append(names, "CS2.exe")
	if s.spotGames(running) != "" || d.Status().Game != "" {
		t.Fatal("proposed without consent")
	}
	d.SetOptions(desktopOptions{Suggest: true})
	if s.spotGames(running) != "CS2.exe" || d.Status().Game != "CS2.exe" || gameName("CS2.exe") != "Counter-Strike 2" {
		t.Fatal("not proposed")
	}
	if s.spotGames(running) != "" || d.Status().Game == "" {
		t.Fatal("proposed twice, or forgotten before an answer")
	}
	d.GameSeen()
	if s.spotGames(running) != "" || d.Status().Game != "" {
		t.Fatal("proposed after the answer")
	}
	// A failed scan is not the end of the game.
	s.list = func() ([]string, error) { return nil, errors.New("busy") }
	s.spotGames(running)
	s.list = func() ([]string, error) { return names, nil }
	if s.spotGames(running) != "" {
		t.Fatal("proposed again after a failed scan")
	}
	names = names[:1]
	s.spotGames(running)
	names = append(names, "cs2.exe")
	if s.spotGames(running) != "cs2.exe" {
		t.Fatal("second launch ignored")
	}
	names = names[:1]
	if s.spotGames(running); d.Status().Game != "" {
		t.Fatal("proposal left after the game ended")
	}
	// Nothing to offer while a priority is already active.
	s.state.Active = true
	names = append(names, "dota2.exe")
	if s.spotGames(running) != "" {
		t.Fatal("proposed during a session")
	}
	s.state.Active = false
	if s.spotGames(running) != "" {
		t.Fatal("proposed late")
	}
}

func TestStays(t *testing.T) {
	s := &session{}
	d := &Desktop{s: s}
	for _, c := range []struct {
		o    desktopOptions
		want bool
	}{{desktopOptions{}, false}, {desktopOptions{Keep: true}, false}, {desktopOptions{Tray: true}, false}, {desktopOptions{Tray: true, Keep: true}, true}} {
		if d.SetOptions(c.o); d.stays() != c.want {
			t.Fatal(c)
		}
	}
	d.updating = true
	if d.stays() {
		t.Fatal("an update must be able to quit")
	}
}

func TestTrayText(t *testing.T) {
	t.Cleanup(func() { english.Store(false) })
	now := time.Now()
	calm := trayState{MS: 23}
	busy := trayState{MS: boxLost, Active: true, Focus: "cs2.exe", Until: now.Add(12*time.Minute + 5*time.Second)}
	if got := calm.tip(now); got != "Velox · 23 ms" {
		t.Fatal(got)
	}
	if got := (trayState{MS: boxUnknown}).tip(now); got != "Velox" {
		t.Fatal(got)
	}
	if got := busy.tip(now); got != "Velox · Pas de réponse\nFocus Counter-Strike 2 · encore 13 min" {
		t.Fatal(got)
	}
	english.Store(true)
	if got := busy.tip(now); got != "Velox · No reply\nFocus Counter-Strike 2 · 13 min left" {
		t.Fatal(got)
	}
	busy.Focus = strings.Repeat("é", 150) + ".exe"
	if got := busy.tip(now); len([]rune(got)) != 120 {
		t.Fatal(len([]rune(got)))
	}
	if got := (&sessionReport{Count: 900, Lost: 14, Spikes: 3, Median: 24}).summary(); got != "Median 24 ms, 3 spikes, 1.6% lost." {
		t.Fatal(got)
	}
	english.Store(false)
	if got := (&sessionReport{Count: 900, Lost: 14, Spikes: 3, Median: 24}).summary(); got != "24 ms de médiane, 3 pics, 1,6 % de pertes." {
		t.Fatal(got)
	}
	if got := (&sessionReport{Count: 900, Median: 24}).summary(); got != "24 ms de médiane, connexion stable." {
		t.Fatal(got)
	}
}

// The digits are compared as text, which also documents how they look.
func TestDrawDelay(t *testing.T) {
	text := func(ms int32, size int) string {
		img := drawDelay(ms, size)
		if len(img) != size*size*4 {
			t.Fatal(len(img))
		}
		var b strings.Builder
		for y := range size {
			for x := range size {
				p := img[(y*size+x)*4:]
				b.WriteByte(map[bool]byte{true: '#', false: '.'}[p[3] == 255 && int(p[0])+int(p[1])+int(p[2]) > 200])
			}
			b.WriteByte('\n')
		}
		return b.String()
	}
	want := strings.Join([]string{
		"................", "................",
		".######.######..", ".######.######..",
		".....##.....##..", ".....##.....##..", ".....##.....##..",
		".######.######..", ".######.######..",
		".##.........##..", ".##.........##..", ".##.........##..",
		".######.######..", ".######.######..",
		"................", "................", ""}, "\n")
	if got := text(23, 16); got != want {
		t.Fatalf("\n%s", got)
	}
	seen := map[string]int32{}
	for _, size := range []int{16, 20, 24, 32, 40} {
		clear(seen)
		for ms := int32(-1); ms < 1000; ms++ {
			s := text(ms, size)
			if other, same := seen[s]; same {
				t.Fatalf("%d and %d look the same at %d px:\n%s", ms, other, size, s)
			}
			seen[s] = ms
		}
		if text(5000, size) != text(999, size) {
			t.Fatal("overflow")
		}
	}
}

func TestTraySnapshot(t *testing.T) {
	calls := 0
	s := &session{probe: func() (uint32, error) { calls++; return 12, nil }}
	d := &Desktop{s: s}
	if st, on := s.traySnapshot(50, true); on || st.MS != boxUnknown || calls != 0 {
		t.Fatal("measured while off", st)
	}
	d.SetOptions(desktopOptions{Tray: true})
	if st, on := s.traySnapshot(boxUnknown, true); !on || st.MS != 12 || calls != 1 {
		t.Fatal(st)
	}
	if st, _ := s.traySnapshot(12, false); st.MS != 12 || calls != 1 {
		t.Fatal("probed too often", st)
	}
	s.tracker = sampled(8, 9)
	if st, _ := s.traySnapshot(12, true); st.MS != 9 || calls != 1 {
		t.Fatal("duplicate probe during a session", st)
	}
	s.tracker = nil
	s.probe = func() (uint32, error) { return 0, errors.New("timeout") }
	if st, _ := s.traySnapshot(12, true); st.MS != boxLost {
		t.Fatal(st)
	}
}

func TestLanguage(t *testing.T) {
	t.Cleanup(func() { english.Store(false) })
	path := filepath.Join(t.TempDir(), languageFile)
	for system, want := range map[string]bool{"fr-FR": false, "fr-CA": false, "FR": false, "en-US": true, "de-DE": true} {
		if startLanguage(path, system); english.Load() != want {
			t.Fatal(system)
		}
	}
	d := &Desktop{language: path}
	if d.SetLanguage("de") == nil || d.SetLanguage("fr") != nil {
		t.Fatal("language")
	}
	// The choice of the user comes before the language of Windows.
	if startLanguage(path, "en-US"); say("oui", "yes") != "oui" {
		t.Fatal("choice forgotten")
	}
	os.WriteFile(path, []byte("damaged"), 0600)
	if startLanguage(path, "en-US"); say("oui", "yes") != "yes" {
		t.Fatal("damaged choice")
	}
	var served string
	h := localized(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { served = r.URL.Path }))
	for _, c := range []struct {
		en         bool
		path, want string
	}{{true, "/", "/en/"}, {true, "/index.html", "/en/"}, {true, "/style.css", "/style.css"}, {false, "/", "/"}} {
		english.Store(c.en)
		r := httptest.NewRequest("GET", c.path, nil)
		if h.ServeHTTP(nil, r); served != c.want || r.URL.Path != c.path {
			t.Fatal(c, served)
		}
	}
}

func TestGameServer(t *testing.T) {
	for addr, want := range map[string]bool{"155.133.226.71": true, "2a00:1450::1": true, "192.168.1.1": false, "10.0.0.1": false, "127.0.0.1": false,
		"169.254.1.1": false, "100.64.0.1": false, "100.128.0.1": true, "0.1.2.3": false, "224.0.0.1": false, "255.255.255.255": false, "fe80::1": false, "fd00::1": false, "::1": false} {
		if publicHost(netip.MustParseAddr(addr)) != want {
			t.Error(addr)
		}
	}
	calls := 0
	var failure error
	s := &session{host: func(netip.Addr) (uint32, error) { calls++; return uint32(20 + calls), failure }}
	apps := []tally{{Name: "chrome.exe", Peer: "142.250.1.1"}, {Name: "cs2.exe", Peer: "155.133.226.71"}, {Name: "Discord.exe", Peer: "162.159.1.1"}, {Name: "dota2.exe"}}
	if r := s.reachServer(apps, ""); r == nil || *r != (gameServer{"cs2.exe", "ok", 23}) || calls != 5 {
		t.Fatalf("%+v %d", r, calls)
	}
	if r := s.reachServer(apps, "discord.exe"); r == nil || r.App != "Discord.exe" {
		t.Fatalf("%+v", r)
	}
	calls, failure = 0, errors.New("timeout")
	if r := s.reachServer(apps, ""); r.State != "silent" || r.MS != 0 || calls != 2 {
		t.Fatalf("%+v %d", r, calls)
	}
	apps[1].Peer = "2a00:1450::1"
	if r := s.reachServer(apps, ""); r.State != "unsupported" {
		t.Fatalf("%+v", r)
	}
	for _, peer := range []string{"", "192.168.1.1", "not an address"} {
		apps[1].Peer = peer
		if r := s.reachServer(apps, ""); r != nil {
			t.Fatalf("%q: %+v", peer, r)
		}
	}
}

func TestMainPeer(t *testing.T) {
	r := record(1)
	at := time.Duration(0)
	send := func(n int, data func() []byte) {
		for range n {
			at += time.Millisecond
			r.packet(0, at, frame(1, data()))
		}
	}
	const game, voice = "155.133.226.71", "162.159.1.1"
	send(300, func() []byte { return ipPacket(voice, here, 17, 0, 500, 50000, 200) }) // one way only
	send(60, func() []byte { return ipPacket(here, game, 17, 0, 50000, 27015, 100) })
	send(80, func() []byte { return ipPacket(game, here, 17, 0, 27015, 50000, 400) })
	send(90, func() []byte { return ipPacket(here, there, 17, 0, 50000, 53, 90) })
	send(90, func() []byte { return ipPacket(there, here, 17, 0, 53, 50000, 90) })
	send(90, func() []byte { return ipPacket(here, there, 6, 0, 50002, 443, 90) })
	send(90, func() []byte { return ipPacket(there, here, 6, 0, 443, 50002, 90) })
	apps, _, err := analyse(r, owners, local)
	if err != nil || len(apps) != 2 {
		t.Fatal(apps, err)
	}
	for _, a := range apps {
		if want := map[string]string{"chrome.exe": game, "backup.exe": ""}[a.Name]; a.Peer != want {
			t.Errorf("%s: %q", a.Name, a.Peer)
		}
	}
}

func TestOwnGames(t *testing.T) {
	open := []string{"cs2.exe", "javaw.exe", "dota2.exe"}
	s := &session{list: func() ([]string, error) { return open, nil }}
	d := &Desktop{s: s}
	d.SetOptions(desktopOptions{Suggest: true, Games: []string{"JavaW.exe", `..\evil.exe`, "svchost.exe"}, Skip: []string{"CS2.exe"}, Up: -5})
	if len(s.options.Games) != 1 || s.options.Up != 0 {
		t.Fatal(s.options)
	}
	if !s.plays("javaw.exe") || !s.plays("cs2.exe") || s.plays("notepad.exe") {
		t.Fatal("games of the user")
	}
	seen := map[string]bool{}
	first := s.spotGames(seen)
	if first != "javaw.exe" && first != "dota2.exe" {
		t.Fatal(first)
	}
	// A game already open is not proposed again when the user changes the lists,
	// and a refused game is no longer pending.
	open = append(open, "notepad.exe")
	s.spotGames(seen)
	d.SetOptions(desktopOptions{Suggest: true, Games: []string{"notepad.exe"}, Skip: []string{first}})
	if got := s.spotGames(seen); got != "" || s.game != "" {
		t.Fatal(got, s.game)
	}
	// It is at its next start.
	open = open[:3]
	s.spotGames(seen)
	open = append(open, "notepad.exe")
	if got := s.spotGames(seen); got != "notepad.exe" {
		t.Fatal(got)
	}
	if gameTitle("cs2.exe") != "Counter-Strike 2" || gameTitle("javaw.exe") != "javaw" || gameTitle(".exe") != ".exe" {
		t.Fatal("titles")
	}
	many := make([]string, 100)
	for i := range many {
		many[i] = "jeu" + string(rune('a'+i%26)) + ".exe"
	}
	if d.SetOptions(desktopOptions{Games: many}); len(s.options.Games) != maxGames {
		t.Fatal(len(s.options.Games))
	}
}
