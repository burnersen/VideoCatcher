// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2027 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !windows

package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const oldInstallMark = "X-VideoCatcher-v2-Installed=true"

// goOnAs goes on as the program under its new file name, in this process.
func goOnAs(exe string, args []string) error {
	return syscall.Exec(exe, append([]string{exe}, args...), os.Environ())
}

// moveShortcuts: on Linux the start menu entry is the only one.
func moveShortcuts(string, string) error { return nil }

// moveStartMenu makes the entry of "videocatcher install" anew under the name
// of today. Another program file, one that was only downloaded, leaves it.
func moveStartMenu(exe string) error {
	p, err := installPlaces()
	if err != nil {
		return err
	}
	named := func(f string) string { return filepath.Join(filepath.Dir(f), oldID+filepath.Ext(f)) }
	raw, err := readLimited(named(p.entry), 64<<10)
	if err != nil || !strings.Contains(string(raw), oldInstallMark) || exe != p.bin {
		return nil // not installed here
	}
	icon, err := assets.ReadFile("frontend/dist/icon-512.png")
	if err == nil {
		err = writeFileAtomic(p.icon, icon, 0o644)
	}
	if err == nil {
		err = writeFileAtomic(p.entry, []byte(menuEntry(p)), 0o644)
	}
	if err != nil {
		return err
	}
	for _, f := range []string{named(p.entry), named(p.icon), named(p.bin), named(p.bin) + ".bak"} {
		if e := os.Remove(f); !errors.Is(e, fs.ErrNotExist) {
			err = errors.Join(err, e)
		}
	}
	refreshMenu(p)
	return err
}
