// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"io"
	"os"
	"sync"

	"golang.org/x/sys/windows"
)

// console finds where output goes. This is a Windows program without a
// console window: started from a terminal it writes into that one.
var console = sync.OnceValue(func() io.Writer {
	if st, err := os.Stdout.Stat(); err == nil && st.Mode()&os.ModeCharDevice == 0 {
		return os.Stdout // a pipe or a file
	}
	k := windows.NewLazySystemDLL("kernel32.dll")
	const attachParentProcess = ^uintptr(0)
	k.NewProc("AttachConsole").Call(attachParentProcess) // fails when there is one already
	con, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0)
	if err != nil {
		return os.Stdout
	}
	if in, err := os.OpenFile("CONIN$", os.O_RDWR, 0); err == nil {
		os.Stdin = in
	}
	return con
})
