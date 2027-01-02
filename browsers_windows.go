// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"os"

	"golang.org/x/sys/windows/registry"
)

// Windows lists every browser that is installed properly under
// Clients\StartMenuInternet: the same list as the choice of the default
// browser in the settings of Windows.
func foundBrowsers() []Browser {
	var out []Browser
	places := []struct {
		root registry.Key
		path string
	}{
		{registry.CURRENT_USER, `SOFTWARE\Clients\StartMenuInternet`},
		{registry.LOCAL_MACHINE, `SOFTWARE\Clients\StartMenuInternet`},
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Clients\StartMenuInternet`},
	}
	for _, p := range places {
		k, err := registry.OpenKey(p.root, p.path, registry.ENUMERATE_SUB_KEYS)
		if err != nil {
			continue
		}
		names, _ := k.ReadSubKeyNames(-1) // an unreadable list is an empty one
		k.Close()
		for _, id := range names {
			if b, ok := readBrowser(p.root, p.path+`\`+id, id); ok {
				out = append(out, b)
			}
		}
	}
	return out
}

func readBrowser(root registry.Key, path, id string) (Browser, bool) {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return Browser{}, false
	}
	name, _, _ := k.GetStringValue("") // empty: the key's name below
	k.Close()
	c, err := registry.OpenKey(root, path+`\shell\open\command`, registry.QUERY_VALUE)
	if err != nil {
		return Browser{}, false
	}
	command, _, err := c.GetStringValue("")
	c.Close()
	if err != nil {
		return Browser{}, false
	}
	exe := browserExe(command)
	if exe == "" {
		return Browser{}, false
	}
	if _, err := os.Stat(exe); err != nil {
		return Browser{}, false // left behind by an uninstalled browser
	}
	if name == "" {
		name = id
	}
	return Browser{ID: id, Name: name, exe: exe}, true
}
