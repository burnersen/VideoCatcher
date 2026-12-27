// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// Start with the computer, on Windows: a value under HKCU\...\Run.

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func autostartText(exe string) string { return `"` + exe + `" ` + autostartFlag }

// autostartState: is there an entry, and does it start exe?
func autostartState(exe string) (on, here bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false, false
	}
	defer k.Close() // read only
	v, _, err := k.GetStringValue(appName)
	return err == nil, v == autostartText(exe)
}

func setAutostart(exe string, on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close() // the value is written or err says why
	if on {
		return k.SetStringValue(appName, autostartText(exe))
	}
	if err := k.DeleteValue(appName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
