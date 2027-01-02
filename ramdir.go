// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// A folder in memory. yt-dlp takes the login of a site only as a file, in
// plain text. In memory that file never reaches the disk, where it could be
// found in a backup or brought back after it was deleted.
//
// It is the one systemd makes for the service (RuntimeDirectory= in
// linux/setup.sh), on a desktop the one of the session. Not /dev/shm: there
// systemd deletes the files of a user when their last session ends
// (RemoveIPC), in the middle of a download of the service. Elsewhere
// (Windows) there is none, and the files go into the data folder as before.
//
// The same file is in CryptCentral (internal/ramdir/ramdir.go): a change
// goes into both.

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
)

// RamFolder is the folder in memory of the program name with this data
// folder, made when it is missing; "" when there is none.
func RamFolder(name, dataDir string) string {
	mounts, err := os.ReadFile("/proc/self/mounts")
	if err != nil {
		return ""
	}
	sum := sha256.Sum256([]byte(dataDir)) // another data folder is another program
	service, _, _ := strings.Cut(os.Getenv("RUNTIME_DIRECTORY"), ":")
	for _, dir := range []string{service, os.Getenv("XDG_RUNTIME_DIR")} {
		if !filepath.IsAbs(dir) || !inMemory(filepath.Clean(dir), string(mounts)) {
			continue
		}
		dir = filepath.Join(dir, name+"-"+hex.EncodeToString(sum[:4]))
		if os.MkdirAll(dir, 0o700) == nil {
			return dir
		}
	}
	return ""
}

// inMemory reports whether dir is in memory by the list of mounts.
func inMemory(dir, mounts string) bool {
	at, kind := "", ""
	for line := range strings.Lines(mounts) {
		f := strings.Fields(line)
		if len(f) < 3 || len(f[1]) < len(at) {
			continue
		}
		if f[1] == "/" || dir == f[1] || strings.HasPrefix(dir, f[1]+"/") {
			at, kind = f[1], f[2] // the later one lies on top
		}
	}
	return kind == "tmpfs" || kind == "ramfs"
}

// EmptyFolder removes what is in dir: leftovers of a crash.
func EmptyFolder(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return // nothing there
	}
	for _, e := range entries {
		os.RemoveAll(filepath.Join(dir, e.Name())) // ignore: tried again next start
	}
}
