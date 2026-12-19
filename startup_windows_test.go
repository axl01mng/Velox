package main

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

// Uses its own name: the entry of an installed Velox is never touched.
func TestWindowsStartup(t *testing.T) {
	const name = "Velox-test"
	s := windowsStartup(`C:\Jeux\Velox.exe`, name)
	s.remove()
	defer s.remove()
	if s.state() != "off" || s.remove() != nil {
		t.Fatal(s.state())
	}
	if err := s.write(startupCommand(s.exe)); err != nil || s.state() != "on" {
		t.Fatal(err, s.state())
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, approvedKey, registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	defer k.DeleteValue(name)
	for first, want := range map[byte]string{2: "on", 3: "blocked"} {
		k.SetBinaryValue(name, []byte{first, 0, 0, 0})
		if s.state() != want {
			t.Fatal(first, s.state())
		}
	}
	t.Logf("wifi: %+v", currentWifi())
	if in, out, ok := carried(); ok && in == 0 && out == 0 {
		t.Fatal("counters")
	}
}
