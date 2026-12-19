package main

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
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
		warn("Velox est déjà en cours de démarrage ou une ancienne version est ouverte. Si vous utilisiez la version 1.3, fermez ses onglets et attendez la fin de son service local.")
		return
	}
	if iconic, _, _ := user32.NewProc("IsIconic").Call(h); iconic != 0 {
		user32.NewProc("ShowWindowAsync").Call(h, 9) // SW_RESTORE
	}
	user32.NewProc("SetForegroundWindow").Call(h)
}

func confirmClose() bool {
	const question = 0x24 | 0x100 // MB_YESNO, MB_ICONQUESTION, default No
	response, _, _ := user32.NewProc("MessageBoxW").Call(windowHandle(),
		uintptr(unsafe.Pointer(wide("Une priorité réseau est active. Voulez-vous arrêter la session et quitter Velox ?\n\nPour garder la priorité, choisissez Non puis réduisez la fenêtre."))),
		uintptr(unsafe.Pointer(wide("Quitter Velox"))), question)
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
		Title: "Exporter l’historique de Velox", DefaultFilename: "Velox-tests.csv",
		Filters: []wruntime.FileFilter{{DisplayName: "Tableau CSV (*.csv)", Pattern: "*.csv"}},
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

func runDesktop(s *session) error {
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
	messages.InstallationRequired = "Velox utilise Microsoft Edge WebView2 pour afficher sa fenêtre. Cliquez sur OK pour télécharger et installer ce composant Microsoft."
	messages.UpdateRequired = "WebView2 doit être mis à jour. Cliquez sur OK pour lancer sa mise à jour."
	messages.Error = "Erreur au lancement de Velox"
	messages.MissingRequirements = "Velox · Composant Windows requis"
	messages.Webview2NotInstalled = "Microsoft Edge WebView2 n’est pas installé."
	messages.FailedToInstall = "Installation impossible. Installez le module WebView2 de Microsoft puis relancez Velox."
	messages.WebView2ProcessCrash = "Le composant d’affichage de Velox s’est arrêté. Relancez l’application."
	var appCtx context.Context
	ready := make(chan struct{})
	d := &Desktop{s: s, save: func(data string) (bool, error) { <-ready; return saveCSV(appCtx, data) }}
	d.updates = windowsUpdates(func() { <-ready; wruntime.Quit(appCtx) })
	err = wails.Run(&options.App{
		Title: "Velox", Width: width, Height: height, MinWidth: 640, MinHeight: 440,
		BackgroundColour: options.NewRGB(9, 12, 19),
		AssetServer:      &assetserver.Options{Assets: files, Middleware: desktopSecurity},
		Bind:             []interface{}{d},
		Windows: &windows.Options{
			WindowClassName: windowClass, Theme: windows.Dark, WebviewUserDataPath: profile,
			Messages: messages, DLLSearchPaths: windows.DLLSearchSystem32,
			IsZoomControlEnabled: true,
		},
		OnStartup:     func(ctx context.Context) { appCtx = ctx; close(ready) },
		OnBeforeClose: func(context.Context) bool { return !d.closeRequested(confirmClose) },
	})
	// Closing a window terminates the rules, minimising it does not.
	s.stop()
	s.keepReport(pending)
	if d.Status().Error == "cleanup" {
		warn("Le retrait des règles réseau n’a pas pu être confirmé. Redémarrez Windows si une limite persiste.")
	}
	return err
}
