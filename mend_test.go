// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// filmWorld answers like FFmpeg and ffprobe: a file that begins with
// "lost" has lost the order of its pictures, a copy made with the filter
// has it no more.
type filmWorld struct {
	repairs int
	make    func(src []byte) ([]byte, error)
}

func (m *filmWorld) Run(ctx context.Context, exe string, args []string, onLine func(bool, string)) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if exe == "ffprobe" {
		file := args[len(args)-1]
		src, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if strings.HasPrefix(string(src), "junk") {
			return errors.New("invalid data found when processing input")
		}
		if slices.Contains(args, "json") {
			onLine(false, fmt.Sprintf(`{"streams":[{"codec_type":"video","codec_name":"h264","width":1920,"height":1080,"avg_frame_rate":"25/1","duration":"100"}],"format":{"format_name":"mov,mp4","duration":"100","size":"%d"}}`, len(src)))
		}
		return nil
	}
	src, err := os.ReadFile(args[slices.Index(args, "-i")+1])
	if err != nil {
		return err
	}
	if out := args[len(args)-1]; out != "-" {
		m.repairs++
		b, err := m.make(src)
		if werr := os.WriteFile(out, b, 0o600); werr != nil {
			return werr
		}
		onLine(false, "out_time_us=50000000")
		return err
	}
	wrong := strings.HasPrefix(string(src), "lost") && slices.Contains(args, "dts2pts") || strings.HasPrefix(string(src), "good")
	for i := range 20 {
		pts := i
		if wrong && i%4 == 1 {
			pts += 6
		}
		onLine(false, fmt.Sprintf("0, %d, %d, 1, 100, 0x0", i, pts))
	}
	return nil
}

func mended(b []byte) ([]byte, error) { return append([]byte("good"), b[4:]...), nil }

func TestMendFiles(t *testing.T) {
	old := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	body := strings.Repeat("x", 1000)
	for name, c := range map[string]struct {
		film, file, want string
		make             func([]byte) ([]byte, error)
		repairs          int
		note             string
	}{
		"repaired":   {"lost" + body, "a.mp4", "good" + body, mended, 1, "wrong order (it would stutter everywhere); repaired without"},
		"sound":      {"good" + body, "a.mp4", "good" + body, nil, 0, ""},
		"unreadable": {"junk" + body, "a.mp4", "junk" + body, nil, 0, ""},
		"no video":   {"lost" + body, "a.mp3", "lost" + body, nil, 0, ""},
		"ffmpeg stops in the middle": {"lost" + body, "a.mp4", "lost" + body,
			func(b []byte) ([]byte, error) { return []byte("good"), errors.New("no space left on device") }, 1, "could not be repaired"},
		"half a film":        {"lost" + body, "a.mp4", "lost" + body, func(b []byte) ([]byte, error) { return []byte("good"), nil }, 1, "could not be repaired"},
		"still wrong inside": {"lost" + body, "a.mp4", "lost" + body, func(b []byte) ([]byte, error) { return b, nil }, 1, "could not be repaired"},
	} {
		dir, temp := t.TempDir(), t.TempDir()
		file := filepath.Join(dir, c.file)
		if err := os.WriteFile(file, []byte(c.film), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file, old, old); err != nil {
			t.Fatal(err)
		}
		r := &filmWorld{make: c.make}
		q := newQueue(r, toolSet{FFmpeg: "ffmpeg", FFprobe: "ffprobe"}, func(string) bool { return true }, t.TempDir(), slog.New(slog.DiscardHandler))
		q.jobs = append(q.jobs, &Job{ID: "1", Files: []string{file}})
		q.mendFiles(context.Background(), "1", temp, nil)
		got, err := os.ReadFile(file)
		if err != nil || string(got) != c.want || r.repairs != c.repairs {
			t.Errorf("%s: %d bytes %.4s, %d repairs, %v", name, len(got), got, r.repairs, err)
		}
		if info, err := os.Stat(file); err != nil || !info.ModTime().Equal(old) {
			t.Errorf("%s: another date: %v", name, err)
		}
		if said := strings.Join(q.jobs[0].Details, "\n"); !strings.Contains(said, c.note) || c.note == "" && said != "" {
			t.Errorf("%s: said %q", name, said)
		}
		for _, d := range []string{dir, temp} {
			left, err := os.ReadDir(d)
			if want := map[bool]int{true: 1}[d == dir]; err != nil || len(left) != want {
				t.Errorf("%s: %d files left in %s, %v", name, len(left), d, err)
			}
		}
	}
}
