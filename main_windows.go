package main

import (
	"context"
	"encoding/json"
	"fmt"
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

	"golang.org/x/sys/windows"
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
func instance(hidden bool) syscall.Handle {
	kernel := syscall.NewLazyDLL("kernel32.dll")
	h, _, err := kernel.NewProc("CreateEventW").Call(0, 0, 0, uintptr(unsafe.Pointer(wide("Local\\VeloxPanel_89b73075"))))
	if h == 0 {
		warn(say("Windows ne peut pas ouvrir Velox.", "Windows cannot open Velox."))
		return 0
	}
	if err == syscall.ERROR_ALREADY_EXISTS {
		if !hidden {
			activateWindow()
		}
		syscall.CloseHandle(syscall.Handle(h))
		return 0
	}
	return syscall.Handle(h)
}

// systemLanguage is the display language of Windows, such as fr-FR.
func systemLanguage() string {
	names, err := windows.GetUserPreferredUILanguages(8) // MUI_LANGUAGE_NAME
	if err != nil || len(names) == 0 {
		return "fr"
	}
	return names[0]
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
	hidden := len(os.Args) == 2 && os.Args[1] == hiddenFlag
	if len(os.Args) > 1 && !hidden {
		if len(os.Args) != 4 {
			return
		}
		port, err := strconv.Atoi(os.Args[2])
		if err != nil {
			return
		}
		switch os.Args[1] {
		case "--session":
			dialWorker(port, os.Args[3], powershell)
		case "--inspect":
			if conn := dialParent(port, os.Args[3]); conn != nil {
				inspector(conn, os.Args[3], captureTraffic)
			}
		}
		return
	}
	base, err := os.UserCacheDir()
	if err == nil {
		startLanguage(filepath.Join(base, "Velox", languageFile), systemLanguage())
	}
	event := instance(hidden)
	if event == 0 {
		return
	}
	defer syscall.CloseHandle(event)
	file, err := ownFile()
	if err != nil {
		return
	}
	elevated := func(mode string) func(int, string) bool {
		return func(port int, nonce string) bool {
			return open("runas", file, fmt.Sprintf("%s %d %s", mode, port, nonce))
		}
	}
	s := &session{scan: scanKnown, list: listApps, probe: echoPing, router: routerPing, host: hostPing, exchanged: exchanged, carried: carried, link: currentLink, wifi: currentWifi, launch: elevated("--session"), inspect: elevated("--inspect")}
	if b, err := os.ReadFile(filepath.Join(filepath.Dir(file), "profil.json")); err == nil && len(b) < 1024 {
		var config settings
		if json.Unmarshal(b, &config) == nil && config.valid() && config.Focus == "" {
			s.state.Config = config
		}
	}
	if raw, err := os.ReadFile(filepath.Join(filepath.Dir(file), "focus.json")); err == nil && len(raw) < 1024 {
		var plan focusPlan
		if json.Unmarshal(raw, &plan) == nil && plan.valid() {
			s.focusPlan = &plan
		}
	}
	if err := runDesktop(s, file, hidden); err != nil {
		warn(say("Velox ne peut pas ouvrir sa fenêtre. Vérifiez que Microsoft Edge WebView2 est installé et à jour.", "Velox cannot open its window. Check that Microsoft Edge WebView2 is installed and up to date.") + "\n\n" + err.Error())
	}
}
