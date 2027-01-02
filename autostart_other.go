// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !windows

package main

// Start with the computer, on Linux: a desktop file in ~/.config/autostart.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

func autostartPath(id string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configHome(home), "autostart", id+".desktop"), nil
}

func autostartText(exe string) string {
	return "[Desktop Entry]\nType=Application\nName=" + displayName + "\nExec=" + desktopQuote(exe) + " " + autostartFlag + "\n" +
		"Icon=" + appID + "\nTerminal=false\nX-GNOME-Autostart-enabled=true\n"
}

// autostartState: is there an entry, and does it start exe?
func autostartState(exe string) (on, here bool) { return autostartNamed(appName, appID, exe) }

func autostartNamed(_, id, exe string) (on, here bool) {
	p, err := autostartPath(id)
	if err != nil {
		return false, false
	}
	raw, err := readLimited(p, 64<<10)
	return err == nil, string(raw) == autostartText(exe)
}

func setAutostart(exe string, on bool) error { return setAutostartNamed(appName, appID, exe, on) }

func setAutostartNamed(_, id, exe string, on bool) error {
	p, err := autostartPath(id)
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
