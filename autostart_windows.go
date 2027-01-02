// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// Start with the computer, on Windows: a value under HKCU\...\Run.

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func autostartText(exe string) string { return `"` + exe + `" ` + autostartFlag }

// autostartState: is there an entry, and does it start exe?
func autostartState(exe string) (on, here bool) { return autostartNamed(appName, appID, exe) }

func autostartNamed(name, _, exe string) (on, here bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false, false
	}
	defer k.Close() // read only
	v, _, err := k.GetStringValue(name)
	return err == nil, v == autostartText(exe)
}

func setAutostart(exe string, on bool) error { return setAutostartNamed(appName, appID, exe, on) }

func setAutostartNamed(name, _, exe string, on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close() // the value is written or err says why
	if on {
		return k.SetStringValue(name, autostartText(exe))
	}
	if err := k.DeleteValue(name); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
