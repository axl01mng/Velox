package main

import (
	"context"
	"encoding/binary"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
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
	var sent atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		conn, err := net.Dial("udp4", "1.1.1.1:53")
		if err != nil {
			return
		}
		defer conn.Close()
		payload := make([]byte, 600)
		for ctx.Err() == nil {
			binary.BigEndian.PutUint32(payload[20:], uint32(sent.Add(1)))
			conn.Write(payload)
			time.Sleep(10 * time.Millisecond)
		}
	}()
	measure := func(step string) *marking {
		before, start := sent.Load(), time.Now()
		found := captureTraffic(ctx)
		rate := float64(sent.Load()-before) / time.Since(start).Seconds()
		if found.Error != "" {
			t.Fatalf("%s: %s", step, found.Error)
		}
		for _, a := range found.Apps {
			if a.Name == name {
				t.Logf("%s: %.1f s, %+v", step, found.Seconds, a)
				if got := float64(a.Sent[0]) / found.Seconds; got < rate*.8 || got > rate*1.2 {
					t.Errorf("%s: %.0f packets per second counted, %.0f sent", step, got, rate)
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
