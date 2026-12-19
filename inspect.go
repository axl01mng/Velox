package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/maphash"
	"io"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"
)

const (
	inspectSeconds = 10
	inspectApps    = 8
	inspectPackets = 20 // below this, a marking rate means nothing
)

// trafficApp gives the average rates of one executable, in kbit/s.
type trafficApp struct {
	Name  string `json:"name"`
	Up    int    `json:"up"`
	Down  int    `json:"down"`
	Limit bool   `json:"limit"`
}

// marking tells whether Windows really tags the packets of the Focus target.
// State is ok, partial, none or unknown. Rates are percentages, -1 if unknown.
type marking struct {
	State string `json:"state"`
	UDP   int    `json:"udp"`
	TCP   int    `json:"tcp"`
}
type traffic struct {
	Apps   []trafficApp `json:"apps"`
	Focus  *marking     `json:"focus,omitempty"`
	Server *gameServer  `json:"server,omitempty"`
	Error  string       `json:"error,omitempty"`
}

// gameServer is the delay to the server, or relay, that a program talks to.
// State is ok, silent or unsupported. Its address stays in this process.
type gameServer struct {
	App   string `json:"app"`
	State string `json:"state"`
	MS    int    `json:"ms"`
}

type portKey struct {
	proto uint8
	port  uint16
}
type tally struct {
	Name         string
	Up, Down     int64
	Sent, Marked [2]int // UDP then TCP
	// The public address that exchanged the most UDP packets both ways.
	Peer string `json:",omitempty"`
}

// inspection is the only thing that the elevated process sends back.
type inspection struct {
	Token   string
	Error   string
	Seconds float64
	Apps    []tally
}

var errCapture = errors.New("capture illisible")

type captured struct {
	link    uint16
	divisor float64
}

// readCapture walks the little-endian pcapng file written by pktmon. A
// truncated last block is ignored.
func readCapture(src io.Reader, each func(link uint16, data []byte, size int, at float64)) (seconds float64, err error) {
	r := bufio.NewReaderSize(src, 1<<16)
	var ifaces []captured
	first, last := -1.0, 0.0
	head := make([]byte, 8)
	for blocks := 0; ; blocks++ {
		if _, e := io.ReadFull(r, head); e != nil {
			if blocks == 0 {
				return 0, errCapture
			}
			break
		}
		kind, size := binary.LittleEndian.Uint32(head), binary.LittleEndian.Uint32(head[4:])
		if size < 12 || size%4 != 0 || size > 1<<24 || (blocks == 0 && kind != 0x0A0D0D0A) {
			return 0, errCapture
		}
		body := make([]byte, size-8)
		if _, e := io.ReadFull(r, body); e != nil {
			break
		}
		body = body[:len(body)-4]
		switch kind {
		case 0x0A0D0D0A:
			ifaces = nil
		case 1:
			if len(body) >= 8 {
				ifaces = append(ifaces, captured{binary.LittleEndian.Uint16(body), resolution(body[8:])})
			}
		case 6:
			if len(body) < 20 {
				continue
			}
			id, n := int(binary.LittleEndian.Uint32(body)), int(binary.LittleEndian.Uint32(body[12:]))
			if id >= len(ifaces) || n > len(body)-20 {
				continue
			}
			at := float64(uint64(binary.LittleEndian.Uint32(body[4:]))<<32|uint64(binary.LittleEndian.Uint32(body[8:]))) / ifaces[id].divisor
			if first < 0 || at < first {
				first = at
			}
			last = max(last, at)
			each(ifaces[id].link, body[20:20+n], int(binary.LittleEndian.Uint32(body[16:])), at)
		}
	}
	return max(0, last-first), nil
}

// resolution reads the if_tsresol option. Microseconds are the default.
func resolution(opts []byte) float64 {
	for len(opts) >= 4 {
		code, n := binary.LittleEndian.Uint16(opts), int(binary.LittleEndian.Uint16(opts[2:]))
		if code == 0 || len(opts) < 4+n {
			break
		}
		if code == 9 && n == 1 {
			base, v := 10.0, 1.0
			if opts[4]&0x80 != 0 {
				base = 2
			}
			for range opts[4] & 0x7f {
				v *= base
			}
			return v
		}
		opts = opts[min(len(opts), 4+(n+3)/4*4):]
	}
	return 1e6
}

type packet struct {
	src, dst         netip.Addr
	proto, dscp      uint8
	srcPort, dstPort uint16
	size             int
	print            uint64
}

var printSeed = maphash.MakeSeed()

// fingerprint recognises one packet seen at several points of the network
// stack. It skips what may change in between: DSCP, length, TTL, checksums.
func fingerprint(h []byte, body int, proto uint8) uint64 {
	var b [88]byte
	n := copy(b[:], h)
	clear(b[1:4])
	if b[0]>>4 == 4 {
		b[0] = 4
		b[8], b[10], b[11] = 0, 0, 0
	} else {
		b[0], b[4], b[5], b[7] = 6, 0, 0, 0
	}
	sum := body + 6
	if proto == 6 {
		sum = body + 16
	}
	if sum+2 <= n {
		b[sum], b[sum+1] = 0, 0
	}
	return maphash.Bytes(printSeed, b[:n])
}

// recent remembers fingerprints for 100 to 200 ms, so its size stays bounded.
type recent struct {
	current, previous map[uint64]struct{}
	since             float64
}

func (r *recent) seen(print uint64, at float64) bool {
	if gap := at - r.since; r.current == nil || gap > .1 || gap < -.1 {
		r.previous = nil
		if gap > 0 && gap <= .2 {
			r.previous = r.current
		}
		r.current, r.since = map[uint64]struct{}{}, at
	}
	_, a := r.current[print]
	_, b := r.previous[print]
	r.current[print] = struct{}{}
	return a || b
}

func readPacket(link uint16, p []byte, size int) (packet, bool) {
	var none packet
	ip, ether := 0, uint16(0)
	switch link {
	case 1: // Ethernet, with optional VLAN tags
		if len(p) < 14 {
			return none, false
		}
		ip, ether = 14, binary.BigEndian.Uint16(p[12:])
		for (ether == 0x8100 || ether == 0x88A8) && len(p) >= ip+4 {
			ether = binary.BigEndian.Uint16(p[ip+2:])
			ip += 4
		}
	case 105: // Native Wi-Fi data frames
		if len(p) < 24 || p[0]>>2&3 != 2 || p[0]&0x40 != 0 {
			return none, false
		}
		ip = 24
		if p[1]&3 == 3 {
			ip += 6
		}
		if p[0]&0x80 != 0 {
			ip += 2
			if p[1]&0x80 != 0 {
				ip += 4
			}
		}
		if len(p) < ip+8 || p[ip] != 0xAA || p[ip+1] != 0xAA {
			return none, false
		}
		ether = binary.BigEndian.Uint16(p[ip+6:])
		ip += 8
	case 101, 228, 229: // Raw IP, used by tunnels
		if len(p) < 1 {
			return none, false
		}
		ether = 0x0800
		if p[0]>>4 == 6 {
			ether = 0x86DD
		}
	default:
		return none, false
	}
	h := p[min(ip, len(p)):]
	out := packet{size: max(0, size-ip)}
	body, total := 0, 0
	switch {
	case ether == 0x0800 && len(h) >= 20 && h[0]>>4 == 4:
		if binary.BigEndian.Uint16(h[6:])&0x1FFF != 0 {
			return none, false
		}
		out.dscp, out.proto, body = h[1]>>2, h[9], int(h[0]&15)*4
		out.src, out.dst = netip.AddrFrom4([4]byte(h[12:16])), netip.AddrFrom4([4]byte(h[16:20]))
		total = int(binary.BigEndian.Uint16(h[2:]))
	case ether == 0x86DD && len(h) >= 40 && h[0]>>4 == 6:
		out.dscp, out.proto, body = (h[0]<<4|h[1]>>4)>>2, h[6], 40
		out.src, out.dst = netip.AddrFrom16([16]byte(h[8:24])), netip.AddrFrom16([16]byte(h[24:40]))
		total = int(binary.BigEndian.Uint16(h[4:])) + 40
	default:
		return none, false
	}
	// Segments prepared for the network card may leave the IP length at zero.
	out.size = max(out.size, total)
	if (out.proto != 6 && out.proto != 17) || len(h) < body+4 || out.dst.IsMulticast() || out.dst == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
		return none, false
	}
	out.print = fingerprint(h, body, out.proto)
	out.srcPort, out.dstPort = binary.BigEndian.Uint16(h[body:]), binary.BigEndian.Uint16(h[body+2:])
	return out, true
}

// analyse attributes packets to programs through their local ports. Windows
// reports a packet once per layer or adapter it crosses: each counts once.
func analyse(src io.Reader, owners map[portKey]string, local map[netip.Addr]bool) ([]tally, float64, error) {
	all := map[string]*tally{}
	peers := map[string]map[netip.Addr]*[2]int{}
	var known recent
	seconds, err := readCapture(src, func(link uint16, data []byte, size int, at float64) {
		p, ok := readPacket(link, data, size)
		if !ok {
			return
		}
		out, in := local[p.src], local[p.dst]
		if out == in || known.seen(p.print, at) {
			return
		}
		port := p.srcPort
		if in {
			port = p.dstPort
		}
		name := owners[portKey{p.proto, port}]
		t := all[name]
		if t == nil {
			t = &tally{Name: name}
			all[name] = t
		}
		if far, way := p.dst, 0; p.proto == 17 && p.srcPort != 53 && p.dstPort != 53 {
			if in {
				far, way = p.src, 1
			}
			if peers[name] == nil {
				peers[name] = map[netip.Addr]*[2]int{}
			}
			if peers[name][far] == nil {
				peers[name][far] = &[2]int{}
			}
			peers[name][far][way]++
		}
		if in {
			t.Down += int64(p.size)
			return
		}
		t.Up += int64(p.size)
		i, want := 0, uint8(46)
		if p.proto == 6 {
			i, want = 1, 34
		}
		t.Sent[i]++
		if p.dscp == want {
			t.Marked[i]++
		}
	})
	if err != nil {
		return nil, 0, err
	}
	apps := make([]tally, 0, len(all))
	for name, t := range all {
		t.Peer = mainPeer(peers[name])
		apps = append(apps, *t)
	}
	slices.SortFunc(apps, func(a, b tally) int {
		if c := b.Up - a.Up; c != 0 {
			return int(max(-1, min(1, c)))
		}
		return strings.Compare(a.Name, b.Name)
	})
	return apps, seconds, nil
}

// mainPeer ignores servers that only answered now and then.
func mainPeer(peers map[netip.Addr]*[2]int) string {
	best, most := "", inspectPackets-1
	for addr, n := range peers {
		if both := min(n[0], n[1]); both > most || both == most && best != "" && addr.String() < best {
			best, most = addr.String(), both
		}
	}
	return best
}

// publicHost refuses this PC, the home network and special addresses.
func publicHost(a netip.Addr) bool {
	b := a.As16()
	shared := a.Is4() && b[12] == 100 && b[13]&0xC0 == 64
	return a.IsValid() && a.IsGlobalUnicast() && !a.IsPrivate() && !shared && !(a.Is4() && b[12] == 0)
}

// reachServer pings the server of the Focus target or of a known game.
func (s *session) reachServer(apps []tally, focus string) *gameServer {
	for _, a := range apps {
		if a.Peer == "" || (focus != "" && !strings.EqualFold(a.Name, focus)) || (focus == "" && gameName(a.Name) == "") {
			continue
		}
		addr, err := netip.ParseAddr(a.Peer)
		if err != nil || !publicHost(addr) {
			continue
		}
		out := &gameServer{App: a.Name, State: "unsupported"}
		if !addr.Is4() || s.host == nil {
			return out
		}
		out.State = "silent"
		var values []int32
		// Most silent servers never answer: two tries are enough.
		for i := 0; i < 5 && (i < 2 || len(values) > 0); i++ {
			if ms, err := s.host(addr); err == nil {
				values = append(values, int32(min(ms, 9999)))
			}
		}
		if len(values) >= 2 {
			slices.Sort(values)
			out.State, out.MS = "ok", int(percentile(values, 50))
		}
		return out
	}
	return nil
}

// portTable decodes the owner tables of Windows IP Helper. Ports are stored
// in network order in the first two bytes of their field.
func portTable(buf []byte, row, port, pid int, each func(port uint16, pid uint32)) {
	if len(buf) < 4 {
		return
	}
	n := int(binary.LittleEndian.Uint32(buf))
	for buf = buf[4:]; n > 0 && len(buf) >= row; n, buf = n-1, buf[row:] {
		each(binary.BigEndian.Uint16(buf[port:]), binary.LittleEndian.Uint32(buf[pid:]))
	}
}

func checkMarking(apps []tally, target string) *marking {
	m := &marking{State: "unknown", UDP: -1, TCP: -1}
	for _, a := range apps {
		if !strings.EqualFold(a.Name, target) {
			continue
		}
		good, bad, enough := 0, 0, 0
		for i, rate := range []*int{&m.UDP, &m.TCP} {
			if a.Sent[i] < inspectPackets {
				continue
			}
			enough++
			*rate = 100 * a.Marked[i] / a.Sent[i]
			if *rate >= 90 {
				good++
			} else if *rate < 10 {
				bad++
			}
		}
		switch {
		case enough == 0:
		case good == enough:
			m.State = "ok"
		case bad == enough:
			m.State = "none"
		default:
			m.State = "partial"
		}
	}
	return m
}

func summarise(found inspection, target string) traffic {
	t := traffic{Apps: []trafficApp{}, Error: found.Error}
	if t.Error != "" {
		return t
	}
	if found.Seconds < 1 || found.Seconds > 60 {
		found.Seconds = inspectSeconds
	}
	rate := func(n int64) int { return int(float64(n) * 8 / 1000 / found.Seconds) }
	for _, a := range found.Apps {
		app := trafficApp{Name: a.Name, Up: rate(a.Up), Down: rate(a.Down), Limit: limitName(a.Name)}
		if len(t.Apps) < inspectApps && app.Up+app.Down > 0 && len(a.Name) <= 260 {
			t.Apps = append(t.Apps, app)
		}
	}
	if target != "" {
		t.Focus = checkMarking(found.Apps, target)
	}
	return t
}

// inspector runs in the elevated process. It takes no setting from the
// interface and stops early if Velox goes away.
func inspector(conn net.Conn, token string, capture func(context.Context) inspection) {
	defer conn.Close()
	conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	enc := json.NewEncoder(conn)
	if enc.Encode(message{token, "hello"}) != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	go func() {
		var b [1]byte
		conn.Read(b[:])
		cancel()
	}()
	out := capture(ctx)
	out.Token = token
	if len(out.Apps) > 200 {
		out.Apps = out.Apps[:200]
	}
	conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	enc.Encode(out)
}

func (s *session) inspectTraffic() inspection {
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return inspection{Error: "failed"}
	}
	defer listener.Close()
	token := random()
	if !s.inspect(listener.Addr().(*net.TCPAddr).Port, token) {
		return inspection{Error: "denied"}
	}
	listener.SetDeadline(time.Now().Add(16 * time.Second))
	conn, err := listener.AcceptTCP()
	if err != nil {
		return inspection{Error: "failed"}
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(100 * time.Second))
	dec := json.NewDecoder(io.LimitReader(conn, 1<<20))
	var m message
	var out inspection
	if dec.Decode(&m) != nil || m.Token != token || m.Event != "hello" || dec.Decode(&out) != nil || out.Token != token {
		return inspection{Error: "failed"}
	}
	return out
}

// Inspect measures for a few seconds which programs use the connection.
func (d *Desktop) Inspect() traffic {
	s := d.s
	s.Lock()
	if s.inspect == nil || s.inspecting || s.closing || d.updating {
		s.Unlock()
		return traffic{Apps: []trafficApp{}, Error: "busy"}
	}
	s.inspecting = true
	focus := func() string {
		if !s.state.Active {
			return ""
		}
		return s.state.Config.Focus
	}
	before := focus()
	s.Unlock()
	found := s.inspectTraffic()
	server := s.reachServer(found.Apps, before)
	s.Lock()
	defer s.Unlock()
	s.inspecting = false
	if focus() != before {
		before = ""
	}
	out := summarise(found, before)
	if out.Error == "" {
		out.Server = server
	}
	return out
}
