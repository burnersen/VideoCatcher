// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"os"
	"runtime"
	"testing"
)

func TestInMemory(t *testing.T) {
	const mounts = "/dev/vda / ext4 rw 0 0\ntmpfs /run tmpfs rw 0 0\n/dev/vdb /run/media ext4 rw 0 0\ntmpfs /run/user/1000 tmpfs rw 0 0\n" +
		"/dev/vdc /run/onion ext4 rw 0 0\ntmpfs /run/onion tmpfs rw 0 0\n"
	for dir, want := range map[string]bool{"/run/videocatcher": true, "/run/user/1000": true, "/run/media/x": false, "/run/mediax": true, "/home/me": false, "/runner": false, "/run/onion/a": true} {
		if got := inMemory(dir, mounts); got != want {
			t.Errorf("%s: %v", dir, got)
		}
	}
}

func TestRamFolder(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "")
	t.Setenv("RUNTIME_DIRECTORY", "relative")
	if got := RamFolder("x", "/data"); got != "" {
		t.Errorf("made up: %q", got)
	}
	shm, err := os.MkdirTemp("/dev/shm", "ramdir-test-")
	if runtime.GOOS != "linux" || err != nil {
		t.Skip("no folder in memory here")
	}
	t.Cleanup(func() { os.RemoveAll(shm) })
	t.Setenv("RUNTIME_DIRECTORY", shm+":/other")
	a, b := RamFolder("x", "/data"), RamFolder("x", "/other")
	if a == "" || a == b || a != RamFolder("x", "/data") {
		t.Fatalf("%q %q", a, b)
	}
	if st, err := os.Stat(a); err != nil || st.Mode().Perm() != 0o700 {
		t.Errorf("%v %v", st, err)
	}
	if err := os.WriteFile(a+"/left", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	EmptyFolder(a)
	if left, err := os.ReadDir(a); err != nil || len(left) != 0 {
		t.Errorf("%v %v", left, err)
	}
}
