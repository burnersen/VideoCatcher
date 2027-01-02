// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !windows

package main

import "os/exec"

// knownBrowsers are the commands of common browsers on Linux; the ID is the
// command, which stays the same.
var knownBrowsers = []struct{ cmd, name string }{
	{"firefox", "Firefox"}, {"firefox-esr", "Firefox"},
	{"brave-browser", "Brave"}, {"brave", "Brave"},
	{"google-chrome", "Google Chrome"}, {"google-chrome-stable", "Google Chrome"},
	{"chromium", "Chromium"}, {"chromium-browser", "Chromium"},
	{"microsoft-edge", "Microsoft Edge"}, {"microsoft-edge-stable", "Microsoft Edge"},
	{"vivaldi", "Vivaldi"}, {"vivaldi-stable", "Vivaldi"},
	{"opera", "Opera"}, {"librewolf", "LibreWolf"}, {"epiphany", "GNOME Web"},
}

func foundBrowsers() []Browser {
	var out []Browser
	for _, k := range knownBrowsers {
		if p, err := exec.LookPath(k.cmd); err == nil {
			out = append(out, Browser{ID: k.cmd, Name: k.name, exe: p})
		}
	}
	return out
}
