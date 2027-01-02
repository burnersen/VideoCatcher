// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !windows

package main

// The helper for the browser extension on Linux: starting the program so it
// outlives the helper, and telling the browsers where the helper is. Only
// files of this user, and only after the user turned it on.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// hostPlace is where a browser looks for helpers of the user. base is the
// folder the browser has once it ran: without it, it is not installed.
type hostPlace struct {
	base    string
	dir     string
	firefox bool
}

// hostPlaces (checked 2026-12-27: developer.chrome.com native messaging,
// Microsoft Edge docs, MDN "Native manifests", the sources of Brave and
// Vivaldi). Firefox as a snap (Ubuntu) asks the desktop's portal, which
// looks into the same folder as Firefox itself.
func hostPlaces() ([]hostPlace, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	conf := configHome(home)
	out := []hostPlace{{home, filepath.Join(home, ".mozilla", "native-messaging-hosts"), true}} // always: a snap keeps its own folder elsewhere
	for _, b := range []string{"google-chrome", "google-chrome-beta", "chromium", "microsoft-edge", "BraveSoftware/Brave-Browser", "vivaldi", "opera"} {
		base := filepath.Join(conf, filepath.FromSlash(b))
		out = append(out, hostPlace{base, filepath.Join(base, "NativeMessagingHosts"), false})
	}
	return out, nil
}

func startDetached(exe string, args ...string) error {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // the browser ends its helpers as a group
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", exe, err)
	}
	return cmd.Process.Release()
}

// nativeHostState: "on" (every installed browser knows this program),
// "moved" (some know another place, or a browser is new) or "off".
func nativeHostState(_, exe string) string {
	places, err := hostPlaces()
	if err != nil {
		return "off"
	}
	seen, missing := 0, 0
	for _, p := range places {
		if !isDir(p.base) {
			continue
		}
		for _, id := range hostIDs {
			file := filepath.Join(p.dir, id.name+".json")
			switch {
			case manifestPointsTo(file, id, exe):
				seen++
			case fileExists(file):
				seen++
				missing++
			default:
				missing++
			}
		}
	}
	switch {
	case seen == 0:
		return "off"
	case missing > 0:
		return "moved"
	}
	return "on"
}

func registerNativeHost(_, exe string) error {
	places, err := hostPlaces()
	if err != nil {
		return err
	}
	for _, p := range places {
		if !isDir(p.base) {
			continue
		}
		for _, id := range hostIDs {
			text, firefox, err := nativeManifests(id, exe)
			if err != nil {
				return err
			}
			if p.firefox {
				text = firefox
			}
			if err := writeFileAtomic(filepath.Join(p.dir, id.name+".json"), append(text, '\n'), 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

func unregisterNativeHost() error {
	places, err := hostPlaces()
	if err != nil {
		return err
	}
	for _, p := range places {
		for _, id := range hostIDs {
			if err := os.Remove(filepath.Join(p.dir, id.name+".json")); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}
