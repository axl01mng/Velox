package main

import (
	"fmt"
	"path/filepath"
	"syscall"
	"unsafe"
)

// Microsoft IP Helper returns network round-trip time in milliseconds.
// The destination is fixed. Neither the UI nor another site can supply a host.
var ipHelper = syscall.NewLazyDLL(filepath.Join(sysdir(), "iphlpapi.dll"))
var icmpOpen = ipHelper.NewProc("IcmpCreateFile")
var icmpSend = ipHelper.NewProc("IcmpSendEcho")
var icmpClose = ipHelper.NewProc("IcmpCloseHandle")

func echoPing() (uint32, error) {
	if icmpOpen.Find() != nil || icmpSend.Find() != nil || icmpClose.Find() != nil {
		return 0, fmt.Errorf("ICMP unavailable")
	}
	h, _, err := icmpOpen.Call()
	if h == ^uintptr(0) || h == 0 {
		return 0, err
	}
	defer icmpClose.Call(h)
	const address = 0x01010101
	var payload [32]byte
	// Fixed leading fields of ICMP_ECHO_REPLY on both 32- and 64-bit Windows.
	var reply struct {
		Address, Status, RTT uint32
		Rest                 [128]uint64
	}
	n, _, err := icmpSend.Call(h, address, uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)), 0, uintptr(unsafe.Pointer(&reply)), unsafe.Sizeof(reply), 1600)
	if n == 0 {
		return 0, err
	}
	if reply.Status != 0 || reply.Address != address {
		return 0, fmt.Errorf("echo status %d", reply.Status)
	}
	return reply.RTT, nil
}
