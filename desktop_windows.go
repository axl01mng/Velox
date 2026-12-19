package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const windowClass = "VeloxDesktopWindow"

var user32 = syscall.NewLazyDLL("user32.dll")

func windowHandle() uintptr {
	h, _, _ := user32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(wide(windowClass))), 0)
	return h
}

// The first instance owns the session. A second launch only restores it.
func activateWindow() {
	h := windowHandle()
	if h == 0 {
		warn(say("Velox est déjà en cours de démarrage ou une ancienne version est ouverte. Si vous utilisiez la version 1.3, fermez ses onglets et attendez la fin de son service local.", "Velox is already starting, or an older version is open. If you used version 1.3, close its tabs and wait for its local service to end."))
		return
	}
	if iconic, _, _ := user32.NewProc("IsIconic").Call(h); iconic != 0 {
		user32.NewProc("ShowWindowAsync").Call(h, 9) // SW_RESTORE
	} else if windowAway() {
		user32.NewProc("ShowWindowAsync").Call(h, 5) // SW_SHOW
	}
	user32.NewProc("SetForegroundWindow").Call(h)
}

// windowAway is true when the user cannot see what Velox displays.
func windowAway() bool {
	h := windowHandle()
	iconic, _, _ := user32.NewProc("IsIconic").Call(h)
	visible, _, _ := user32.NewProc("IsWindowVisible").Call(h)
	return iconic != 0 || visible == 0
}

// hideWindow leaves only the icon near the clock. Minimising first suspends
// the page, and makes any later activation restore the window.
func hideWindow() {
	h := windowHandle()
	user32.NewProc("ShowWindow").Call(h, 6) // SW_MINIMIZE
	user32.NewProc("ShowWindow").Call(h, 0) // SW_HIDE
}

func confirmClose() bool {
	question, owner := uintptr(0x24|0x100), windowHandle() // MB_YESNO, MB_ICONQUESTION, default No
	if windowAway() {
		question, owner = question|0x50000, 0 // MB_SETFOREGROUND, MB_TOPMOST
	}
	response, _, _ := user32.NewProc("MessageBoxW").Call(owner,
		uintptr(unsafe.Pointer(wide(say("Une priorité réseau est active. Voulez-vous arrêter la session et quitter Velox ?\n\nPour garder la priorité, choisissez Non puis réduisez la fenêtre.", "A network priority is active. Stop the session and quit Velox?\n\nTo keep the priority, choose No, then minimize the window.")))),
		uintptr(unsafe.Pointer(wide(say("Quitter Velox", "Quit Velox")))), question)
	return response == 6
}

// Measure the available work area in logical pixels, leaving room for the
// title bar, monitor scaling and taskbar on smaller laptop displays.
func windowSize() (int, int) {
	var r struct{ X, Y, Right, Bottom int32 }
	ok, _, _ := user32.NewProc("SystemParametersInfoW").Call(0x0030, 0, uintptr(unsafe.Pointer(&r)), 0)
	if ok == 0 {
		return 1050, 700
	}
	dpi := 96
	proc := user32.NewProc("GetDpiForSystem")
	if proc.Find() == nil {
		v, _, _ := proc.Call()
		if v > 0 {
			dpi = int(v)
		}
	}
	return max(640, min(1330, int(r.Right-r.X)*96/dpi-48)), max(440, min(965, int(r.Bottom-r.Y)*96/dpi-64))
}

func saveCSV(ctx context.Context, data string) (bool, error) {
	path, err := wruntime.SaveFileDialog(ctx, wruntime.SaveDialogOptions{
		Title: say("Exporter l’historique de Velox", "Export the Velox history"), DefaultFilename: "Velox-tests.csv",
		Filters: []wruntime.FileFilter{{DisplayName: say("Tableau CSV (*.csv)", "CSV table (*.csv)"), Pattern: "*.csv"}},
	})
	if err != nil || path == "" {
		return false, err
	}
	if !strings.EqualFold(filepath.Ext(path), ".csv") {
		return false, errors.New("extension CSV requise")
	}
	if err = os.WriteFile(path, []byte(data), 0600); err != nil {
		return false, err
	}
	return true, nil
}

func desktopSecurity(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self' https://speed.cloudflare.com; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; script-src 'self'; base-uri 'none'; frame-src 'none'; frame-ancestors 'none'; form-action 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func runDesktop(s *session, file string, hidden bool) error {
	files, err := fs.Sub(site, "site")
	if err != nil {
		return err
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	profile := filepath.Join(base, "Velox", "WebView2")
	if err = os.MkdirAll(profile, 0700); err != nil {
		return err
	}
	pending := filepath.Join(base, "Velox", "rapport.json")
	s.restoreReport(pending)
	width, height := windowSize()
	messages := windows.DefaultMessages()
	messages.InstallationRequired = say("Velox utilise Microsoft Edge WebView2 pour afficher sa fenêtre. Cliquez sur OK pour télécharger et installer ce composant Microsoft.", "Velox uses Microsoft Edge WebView2 to display its window. Click OK to download and install this Microsoft component.")
	messages.UpdateRequired = say("WebView2 doit être mis à jour. Cliquez sur OK pour lancer sa mise à jour.", "WebView2 must be updated. Click OK to start the update.")
	messages.Error = say("Erreur au lancement de Velox", "Velox could not start")
	messages.MissingRequirements = say("Velox · Composant Windows requis", "Velox · Windows component required")
	messages.Webview2NotInstalled = say("Microsoft Edge WebView2 n’est pas installé.", "Microsoft Edge WebView2 is not installed.")
	messages.FailedToInstall = say("Installation impossible. Installez le module WebView2 de Microsoft puis relancez Velox.", "Installation failed. Install WebView2 from Microsoft, then start Velox again.")
	messages.WebView2ProcessCrash = say("Le composant d’affichage de Velox s’est arrêté. Relancez l’application.", "The display component of Velox stopped. Start the application again.")
	var appCtx context.Context
	ready := make(chan struct{})
	d := &Desktop{s: s, save: func(data string) (bool, error) { <-ready; return saveCSV(appCtx, data) }}
	// The page cannot notice a hidden start: WebView2 reports it as visible.
	var sleeping atomic.Bool
	sleeping.Store(hidden)
	d.asleep = func() bool {
		if sleeping.Load() && !windowAway() {
			sleeping.Store(false)
		}
		return sleeping.Load()
	}
	d.startup = windowsStartup(file, startupName)
	d.startup.repair()
	d.language = filepath.Join(base, "Velox", languageFile)
	s.hours = openWatcher(filepath.Join(base, "Velox", "suivi.json"))
	quit := func() { <-ready; d.leaving.Store(true); wruntime.Quit(appCtx) }
	d.updates = windowsUpdates(quit)
	icon, _ := openTray()
	done := make(chan struct{})
	open := func(reason string) { <-ready; activateWindow(); wruntime.EventsEmit(appCtx, "wake", reason) }
	if icon != nil {
		go d.follow(icon, done)
		go d.answer(icon, done, open, quit)
	}
	go s.background(done, func(exe string) {
		if icon != nil && windowAway() {
			icon.notify(fmt.Sprintf(say("%s est ouvert", "%s is open"), gameTitle(exe)), say("Cliquez ici pour activer le Focus.", "Click here to turn on Focus."))
		}
	})
	go s.watchHours(watchEvery, done)
	if hidden {
		// Without its icon, a hidden Velox would be impossible to find.
		time.AfterFunc(45*time.Second, func() {
			if !icon.visible() && windowAway() {
				open("start")
			}
		})
	}
	err = wails.Run(&options.App{
		StartHidden: hidden,
		Title:       "Velox", Width: width, Height: height, MinWidth: 640, MinHeight: 440,
		BackgroundColour: options.NewRGB(9, 12, 19),
		AssetServer:      &assetserver.Options{Assets: files, Middleware: func(next http.Handler) http.Handler { return desktopSecurity(localized(next)) }},
		Bind:             []interface{}{d},
		Windows: &windows.Options{
			WindowClassName: windowClass, Theme: windows.Dark, WebviewUserDataPath: profile,
			Messages: messages, DLLSearchPaths: windows.DLLSearchSystem32,
			IsZoomControlEnabled: true,
		},
		OnStartup: func(ctx context.Context) { appCtx = ctx; close(ready) },
		OnBeforeClose: func(context.Context) bool {
			leaving := d.leaving.Swap(false)
			if !leaving && d.stays() && icon.visible() {
				hideWindow()
				return true
			}
			return !d.closeRequested(confirmClose)
		},
	})
	close(done)
	icon.close()
	// Closing a window terminates the rules, minimising it does not.
	s.stop()
	s.keepReport(pending)
	s.hours.save()
	if d.Status().Error == "cleanup" {
		warn(say("Le retrait des règles réseau n’a pas pu être confirmé. Redémarrez Windows si une limite persiste.", "The network rules could not be confirmed as removed. Restart Windows if a limit remains."))
	}
	return err
}

// follow keeps the icon up to date and announces what happens meanwhile.
func (d *Desktop) follow(icon *tray, done <-chan struct{}) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	ms, seen := boxUnknown, d.Report().ID
	for n := 0; ; n++ {
		state, on := d.s.traySnapshot(ms, n%5 == 0)
		ms = state.MS
		icon.set(state, state.tip(time.Now()), on)
		if r := d.Report(); r.ID != seen {
			if seen = r.ID; r.ID != 0 && windowAway() {
				icon.notify(say("Session terminée", "Session over"), r.summary())
			}
		}
		select {
		case <-done:
			return
		case <-ticker.C:
		}
	}
}
func (d *Desktop) answer(icon *tray, done <-chan struct{}, open func(string), quit func()) {
	for {
		select {
		case <-done:
			return
		case event := <-icon.events:
			switch event {
			case "open", "notice":
				open(event)
			case "stop":
				go d.Stop()
			case "quit":
				go quit()
			}
		}
	}
}
