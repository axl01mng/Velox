package main

import (
	"context"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Packet Monitor ships with Windows. Only fixed commands are run.
func pktmon(args ...string) bool {
	root := sysdir()
	if root == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(root, "PktMon.exe"), args...)
	cmd.Dir = root
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return cmd.Run() == nil
}

func processNames() map[uint32]string {
	names := map[uint32]string{}
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return names
	}
	defer syscall.CloseHandle(snap)
	var entry syscall.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = syscall.Process32First(snap, &entry); err == nil; err = syscall.Process32Next(snap, &entry) {
		names[entry.ProcessID] = syscall.UTF16ToString(entry.ExeFile[:])
	}
	return names
}

// addOwners records which program holds each local port at this instant.
func addOwners(owners map[portKey]string) {
	names := processNames()
	for _, t := range []struct {
		call                             string
		proto                            uint8
		family, class, row, port, pidPos int
	}{
		{"GetExtendedTcpTable", 6, windows.AF_INET, 5, 24, 8, 20},
		{"GetExtendedTcpTable", 6, windows.AF_INET6, 5, 56, 20, 52},
		{"GetExtendedUdpTable", 17, windows.AF_INET, 1, 12, 4, 8},
		{"GetExtendedUdpTable", 17, windows.AF_INET6, 1, 28, 20, 24},
	} {
		proc := ipHelper.NewProc(t.call)
		if proc.Find() != nil {
			continue
		}
		size := uint32(1 << 16)
		for range 4 {
			buf := make([]byte, size)
			code, _, _ := proc.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, uintptr(t.family), uintptr(t.class), 0)
			if code == uintptr(windows.ERROR_INSUFFICIENT_BUFFER) {
				size += 4096
				continue
			}
			if code == 0 {
				portTable(buf, t.row, t.port, t.pidPos, func(port uint16, pid uint32) {
					// Closing connections lose their owner. Keep the known one.
					if name := names[pid]; pid != 0 && name != "" {
						owners[portKey{t.proto, port}] = name
					}
				})
			}
			break
		}
	}
}

func captureTraffic(ctx context.Context) inspection {
	root, err := windows.GetSystemWindowsDirectory()
	if err != nil {
		return inspection{Error: "failed"}
	}
	if _, err = os.Stat(filepath.Join(sysdir(), "PktMon.exe")); err != nil {
		return inspection{Error: "unsupported"}
	}
	// The capture holds packet headers only and never outlives this function.
	dir, err := os.MkdirTemp(filepath.Join(root, "Temp"), "velox-")
	if err != nil {
		return inspection{Error: "failed"}
	}
	defer os.RemoveAll(dir)
	etl, out := filepath.Join(dir, "trafic.etl"), filepath.Join(dir, "trafic.pcapng")
	// A failed start usually means that another capture runs: leave it alone.
	if !pktmon("start", "--capture", "--comp", "nics", "--pkt-size", "128", "--file-size", "256", "--file-name", etl) {
		return inspection{Error: "capture"}
	}
	owners := map[portKey]string{}
	start := time.Now()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for more := true; more && time.Since(start) < inspectSeconds*time.Second; {
		addOwners(owners)
		select {
		case <-ctx.Done():
			more = false
		case <-ticker.C:
		}
	}
	stopped := pktmon("stop")
	if ctx.Err() != nil {
		return inspection{Error: "failed"}
	}
	if !stopped || !pktmon("etl2pcap", etl, "--out", out) {
		return inspection{Error: "capture"}
	}
	file, err := os.Open(out)
	if err != nil {
		return inspection{Error: "capture"}
	}
	defer file.Close()
	local := map[netip.Addr]bool{}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if p, err := netip.ParsePrefix(a.String()); err == nil {
			local[p.Addr().Unmap().WithZone("")] = true
		}
	}
	apps, seconds, err := analyse(file, owners, local)
	if err != nil {
		return inspection{Error: "capture"}
	}
	return inspection{Seconds: seconds, Apps: apps}
}

// currentLink describes the adapter used to reach the test server. Neither
// the network name nor any address is read.
func currentLink() linkInfo {
	var index uint32
	if windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: [4]byte{1, 1, 1, 1}}, &index) != nil {
		return linkInfo{}
	}
	row := windows.MibIfRow2{InterfaceIndex: index}
	if windows.GetIfEntry2Ex(windows.MibIfEntryNormalWithoutStatistics, &row) != nil {
		return linkInfo{}
	}
	return describeLink(row.Type, row.PhysicalMediumType, row.InterfaceAndOperStatusFlags&1 != 0, row.ReceiveLinkSpeed)
}
