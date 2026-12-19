package main

import (
	"encoding/binary"
	"errors"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmApp          = 0x8000
	wmTrayEvent    = wmApp + 1
	wmTrayRefresh  = wmApp + 2
	wmTrayClose    = wmApp + 3
	wmDestroy      = 0x0002
	wmContextMenu  = 0x007B
	ninSelect      = 0x0400
	ninKeySelect   = 0x0401
	ninBalloonOpen = 0x0405
	menuOpen       = 1
	menuStop       = 2
	menuQuit       = 3
)

// notifyIconData is NOTIFYICONDATAW.
type notifyIconData struct {
	Size             uint32
	Wnd              uintptr
	ID, Flags, Event uint32
	Icon             uintptr
	Tip              [128]uint16
	State, StateMask uint32
	Info             [256]uint16
	Version          uint32
	InfoTitle        [64]uint16
	InfoFlags        uint32
	GUID             windows.GUID
	BalloonIcon      uintptr
}

var shell32 = syscall.NewLazyDLL("shell32.dll")
var notifyIcon = shell32.NewProc("Shell_NotifyIconW")

// tray owns the icon near the clock. Its window lives on one thread: other
// goroutines only leave a request and post a message.
type tray struct {
	events chan string
	wnd    uintptr
	mu     sync.Mutex
	state  trayState
	on     bool
	tip    string
	title  string
	info   string
	added  bool
	// Used by the thread of the window only.
	icon   uintptr
	shown  int32
	drawn  bool
	reborn uint32
}

func copyText(to []uint16, text string) {
	raw := syscall.StringToUTF16(text)
	if len(raw) > len(to) {
		raw = raw[:len(to)]
		raw[len(raw)-1] = 0
	}
	copy(to, raw)
}

// iconResource wraps the pixels in the format of an icon stored in a program.
func iconResource(pixels []byte, size int) []byte {
	out := make([]byte, 40, 40+len(pixels)+size*(size+31)/32*4)
	binary.LittleEndian.PutUint32(out, 40)
	binary.LittleEndian.PutUint32(out[4:], uint32(size))
	binary.LittleEndian.PutUint32(out[8:], uint32(size*2))
	binary.LittleEndian.PutUint16(out[12:], 1)
	binary.LittleEndian.PutUint16(out[14:], 32)
	for y := size - 1; y >= 0; y-- {
		out = append(out, pixels[y*size*4:(y+1)*size*4]...)
	}
	return append(out, make([]byte, (size+31)/32*4*size)...)
}
func smallIcon() int {
	n, _, _ := user32.NewProc("GetSystemMetrics").Call(49) // SM_CXSMICON
	return max(16, min(64, int(n)))
}
func delayIcon(ms int32) uintptr {
	size := smallIcon()
	raw := iconResource(drawDelay(ms, size), size)
	h, _, _ := user32.NewProc("CreateIconFromResourceEx").Call(uintptr(unsafe.Pointer(&raw[0])), uintptr(len(raw)), 1, 0x00030000, uintptr(size), uintptr(size), 0)
	return h
}

// veloxIcon is the icon of the program itself, number 3 in its resources.
func veloxIcon() uintptr {
	var module windows.Handle
	if windows.GetModuleHandleEx(0, nil, &module) != nil {
		return 0
	}
	size := uintptr(smallIcon())
	h, _, _ := user32.NewProc("LoadImageW").Call(uintptr(module), 3, 1, size, size, 0)
	return h
}

func openTray() (*tray, error) {
	t := &tray{events: make(chan string, 8), shown: boxUnknown}
	opened := make(chan bool)
	go t.run(opened)
	if !<-opened {
		return nil, errors.New("tray unavailable")
	}
	return t, nil
}

func (t *tray) run(opened chan<- bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	name := wide("VeloxTrayWindow")
	var module windows.Handle
	windows.GetModuleHandleEx(0, nil, &module)
	class := struct {
		Size, Style                        uint32
		Proc                               uintptr
		ClassExtra, WindowExtra            int32
		Instance, Icon, Cursor, Background uintptr
		Menu, Name                         *uint16
		SmallIcon                          uintptr
	}{Proc: syscall.NewCallback(t.proc), Instance: uintptr(module), Name: name}
	class.Size = uint32(unsafe.Sizeof(class))
	user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&class)))
	// Explorer announces a new taskbar to top-level windows only, so this one
	// cannot be a message-only window. It is never shown.
	t.wnd, _, _ = user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), 0, 0, 0, 0, 0, 0, 0, uintptr(module), 0)
	again, _, _ := user32.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(wide("TaskbarCreated"))))
	t.reborn = uint32(again)
	opened <- t.wnd != 0
	if t.wnd == 0 {
		return
	}
	var msg struct {
		Wnd            uintptr
		Message        uint32
		WParam, LParam uintptr
		Time           uint32
		X, Y           int32
		Private        uint32
	}
	get, dispatch := user32.NewProc("GetMessageW"), user32.NewProc("DispatchMessageW")
	for {
		if more, _, _ := get.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0); int32(more) <= 0 {
			return
		}
		dispatch.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (t *tray) send(event string) {
	select {
	case t.events <- event:
	default:
	}
}

func (t *tray) proc(wnd uintptr, message uint32, w, l uintptr) uintptr {
	switch {
	case message == wmTrayEvent:
		switch uint32(l) & 0xFFFF {
		case ninSelect, ninKeySelect:
			t.send("open")
		case ninBalloonOpen:
			t.send("notice")
		case wmContextMenu:
			t.menu(int32(int16(w)), int32(int16(w>>16)))
		}
		return 0
	case message == wmTrayRefresh:
		t.refresh()
		return 0
	case message == wmTrayClose:
		user32.NewProc("DestroyWindow").Call(wnd)
		return 0
	case message == wmDestroy:
		t.remove()
		user32.NewProc("PostQuitMessage").Call(0)
		return 0
	case t.reborn != 0 && message == t.reborn:
		t.mu.Lock()
		t.added = false
		t.mu.Unlock()
		t.refresh()
		return 0
	}
	r, _, _ := user32.NewProc("DefWindowProcW").Call(wnd, uintptr(message), w, l)
	return r
}

func (t *tray) data(flags uint32) *notifyIconData {
	d := &notifyIconData{Wnd: t.wnd, ID: 1, Flags: flags, Event: wmTrayEvent}
	d.Size = uint32(unsafe.Sizeof(*d))
	return d
}
func (t *tray) remove() {
	t.mu.Lock()
	added := t.added
	t.added = false
	t.mu.Unlock()
	if added {
		notifyIcon.Call(2, uintptr(unsafe.Pointer(t.data(0)))) // NIM_DELETE
	}
	if t.icon != 0 {
		user32.NewProc("DestroyIcon").Call(t.icon)
		t.icon = 0
	}
	t.drawn = false
}

func (t *tray) refresh() {
	t.mu.Lock()
	on, ms, tip, title, info, added := t.on, t.state.MS, t.tip, t.title, t.info, t.added
	t.title, t.info = "", ""
	t.mu.Unlock()
	if !on {
		t.remove()
		return
	}
	const message, icon, text, balloon, showTip = 1, 2, 4, 0x10, 0x80
	d := t.data(message | icon | text | showTip)
	old := uintptr(0)
	if !t.drawn || t.shown != ms {
		old = t.icon
		if t.icon = 0; ms != boxUnknown {
			t.icon = delayIcon(ms)
		}
		if t.icon == 0 {
			t.icon = veloxIcon()
		}
		t.shown, t.drawn = ms, true
	}
	d.Icon = t.icon
	copyText(d.Tip[:], tip)
	if !added {
		ok, _, _ := notifyIcon.Call(0, uintptr(unsafe.Pointer(d))) // NIM_ADD
		if ok != 0 {
			d.Version = 4
			notifyIcon.Call(4, uintptr(unsafe.Pointer(d))) // NIM_SETVERSION
			t.mu.Lock()
			t.added = true
			t.mu.Unlock()
			added = true
		}
	} else if ok, _, _ := notifyIcon.Call(1, uintptr(unsafe.Pointer(d))); ok == 0 { // NIM_MODIFY
		// Explorer lost the icon: add it again on the next refresh.
		t.mu.Lock()
		t.added = false
		t.mu.Unlock()
	}
	if old != 0 {
		user32.NewProc("DestroyIcon").Call(old)
	}
	if added && info != "" {
		d = t.data(balloon)
		copyText(d.InfoTitle[:], title)
		copyText(d.Info[:], info)
		d.InfoFlags = 0x90 // silent, and respects the quiet hours of Windows
		notifyIcon.Call(1, uintptr(unsafe.Pointer(d)))
	}
}

func (t *tray) menu(x, y int32) {
	menu, _, _ := user32.NewProc("CreatePopupMenu").Call()
	if menu == 0 {
		return
	}
	defer user32.NewProc("DestroyMenu").Call(menu)
	t.mu.Lock()
	state := t.state
	t.mu.Unlock()
	add := func(flags, id uintptr, text string) {
		user32.NewProc("AppendMenuW").Call(menu, flags, id, uintptr(unsafe.Pointer(wide(text))))
	}
	add(0, menuOpen, say("Ouvrir Velox", "Open Velox"))
	if state.Active {
		add(0, menuStop, say("Arrêter · ", "Stop · ")+state.name())
	}
	add(0x800, 0, "")
	add(0, menuQuit, say("Quitter Velox", "Quit Velox"))
	user32.NewProc("SetMenuDefaultItem").Call(menu, menuOpen, 0)
	// Without this, a click elsewhere would leave the menu open.
	user32.NewProc("SetForegroundWindow").Call(t.wnd)
	picked, _, _ := user32.NewProc("TrackPopupMenu").Call(menu, 0x0100|0x0080|0x0002, uintptr(x), uintptr(y), 0, t.wnd, 0)
	user32.NewProc("PostMessageW").Call(t.wnd, 0, 0, 0)
	switch picked {
	case menuOpen:
		t.send("open")
	case menuStop:
		t.send("stop")
	case menuQuit:
		t.send("quit")
	}
}

func (t *tray) post(message uintptr) {
	user32.NewProc("PostMessageW").Call(t.wnd, message, 0, 0)
}

// set updates the icon. An unchanged state costs nothing once it is shown.
func (t *tray) set(state trayState, tip string, on bool) {
	t.mu.Lock()
	same := t.on == on && t.added == on && t.tip == tip && t.state.MS == state.MS && t.state.Active == state.Active
	t.state, t.tip, t.on = state, tip, on
	t.mu.Unlock()
	if !same {
		t.post(wmTrayRefresh)
	}
}

// notify shows a Windows notification. Clicking it opens Velox.
func (t *tray) notify(title, info string) {
	t.mu.Lock()
	on := t.on
	if on {
		t.title, t.info = title, info
	}
	t.mu.Unlock()
	if on {
		t.post(wmTrayRefresh)
	}
}

// visible tells whether the user can get Velox back from the icon.
func (t *tray) visible() bool {
	if t == nil {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.on && t.added
}
func (t *tray) close() {
	if t != nil {
		t.post(wmTrayClose)
	}
}
