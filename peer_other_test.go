// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !windows

package main

import "testing"

func TestConnectionUser(t *testing.T) {
	const table = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 0100007F:BB34 0100007F:C001 01 00000000:00000000 00:00000000 00000000  1000        0 1
   1: 0100007F:C001 0100007F:BB34 01 00000000:00000000 00:00000000 00000000  1001        0 2
   2: 0000000000000000FFFF00000100007F:C002 0000000000000000FFFF00000100007F:BB34 01 0:0 00:0 0  1002        0 3
   3: 0200000A:C003 0100007F:BB34 01 00000000:00000000 00:00000000 00000000  1003        0 4
`
	for port, want := range map[uint16]int{0xC001: 1001, 0xC002: 1002, 0xC003: 0, 0xC004: 0} {
		if uid, ok := connectionUser(table, port, 0xBB34); uid != want || ok != (want != 0) {
			t.Errorf("%X: %d %v", port, uid, ok)
		}
	}
}
