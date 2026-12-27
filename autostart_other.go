// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

//go:build !windows

package main

// Start with the computer, on Linux: a desktop file in ~/.config/autostart.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

func autostartPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configHome(home), "autostart", appID+".desktop"), nil
}

func autostartText(exe string) string {
	return "[Desktop Entry]\nType=Application\nName=" + displayName + "\nExec=" + desktopQuote(exe) + " " + autostartFlag + "\n" +
		"Icon=" + appID + "\nTerminal=false\nX-GNOME-Autostart-enabled=true\n"
}

// autostartState: is there an entry, and does it start exe?
func autostartState(exe string) (on, here bool) {
	p, err := autostartPath()
	if err != nil {
		return false, false
	}
	raw, err := readLimited(p, 64<<10)
	return err == nil, string(raw) == autostartText(exe)
}

func setAutostart(exe string, on bool) error {
	p, err := autostartPath()
	if err != nil {
		return err
	}
	if on {
		return writeFileAtomic(p, []byte(autostartText(exe)), 0o644)
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
