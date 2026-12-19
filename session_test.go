package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func mockSession(run executor) *session {
	return &session{launch: func(port int, nonce string) bool { go dialWorker(port, nonce, run); return true }}
}

var cfg = settings{1, 1000, 120, []int{1, 2}, 0, false, "", nil}

func TestSession(t *testing.T) {
	var count atomic.Int32
	s := mockSession(func(ps string) bool {
		count.Add(1)
		if !strings.Contains(ps, "-PolicyStore ActiveStore") {
			t.Error("wrong store")
		}
		if count.Load() == 1 && (!strings.Contains(ps, "'GoogleDriveFS.exe'") || !strings.Contains(ps, "'Dropbox.exe'") || !strings.Contains(ps, " 1000000 ") || strings.Contains(ps, "OneDrive")) {
			t.Error("incorrect app or rate")
		}
		if count.Load() == 2 && !strings.Contains(ps, "Remove-NetQosPolicy -Name $n") {
			t.Error("cleanup missing")
		}
		return true
	})
	s.Lock()
	if e := s.start(cfg); e != "" || !s.state.Active || s.state.Until < time.Now().Add(119*time.Minute).UnixMilli() {
		t.Fatal("not active", e)
	}
	if s.start(cfg) != "failed" {
		t.Error("duplicate start")
	}
	s.Unlock()
	s.stop()
	s.stop()
	s.Lock()
	defer s.Unlock()
	if count.Load() != 2 || s.state.Active || s.state.Error != "" {
		t.Fatalf("stop: %+v", s.state)
	}
}
func TestRollback(t *testing.T) {
	for _, fail := range []bool{false, true} {
		var count atomic.Int32
		s := mockSession(func(ps string) bool { count.Add(1); return !fail && strings.Contains(ps, "Remove-NetQosPolicy") })
		want := "failed"
		var calls int32 = 2
		if fail {
			want = "cleanup"
			calls = 3
		}
		if e := s.start(cfg); e != want || s.state.Active || count.Load() != calls {
			t.Error("rollback", e, count.Load())
		}
	}
	s := &session{launch: func(_ int, _ string) bool { return false }}
	if s.start(cfg) != "denied" || s.state.Active {
		t.Error("UAC failure")
	}
}
func TestDisconnect(t *testing.T) {
	a, b := net.Pipe()
	done := make(chan bool, 1)
	go worker(a, "id", func(ps string) bool {
		if strings.Contains(ps, "Remove-NetQosPolicy") {
			done <- true
		}
		return true
	})
	var msg message
	dec := json.NewDecoder(b)
	dec.Decode(&msg)
	json.NewEncoder(b).Encode(cfg)
	dec.Decode(&msg)
	b.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("no cleanup on disconnect")
	}
}
func TestInputs(t *testing.T) {
	for _, c := range []settings{{0, 42, 60, []int{1}, 0, false, "", nil}, {0, 500, 0, []int{1}, 0, false, "", nil}, {0, 500, 30, []int{9}, 0, false, "", nil}, {0, 500, 30, []int{1, 1}, 0, false, "", nil}, {0, 500, 30, []int{}, 0, false, "", nil}, {-1, 500, 60, []int{0}, 0, false, "", nil}} {
		if c.valid() {
			t.Error("invalid allowed")
		}
		if a, b := scripts(c, random()[:32]); a != "" || b != "" {
			t.Error("invalid script")
		}
	}
	if a, _ := scripts(cfg, strings.Repeat(";", 32)); a != "" {
		t.Error("id validation")
	}
}
func TestHTTP(t *testing.T) {
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	for _, tc := range []struct {
		k, origin, method string
		code              int
	}{{"", "http://localhost", "POST", 403}, {"a", "https://bad.example", "POST", 403}, {"a", "http://localhost", "GET", 403}, {"a", "http://localhost", "POST", 204}} {
		r := httptest.NewRequest(tc.method, "http://localhost/api/start", nil)
		r.Header.Set("X-Velox", tc.k)
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler("a", api).ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Error(w.Code)
		}
	}
}
func TestGame(t *testing.T) {
	match := detect(func(s string) bool { return s == "RocketLeague.exe" || s == "qbittorrent.exe" || s == "unrelated.exe" })
	if len(match.Games) != 1 || len(match.Apps) != 1 {
		t.Fatalf("detection: %+v", match)
	}
	c := settings{Rate: 64, Duration: 15, Apps: match.Apps, Game: match.Games[0], Auto: true}
	a, r := scripts(c, random()[:32])
	for _, part := range []string{"'RocketLeague.exe' -IPProtocolMatchCondition UDP -DSCPAction 46", "'qbittorrent.exe' -ThrottleRateActionBitsPerSecond 64000", "-PolicyStore ActiveStore"} {
		if !strings.Contains(a, part) {
			t.Fatal(a)
		}
	}
	if strings.Count(a, "New-NetQosPolicy") != 2 || !strings.Contains(r, "game-0") || strings.Contains(a, "unrelated") {
		t.Fatal("incorrect targets")
	}
	c.Apps = []int{}
	if !c.valid() {
		t.Fatal("single game should work")
	}
	c.Game = len(catalog.Games)
	if c.valid() {
		t.Fatal("game out of range")
	}
	for _, row := range catalog.Games[1:] {
		for _, exe := range row[1:] {
			if !strings.HasSuffix(exe, ".exe") || strings.ContainsAny(exe, "'\\/:;$*?") {
				t.Fatal("unexpected exe", exe)
			}
		}
	}
}
func TestZipSettings(t *testing.T) {
	c := parseConfig(httptest.NewRequest("GET", "/Velox-Windows.zip?profile=0&rate=32&duration=30&game=6&apps=0,1,2,3,4,5,6,7,8&auto=1", nil))
	if !c.valid() || len(c.Apps) != 9 || c.Game != 6 || c.Rate != 32 || !c.Auto {
		t.Fatal(c)
	}
}
