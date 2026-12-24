// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package order

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// said is an FFmpeg that names these times, without and with the filter.
func said(plain, ordered []int, err error) Runner {
	return func(_ context.Context, args []string, line func(string)) error {
		p := plain
		if slices.Contains(args, Filter) {
			p = ordered
		}
		line("#software: Lavf")
		for i, t := range p {
			line(fmt.Sprintf("0, %10d, %10d, %8d, %8d, 0x00000000", i, t, 1, 100))
		}
		return err
	}
}

func TestLost(t *testing.T) {
	up := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	mixed := []int{0, 4, 1, 2, 3, 8, 5, 6, 7, 12, 9, 10, 11}
	for name, c := range map[string]struct {
		run  Runner
		want bool
	}{
		"lost":                        {said(up, mixed, nil), true},
		"the times are there":         {said(mixed, mixed, nil), false},
		"stored as shown":             {said(up, up, nil), false},
		"no codec for the filter":     {said(up, nil, errors.New("not supported")), false},
		"too short to say":            {said(up[:5], mixed[:5], nil), false},
		"cannot be read":              {said(nil, nil, errors.New("no such file")), false},
		"one step back is no proof":   {said(up, []int{0, 1, 3, 2, 4, 5, 6, 7, 8, 9, 10}, nil), false},
		"broken off, but proved well": {said(up, mixed, errors.New("cut off")), true},
	} {
		if got := Lost(context.Background(), c.run, "film.mp4"); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestMayBe(t *testing.T) {
	for name, want := range map[string]bool{"a.mp4": true, "a.MOV": true, "a.mkv": true, "a.webm": false, "a.mp3": false, "a": false} {
		if MayBe(name) != want {
			t.Errorf("%s: %v", name, !want)
		}
	}
}

// TestWithRealFFmpeg takes the times out of a film and gets each picture
// back at its place.
func TestWithRealFFmpeg(t *testing.T) {
	exe, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg here")
	}
	if out, _ := exec.Command(exe, "-hide_banner", "-bsfs").Output(); !strings.Contains(string(out), Filter) { // ignore: an old one has no such filter
		t.Skip("this ffmpeg has no " + Filter)
	}
	run := func(ctx context.Context, args []string, line func(string)) error {
		cmd := exec.CommandContext(ctx, exe, args...)
		out, err := cmd.StdoutPipe()
		if err != nil {
			return err
		}
		if err := cmd.Start(); err != nil {
			return err
		}
		for s := bufio.NewScanner(out); s.Scan(); {
			line(s.Text())
		}
		return cmd.Wait()
	}
	dir := t.TempDir()
	do := func(args ...string) string {
		t.Helper()
		out, err := exec.Command(exe, append([]string{"-v", "error", "-y"}, args...)...).Output()
		if err != nil {
			t.Fatalf("ffmpeg %v: %v", args, err)
		}
		return string(out)
	}
	// pictures lists the pictures as they are shown, each with its time.
	pictures := func(f string) []string {
		var p []string
		for l := range strings.Lines(do("-i", f, "-map", "0:v:0", "-fps_mode", "passthrough", "-copyts", "-f", "framemd5", "-")) {
			if c := strings.Split(l, ","); len(c) == 6 && !strings.HasPrefix(l, "#") {
				p = append(p, strings.TrimSpace(c[2])+" "+strings.TrimSpace(c[5]))
			}
		}
		return p
	}
	good, plain := filepath.Join(dir, "good.mp4"), filepath.Join(dir, "plain.mp4")
	do("-f", "lavfi", "-i", "testsrc2=s=320x180:r=30", "-f", "lavfi", "-i", "sine", "-t", "12", "-c:v", "libx264", "-preset", "veryfast", "-bf", "3", "-c:a", "aac", good)
	do("-i", good, "-an", "-c:v", "libx264", "-preset", "veryfast", "-bf", "0", plain)
	for _, f := range []string{good, plain} {
		if Lost(context.Background(), run, f) {
			t.Errorf("%s is sound", filepath.Base(f))
		}
	}
	for _, ext := range []string{".mp4", ".mkv"} {
		bad, fixed := filepath.Join(dir, "bad"+ext), filepath.Join(dir, "fixed"+ext)
		do("-i", good, "-c", "copy", "-bsf:v", "setts=pts=DTS", bad)
		if !Lost(context.Background(), run, bad) {
			t.Errorf("%s: the fault was not found", ext)
		}
		if err := run(context.Background(), RepairArgs(bad, fixed), func(string) {}); err != nil {
			t.Fatal(err)
		}
		if Lost(context.Background(), run, fixed) {
			t.Errorf("%s: still there after the repair", ext)
		}
		if info, err := os.Stat(fixed); err != nil || info.Size() == 0 {
			t.Fatal("no file", err)
		}
		if ext != ".mp4" {
			continue // MKV counts in milliseconds
		}
		want, got := pictures(good), pictures(fixed)
		wrong, last := 0, true
		for i := range min(len(want), len(got)) {
			if want[i] != got[i] {
				wrong++
				last = last && i >= len(want)-6
			}
		}
		// The filter may give the very last picture a wrong time, which
		// changes places with the one there.
		if len(want) != len(got) || wrong > 2 || !last {
			t.Errorf("%d of %d pictures, %d at a wrong place", len(got), len(want), wrong)
		}
	}
}
