// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// VideoCatcher's own part of yt-dlp (package plugin, which CryptCentral
// uses as well) and the postprocessor of place.go, in the data folder, and
// the link only that part knows.

import (
	"net/url"
	"path/filepath"

	"github.com/burnersen/VideoCatcher/plugin"
)

// installPlugin writes the plugin below dataDir and returns the folder for
// --plugin-dirs.
func installPlugin(dataDir string) (string, error) {
	dir := pluginDir(dataDir)
	if err := plugin.Install(dir); err != nil {
		return dir, err
	}
	return dir, installPlace(dir)
}

func pluginDir(dataDir string) string { return filepath.Join(dataDir, "plugin") }

// pairLink is the link the plugin understands as "this picture and this
// sound belong together". It is made here only: checkURL lets no such link
// in from outside.
func pairLink(picture, sound string) string {
	return "videocatcher://pair?" + url.Values{"v": {picture}, "a": {sound}}.Encode()
}
