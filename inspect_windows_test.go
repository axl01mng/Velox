package main

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Runs the real Windows tools. Needs an administrator and VELOX_WINDOWS=1,
// which the test workflow sets on its disposable machine.
func TestWindowsCapture(t *testing.T) {
	if os.Getenv("VELOX_WINDOWS") != "1" {
		t.Skip("VELOX_WINDOWS not set")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Base(self)
	t.Logf("link: %+v", currentLink())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		conn, err := net.Dial("udp4", "1.1.1.1:53")
		if err != nil {
			return
		}
		defer conn.Close()
		for ctx.Err() == nil {
			conn.Write(make([]byte, 600))
			time.Sleep(10 * time.Millisecond)
		}
	}()
	measure := func(step string) *marking {
		found := captureTraffic(ctx)
		if found.Error != "" {
			t.Fatalf("%s: %s", step, found.Error)
		}
		for _, a := range found.Apps {
			if a.Name == name {
				t.Logf("%s: %.1f s, %+v", step, found.Seconds, a)
				if a.Sent[0] < 200 || a.Up < 100_000 {
					t.Errorf("%s: missing packets", step)
				}
				return checkMarking(found.Apps, name)
			}
		}
		t.Fatalf("%s: %s not found in %+v", step, name, found.Apps)
		return nil
	}
	if m := measure("without Focus"); m.State != "none" {
		t.Errorf("marked without Focus: %+v", m)
	}
	c := settings{Focus: name, Rate: 128, Duration: 15, Apps: []int{0}, Extra: []string{"velox-extra.exe"}}
	add, remove := scripts(c, random()[:32])
	if add == "" || !powershell(add) {
		t.Fatal("rules refused")
	}
	defer func() {
		if !powershell(remove) {
			t.Error("cleanup")
		}
	}()
	if m := measure("with Focus"); m.State != "ok" {
		t.Errorf("Windows does not mark the packets: %+v", m)
	}
}
