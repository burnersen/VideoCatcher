// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// Noticing copied links on Windows, and copying the address of the page
// (plain Win32).

import (
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procGetClipboardSeq    = windows.NewLazySystemDLL("user32.dll").NewProc("GetClipboardSequenceNumber")
	procOpenClipboard      = windows.NewLazySystemDLL("user32.dll").NewProc("OpenClipboard")
	procCloseClipboard     = windows.NewLazySystemDLL("user32.dll").NewProc("CloseClipboard")
	procGetClipboardData   = windows.NewLazySystemDLL("user32.dll").NewProc("GetClipboardData")
	procClipboardAvailable = windows.NewLazySystemDLL("user32.dll").NewProc("IsClipboardFormatAvailable")
	procEmptyClipboard     = windows.NewLazySystemDLL("user32.dll").NewProc("EmptyClipboard")
	procSetClipboardData   = windows.NewLazySystemDLL("user32.dll").NewProc("SetClipboardData")
	procGlobalAlloc        = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalAlloc")
	procGlobalFree         = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalFree")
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

// Copy puts text into the clipboard. It needs a window of this program: the
// one of the icon.
func (t *trayIcon) Copy(text string) bool {
	u, err := windows.UTF16FromString(text)
	if err != nil {
		return false
	}
	clipboardMu.Lock()
	defer clipboardMu.Unlock()
	runtime.LockOSThread() // see clipboardText
	defer runtime.UnlockOSThread()
	open := false
	for range 10 { // another program may have it open for a moment
		if ok, _, _ := procOpenClipboard.Call(t.hwnd); ok != 0 {
			open = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !open {
		return false
	}
	defer procCloseClipboard.Call()
	const moveable = 0x0002
	h, _, _ := procGlobalAlloc.Call(moveable, uintptr(len(u)*2))
	if h == 0 {
		return false
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		procGlobalFree.Call(h)
		return false
	}
	copy(unsafe.Slice((*uint16)(*(*unsafe.Pointer)(unsafe.Pointer(&p))), len(u)), u)
	procGlobalUnlock.Call(h)
	procEmptyClipboard.Call()
	if ok, _, _ := procSetClipboardData.Call(cfUnicodeText, h); ok == 0 {
		procGlobalFree.Call(h) // Windows took it only when this worked
		return false
	}
	return true
}
