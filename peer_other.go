// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !windows

package main

// Whose program is at the other end of a connection from this computer.

import (
	"net/netip"
	"os"
	"strconv"
	"strings"
)

// sameUser says whether the connection from peer to this program's port
// belongs to a program of this user. The kernel keeps the user of every
// connection in /proc/net/tcp. In doubt: no.
func sameUser(peer netip.AddrPort, port int) bool {
	for _, file := range []string{"/proc/net/tcp", "/proc/net/tcp6"} { // a browser may use an IPv6 socket for an IPv4 address
		raw, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		if uid, ok := connectionUser(string(raw), peer.Port(), uint16(port)); ok {
			return uid == os.Getuid()
		}
	}
	return false
}

// connectionUser finds the user of the connection from the port "from" to the
// port "to", both on 127.0.0.1. A line is:
//
//	sl local_address rem_address st tx:rx tr:when retrnsmt uid ...
func connectionUser(table string, from, to uint16) (uid int, ok bool) {
	for line := range strings.Lines(table) {
		f := strings.Fields(line)
		if len(f) < 8 || !loopbackPort(f[1], from) || !loopbackPort(f[2], to) {
			continue
		}
		uid, err := strconv.Atoi(f[7])
		return uid, err == nil
	}
	return 0, false
}

// loopbackPort: "0100007F:BB34"; over an IPv6 socket the address has
// "0000000000000000FFFF0000" in front.
func loopbackPort(field string, port uint16) bool {
	addr, p, _ := strings.Cut(field, ":")
	n, err := strconv.ParseUint(p, 16, 16)
	return err == nil && uint16(n) == port && (addr == "0100007F" || addr == "0000000000000000FFFF00000100007F")
}
