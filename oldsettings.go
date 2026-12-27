// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// The settings of the first VideoCatcher (up to 0.13) taken over at a
// click. Its file is only read; its downloads and its extension stay with
// it, and both programs can go on side by side.

import (
	"errors"
	"os"
	"path/filepath"
)

// oldConfigFile is where the first VideoCatcher keeps its settings, or "".
func oldConfigFile() string {
	if os.Getenv(homeEnv) != "" && os.Getenv("VIDEOCATCHER_HOME") == "" {
		return "" // a test, or files on another drive: never look into the user's own
	}
	if dir := os.Getenv("VIDEOCATCHER_HOME"); dir != "" {
		return filepath.Join(dir, "VideoCatcher.ini")
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "videocatcher", "videocatcher.ini")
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
