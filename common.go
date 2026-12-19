package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

//go:embed site
var site embed.FS

// Loaded from the embedded read-only build, never from a browser submission.
var catalog struct {
	Apps  [][4]string
	Games [][]string
}

func init() {
	raw, err := site.ReadFile("site/catalog.json")
	if err != nil || json.Unmarshal(raw, &catalog) != nil || len(catalog.Games) < 1 {
		panic("Catalogue manquant")
	}
}

type detection struct {
	Apps  []int `json:"apps"`
	Games []int `json:"games"`
}

func detect(match func(string) bool) detection {
	d := detection{[]int{}, []int{}}
	for i, app := range catalog.Apps {
		if match(app[1]) {
			d.Apps = append(d.Apps, i)
		}
	}
	for i, game := range catalog.Games {
		if i == 0 {
			continue
		}
		for _, exe := range game[1:] {
			if match(exe) {
				d.Games = append(d.Games, i)
				break
			}
		}
	}
	return d
}

// Only bare Windows executable names may be selected. No patterns, paths,
// quoting characters or command syntax can enter the privileged process.
var appPattern = regexp.MustCompile(`(?i)^[\p{L}\p{N}_][\p{L}\p{N} _()+.\-]{0,156}\.exe$`)

func focusName(name string) bool {
	if !appPattern.MatchString(name) || strings.Contains(name, "..") {
		return false
	}
	switch strings.ToLower(name) {
	case "velox.exe", "explorer.exe", "system.exe", "svchost.exe", "dwm.exe", "taskhostw.exe", "winlogon.exe", "csrss.exe", "sihost.exe", "conhost.exe", "runtimebroker.exe", "dllhost.exe", "fontdrvhost.exe", "userinit.exe", "lsass.exe", "shellexperiencehost.exe", "searchhost.exe", "startmenuexperiencehost.exe", "textinputhost.exe", "applicationframehost.exe", "ctfmon.exe", "smartscreen.exe", "securityhealthsystray.exe", "audiodg.exe", "taskmgr.exe", "powershell.exe", "cmd.exe", "backgroundtaskhost.exe", "lockapp.exe":
		return false
	}
	return true
}

// limitName accepts the programs that may be throttled without harming
// Windows or Velox itself, whose window and tests run in WebView2.
func limitName(name string) bool {
	return focusName(name) && !strings.EqualFold(name, "msedgewebview2.exe")
}

const maxExtra = 4

type focusPlan struct {
	Preset  int  `json:"preset"`
	Minutes int  `json:"minutes"`
	Limit   bool `json:"limit"`
}

func (p focusPlan) valid() bool {
	return p.Preset >= 0 && p.Preset <= 64 && slices.Contains([]int{15, 30, 60, 120, 240}, p.Minutes)
}

type settings struct {
	Profile  int    `json:"profile"`
	Rate     int    `json:"rate"`
	Duration int    `json:"duration"`
	Apps     []int  `json:"apps"`
	Game     int    `json:"game,omitempty"`
	Auto     bool   `json:"auto,omitempty"`
	Focus    string `json:"focus,omitempty"`
	// Programs outside the catalog that the user chose to limit.
	Extra []string `json:"extra,omitempty"`
}

// target names what the session favours, for its report.
func (s settings) target() string {
	if s.Focus != "" {
		return s.Focus
	}
	if s.Game > 0 {
		return catalog.Games[s.Game][0]
	}
	return ""
}

func (s settings) valid() bool {
	if s.Focus != "" && (s.Game != 0 || !focusName(s.Focus)) {
		return false
	}
	if s.Profile < 0 || s.Profile > 2 || !slices.Contains([]int{32, 64, 128, 250, 500, 1000, 2000, 5000, 10000}, s.Rate) || !slices.Contains([]int{15, 30, 60, 120, 240}, s.Duration) || (len(s.Apps) == 0 && len(s.Extra) == 0 && s.Game == 0 && s.Focus == "") || s.Game < 0 || s.Game >= len(catalog.Games) || (s.Game != 0 && s.Profile != 0) || len(s.Apps) > len(catalog.Apps) {
		return false
	}
	seen := map[int]bool{}
	for _, i := range s.Apps {
		if i < 0 || i >= len(catalog.Apps) || seen[i] || strings.EqualFold(s.Focus, catalog.Apps[i][1]) {
			return false
		}
		seen[i] = true
	}
	if len(s.Extra) > maxExtra {
		return false
	}
	for i, name := range s.Extra {
		same := func(other string) bool { return strings.EqualFold(name, other) }
		if !limitName(name) || same(s.Focus) || slices.ContainsFunc(s.Extra[:i], same) ||
			slices.ContainsFunc(catalog.Apps, func(app [4]string) bool { return same(app[1]) }) ||
			(s.Game > 0 && slices.ContainsFunc(catalog.Games[s.Game][1:], same)) {
			return false
		}
	}
	return true
}
func random() string {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buf[:])
}
func handler(key string, api http.Handler) http.Handler {
	sub, _ := fs.Sub(site, "site")
	files := http.FileServer(http.FS(sub))
	index, _ := site.ReadFile("site/index.html")
	html := strings.Replace(string(index), "{{KEY}}", key, 1)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		csp := "default-src 'self'; img-src 'self' data:; connect-src 'self' https://speed.cloudflare.com; style-src 'self' 'unsafe-inline'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'"
		if key == "" {
			csp = strings.Replace(csp, "frame-ancestors 'none'; ", "", 1)
		}
		w.Header().Set("Content-Security-Policy", csp)
		w.Header().Set("Cache-Control", "no-store")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if key == "" || r.Method != "POST" || r.Header.Get("X-Velox") != key || r.Header.Get("Origin") != "http://"+r.Host || r.Header.Get("Content-Type") != "application/json" {
				http.Error(w, "Interdit", 403)
				return
			}
			api.ServeHTTP(w, r)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			http.Error(w, "Méthode refusée", 405)
			return
		}
		switch r.URL.Path {
		case "/", "/index.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, html)
		case "/Velox-Windows.zip":
			if key == "" {
				download(w, r)
			} else {
				http.NotFound(w, r)
			}
		default:
			files.ServeHTTP(w, r)
		}
	})
}
func parseConfig(r *http.Request) settings {
	q := r.URL.Query()
	p, _ := strconv.Atoi(q.Get("profile"))
	rate, _ := strconv.Atoi(q.Get("rate"))
	d, _ := strconv.Atoi(q.Get("duration"))
	g, _ := strconv.Atoi(q.Get("game"))
	s := settings{Profile: p, Rate: rate, Duration: d, Game: g, Auto: q.Get("auto") == "1", Apps: []int{}}
	if len(q.Get("apps")) <= 32 {
		for _, v := range strings.Split(q.Get("apps"), ",") {
			i, err := strconv.Atoi(v)
			if err == nil {
				s.Apps = append(s.Apps, i)
			}
		}
	}
	if !s.valid() {
		return settings{Profile: 0, Rate: 128, Duration: 60, Apps: []int{0}, Auto: true}
	}
	return s
}
func parseBody(w http.ResponseWriter, r *http.Request) (s settings, ok bool) {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if err := d.Decode(&s); err != nil || !s.valid() {
		http.Error(w, "Réglages refusés", 400)
		return s, false
	}
	return s, true
}
