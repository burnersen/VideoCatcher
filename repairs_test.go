// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func newTestRepairs(t *testing.T, w runner) (*repairs, func()) {
	t.Helper()
	r := newRepairs(filmTools(w, toolSet{FFmpeg: "ffmpeg", FFprobe: "ffprobe"}), slog.New(slog.DiscardHandler), func(RepairItem) {})
	t.Cleanup(r.Stop)
	return r, func() { // until the worker has nothing more to do
		t.Helper()
		for range 500 {
			r.mu.Lock()
			running := r.running
			r.mu.Unlock()
			if !running {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("still running")
	}
}

func states(r *repairs) map[string]string {
	out := map[string]string{}
	for _, x := range r.List() {
		out[x.Name] = x.State
	}
	return out
}

// TestRepairs: a folder is looked through, a faulty video gets a repaired
// one beside it, and no video changes.
func TestRepairs(t *testing.T) {
	dir := t.TempDir()
	body := strings.Repeat("x", 1000)
	films := map[string]string{"bad.mp4": "lost" + body, "good.mp4": "good" + body, "junk.mp4": "junk" + body, filepath.Join("sub", "deep.mkv"): "lost" + body,
		"text.txt": "lost", ".hidden.mp4": "lost" + body, "bad (repariert).mp4": "good" + body}
	for name, b := range films {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w := &filmWorld{make: mended}
	r, wait := newTestRepairs(t, w)
	if err := r.Add([]string{dir}); err != nil {
		t.Fatal(err)
	}
	wait()
	if r.Left() != 0 {
		t.Errorf("%d left", r.Left())
	}
	want := map[string]string{"bad.mp4": repairFaulty, "good.mp4": repairSound, "junk.mp4": repairUnreadable, "deep.mkv": repairFaulty, "bad (repariert).mp4": repairSound}
	if got := states(r); len(got) != len(want) || got["bad.mp4"] != repairFaulty || got["good.mp4"] != repairSound || got["junk.mp4"] != repairUnreadable || got["deep.mkv"] != repairFaulty {
		t.Fatalf("found %v", got)
	}
	var ids []string
	for _, x := range r.List() { // the sound ones too: nothing happens to them
		ids = append(ids, x.ID)
	}
	r.Start(ids, `repa/riert"`)
	wait()
	for _, x := range r.List() {
		if x.Name == "bad.mp4" && (x.State != repairDone || x.Result != "bad (repariert) (2).mp4" || x.Percent != 100) {
			t.Errorf("%+v", x)
		}
	}
	if w.repairs != 2 {
		t.Errorf("%d repairs", w.repairs)
	}
	for name, b := range films {
		if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(got) != b {
			t.Errorf("%s changed: %v", name, err)
		}
	}
	if got, err := os.ReadFile(filepath.Join(dir, "sub", "deep (repariert).mkv")); err != nil || !strings.HasPrefix(string(got), "good") {
		t.Errorf("no repaired video: %v", err)
	}
	r.Clear()
	if len(r.List()) != 0 {
		t.Error("not empty")
	}
	if err := r.Add([]string{t.TempDir()}); err == nil {
		t.Error("an empty folder without a word")
	}
}

// TestRepairsFail: a repair that goes wrong leaves nothing behind, and the
// video can be tried again.
func TestRepairsFail(t *testing.T) {
	dir := t.TempDir()
	film := filepath.Join(dir, "bad.mp4")
	if err := os.WriteFile(film, []byte("lost"+strings.Repeat("x", 1000)), 0o644); err != nil {
		t.Fatal(err)
	}
	w := &filmWorld{make: func([]byte) ([]byte, error) { return []byte("good"), errors.New("no space left on device") }}
	r, wait := newTestRepairs(t, w)
	if err := r.Add([]string{film}); err != nil {
		t.Fatal(err)
	}
	wait()
	r.Start([]string{"1"}, "repaired")
	wait()
	if x := r.List()[0]; x.State != repairFailed || !strings.Contains(x.Error, "no space left") {
		t.Errorf("%+v", x)
	}
	left, err := os.ReadDir(dir)
	if err != nil || len(left) != 1 {
		t.Errorf("left behind: %v %v", left, err)
	}
	w.make = mended
	r.Start([]string{"1"}, "repaired")
	wait()
	if x := r.List()[0]; x.State != repairDone {
		t.Errorf("second try: %+v", x)
	}
}

// slowFilms holds a repair until it is stopped.
type slowFilms struct {
	filmWorld
	begun chan struct{}
}

func (s *slowFilms) Run(ctx context.Context, exe string, args []string, onLine func(bool, string)) error {
	if exe == "ffmpeg" && slices.Contains(args, "-progress") {
		close(s.begun)
		<-ctx.Done()
		return ctx.Err()
	}
	return s.filmWorld.Run(ctx, exe, args, onLine)
}

func TestRepairsStop(t *testing.T) {
	dir := t.TempDir()
	film := filepath.Join(dir, "bad.mp4")
	if err := os.WriteFile(film, []byte("lost"+strings.Repeat("x", 1000)), 0o644); err != nil {
		t.Fatal(err)
	}
	w := &slowFilms{begun: make(chan struct{})}
	r, wait := newTestRepairs(t, w)
	if err := r.Add([]string{film}); err != nil {
		t.Fatal(err)
	}
	wait()
	r.Start([]string{"1"}, "")
	<-w.begun
	if r.Left() != 1 {
		t.Errorf("%d left while one is repaired", r.Left())
	}
	r.Stop()
	if x := r.List()[0]; x.State != repairFaulty {
		t.Errorf("%+v", x)
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) != 1 {
		t.Errorf("left behind: %v %v", left, err)
	}
}
