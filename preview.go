//go:build !windows

package main

import (
	"archive/zip"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"
)

func download(w http.ResponseWriter, r *http.Request) {
	c := parseConfig(r)
	cfg, _ := json.MarshalIndent(c, "", "  ")
	payload, err := os.Open("../release/base.zip")
	if err != nil {
		http.Error(w, "Archive indisponible", 503)
		return
	}
	defer payload.Close()
	stat, err := payload.Stat()
	if err != nil {
		http.Error(w, "Archive indisponible", 503)
		return
	}
	src, err := zip.NewReader(payload, stat.Size())
	if err != nil {
		http.Error(w, "Archive indisponible", 503)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", "attachment; filename=\"Velox-Windows.zip\"")
	if r.Method == "HEAD" {
		return
	}
	z := zip.NewWriter(w)
	defer z.Close()
	for _, file := range src.File {
		if err := z.Copy(file); err != nil {
			return
		}
	}
	if r.URL.Query().Get("focus") == "1" {
		q := r.URL.Query()
		preset, _ := strconv.Atoi(q.Get("preset"))
		minutes, _ := strconv.Atoi(q.Get("minutes"))
		plan := focusPlan{preset, minutes, q.Get("limit") != "0"}
		if !plan.valid() {
			plan = focusPlan{0, 60, true}
		}
		f, err := z.Create("Velox/focus.json")
		if err == nil {
			json.NewEncoder(f).Encode(plan)
		}
	}
	out, err := z.Create("Velox/profil.json")
	if err == nil {
		out.Write(cfg)
	}
}
func main() {
	srv := http.Server{Addr: "0.0.0.0:3000", Handler: handler("", nil), ReadHeaderTimeout: 8 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32768}
	log.Fatal(srv.ListenAndServe())
}
