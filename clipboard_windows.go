// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// Noticing copied links on Windows (plain Win32).

import (
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procGetClipboardSeq    = windows.NewLazySystemDLL("user32.dll").NewProc("GetClipboardSequenceNumber")
	procOpenClipboard      = windows.NewLazySystemDLL("user32.dll").NewProc("OpenClipboard")
	procCloseClipboard     = windows.NewLazySystemDLL("user32.dll").NewProc("CloseClipboard")
	procGetClipboardData   = windows.NewLazySystemDLL("user32.dll").NewProc("GetClipboardData")
	procClipboardAvailable = windows.NewLazySystemDLL("user32.dll").NewProc("IsClipboardFormatAvailable")
	procGlobalLock         = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalLock")
	procGlobalUnlock       = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalUnlock")
	procGlobalSize         = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalSize")

	clipboardMu   sync.Mutex
	clipboardSeq  uintptr
	clipboardLast string
)

const cfUnicodeText = 13

func canWatchClipboard() bool { return true }

// clipboardText is the text in the clipboard, or "". It opens the clipboard
// only when something was copied since the last look: while it is open, no
// other program can copy.
func clipboardText() string {
	clipboardMu.Lock()
	defer clipboardMu.Unlock()
	seq, _, _ := procGetClipboardSeq.Call()
	if seq != 0 && seq == clipboardSeq {
		return clipboardLast
	}
	runtime.LockOSThread() // the clipboard belongs to the thread that opened it
	defer runtime.UnlockOSThread()
	if ok, _, _ := procClipboardAvailable.Call(cfUnicodeText); ok == 0 {
		clipboardSeq, clipboardLast = seq, ""
		return ""
	}
	if ok, _, _ := procOpenClipboard.Call(0); ok == 0 {
		return clipboardLast // another program has it open; the next look gets it
	}
	defer procCloseClipboard.Call()
	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return ""
	}
	size, _, _ := procGlobalSize.Call(h)
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return ""
	}
	defer procGlobalUnlock.Call(h)
	n := min(size/2, 2*maxURLLen) // a longer text is no link
	text := windows.UTF16ToString(unsafe.Slice((*uint16)(*(*unsafe.Pointer)(unsafe.Pointer(&p))), n))
	clipboardSeq, clipboardLast = seq, text
	return text
}
