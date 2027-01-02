// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !windows

package main

// Noticing copied links on Linux: only under X11, with one of the two small
// programs that read its clipboard. Wayland gives the clipboard to the
// window in front alone, on purpose, so there is nothing to watch.

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

var clipboardTool = sync.OnceValue(func() []string {
	if os.Getenv("DISPLAY") == "" || os.Getenv("WAYLAND_DISPLAY") != "" {
		return nil
	}
	for _, c := range [][]string{{"xclip", "-selection", "clipboard", "-o"}, {"xsel", "--clipboard", "--output"}} {
		if p, err := exec.LookPath(c[0]); err == nil {
			return append([]string{p}, c[1:]...)
		}
	}
	return nil
})

func canWatchClipboard() bool { return clipboardTool() != nil }

// clipboardText is the text in the clipboard, or "".
func clipboardText() string {
	c := clipboardTool()
	if c == nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, c[0], c[1:]...).Output()
	if err != nil {
		return "" // empty, or a picture
	}
	return string(out)
}

// Copy puts text into the clipboard, with one of the small programs for it.
func (t *trayIcon) Copy(text string) bool {
	tools := [][]string{{"xclip", "-selection", "clipboard"}, {"xsel", "--clipboard", "--input"}}
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		tools = append([][]string{{"wl-copy"}}, tools...) // the others reach it through XWayland
	}
	for _, c := range tools {
		p, err := exec.LookPath(c[0])
		if err != nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		cmd := exec.CommandContext(ctx, p, c[1:]...)
		cmd.Stdin = strings.NewReader(text)
		err = cmd.Run() // it goes on in the background and holds the text
		cancel()
		if err == nil {
			return true
		}
	}
	return false
}
