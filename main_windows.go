package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func download(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }
func wide(s string) *uint16                           { p, _ := syscall.UTF16PtrFromString(s); return p }
func open(verb, file, params string) bool {
	fn := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ret, _, _ := fn.Call(0, uintptr(unsafe.Pointer(wide(verb))), uintptr(unsafe.Pointer(wide(file))), uintptr(unsafe.Pointer(wide(params))), 0, 1)
	return ret > 32
}
func warn(text string) {
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(wide(text))), uintptr(unsafe.Pointer(wide("Velox"))), 0x30)
}
func sysdir() string {
	buf := make([]uint16, 512)
	n, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 || n >= uintptr(len(buf)) {
		return ""
	}
	return syscall.UTF16ToString(buf)
}
func powershell(script string) bool {
	root := sysdir()
	if root == "" || script == "" {
		return false
	}
	bin := filepath.Join(root, "WindowsPowerShell", "v1.0", "powershell.exe")
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Dir = root
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	output, err := cmd.Output()
	return err == nil && strings.HasSuffix(strings.TrimSpace(string(output)), "verified")
}

// Reopening Velox brings back the same session, including an active timer.
func instance() syscall.Handle {
	kernel := syscall.NewLazyDLL("kernel32.dll")
	h, _, err := kernel.NewProc("CreateEventW").Call(0, 0, 0, uintptr(unsafe.Pointer(wide("Local\\VeloxPanel_89b73075"))))
	if h == 0 {
		warn("Windows ne peut pas ouvrir Velox.")
		return 0
	}
	if err == syscall.ERROR_ALREADY_EXISTS {
		kernel.NewProc("SetEvent").Call(h)
		syscall.CloseHandle(syscall.Handle(h))
		return 0
	}
	return syscall.Handle(h)
}

// Group by executable within the current interactive Windows session.
// Never collect window titles, full paths or command lines.
var getSession = syscall.NewLazyDLL("kernel32.dll").NewProc("ProcessIdToSessionId")

func sessionOf(pid uint32) (uint32, bool) {
	var sid uint32
	ok, _, _ := getSession.Call(uintptr(pid), uintptr(unsafe.Pointer(&sid)))
	return sid, ok != 0
}
func listApps() ([]string, error) {
	ours, ok := sessionOf(uint32(os.Getpid()))
	if !ok {
		return nil, fmt.Errorf("session unavailable")
	}
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(snap)
	var entry syscall.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	seen := map[string]bool{}
	names := []string{}
	for err = syscall.Process32First(snap, &entry); err == nil; err = syscall.Process32Next(snap, &entry) {
		if entry.ProcessID == uint32(os.Getpid()) {
			continue
		}
		name := syscall.UTF16ToString(entry.ExeFile[:])
		key := strings.ToLower(name)
		if !focusName(name) || seen[key] {
			continue
		}
		if id, ok := sessionOf(entry.ProcessID); !ok || id != ours {
			continue
		}
		names = append(names, name)
		seen[key] = true
	}
	if err != syscall.ERROR_NO_MORE_FILES {
		return nil, err
	}
	sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
	return names, nil
}
func scanKnown() (detection, error) {
	names, err := listApps()
	if err != nil {
		return detection{}, err
	}
	return detect(func(exe string) bool {
		for _, name := range names {
			if strings.EqualFold(name, exe) {
				return true
			}
		}
		return false
	}), nil
}

func main() {
	if len(os.Args) > 1 {
		if len(os.Args) == 4 && os.Args[1] == "--session" {
			port, err := strconv.Atoi(os.Args[2])
			if err == nil {
				dialWorker(port, os.Args[3], powershell)
			}
		}
		return
	}
	event := instance()
	if event == 0 {
		return
	}
	defer syscall.CloseHandle(event)
	file, err := os.Executable()
	if err != nil {
		return
	}
	l, err := net.Listen("tcp4", "127.0.0.1:53274")
	if err != nil {
		// Never send the browser to an unverified process on this port.
		l, err = net.Listen("tcp4", "127.0.0.1:0")
	}
	if err != nil {
		warn("Impossible d’ouvrir le panneau sur cet ordinateur.")
		return
	}
	defer l.Close()
	s := &session{scan: scanKnown, list: listApps, probe: echoPing, lastSeen: time.Now(), launch: func(port int, nonce string) bool {
		return open("runas", file, fmt.Sprintf("--session %d %s", port, nonce))
	}}
	if b, err := os.ReadFile(filepath.Join(filepath.Dir(file), "profil.json")); err == nil && len(b) < 1024 {
		var config settings
		if json.Unmarshal(b, &config) == nil && config.valid() && config.Focus == "" {
			s.state.Config = config
		}
	}
	host := l.Addr().String()
	landing := "http://" + host + "/"
	if raw, err := os.ReadFile(filepath.Join(filepath.Dir(file), "focus.json")); err == nil && len(raw) < 1024 {
		var plan focusPlan
		if json.Unmarshal(raw, &plan) == nil && plan.valid() {
			s.focusPlan = &plan
			landing += "#focus"
		}
	}
	h := handler(random(), s)
	srv := http.Server{ReadHeaderTimeout: 6 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 16384, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "Hôte refusé", 403)
			return
		}
		h.ServeHTTP(w, r)
	})}
	go func() {
		for range time.Tick(10 * time.Second) {
			s.Lock()
			quit := !s.state.Active && time.Since(s.lastSeen) > 3*time.Minute
			s.Unlock()
			if quit {
				srv.Close()
				return
			}
		}
	}()
	go func() {
		for {
			s.Lock()
			s.lastSeen = time.Now()
			s.Unlock()
			if !open("open", landing, "") {
				warn("Ouvrez cette adresse dans votre navigateur sur ce PC : http://" + host + "/")
			}
			r, e := syscall.WaitForSingleObject(event, syscall.INFINITE)
			if e != nil || r != syscall.WAIT_OBJECT_0 {
				return
			}
		}
	}()
	srv.Serve(l)
	s.stop()
}
