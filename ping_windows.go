package main

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Microsoft IP Helper returns network round-trip time in milliseconds.
// Destinations are the fixed test server, the router that Windows uses to
// reach it, or the game server seen in a capture. The interface names none.
var ipHelper = syscall.NewLazyDLL(filepath.Join(sysdir(), "iphlpapi.dll"))
var icmpOpen = ipHelper.NewProc("IcmpCreateFile")
var icmpSend = ipHelper.NewProc("IcmpSendEcho")
var icmpClose = ipHelper.NewProc("IcmpCloseHandle")
var bestRoute = ipHelper.NewProc("GetBestRoute")

var testServer = netip.AddrFrom4([4]byte{1, 1, 1, 1})

// Addresses are passed in network order, as stored in memory.
func rawAddr(a netip.Addr) uint32 {
	b := a.As4()
	return binary.LittleEndian.Uint32(b[:])
}

func echo(to netip.Addr, timeout uint32) (uint32, error) {
	if !to.Is4() || icmpOpen.Find() != nil || icmpSend.Find() != nil || icmpClose.Find() != nil {
		return 0, fmt.Errorf("ICMP unavailable")
	}
	h, _, err := icmpOpen.Call()
	if h == ^uintptr(0) || h == 0 {
		return 0, err
	}
	defer icmpClose.Call(h)
	address := rawAddr(to)
	var payload [32]byte
	// Fixed leading fields of ICMP_ECHO_REPLY on both 32- and 64-bit Windows.
	var reply struct {
		Address, Status, RTT uint32
		Rest                 [128]uint64
	}
	n, _, err := icmpSend.Call(h, uintptr(address), uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)), 0, uintptr(unsafe.Pointer(&reply)), unsafe.Sizeof(reply), uintptr(timeout))
	if n == 0 {
		return 0, err
	}
	if reply.Status != 0 || reply.Address != address {
		return 0, fmt.Errorf("echo status %d", reply.Status)
	}
	return reply.RTT, nil
}

func echoPing() (uint32, error) { return echo(testServer, 1600) }
func hostPing(to netip.Addr) (uint32, error) {
	if !publicHost(to) {
		return 0, fmt.Errorf("address refused")
	}
	return echo(to, 1200)
}

// routerPing reaches the next hop towards the test server: the user's box.
func routerPing() (uint32, error) {
	var row [14]uint32 // MIB_IPFORWARDROW
	if bestRoute.Find() != nil {
		return 0, errNoRouter
	}
	code, _, _ := bestRoute.Call(uintptr(rawAddr(testServer)), 0, uintptr(unsafe.Pointer(&row)))
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], row[3])
	// 4 is a route through another device. A box has a private address.
	if next := netip.AddrFrom4(b); code == 0 && row[5] == 4 && next.IsPrivate() {
		return echo(next, 1200)
	}
	return 0, errNoRouter
}

// carried counts the bytes of the adapter that reaches Internet.
func carried() (in, out uint64, ok bool) {
	var index uint32
	if windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: testServer.As4()}, &index) != nil {
		return 0, 0, false
	}
	row := windows.MibIfRow2{InterfaceIndex: index}
	if windows.GetIfEntry2Ex(windows.MibIfEntryNormal, &row) != nil {
		return 0, 0, false
	}
	return row.InOctets, row.OutOctets, true
}
func exchanged() (uint64, bool) {
	in, out, ok := carried()
	return in + out, ok
}
