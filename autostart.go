// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// Start with the computer (only when the user turned it on) and what a
// start is meant to show.

import "os"

// autostartFlag: started with the computer, so no page opens.
const autostartFlag = "-autostart"

// quietStart: a start that opens no page by itself: with the computer, or
// by the helper of the browser's extension.
func quietStart(args []string) bool {
	for _, a := range args {
		if a == autostartFlag || a == afterUpdateFlag || a == "--request" || a == "-request" {
			return true
		}
	}
	return false
}

// Autostart says whether the program starts with the computer.
func (a *App) Autostart() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	on, _ := autostartState(exe)
	return on
}

func (a *App) SetAutostart(on bool) error {
	exe, err := os.Executable()
	if err == nil {
		err = setAutostart(exe, on)
	}
	if err != nil {
		return a.uiError(userError(err, "The start with the computer could not be changed", "Try again. The log file has the details."))
	}
	a.logger.Info("start with the computer", "on", on)
	return nil
}

// refreshAutostart: the program file was moved; the entry follows it.
func (a *App) refreshAutostart() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if on, here := autostartState(exe); on && !here {
		if err := setAutostart(exe, true); err != nil {
			a.logger.Warn("start with the computer not updated", "err", err)
		}
	}
}
