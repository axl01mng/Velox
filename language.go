package main

import (
	"errors"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
)

// The interface exists in two builds made from the same source. Go serves
// the one that matches and translates its few own messages.
var english atomic.Bool

const languageFile = "langue.txt"

var errLanguage = errors.New("langue inconnue")

func say(fr, en string) string {
	if english.Load() {
		return en
	}
	return fr
}

// startLanguage applies the saved choice, or the language of Windows.
func startLanguage(path, system string) {
	if raw, err := os.ReadFile(path); err == nil && len(raw) == 2 {
		system = string(raw)
	}
	english.Store(!strings.HasPrefix(strings.ToLower(system), "fr"))
}

// SetLanguage accepts fr or en. The page must be reloaded afterwards.
func (d *Desktop) SetLanguage(code string) error {
	if code != "fr" && code != "en" {
		return errLanguage
	}
	if d.language != "" {
		if err := os.WriteFile(d.language, []byte(code), 0600); err != nil {
			return err
		}
	}
	english.Store(code == "en")
	return nil
}

// localized serves the page of the current language at the same address.
func localized(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if english.Load() && (r.URL.Path == "/" || r.URL.Path == "/index.html") {
			r = r.Clone(r.Context())
			r.URL.Path = "/en/"
		}
		next.ServeHTTP(w, r)
	})
}
