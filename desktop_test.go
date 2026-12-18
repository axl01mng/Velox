package main

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestDesktopLifecycle(t *testing.T) {
	s := mockSession(func(string) bool { return true })
	s.list = func() ([]string, error) { return []string{"Discord.exe", "OneDrive.exe"}, nil }
	s.scan = func() (detection, error) { return detection{Apps: []int{0}}, nil }
	s.focusPlan = &focusPlan{1, 30, true}
	d := &Desktop{s: s}
	if !d.Status().OpenFocus {
		t.Fatal("missing Focus landing")
	}
	list, err := d.Apps()
	if err != nil || len(list.Names) != 2 || list.Plan.Minutes != 30 {
		t.Fatal(list, err)
	}
	if found, err := d.Detect(); err != nil || len(found.Apps) != 1 {
		t.Fatal(found, err)
	}
	if v := d.Start(settings{}); v.Active || v.Error != "failed" {
		t.Fatal("unvalidated settings")
	}
	if v := d.Start(focusSample()); !v.Active || v.Config.Focus != "Discord.exe" {
		t.Fatal(v)
	}
	if d.closeRequested(func() bool { return false }) || !d.Status().Active {
		t.Fatal("close cancelled")
	}
	if !d.closeRequested(func() bool { return true }) {
		t.Fatal("close refused")
	}
	if v := d.Stop(); v.Active || v.Error != "" {
		t.Fatal("not stopped", v)
	}
	if d.Start(cfg).Active {
		t.Fatal("rules installed after close")
	}
}
func TestDesktopExport(t *testing.T) {
	called := false
	d := &Desktop{save: func(body string) (bool, error) { called = true; return true, nil }}
	if _, err := d.SaveCSV(strings.Repeat("x", 130*1024)); err == nil || called {
		t.Fatal("oversized export")
	}
	if ok, err := d.SaveCSV("\ufeffDate UTC;Test;Méthode;Ping\r\n"); err != nil || !ok || !called {
		t.Fatal("export failed")
	}
}
func TestDesktopPing(t *testing.T) {
	s := &session{probe: func() (uint32, error) { return 21, nil }}
	d := &Desktop{s: s}
	if r := d.Ping(); r.Code != 200 || r.MS == nil || *r.MS != 21 {
		t.Fatal("ping failed", r)
	}
	if d.Ping().Code != 429 {
		t.Fatal("missing rate limit")
	}
	s.lastProbe = time.Time{}
	s.probe = func() (uint32, error) { return 0, errors.New("timeout") }
	if r := d.Ping(); r.Code != 504 || r.MS != nil {
		t.Fatal("timeout appears as zero", r)
	}
}
