package main

// linkInfo is wifi, ethernet, mobile, vpn or empty when Windows is unsure.
type linkInfo struct {
	Kind string `json:"kind"`
	Mbps int    `json:"mbps"`
}

func describeLink(ifType, medium uint32, hardware bool, bits uint64) linkInfo {
	l := linkInfo{}
	switch {
	case ifType == 71 || medium == 9: // IEEE 802.11
		l.Kind = "wifi"
	case ifType == 243 || ifType == 244 || medium == 8: // mobile broadband
		l.Kind = "mobile"
	case ifType == 23 || ifType == 53 || ifType == 131: // PPP, virtual, tunnel
		l.Kind = "vpn"
	case ifType == 6 && hardware && medium == 14: // IEEE 802.3
		l.Kind = "ethernet"
	}
	// Disconnected or virtual adapters can report an absurd speed.
	if l.Kind != "" && l.Kind != "vpn" && bits <= 400e9 {
		l.Mbps = int(bits / 1e6)
	}
	return l
}

func (d *Desktop) Link() linkInfo {
	if d.s.link == nil {
		return linkInfo{}
	}
	return d.s.link()
}
