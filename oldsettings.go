// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// The settings of the first VideoCatcher (up to 0.13) taken over at a
// click. Its folders were put aside at the first start (oldname.go); the
// file is only read.

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

// oldConfigFile is the settings file of the first VideoCatcher, or "".
func oldConfigFile() string {
	dir, err := os.UserConfigDir()
	if err != nil || runtime.GOOS != "windows" || os.Getenv(homeEnv) != "" || os.Getenv(oldHomeEnv) != "" {
		return "" // it ran on Windows only; a test never looks into the user's own files
	}
	return filepath.Join(dir, appName+firstAside, appName+".ini")
}

// OldSettings says whether there are settings of the first VideoCatcher.
func (a *App) OldSettings() bool {
	p := oldConfigFile()
	return p != "" && fileExists(p)
}

// TakeOldSettings uses them from now on; what only this version has stays.
func (a *App) TakeOldSettings() error {
	p := oldConfigFile()
	if p == "" || !fileExists(p) {
		return a.uiError(userError(errors.New("no old settings"), "There are no settings of VideoCatcher", ""))
	}
	c := peekConfig(p) // unknown lines (the window, its close button) are passed over
	a.mu.Lock()
	browser, linkTo, auto := a.cfg.Browser, a.cfg.LinkTo, a.cfg.AutoUpdate
	a.mu.Unlock()
	s := Settings{Defaults: c.Defaults, DownloadDir: c.DownloadDir, Parallel: c.Parallel, CheckUpdates: c.CheckUpdates,
		Language: c.Language, WatchClipboard: c.WatchClipboard, Browser: browser, LinkTo: linkTo, AutoUpdate: auto}
	return a.SaveSettings(s)
}
