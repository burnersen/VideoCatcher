// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// What Video-Catcher adds to yt-dlp: a plugin (plugin/, one Python file)
// that reads pages of sites yt-dlp has no reader of its own for more
// closely. It is built into the program, written into the data folder at
// the start, and handed to yt-dlp with --plugin-dirs. yt-dlp itself is not
// changed, and its signature still counts (ytdlp.go).

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
)

//go:embed plugin
var pluginFiles embed.FS

// installPlugin writes the plugin below dataDir and returns the folder for
// --plugin-dirs. A file that is there already and the same stays.
func installPlugin(dataDir string) (string, error) {
	err := fs.WalkDir(pluginFiles, "plugin", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		want, err := pluginFiles.ReadFile(p)
		if err != nil {
			return err
		}
		to := filepath.Join(dataDir, filepath.FromSlash(p))
		if have, err := os.ReadFile(to); err == nil && bytes.Equal(have, want) {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return err
		}
		return writeFileAtomic(to, want, 0o600)
	})
	if err != nil {
		return "", fmt.Errorf("write the yt-dlp plugin: %w", err)
	}
	return filepath.Join(dataDir, "plugin"), nil
}

// pairLink is the link the plugin understands as "this picture and this
// sound belong together". It is made here only: checkURL lets no such link
// in from outside.
func pairLink(picture, sound string) string {
	return "videocatcher://pair?" + url.Values{"v": {picture}, "a": {sound}}.Encode()
}
