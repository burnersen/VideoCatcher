// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

// Package plugin is what Video-Catcher adds to yt-dlp: one Python file that
// reads pages of sites yt-dlp has no reader of its own for more closely
// (videocatcher/yt_dlp_plugins/extractor/videocatcher.py). It is built into
// the program, written into a folder at the start and handed to yt-dlp with
// --plugin-dirs. yt-dlp itself is not changed.
//
// CryptCentral imports this package by version, so the rules for reading a
// page are kept in one place: here. A change here reaches it when it raises
// the version.
package plugin

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed videocatcher
var files embed.FS

// Install writes the plugin below dir, the folder for --plugin-dirs. A file
// that is there already and the same stays.
func Install(dir string) error {
	err := fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		want, err := files.ReadFile(p)
		if err != nil {
			return err
		}
		to := filepath.Join(dir, filepath.FromSlash(p))
		if have, err := os.ReadFile(to); err == nil && bytes.Equal(have, want) {
			return nil
		}
		return write(to, want)
	})
	if err != nil {
		return fmt.Errorf("write the yt-dlp plugin: %w", err)
	}
	return nil
}

// write puts a file in place whole or not at all: yt-dlp may be reading it.
func write(to string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(to), "new-*.tmp")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), to)
	}
	if err != nil {
		os.Remove(f.Name()) // ignore: cleanup after the error that is returned
	}
	return err
}
