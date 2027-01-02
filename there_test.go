// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A video whose name the folder has already is not loaded before the user
// says what to do, and each answer does what it says.
func TestFolderHasTheName(t *testing.T) {
	for _, c := range []struct {
		answer, old, title string
		clean              bool
		want               string
	}{
		{overLeave, "A.film.mp4", "A film", true, "A.film.mp4=old"},
		{overKeep, "A.film.mp4", "A film", true, "A.film.2.mp4=a whole film, A.film.mp4=old"},
		{overReplace, "A.film.mp4", "A film", true, "A.film.mp4=a whole film"},
		{overReplace, "A film.mkv", "A film", true, "A.film.mp4=a whole film"},
		{overReplace, "A film.mp4", "A film", false, "A film.mp4=a whole film"},
		{overKeep, "A film.mp4", "A film", false, "A film (2).mp4=a whole film, A film.mp4=old"},
	} {
		t.Run(c.answer+" "+c.old, func(t *testing.T) {
			runs := 0
			r := funcRunner(func(ctx context.Context, args []string, line func(bool, string)) error {
				runs++
				name := filepath.Base(strings.NewReplacer("%(title)s", c.title, " [%(id)s]", "", "%(ext)s", "mp4").Replace(argAfter(args, "-o")))
				line(false, "VCITEM NA|NA|x|not_live|"+c.title)
				line(false, "VCNAME NA|"+filepath.Join(outOf(args), name))
				if ctx.Err() != nil {
					return ctx.Err()
				}
				line(false, "VCFILE "+fakePP{args, line}.film(t, 1, name))
				return nil
			})
			data := t.TempDir()
			q := newQueue(r, newToolSet(data), noFFmpeg, data, slog.New(slog.DiscardHandler))
			t.Cleanup(q.Close)
			o := testOptions(t)
			o.CleanNames = c.clean
			old := filepath.Join(o.OutputDir, c.old)
			if err := os.WriteFile(old, []byte("old"), 0o644); err != nil {
				t.Fatal(err)
			}
			j, err := q.Add("https://example.org/v", o, "window", "", "", "")
			if err != nil {
				t.Fatal(err)
			}
			waitFor(t, "the question", func() bool { return jobByID(q, j.ID).Status == jobConfirm })
			if got := jobByID(q, j.ID); got.There != old || got.ThereSize != 3 || runs != 1 {
				t.Fatalf("there %q, %d bytes, %d runs", got.There, got.ThereSize, runs)
			}
			if err := q.Confirm(j.ID); err != nil || jobByID(q, j.ID).Status != jobConfirm {
				t.Fatal("the OK for a link of a web page is no answer to this")
			}
			if err := q.AnswerThere(j.ID, c.answer); err != nil {
				t.Fatal(err)
			}
			if c.answer == overLeave {
				if len(q.List()) != 0 {
					t.Error("the job is still in the list")
				}
			} else {
				waitFor(t, "the end", func() bool { return isFinished(jobByID(q, j.ID).Status) })
				if got := jobByID(q, j.ID); got.Status != jobDone || len(got.Files) != 1 || !fileExists(got.Files[0]) {
					t.Errorf("%s %q %v", got.Status, got.Error, got.Files)
				}
			}
			var have []string
			entries, err := os.ReadDir(o.OutputDir)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				b, err := os.ReadFile(filepath.Join(o.OutputDir, e.Name()))
				if err != nil {
					t.Fatal(err)
				}
				have = append(have, e.Name()+"="+string(b))
			}
			if got := strings.Join(have, ", "); got != c.want {
				t.Errorf("in the folder: %s\nwant: %s", got, c.want)
			}
		})
	}
}

// The sound of a film that is there is no second film, a live stream is
// recorded in any case, and a playlist is not asked about.
func TestWhatIsNotAskedAbout(t *testing.T) {
	data := t.TempDir()
	q := newQueue(funcRunner(func(context.Context, []string, func(bool, string)) error { return nil }), newToolSet(data), noFFmpeg, data, slog.New(slog.DiscardHandler))
	t.Cleanup(q.Close)
	o := testOptions(t)
	film := filepath.Join(o.OutputDir, "Film.mp4")
	if err := os.WriteFile(film, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	sound := o
	sound.Quality = "audio"
	for _, c := range []struct {
		what    string
		j       Job
		several bool
		want    bool
	}{
		{"film", Job{Options: o}, false, true}, {"sound", Job{Options: sound}, false, false},
		{"live", Job{Options: o, Live: true}, false, false}, {"list", Job{Options: o}, true, false},
		{"answered", Job{Options: o, Over: overKeep}, false, false},
	} {
		c.j.ID = c.what
		q.mu.Lock()
		q.jobs = []*Job{&c.j}
		q.mu.Unlock()
		if got := q.foundThere(c.what, film, c.several); got != c.want {
			t.Errorf("%s: %v", c.what, got)
		}
	}
	q.mu.Lock()
	q.jobs = nil
	q.mu.Unlock()
}

// A replacement that cannot be made leaves the old film.
func TestReplaceKeepsTheOldOne(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "Film.mp4")
	if err := os.WriteFile(old, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := placeOver(t.Context(), filepath.Join(dir, "gone.mp4"), old, old); err == nil {
		t.Error("no error")
	}
	from := filepath.Join(t.TempDir(), "new.mp4")
	if err := os.WriteFile(from, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if err := placeOver(ctx, from, old, old); err == nil {
		t.Error("no error after a stop")
	}
	if b, err := os.ReadFile(old); err != nil || string(b) != "old" || names(t, dir) != "Film.mp4" {
		t.Errorf("%q %v, in the folder: %s", b, err, names(t, dir))
	}
}
