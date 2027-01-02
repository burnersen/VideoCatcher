// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// The browsers of this computer, and the page opened in one of them (from
// CryptCentral, internal/browsers). The user chooses which one the program
// opens, or that it opens none.

import (
	"os/exec"
	"sort"
	"strings"
)

const (
	browserDefault = ""     // the setting "browser": the default browser of the system
	browserNone    = "none" // the program opens no page, it tells the address
)

// Browser is a browser of this computer. ID stays the same between starts:
// it is what the settings keep.
type Browser struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	exe  string
}

// listBrowsers returns the browsers found here, sorted by name, each name once.
func listBrowsers() []Browser { return tidyBrowsers(foundBrowsers()) }

func tidyBrowsers(list []Browser) []Browser {
	seen := map[string]bool{}
	out := []Browser{}
	for _, b := range list {
		key := strings.ToLower(b.Name)
		if b.ID == "" || b.exe == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// openBrowser opens a page in the browser id, or in the default browser when
// id is empty or no longer installed. The address is made by this program
// (single.go, app.go), never by a site.
func openBrowser(u, id string) error {
	for _, b := range listBrowsers() {
		if b.ID != id {
			continue
		}
		cmd := exec.Command(b.exe, u)
		if cmd.Start() == nil {
			go cmd.Wait() // ignore: the browser lives on its own
			return nil
		}
	}
	return openDefaultBrowser(u)
}

// browserExe takes the program out of a command line as Windows keeps it for
// a browser: `"C:\Program Files\Mozilla Firefox\firefox.exe" -osint -url "%1"`
// or, rarely, without quotes.
func browserExe(command string) string {
	c := strings.TrimSpace(command)
	if strings.HasPrefix(c, `"`) {
		if end := strings.Index(c[1:], `"`); end >= 0 {
			return c[1 : end+1]
		}
		return ""
	}
	if i := strings.Index(strings.ToLower(c), ".exe"); i >= 0 {
		return c[:i+4]
	}
	if i := strings.IndexByte(c, ' '); i >= 0 {
		return c[:i]
	}
	return c
}
