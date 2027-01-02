// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// yt-dlp is one file that unpacks itself at every start, some 85 MB, into
// the folder for temporary files, and takes them away when it ends. When it
// is stopped (a pause, a check that has seen enough) they stay. /tmp of a
// server was full of them one day, and yt-dlp did not start any more (exit
// code 255), although the disk had room: since systemd 258 a user may fill
// only 80 % of a /tmp in memory.
//
// So every run gets a folder of its own beside the program, which goes with
// the run, however it ended.
//
// The same file is in CryptCentral (internal/ytdlp/unpack.go): a change
// goes into both.

import (
	"os"
	"path/filepath"
	"time"
)

// unpackRoot is where the yt-dlp at exe unpacks itself.
func unpackRoot(exe string) string { return filepath.Join(filepath.Dir(exe), "unpacked") }

// unpackPlace makes the folder for one run of exe. env goes behind the
// environment of the run, done takes the folder away after its end. When it
// cannot be made, the run uses the system's folder as before.
func unpackPlace(exe string) (env []string, done func()) {
	root := unpackRoot(exe)
	if os.MkdirAll(root, 0o700) != nil {
		return nil, func() {}
	}
	dir, err := os.MkdirTemp(root, "")
	if err != nil {
		return nil, func() {}
	}
	return []string{"TMPDIR=" + dir, "TEMP=" + dir, "TMP=" + dir}, func() {
		// Windows lets go of the files of a stopped program a moment late.
		for range 20 {
			if os.RemoveAll(dir) == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
}

// sweepUnpacked removes what a crash or a power cut left, at the start of
// the program. What is younger than an hour may belong to a run beside it.
func sweepUnpacked(exe string) {
	root := unpackRoot(exe)
	entries, err := os.ReadDir(root)
	if err != nil {
		return // nothing there
	}
	for _, e := range entries {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > time.Hour {
			os.RemoveAll(filepath.Join(root, e.Name())) // ignore: tried again next start
		}
	}
}
