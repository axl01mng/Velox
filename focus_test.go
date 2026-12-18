package main

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func focusSample() settings {
	return settings{Focus: "Discord.exe", Apps: []int{0}, Profile: 0, Auto: true, Rate: 64, Duration: 15}
}
func TestFocusSafety(t *testing.T) {
	for _, name := range []string{"*.exe", "A.exe;echo", "A.exe'", "A$B.exe", "A/B.exe", "C:\\Bad.exe", "a\n.exe", "svchost.exe", "Velox.exe", "a.exe.ps1", "a[1].exe", "a+.cmd", "..exe"} {
		c := focusSample()
		c.Focus = name
		if c.valid() {
			t.Errorf("accepted %q", name)
		}
		a, r := scripts(c, random()[:32])
		if a != "" || r != "" {
			t.Errorf("script for %q", name)
		}
	}
	for _, name := range []string{"7-zip.exe", "Mon programme (x64).exe", "Música.EXE", "client_win64-shipping.exe"} {
		if !focusName(name) {
			t.Error("name rejected", name)
		}
	}
	c := focusSample()
	c.Focus = "ONEDRIVE.EXE"
	if c.valid() {
		t.Fatal("target throttled")
	}
	c = focusSample()
	c.Game = 2
	if c.valid() {
		t.Fatal("two priority targets")
	}
	c = focusSample()
	c.Apps = []int{}
	if !c.valid() {
		t.Fatal("focus only")
	}
}
func TestFocus(t *testing.T) {
	var calls atomic.Int32
	s := mockSession(func(ps string) bool {
		calls.Add(1)
		if strings.Contains(ps, "New-NetQosPolicy") {
			for _, k := range []string{"-IPProtocolMatchCondition UDP -DSCPAction 46", "-IPProtocolMatchCondition TCP -DSCPAction 34", "'OneDrive.exe' -ThrottleRateActionBitsPerSecond 64000", "RGlzY29yZC5leGU="} {
				if !strings.Contains(ps, k) {
					t.Error("script", k)
				}
			}
		} else if !strings.Contains(ps, "-focus-TCP") || !strings.Contains(ps, "-focus-UDP") {
			t.Error("missing cleanup")
		}
		return true
	})
	var running atomic.Bool
	s.list = func() ([]string, error) {
		if running.Load() {
			return []string{"DISCORD.exe"}, nil
		}
		return nil, nil
	}
	c := focusSample()
	if e := s.start(c); e != "closed" || calls.Load() != 0 {
		t.Fatal("accepted dead process", e)
	}
	running.Store(true)
	s.Lock()
	if e := s.start(c); e != "" {
		t.Fatal(e)
	}
	conn := s.socket
	s.Unlock()
	if n, ok := s.checkFocus(conn, c.Focus, 0); n != 0 || !ok {
		t.Fatal("closed early")
	}
	running.Store(false)
	n, ok := s.checkFocus(conn, c.Focus, 0)
	if n != 1 || !ok {
		t.Fatal("missing grace period")
	}
	if _, ok = s.checkFocus(conn, c.Focus, n); ok {
		t.Fatal("still running")
	}
	s.Lock()
	if s.state.Active || s.socket != nil || calls.Load() != 2 || s.state.Error != "" {
		t.Fatal("cleanup failed", s.state)
	}
	s.Unlock()
}
func TestFocusExitDuringApproval(t *testing.T) {
	s := mockSession(func(ps string) bool { t.Error("ran after target exit"); return true })
	var calls atomic.Int32
	s.list = func() ([]string, error) {
		if calls.Add(1) == 1 {
			return []string{"Discord.exe"}, nil
		}
		return nil, nil
	}
	if s.start(focusSample()) != "closed" {
		t.Fatal("app gone after UAC")
	}
}
func TestPingEndpoint(t *testing.T) {
	s := &session{probe: func() (uint32, error) { return 0, nil }}
	request := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://localhost/api/ping", strings.NewReader("{}"))
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	if w := request(); w.Code != 200 || !strings.Contains(w.Body.String(), "\"ms\":0") {
		t.Fatal(w)
	}
	if w := request(); w.Code != 429 {
		t.Fatal("missing limit")
	}
	s.lastProbe = time.Time{}
	s.probe = func() (uint32, error) { return 0, fmt.Errorf("timeout") }
	if w := request(); w.Code != 504 || strings.Contains(w.Body.String(), "\"ms\"") {
		t.Fatal("timeout counted as reply")
	}
}
