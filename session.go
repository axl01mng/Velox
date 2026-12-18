package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type result struct {
	Active bool     `json:"active"`
	Until  int64    `json:"until"`
	Config settings `json:"config"`
	Error  string   `json:"error,omitempty"`
}
type session struct {
	scan      func() (detection, error)
	list      func() ([]string, error)
	probe     func() (uint32, error)
	focusPlan *focusPlan
	lastProbe time.Time
	probeLock sync.Mutex
	sync.Mutex
	state    result
	socket   net.Conn
	lastSeen time.Time
	launch   func(int, string) bool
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
		conn.Close()
		if s.state.Config.Focus != "" {
			s.state.Config = settings{}
		}
		s.state.Active = false
		s.state.Until = 0
		if !ok {
			s.state.Error = "cleanup"
		}
		s.lastSeen = time.Now()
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
			s.Unlock()
			return
		}
		s.Unlock()
	}
}
func (s *session) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/api/ping" {
		if s.probe == nil {
			http.Error(w, "ICMP indisponible", 503)
			return
		}
		s.probeLock.Lock()
		if time.Since(s.lastProbe) < 25*time.Millisecond {
			s.probeLock.Unlock()
			http.Error(w, "Patientez", 429)
			return
		}
		s.lastProbe = time.Now()

		s.probeLock.Unlock()
		ms, err := s.probe()
		if err != nil {
			http.Error(w, "Écho indisponible", 504)
			return
		}
		json.NewEncoder(w).Encode(map[string]uint32{"ms": ms})
		return
	}
	if r.URL.Path == "/api/stop" {
		s.stop()
	}
	s.Lock()
	defer s.Unlock()
	switch r.URL.Path {
	case "/api/apps":
		if s.list == nil {
			http.Error(w, "Liste indisponible", 503)
			return
		}
		apps, err := s.list()
		if err != nil {
			http.Error(w, "Actualisation impossible", 503)
			return
		}
		s.lastSeen = time.Now()
		json.NewEncoder(w).Encode(map[string]any{"names": apps, "plan": s.focusPlan})
		return
	case "/api/detect":
		if s.scan == nil {
			http.Error(w, "Détection indisponible", 503)
			return
		}
		hits, err := s.scan()
		if err != nil {
			http.Error(w, "Détection impossible", 503)
			return
		}
		s.lastSeen = time.Now()
		json.NewEncoder(w).Encode(hits)
		return
	case "/api/start":
		config, ok := parseBody(w, r)
		if !ok {
			return
		}
		if !s.state.Active {
			s.state.Error = s.start(config)
		}
	case "/api/status", "/api/stop":
	default:
		http.NotFound(w, r)
		return
	}
	s.lastSeen = time.Now()
	json.NewEncoder(w).Encode(s.state)
}
func dialWorker(port int, token string, run executor) {
	if port < 1024 || port > 65535 || len(token) != 64 {
		return
	}
	conn, err := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", port), 6*time.Second)
	if err == nil {
		worker(conn, token, run)
	}
}
