package main

import (
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var wlanAPI = syscall.NewLazyDLL(filepath.Join(sysdir(), "wlanapi.dll"))

// Since 2024 Windows asks for the location permission before it describes a
// network by name. The values below are exempt: they reveal no place.
const (
	wlanChannel  = 8
	wlanQuality  = 19 // recent versions of Windows 11
	wlanStrength = 0x10000102
)

func currentWifi() wifiInfo {
	unknown := wifiInfo{State: "unknown"}
	open, query := wlanAPI.NewProc("WlanOpenHandle"), wlanAPI.NewProc("WlanQueryInterface")
	list, release, closing := wlanAPI.NewProc("WlanEnumInterfaces"), wlanAPI.NewProc("WlanFreeMemory"), wlanAPI.NewProc("WlanCloseHandle")
	for _, p := range []*syscall.LazyProc{open, query, list, release, closing} {
		if p.Find() != nil {
			return unknown
		}
	}
	var version uint32
	var handle uintptr
	if code, _, _ := open.Call(2, 0, uintptr(unsafe.Pointer(&version)), uintptr(unsafe.Pointer(&handle))); code != 0 {
		return unknown
	}
	defer closing.Call(handle, 0)
	// WLAN_INTERFACE_INFO_LIST holds entries of 532 bytes after two counters.
	type entry struct {
		GUID  windows.GUID
		Name  [256]uint16
		State uint32
	}
	var found *struct {
		Count, Index uint32
		Items        [8]entry
	}
	if code, _, _ := list.Call(handle, 0, uintptr(unsafe.Pointer(&found))); code != 0 || found == nil {
		return unknown
	}
	defer release.Call(uintptr(unsafe.Pointer(found)))
	for i := range min(int(found.Count), len(found.Items)) {
		item := &found.Items[i]
		if item.State != 1 { // connected
			continue
		}
		ask := func(opcode uintptr) []byte {
			var size uint32
			var data *byte
			code, _, _ := query.Call(handle, uintptr(unsafe.Pointer(&item.GUID)), opcode, 0, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&data)), 0)
			if code != 0 || data == nil {
				return nil
			}
			defer release.Call(uintptr(unsafe.Pointer(data)))
			return append([]byte(nil), unsafe.Slice(data, size)...)
		}
		if w, ok := readQuality(ask(wlanQuality)); ok {
			return w
		}
		strength, channel := ask(wlanStrength), ask(wlanChannel)
		if len(strength) < 4 {
			continue
		}
		w := wifiInfo{State: "ok", Signal: signalOf(*(*int32)(unsafe.Pointer(&strength[0])))}
		if len(channel) >= 4 {
			_, _, build := windows.RtlGetNtVersionNumbers()
			w.Band = bandOfChannel(*(*uint32)(unsafe.Pointer(&channel[0])), build >= 22000)
		}
		return w
	}
	return unknown
}
