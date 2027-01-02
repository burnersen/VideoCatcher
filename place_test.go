// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func names(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return strings.Join(out, ", ")
}

func outOf(args []string) string {
	for i, a := range args {
		if a == "-P" && !strings.HasPrefix(args[i+1], "temp:") {
			return args[i+1]
		}
	}
	return ""
}

// fakePP does what the postprocessor in yt-dlp does with a finished film.
type fakePP struct {
	args []string
	line func(bool, string)
}

func (h fakePP) film(t *testing.T, n int, name string) string {
	temp, out := tempOf(h.args), outOf(h.args)
	from := filepath.Join(temp, name)
	if err := os.WriteFile(from, []byte("a whole film"), 0o644); err != nil {
		t.Error(err)
	}
	ask, err := json.Marshal(readyFilm{N: n, File: from, Dir: out})
	if err != nil {
		t.Error(err)
	}
	h.line(false, "VCREADY "+string(ask))
	raw, err := os.ReadFile(filepath.Join(temp, fmt.Sprintf("placed-%d.json", n)))
	if err != nil {
		t.Error("yt-dlp would wait for ever:", err)
		return ""
	}
	var a struct{ File string }
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Error(err)
	}
	return a.File
}

type funcRunner func(ctx context.Context, args []string, line func(bool, string)) error

func (f funcRunner) Run(ctx context.Context, _ string, args []string, line func(bool, string)) error {
	return f(ctx, args, line)
}

func noFFmpeg(tool string) bool { return tool == "yt-dlp" }

// The film comes into the folder once, with its tidy name: nothing renames
// it there afterwards. A name that is taken gets a number.
func TestFilmIsPlacedWithItsName(t *testing.T) {
	var placed string
	r := funcRunner(func(ctx context.Context, args []string, line func(bool, string)) error {
		line(false, "VCNAME NA|"+filepath.Join(outOf(args), "A film [x].mp4"))
		if ctx.Err() != nil {
			return ctx.Err() // the folder has it: the user is asked first
		}
		placed = fakePP{args, line}.film(t, 1, "A film [x].mp4")
		if got := names(t, outOf(args)); got != "A.film.x.2.mp4, A.film.x.mp4" {
			t.Errorf("in the folder: %s", got)
		}
		line(false, "VCFILE "+placed)
		return nil
	})
	data := t.TempDir()
	q := newQueue(r, newToolSet(data), noFFmpeg, data, slog.New(slog.DiscardHandler))
	t.Cleanup(q.Close)
	o := testOptions(t)
	o.CleanNames = true
	if err := os.WriteFile(filepath.Join(o.OutputDir, "A.film.x.mp4"), []byte("another"), 0o644); err != nil {
		t.Fatal(err)
	}
	j, err := q.Add("https://example.org/v", o, "window", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the question", func() bool { return jobByID(q, j.ID).Status == jobConfirm })
	if err := q.AnswerThere(j.ID, overKeep); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "done", func() bool { return jobByID(q, j.ID).Status == jobDone })
	if got := jobByID(q, j.ID); len(got.Files) != 1 || got.Files[0] != filepath.Join(o.OutputDir, "A.film.x.2.mp4") || got.Files[0] != placed {
		t.Fatalf("%+v, placed %s", got.Files, placed)
	}
	if b, _ := os.ReadFile(filepath.Join(o.OutputDir, "A.film.x.mp4")); string(b) != "another" {
		t.Fatal("the other film was written over")
	}
	waitFor(t, "no parts", func() bool { return names(t, q.tempRoot) == "" })
}

// The videos of a playlist keep yt-dlp's names until the end: a next try
// knows them by these.
func TestPlaylistKeepsItsNamesUntilTheEnd(t *testing.T) {
	r := funcRunner(func(_ context.Context, args []string, line func(bool, string)) error {
		for i, n := range []string{"One [1].mp4", "Two [2].mp4"} {
			line(false, "VCNAME 2|"+filepath.Join(outOf(args), n))
			line(false, "VCFILE "+fakePP{args, line}.film(t, i+1, n))
		}
		if got := names(t, outOf(args)); got != "One [1].mp4, Two [2].mp4" {
			t.Errorf("in the folder: %s", got)
		}
		return nil
	})
	data := t.TempDir()
	q := newQueue(r, newToolSet(data), noFFmpeg, data, slog.New(slog.DiscardHandler))
	t.Cleanup(q.Close)
	o := testOptions(t)
	o.CleanNames, o.Playlist = true, "all"
	j, err := q.Add("https://example.org/list", o, "window", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "done", func() bool { return jobByID(q, j.ID).Status == jobDone })
	if got := names(t, o.OutputDir); got != "One.1.mp4, Two.2.mp4" {
		t.Fatalf("in the folder: %s", got)
	}
}

// Nothing outside the folders of the job is touched, and yt-dlp always gets
// its answer.
func TestPlaceRefusesOtherFolders(t *testing.T) {
	q, data := newTestQueue(t, &fakeRunner{})
	o := testOptions(t)
	q.jobs = []*Job{{ID: "a", Options: o, Status: jobPaused}}
	temp := filepath.Join(q.tempRoot, "a")
	other := filepath.Join(data, "other.mp4")
	if err := errors.Join(os.MkdirAll(temp, 0o700), os.WriteFile(other, []byte("x"), 0o600), os.WriteFile(filepath.Join(temp, "v.mp4"), []byte("x"), 0o600)); err != nil {
		t.Fatal(err)
	}
	for _, f := range []readyFilm{{1, other, o.OutputDir}, {2, filepath.Join(temp, "v.mp4"), data}} {
		line, err := json.Marshal(f)
		if err != nil {
			t.Fatal(err)
		}
		if to, err := q.place(context.Background(), "a", temp, string(line), false); err == nil || to != "" {
			t.Errorf("%+v went to %q", f, to)
		}
		if raw, err := os.ReadFile(filepath.Join(temp, fmt.Sprintf("placed-%d.json", f.N))); err != nil || string(raw) != `{"file":""}` {
			t.Errorf("answer %q %v", raw, err)
		}
	}
	if !fileExists(other) {
		t.Error("a file outside is gone")
	}
}

// Onto another disk: stopped in the middle, the film stays where it was and
// nothing half is in the folder.
func TestPlaceFileCanBeStopped(t *testing.T) {
	const shm = "/dev/shm"
	if st, err := os.Stat(shm); err != nil || !st.IsDir() {
		t.Skip("no second disk here")
	}
	dir, err := os.MkdirTemp(shm, "vc-place-*")
	if err != nil {
		t.Skip("no second disk here:", err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) }) // ignore: a temporary folder
	from, to := filepath.Join(t.TempDir(), "v.mp4"), filepath.Join(dir, "v.mp4")
	if err := os.WriteFile(from, make([]byte, 3<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	if err := errors.Join(os.WriteFile(to+".moving", []byte("of a power cut"), 0o600), os.Chtimes(to+".moving", past, past)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := placeFile(ctx, from, to); os.Rename(from, from) != nil || !errors.Is(err, context.Canceled) || names(t, dir) != "" {
		t.Fatalf("%v, in the folder: %s", err, names(t, dir))
	}
	if err := placeFile(context.Background(), from, to); err != nil || names(t, dir) != "v.mp4" || fileExists(from) {
		t.Fatalf("%v, in the folder: %s", err, names(t, dir))
	}
}

// A missing part ends the run of a playlist that has videos already: its
// parts stayed until the next start of the program.
func TestNoPartsStayWhenAJobIsOver(t *testing.T) {
	r := funcRunner(func(_ context.Context, args []string, line func(bool, string)) error {
		os.WriteFile(filepath.Join(tempOf(args), "Two.mp4.part"), []byte("half"), 0o644) // ignore: checked below
		line(false, "VCFILE "+filepath.Join(outOf(args), "One.mp4"))
		line(true, "ERROR: fragment 7 not found, unable to continue")
		return errors.New("exit code 1")
	})
	q, _ := newTestQueue(t, r)
	o := testOptions(t)
	o.Playlist = "all"
	j, err := q.Add("https://example.org/list", o, "window", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the end", func() bool { return isFinished(jobByID(q, j.ID).Status) })
	waitFor(t, "no parts", func() bool { return names(t, q.tempRoot) == "" })
}

// What could not be deleted is tried again while the program runs; the
// parts of a paused job stay.
func TestSweep(t *testing.T) {
	q, _ := newTestQueue(t, &fakeRunner{})
	q.jobs = []*Job{{ID: "paused", Status: jobPaused}, {ID: "done", Status: jobDone}}
	for _, d := range []string{"paused", "done", "nobody", goneStart + "old"} {
		if err := errors.Join(os.MkdirAll(filepath.Join(q.tempRoot, d), 0o700), os.WriteFile(filepath.Join(q.tempRoot, d, "v.part"), nil, 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	q.sweep()
	if got := names(t, q.tempRoot); got != "paused" {
		t.Fatalf("left: %s", got)
	}
	if q.sweepTimer == nil {
		t.Fatal("no next look")
	}
}

// The whole way with the real yt-dlp, onto another disk where there is one:
// YTDLP=<yt-dlp> go test -run TestPlaceWithRealYtDlp
func TestPlaceWithRealYtDlp(t *testing.T) {
	exe := os.Getenv("YTDLP")
	ff, err := exec.LookPath("ffmpeg")
	if exe == "" || err != nil {
		t.Skip("YTDLP is not set, or no ffmpeg")
	}
	site := t.TempDir()
	if out, err := exec.Command(ff, "-v", "error", "-f", "lavfi", "-i", "testsrc=d=5:s=320x180", "-f", "lavfi", "-i", "sine=d=5",
		"-c:v", "libx264", "-c:a", "aac", filepath.Join(site, "My film.mp4")).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	srv := httptest.NewServer(http.FileServer(http.Dir(site)))
	t.Cleanup(srv.Close)
	t.Setenv("no_proxy", "127.0.0.1")

	data := t.TempDir()
	ts := newToolSet(data)
	ts.YtDlp, ts.FFmpeg, ts.FFprobe, ts.Dir = exe, ff, filepath.Join(filepath.Dir(ff), "ffprobe"), filepath.Dir(ff)
	if ts.Plugins, err = installPlugin(data); err != nil {
		t.Fatal(err)
	}
	have := func(tool string) bool { return tool != "deno" }
	q := newQueue(execRunner{}, ts, have, data, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	t.Cleanup(q.Close)
	o := testOptions(t)
	if dir, err := os.MkdirTemp("/dev/shm", "vc-real-*"); err == nil {
		t.Cleanup(func() { os.RemoveAll(dir) }) // ignore: a temporary folder
		o.OutputDir = dir
	}
	o.CleanNames, o.EmbedMetadata = true, true
	for i, want := range []string{"My.film.My.film.mp4", "My.film.My.film.2.mp4"} {
		j, err := q.Add(srv.URL+"/My%20film.mp4", o, "window", "", "", "")
		if err != nil {
			t.Fatal(err)
		}
		for end := time.Now().Add(time.Minute); !isFinished(jobByID(q, j.ID).Status) && time.Now().Before(end); {
			if jobByID(q, j.ID).There != "" && jobByID(q, j.ID).Over == "" { // the second one: the folder has its name
				if err := q.AnswerThere(j.ID, overKeep); err != nil {
					t.Fatal(err)
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		got := jobByID(q, j.ID)
		if got.Status != jobDone || len(got.Files) != 1 || filepath.Base(got.Files[0]) != want {
			t.Fatalf("run %d: %s %s %v %v", i, got.Status, got.Error, got.Files, got.Details)
		}
		title, err := exec.Command(ts.FFprobe, "-v", "error", "-show_entries", "format_tags=title", "-of", "csv=p=0", got.Files[0]).Output()
		if err != nil || strings.TrimSpace(string(title)) == "" {
			t.Fatalf("not after the metadata: %q %v", title, err)
		}
	}
	waitFor(t, "no parts", func() bool { return names(t, q.tempRoot) == "" })
	if got := names(t, o.OutputDir); got != "My.film.My.film.2.mp4, My.film.My.film.mp4" {
		t.Fatalf("in the folder: %s", got)
	}
}
