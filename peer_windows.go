// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// Whose program is at the other end of a connection from this computer.

import (
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetExtendedTCPTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

// tcpRow is MIB_TCPROW_OWNER_PID. Ports are in network order.
type tcpRow struct {
	State, LocalAddr, LocalPort, RemoteAddr, RemotePort, PID uint32
}

// sameUser says whether the connection from peer to this program's port
// belongs to a program of this user. In doubt: no.
func sameUser(peer netip.AddrPort, port int) bool {
	const loopback = 0x0100007F // 127.0.0.1
	for _, r := range tcpRows() {
		if r.LocalAddr == loopback && r.RemoteAddr == loopback && hostPort(r.LocalPort) == peer.Port() && hostPort(r.RemotePort) == uint16(port) {
			return r.PID != 0 && processOfThisUser(r.PID)
		}
	}
	return false
}

func hostPort(p uint32) uint16 { return uint16(p&0xFF)<<8 | uint16(p>>8&0xFF) }

// tcpRows are the IPv4 connections of this computer.
func tcpRows() []tcpRow {
	const connections = 4 // TCP_TABLE_OWNER_PID_CONNECTIONS
	size := uint32(32 << 10)
	for range 5 { // the table may grow between two calls
		buf := make([]uint32, size/4+1)
		size = uint32(len(buf) * 4)
		r, _, _ := procGetExtendedTCPTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, windows.AF_INET, connections, 0)
		switch windows.Errno(r) {
		case windows.ERROR_INSUFFICIENT_BUFFER:
			continue // size is what it needs now
		case 0:
			n := min(int(buf[0]), (len(buf)-1)*4/int(unsafe.Sizeof(tcpRow{})))
			if n == 0 {
				return nil
			}
			return unsafe.Slice((*tcpRow)(unsafe.Pointer(&buf[1])), n)
		}
		return nil
	}
	return nil
}

func processOfThisUser(pid uint32) bool {
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(p) // ignore: only looked at
	var t windows.Token
	if err := windows.OpenProcessToken(p, windows.TOKEN_QUERY, &t); err != nil {
		return false
	}
	defer t.Close() // ignore: only looked at
	theirs, err := t.GetTokenUser()
	if err != nil {
		return false
	}
	mine, err := windows.GetCurrentProcessToken().GetTokenUser()
	return err == nil && mine.User.Sid.Equals(theirs.User.Sid)
}
