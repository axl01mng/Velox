package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

type result struct {
	OpenFocus bool     `json:"openFocus,omitempty"`
	Active    bool     `json:"active"`
	Until     int64    `json:"until"`
	Config    settings `json:"config"`
	Error     string   `json:"error,omitempty"`
	// Game is a known game that just started, until the user answers.
	Game string `json:"game,omitempty"`
	// Quiet means that Velox started hidden and was not opened yet.
	Quiet bool `json:"quiet,omitempty"`
}
type session struct {
	scan       func() (detection, error)
	list       func() ([]string, error)
	probe      func() (uint32, error)
	router     func() (uint32, error)
	focusPlan  *focusPlan
	lastProbe  time.Time
	lastRouter time.Time
	probeLock  sync.Mutex
	sync.Mutex
	state   result
	socket  net.Conn
	closing bool
	launch  func(int, string) bool
	// The fields below are protected by the session lock.
	tracker    *tracker
	untracked  bool
	report     *sessionReport
	inspecting bool
	inspect    func(int, string) bool
	link       func() linkInfo
	options    desktopOptions
	game       string
	// The fields below never change once the window is open.
	hours     *watcher
	exchanged func() (uint64, bool)
	host      func(netip.Addr) (uint32, error)
	carried   func() (in, out uint64, ok bool)
	wifi      func() wifiInfo
}
type message struct {
	Token string
	Event string
}
type executor func(string) bool

// The elevated process has no HTTP listener. It validates each setting and
// the executable name again, then cleans up on expiry or disconnection.
func worker(conn net.Conn, token string, run executor) {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	enc, dec := json.NewEncoder(conn), json.NewDecoder(conn)
	send := func(event string) error { return enc.Encode(message{token, event}) }
	var c settings
	if send("hello") != nil || dec.Decode(&c) != nil || !c.valid() {
		return
	}
	conn.SetDeadline(time.Time{})
	add, remove := scripts(c, random()[:32])
	if add == "" || remove == "" {
		return
	}
	outcome := "failed"
	if run(add) {
		outcome = "stopped"
		if send("active") == nil {
			conn.SetReadDeadline(time.Now().Add(time.Duration(c.Duration) * time.Minute))
			var stop string
			dec.Decode(&stop)
		}
	}
	if !run(remove) && !run(remove) {
		outcome = "cleanup"
	}
	conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
	send(outcome)
}

func (s *session) present(name string) (bool, error) {
	if s.list == nil {
		return false, nil
	}
	names, err := s.list()
	if err != nil {
		return false, err
	}
	for _, candidate := range names {
		if strings.EqualFold(name, candidate) {
			return true, nil
		}
	}
	return false, nil
}

// Keep the close watcher scoped to the exact connection it was created for.
func (s *session) checkFocus(conn net.Conn, name string, misses int) (int, bool) {
	s.Lock()
	same := s.socket == conn
	s.Unlock()
	if !same {
		return 0, false
	}
	present, err := s.present(name)
	if err != nil || present {
		return 0, true
	}
	if misses < 1 {
		return misses + 1, true
	}
	s.stopIf(conn)
	return 0, false
}
func (s *session) watchFocus(conn net.Conn, name string) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	misses, more := 0, true
	for more {
		<-ticker.C
		misses, more = s.checkFocus(conn, name, misses)
	}
}
func (s *session) start(c settings) string {
	if s.state.Active || !c.valid() {
		return "failed"
	}
	if c.Focus != "" {
		if present, err := s.present(c.Focus); err != nil || !present {
			return "closed"
		}
	}
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return "failed"
	}
	defer listener.Close()
	token := random()
	if !s.launch(listener.Addr().(*net.TCPAddr).Port, token) {
		return "denied"
	}
	listener.SetDeadline(time.Now().Add(16 * time.Second))
	conn, err := listener.AcceptTCP()
	if err != nil {
		return "failed"
	}
	conn.SetDeadline(time.Now().Add(115 * time.Second))
	dec := json.NewDecoder(conn)
	var m message
	if dec.Decode(&m) != nil || m.Token != token || m.Event != "hello" {
		conn.Close()
		return "failed"
	}
	if c.Focus != "" {
		if present, err := s.present(c.Focus); err != nil || !present {
			conn.Close()
			return "closed"
		}
	}
	if json.NewEncoder(conn).Encode(c) != nil {
		conn.Close()
		return "failed"
	}
	if dec.Decode(&m) != nil || m.Token != token {
		conn.Close()
		return "cleanup"
	}
	if m.Event != "active" {
		conn.Close()
		if m.Event == "cleanup" {
			return "cleanup"
		}
		return "failed"
	}
	conn.SetDeadline(time.Time{})
	s.socket = conn
	if c.Focus != "" {
		go s.watchFocus(conn, c.Focus)
	}
	until := time.Now().Add(time.Duration(c.Duration) * time.Minute)
	s.state = result{Active: true, Until: until.UnixMilli(), Config: c}
	s.track(c.target())
	go func() {
		conn.SetReadDeadline(until.Add(100 * time.Second))
		var msg message
		ok := dec.Decode(&msg) == nil && msg.Token == token && msg.Event == "stopped"
		s.Lock()
		defer s.Unlock()
		if s.socket != conn {
			return
		}
		s.socket = nil
		s.untrack()
		conn.Close()
		if s.state.Config.Focus != "" {
			s.state.Config = settings{}
		}
		s.state.Active = false
		s.state.Until = 0
		if !ok {
			s.state.Error = "cleanup"
		}
	}()
	return ""
}
func (s *session) stop() { s.stopIf(nil) }
func (s *session) stopIf(expected net.Conn) {
	s.Lock()
	conn := s.socket
	if conn == nil || (expected != nil && conn != expected) {
		s.Unlock()
		return
	}
	conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if json.NewEncoder(conn).Encode("stop") != nil {
		conn.Close()
	}
	s.Unlock()
	deadline := time.Now().Add(90 * time.Second)
	for {
		time.Sleep(80 * time.Millisecond)
		s.Lock()
		if s.socket != conn {
			s.Unlock()
			return
		}
		if time.Now().After(deadline) {
			if s.state.Config.Focus != "" {
				s.state.Config = settings{}
			}
			s.state.Active = false
			s.state.Until = 0
			s.state.Error = "cleanup"
			conn.Close()
			s.socket = nil
			s.untrack()
			s.Unlock()
			return
		}
		s.Unlock()
	}
}
func (s *session) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	d := Desktop{s: s}
	var reply any
	var err error
	switch r.URL.Path {
	case "/api/ping":
		p := d.Ping()
		if p.Code != 200 {
			http.Error(w, "Mesure indisponible", p.Code)
			return
		}
		reply = p
	case "/api/apps":
		if s.list == nil {
			http.Error(w, "Indisponible", 503)
			return
		}
		reply, err = d.Apps()
	case "/api/detect":
		if s.scan == nil {
			http.Error(w, "Indisponible", 503)
			return
		}
		reply, err = d.Detect()
	case "/api/start":
		c, ok := parseBody(w, r)
		if !ok {
			return
		}
		reply = d.Start(c)
	case "/api/stop":
		reply = d.Stop()
	case "/api/status":
		reply = d.Status()
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "Indisponible", 503)
		return
	}
	json.NewEncoder(w).Encode(reply)
}
func dialWorker(port int, token string, run executor) {
	if conn := dialParent(port, token); conn != nil {
		worker(conn, token, run)
	}
}
func dialParent(port int, token string) net.Conn {
	if port < 1024 || port > 65535 || len(token) != 64 {
		return nil
	}
	conn, err := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", port), 6*time.Second)
	if err != nil {
		return nil
	}
	return conn
}
