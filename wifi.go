package main

import "encoding/binary"

// wifiInfo describes the radio link only. The name of the network and the
// address of its access point are never read.
type wifiInfo struct {
	State  string `json:"state"`  // ok, none without Wi-Fi, or unknown
	Signal int    `json:"signal"` // 0 to 100
	Band   string `json:"band"`   // 2.4, 5, 6 or empty when Windows is unsure
	Mbps   int    `json:"mbps"`   // speed of the link, not of the Internet
}

// signalOf follows the scale documented by Microsoft: -100 dBm is 0 and
// -50 dBm is 100.
func signalOf(rssi int32) int { return int(min(100, max(0, 2*(rssi+100)))) }

func bandOf(mhz uint32) string {
	if mhz > 100_000 { // the documentation announces kHz under a MHz name
		mhz /= 1000
	}
	switch {
	case mhz >= 2400 && mhz < 2500:
		return "2.4"
	case mhz >= 5000 && mhz < 5925:
		return "5"
	case mhz >= 5925 && mhz < 7200:
		return "6"
	}
	return ""
}

// bandOfChannel is for the versions of Windows that give no frequency. The
// 6 GHz band reuses most numbers: there, only some channels are certain.
func bandOfChannel(channel uint32, sixGHz bool) string {
	switch {
	case channel >= 1 && channel <= 14 && (!sixGHz || channel%4 != 1):
		return "2.4"
	case channel >= 36 && channel <= 177 && (!sixGHz || channel%4 == 0):
		return "5"
	}
	return ""
}

// readQuality decodes WLAN_REALTIME_CONNECTION_QUALITY. With several links
// (Wi-Fi 7), the strongest one is shown.
func readQuality(raw []byte) (w wifiInfo, ok bool) {
	const head, link = 24, 272
	if len(raw) < head+16 {
		return w, false
	}
	u32 := func(at int) uint32 { return binary.LittleEndian.Uint32(raw[at:]) }
	w = wifiInfo{State: "ok", Signal: int(min(100, u32(4)))}
	best := int32(-1000)
	for i := range min(int(u32(20)), 4) {
		at := head + i*link
		if len(raw) < at+16 {
			break
		}
		if rssi := int32(u32(at + 12)); rssi > best {
			best, w.Band = rssi, bandOf(u32(at+4))
		}
	}
	return w, true
}

// Wifi is read again every second while its window is open.
func (d *Desktop) Wifi() wifiInfo {
	link := d.Link()
	if link.Kind != "wifi" || d.s.wifi == nil {
		return wifiInfo{State: "none"}
	}
	w := d.s.wifi()
	w.Mbps = link.Mbps
	return w
}
