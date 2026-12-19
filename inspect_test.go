package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"math/rand/v2"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"
)

const here, here6, there, there6 = "192.168.1.20", "2a01:cb00::20", "142.250.1.1", "2a00:1450::1"

var serial uint32

// ipPacket builds headers, then a unique payload padded up to size bytes.
func ipPacket(src, dst string, proto, dscp uint8, from, to uint16, size int) []byte {
	a, b := netip.MustParseAddr(src), netip.MustParseAddr(dst)
	var h []byte
	if a.Is4() {
		h = make([]byte, 20)
		h[0], h[1], h[9] = 0x45, dscp<<2|1, proto
		binary.BigEndian.PutUint16(h[2:], uint16(size))
		copy(h[12:], a.AsSlice())
		copy(h[16:], b.AsSlice())
	} else {
		h = make([]byte, 40)
		binary.BigEndian.PutUint32(h, 6<<28|uint32(dscp)<<22)
		binary.BigEndian.PutUint16(h[4:], uint16(size-40))
		h[6] = proto
		copy(h[8:], a.AsSlice())
		copy(h[24:], b.AsSlice())
	}
	h = binary.BigEndian.AppendUint16(h, from)
	h = binary.BigEndian.AppendUint16(h, to)
	h = append(h, make([]byte, size-len(h))...)
	// Past the ports: the TCP sequence, or the start of the UDP payload.
	serial++
	binary.BigEndian.PutUint32(h[len(h)-size+map[bool]int{true: 20, false: 40}[a.Is4()]+map[bool]int{true: 4, false: 8}[proto == 6]:], serial)
	return h
}
func frame(link uint16, ip []byte) []byte {
	ether := []byte{8, 0}
	if ip[0]>>4 == 6 {
		ether = []byte{0x86, 0xDD}
	}
	switch link {
	case 1:
		return append(append(make([]byte, 12), ether...), ip...)
	case 105:
		h := make([]byte, 26, 34)
		h[0] = 0x88
		return append(append(append(h, 0xAA, 0xAA, 3, 0, 0, 0), ether...), ip...)
	}
	return ip
}
func vlan(ip []byte) []byte {
	return append(append(make([]byte, 12), 0x81, 0, 0, 5, 8, 0), ip...)
}

type recording struct{ bytes.Buffer }

func (r *recording) block(kind uint32, body []byte) {
	for len(body)%4 != 0 {
		body = append(body, 0)
	}
	size := uint32(len(body) + 12)
	b := binary.LittleEndian.AppendUint32(nil, kind)
	b = binary.LittleEndian.AppendUint32(b, size)
	r.Write(binary.LittleEndian.AppendUint32(append(b, body...), size))
}
func record(links ...uint16) *recording {
	r := &recording{}
	r.block(0x0A0D0D0A, append([]byte{0x4D, 0x3C, 0x2B, 0x1A, 1, 0, 0, 0}, bytes.Repeat([]byte{0xff}, 8)...))
	for _, l := range links {
		// Nanoseconds, as written by the if_tsresol option.
		r.block(1, []byte{byte(l), 0, 0, 0, 128, 0, 0, 0, 9, 0, 1, 0, 9, 0, 0, 0, 0, 0, 0, 0})
	}
	return r
}
func (r *recording) packet(iface int, at time.Duration, data []byte) {
	kept := data[:min(len(data), 128)]
	var b []byte
	for _, v := range []uint32{uint32(iface), uint32(uint64(at) >> 32), uint32(at), uint32(len(kept)), uint32(len(data))} {
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	r.block(6, append(b, kept...))
}

var owners = map[portKey]string{{17, 50000}: "chrome.exe", {6, 50001}: "chrome.exe", {6, 50002}: "backup.exe", {17, 60000}: "chrome.exe"}
var local = map[netip.Addr]bool{netip.MustParseAddr(here): true, netip.MustParseAddr(here6): true}

func TestAnalyse(t *testing.T) {
	r := record(1, 105, 101)
	for i := range 100 {
		at := time.Duration(i) * 2 * time.Second / 99
		r.packet(1, at, frame(105, ipPacket(here, there, 17, 46, 50000, 443, 1250)))
		r.packet(1, at, frame(105, ipPacket(here6, there6, 6, 34, 50001, 443, 1250)))
		r.packet(1, at, frame(105, ipPacket(there, here, 6, 0, 443, 50002, 1250)))
		for range 4 {
			p := ipPacket(here, there, 6, 0, 50002, 443, 1250)
			r.packet(1, at, frame(105, p))
			// Seen again lower in the stack, on the same or another adapter,
			// once the length, TTL and checksums have been filled in.
			p = bytes.Clone(p)
			p[2], p[3], p[8], p[10], p[36], p[37] = 0, 0, 64, 7, 8, 9
			r.packet(i%2, at+time.Millisecond, frame([]uint16{1, 105}[i%2], p))
		}
		// Ignored: multicast, traffic of other machines, unknown protocols.
		r.packet(0, at, frame(1, ipPacket(here, "224.0.0.251", 17, 0, 60000, 5353, 200)))
		r.packet(0, at, frame(1, ipPacket("10.0.0.1", "10.0.0.2", 17, 0, 50000, 443, 200)))
		r.packet(0, at, frame(1, ipPacket(here, there, 47, 0, 50000, 443, 200)))
	}
	r.packet(0, time.Second, vlan(ipPacket(here, there, 17, 0, 40000, 443, 500)))
	apps, seconds, err := analyse(r, owners, local)
	if err != nil || seconds < 1.99 || seconds > 2.01 || len(apps) != 3 {
		t.Fatal(apps, seconds, err)
	}
	b, c := apps[0], apps[1]
	if b.Name != "backup.exe" || b.Up != 500_000 || b.Down != 125_000 {
		t.Fatalf("%+v", b)
	}
	if c.Name != "chrome.exe" || c.Up != 250_000 || c.Sent != [2]int{100, 100} || c.Marked != [2]int{100, 100} {
		t.Fatalf("%+v", c)
	}
	if apps[2].Name != "" || apps[2].Up != 500 {
		t.Fatalf("%+v", apps[2])
	}
	out := summarise(inspection{Seconds: seconds, Apps: apps}, "CHROME.exe")
	if len(out.Apps) != 3 || out.Apps[0].Up < 1990 || out.Apps[0].Up > 2010 || !out.Apps[0].Limit || out.Apps[2].Limit {
		t.Fatalf("%+v", out)
	}
	if out.Focus == nil || *out.Focus != (marking{"ok", 100, 100}) {
		t.Fatalf("%+v", out.Focus)
	}
}

func TestReadCapture(t *testing.T) {
	each := func(uint16, []byte, int, float64) {}
	for _, bad := range []string{"", "not a capture file", strings.Repeat("\x00", 40)} {
		if _, err := readCapture(strings.NewReader(bad), each); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	r := record(1)
	r.packet(0, 0, frame(1, ipPacket(here, there, 17, 46, 50000, 443, 100)))
	r.packet(9, 0, frame(1, ipPacket(here, there, 17, 46, 50000, 443, 100)))
	full := r.Bytes()
	count := 0
	for cut := range full {
		// Every truncation must be survived, whatever the block it falls in.
		readCapture(bytes.NewReader(full[:cut]), each)
	}
	readCapture(bytes.NewReader(full), func(uint16, []byte, int, float64) { count++ })
	if count != 1 {
		t.Fatal("unknown adapter accepted", count)
	}
	p := frame(105, ipPacket(here6, there6, 6, 34, 50001, 443, 90))
	for cut := range p {
		readPacket(105, p[:cut], cut)
	}
}

// Damaged captures must never crash the elevated process.
func TestDamagedCapture(t *testing.T) {
	r := record(1, 105, 101)
	r.packet(0, 0, frame(1, ipPacket(here, there, 17, 46, 50000, 443, 100)))
	r.packet(0, 2, vlan(ipPacket(here, there, 6, 46, 50001, 443, 100)))
	r.packet(1, 5, frame(105, ipPacket(here6, there6, 6, 34, 50001, 443, 100)))
	r.packet(2, 9, ipPacket(there, here, 6, 34, 443, 50001, 100))
	full := r.Bytes()
	random := rand.New(rand.NewPCG(1, 2))
	for range 20_000 {
		data := bytes.Clone(full)
		for range 1 + random.IntN(6) {
			data[random.IntN(len(data))] = byte(random.Uint32())
		}
		analyse(bytes.NewReader(data), owners, local)
	}
}

func TestRecent(t *testing.T) {
	var r recent
	for i, tc := range []struct {
		print uint64
		at    float64
		want  bool
	}{{1, 0, false}, {1, .01, true}, {2, .09, false}, {3, .15, false}, {2, .16, true}, {1, .5, false}, {1, 30, false}, {1, 2, false}} {
		if got := r.seen(tc.print, tc.at); got != tc.want {
			t.Errorf("%d: %v", i, got)
		}
	}
	for i := range 100_000 {
		r.seen(uint64(i)+10, 40+float64(i)/10_000)
	}
	if n := len(r.current) + len(r.previous); n > 2100 {
		t.Error("memory grows with the capture", n)
	}
}

func TestMarking(t *testing.T) {
	for _, tc := range []struct {
		sent, marked [2]int
		want         marking
	}{
		{[2]int{100, 50}, [2]int{95, 50}, marking{"ok", 95, 100}},
		{[2]int{100, 5}, [2]int{100, 0}, marking{"ok", 100, -1}},
		{[2]int{100, 50}, [2]int{0, 0}, marking{"none", 0, 0}},
		{[2]int{100, 50}, [2]int{100, 0}, marking{"partial", 100, 0}},
		{[2]int{100, 0}, [2]int{50, 0}, marking{"partial", 50, -1}},
		{[2]int{19, 19}, [2]int{19, 19}, marking{"unknown", -1, -1}},
	} {
		if got := checkMarking([]tally{{Name: "a.exe"}, {Name: "Jeu.exe", Sent: tc.sent, Marked: tc.marked}}, "jeu.exe"); *got != tc.want {
			t.Errorf("%+v: %+v", tc, got)
		}
	}
	if checkMarking(nil, "jeu.exe").State != "unknown" {
		t.Error("missing target")
	}
}

func TestPortTable(t *testing.T) {
	buf := make([]byte, 4+2*28+5)
	buf[0] = 9 // more rows announced than present
	for i := range 2 {
		row := buf[4+28*i:]
		binary.BigEndian.PutUint16(row[20:], uint16(5353+i))
		binary.LittleEndian.PutUint32(row[24:], uint32(1200+i))
	}
	got := map[uint16]uint32{}
	portTable(buf, 28, 20, 24, func(port uint16, pid uint32) { got[port] = pid })
	if len(got) != 2 || got[5353] != 1200 || got[5354] != 1201 {
		t.Fatal(got)
	}
	portTable(nil, 28, 20, 24, func(uint16, uint32) { t.Fatal("row in an empty table") })
}

func TestInspect(t *testing.T) {
	found := inspection{Seconds: 10, Apps: []tally{{Name: "Discord.exe", Up: 1_250_000, Sent: [2]int{50, 0}, Marked: [2]int{50, 0}}}}
	s := mockSession(func(string) bool { return true })
	s.list = func() ([]string, error) { return []string{"Discord.exe"}, nil }
	d := &Desktop{s: s}
	if d.Inspect().Error != "busy" {
		t.Fatal("no launcher")
	}
	s.inspect = func(port int, token string) bool {
		go inspector(dialParent(port, token), token, func(context.Context) inspection { return found })
		return true
	}
	r := d.Inspect()
	if r.Error != "" || len(r.Apps) != 1 || r.Apps[0].Up != 1000 || r.Focus != nil {
		t.Fatalf("%+v", r)
	}
	if !d.Start(focusSample()).Active {
		t.Fatal("focus")
	}
	if r = d.Inspect(); r.Focus == nil || r.Focus.State != "ok" || r.Focus.TCP != -1 {
		t.Fatalf("%+v", r.Focus)
	}
	d.Stop()
	s.inspect = func(port int, token string) bool {
		go inspector(dialParent(port, token), strings.Repeat("0", 64), func(context.Context) inspection { return found })
		return true
	}
	if d.Inspect().Error != "failed" {
		t.Fatal("foreign process accepted")
	}
	s.inspect = func(int, string) bool { return false }
	if r = d.Inspect(); r.Error != "denied" || r.Apps == nil || s.inspecting {
		t.Fatalf("%+v", r)
	}
}

func TestInspectorStopsWithVelox(t *testing.T) {
	a, b := net.Pipe()
	done := make(chan bool, 1)
	go inspector(a, "id", func(ctx context.Context) inspection {
		<-ctx.Done()
		done <- true
		return inspection{}
	})
	var m message
	if json.NewDecoder(b).Decode(&m) != nil || m.Event != "hello" {
		t.Fatal(m)
	}
	b.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("capture continues")
	}
}

func TestExtraApps(t *testing.T) {
	c := settings{Rate: 128, Duration: 15, Extra: []string{"steam.exe", "Mon outil (x64).exe"}}
	add, remove := scripts(c, random()[:32])
	if strings.Count(add, "New-NetQosPolicy") != 2 || strings.Count(add, "-ThrottleRateActionBitsPerSecond 128000") != 2 || strings.Contains(add, "steam") || strings.Contains(add, "outil") {
		t.Fatal(add)
	}
	if !strings.Contains(remove, "-extra-0'") || !strings.Contains(remove, "-extra-1'") {
		t.Fatal(remove)
	}
	for _, bad := range [][]string{
		{"steam.exe", "STEAM.exe"}, {"OneDrive.exe"}, {"svchost.exe"}, {"msedgewebview2.exe"}, {"velox.exe"}, {"a';calc.exe"},
		{"a.exe", "b.exe", "c.exe", "d.exe", "e.exe"}, {""},
	} {
		c.Extra = bad
		if a, _ := scripts(c, random()[:32]); c.valid() || a != "" {
			t.Error("accepted", bad)
		}
	}
	c.Extra, c.Focus = []string{"Discord.exe"}, "discord.exe"
	if c.valid() {
		t.Error("target throttled")
	}
	c.Focus, c.Game = "", 3
	c.Extra = []string{catalog.Games[3][1]}
	if c.valid() {
		t.Error("game throttled")
	}
}

func TestLink(t *testing.T) {
	for _, tc := range []struct {
		kind, medium uint32
		hardware     bool
		bits         uint64
		want         linkInfo
	}{
		{71, 9, true, 866_000_000, linkInfo{"wifi", 866}},
		{6, 14, true, 1_000_000_000, linkInfo{"ethernet", 1000}},
		{6, 0, false, 10_000_000_000, linkInfo{}}, // virtual switch
		{53, 0, false, 100_000_000_000, linkInfo{"vpn", 0}},
		{243, 8, true, 150_000_000, linkInfo{"mobile", 150}},
		{71, 9, true, ^uint64(0), linkInfo{"wifi", 0}},
	} {
		if got := describeLink(tc.kind, tc.medium, tc.hardware, tc.bits); got != tc.want {
			t.Errorf("%+v: %+v", tc, got)
		}
	}
	if (&Desktop{s: &session{}}).Link() != (linkInfo{}) {
		t.Error("link without Windows")
	}
}
