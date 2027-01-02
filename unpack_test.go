// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestActsAsYtDlp is no test: the copy of this program the test below
// starts in the place of yt-dlp. It unpacks itself and never ends.
func TestActsAsYtDlp(t *testing.T) {
	if os.Getenv("UNPACK_TEST") == "" {
		t.Skip("only for TestStoppedYtDlpLeavesNothing")
	}
	dir, err := os.MkdirTemp("", "_MEI")
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "lib"), make([]byte, 1<<20), 0o600)
	}
	fmt.Println("unpacked", dir, err)
	time.Sleep(time.Minute)
}

// The user's server, 01.01.2027: 2.9 GB of stopped yt-dlp in /tmp, and no
// download started any more.
func TestStoppedYtDlpLeavesNothing(t *testing.T) {
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(t.TempDir(), exeName("yt-dlp"))
	if err := os.WriteFile(exe, self, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("UNPACK_TEST", "1")
	stoppedLeavesNothing(t, exe, "-test.run=^TestActsAsYtDlp$", "-test.v")
}

// With YTDLP: the real one, stopped in the middle of its start and after it.
func TestStoppedRealYtDlpLeavesNothing(t *testing.T) {
	real := os.Getenv("YTDLP")
	if real == "" {
		t.Skip("needs YTDLP")
	}
	b, err := os.ReadFile(real)
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(t.TempDir(), exeName("yt-dlp"))
	if err := os.WriteFile(exe, b, 0o755); err != nil {
		t.Fatal(err)
	}
	system := t.TempDir()
	t.Setenv("TMPDIR", system)
	for _, after := range []time.Duration{150 * time.Millisecond, 500 * time.Millisecond} {
		ctx, stop := context.WithTimeout(context.Background(), after)
		err := execRunner{}.Run(ctx, exe, []string{"--version"}, func(bool, string) {})
		stop()
		t.Logf("after %s: %v", after, err)
		for _, dir := range []string{unpackRoot(exe), system} {
			if left, err := os.ReadDir(dir); err != nil || len(left) > 0 {
				t.Errorf("after %s: %s still holds %v (%v)", after, dir, left, err)
			}
		}
	}
	// No room (Linux, as root): yt-dlp's own words are understood.
	small := unpackRoot(exe)
	if exec.Command("mount", "-t", "tmpfs", "-o", "size=30m", "tmpfs", small).Run() != nil {
		return
	}
	defer exec.Command("umount", small).Run() // ignore: cleanup
	var said []string
	err = execRunner{}.Run(context.Background(), exe, []string{"--version"}, func(_ bool, line string) {
		if l := parseLine(line); l.Kind == lineError {
			said = append(said, l.Text)
		}
	})
	if got := explainYtDlp(said, err).Error(); !strings.Contains(got, "no room to unpack") {
		t.Errorf("no room: %v, %q: %s", err, said, got)
	}
}

func stoppedLeavesNothing(t *testing.T, exe string, args ...string) {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	var where string
	err := execRunner{}.Run(ctx, exe, args, func(_ bool, line string) {
		if f := strings.Fields(line); len(f) > 1 && f[0] == "unpacked" {
			where = f[1]
			stop()
		}
	})
	if err == nil || where == "" {
		t.Fatalf("it did not run until it was stopped: %v", err)
	}
	if !strings.HasPrefix(where, unpackRoot(exe)) {
		t.Errorf("unpacked into %s, not into a folder of its own", where)
	}
	if left, err := os.ReadDir(unpackRoot(exe)); err != nil || len(left) > 0 {
		t.Errorf("left behind: %v, %v", left, err)
	}
}

func TestSweepUnpacked(t *testing.T) {
	exe := filepath.Join(t.TempDir(), exeName("yt-dlp"))
	sweepUnpacked(exe) // nothing there
	old, fresh := filepath.Join(unpackRoot(exe), "1"), filepath.Join(unpackRoot(exe), "2")
	for _, dir := range []string{old, fresh} {
		if err := os.MkdirAll(filepath.Join(dir, "_MEI1"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	before := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(old, before, before); err != nil {
		t.Fatal(err)
	}
	sweepUnpacked(exe)
	if fileExists(old) || !fileExists(fresh) {
		t.Errorf("old is there: %v, the one of a run beside it: %v", fileExists(old), fileExists(fresh))
	}
}
