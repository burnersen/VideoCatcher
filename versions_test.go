// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestFilmTitle(t *testing.T) {
	for _, same := range [][]string{
		{"Film", "Film.cf.1080p.h265", "film.1080p.h264", "Film 720p AV1", "Film.2160p.hdr.h265"},
		{"Die Straße (2020)", "Die.Straße.2020.720p.h264"},
		{"Serie S01E02 WEB-DL 1080p", "Serie.S01E02.720p.h264"},
	} {
		for _, s := range same {
			if got, want := filmTitle(s), filmTitle(same[0]); got != want || got == "" {
				t.Errorf("%q: %q, want %q", s, got, want)
			}
		}
	}
	for _, other := range [][2]string{{"Serie.S01E01.1080p.h264", "Serie.S01E02.1080p.h264"}, {"Film", "Film.2"}, {"Film Teil 1", "Film Teil 2"}} {
		if filmTitle(other[0]) == filmTitle(other[1]) {
			t.Errorf("%q and %q are not one film", other[0], other[1])
		}
	}
}

func TestTitleWithTheIDOfASite(t *testing.T) {
	for name, want := range map[string]string{
		"A film [dQw4w9WgXcQ]": "afilm", "A.film.dQw4w9WgXcQ": "afilm", "A.film.dQw4w9WgXcQ.720p.h264": "afilm",
		"A.film": "", "A.film.2": "", "A.film.2020": "", "A film [x]": "",
	} {
		if got := withoutID(name); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}

func TestOtherVersion(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"Near.720p.h264.mp4", "Near.m4a", "Sub/Far.720p.h264.mkv", "Sub/Deep/Far.480p.mp4", ".trash/Gone.720p.mp4", "Far.jpg", "Two.480p.mp4", "Two.720p.mp4", "Ids.dQw4w9WgXcQ.720p.mp4"} {
		p := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	long := map[string]float64{"Near.720p.h264.mp4": 5400, "Far.720p.h264.mkv": 1200, "Far.480p.mp4": 5401, "Gone.720p.mp4": 5400, "Ids.dQw4w9WgXcQ.720p.mp4": 5400, "Two.480p.mp4": 60, "Two.720p.mp4": 5400}
	for _, c := range []struct {
		title    string
		seconds  float64
		measured bool
		want     string
	}{
		{"Near", 5400, true, "Near.720p.h264.mp4"},
		{"Near", 5390, true, "Near.720p.h264.mp4"}, // cut a little differently
		{"Near", 2600, true, ""},                   // another film of that name
		{"Near", 0, true, "Near.720p.h264.mp4"},    // not known: in the same folder it is asked about
		{"Near", 5400, false, "Near.720p.h264.mp4"},
		{"Far", 5400, true, "Sub/Deep/Far.480p.mp4"}, // the other one is another episode
		{"Far", 0, true, ""},
		{"Far", 5400, false, ""},
		{"Two", 5400, true, "Two.720p.mp4"},
		{"Ids", 5400, true, "Ids.dQw4w9WgXcQ.720p.mp4"},
		{"Ids", 0, true, ""},
		{"Ids [aBc123]", 5400, true, "Ids.dQw4w9WgXcQ.720p.mp4"},
		{"Gone", 5400, true, ""},
		{"Nothing", 5400, true, ""},
	} {
		got, _ := otherVersion(t.Context(), root, filepath.Join(root, c.title+".mp4"), "aBc123", c.seconds, func(_ context.Context, p string) filmFacts {
			if !c.measured {
				return filmFacts{}
			}
			return filmFacts{Seconds: long[filepath.Base(p)]}
		})
		if got != "" {
			got, _ = filepath.Rel(root, got) // ignore: both are below root
		}
		if filepath.ToSlash(got) != c.want {
			t.Errorf("%s, %v s, measured %v: %q, want %q", c.title, c.seconds, c.measured, got, c.want)
		}
	}
}

// The whole way: the job stops, says which version is there, and each
// answer does what it says.
func TestAnotherVersionIsThere(t *testing.T) {
	for _, c := range []struct{ answer, want string }{
		{overLeave, "Old/A.film.720p.h264.mp4=old"},
		{overKeep, "A.film.mp4=a whole film, Old/A.film.720p.h264.mp4=old"},
		{overReplace, "A.film.mp4=a whole film"},
	} {
		t.Run(c.answer, func(t *testing.T) {
			r := funcRunner(func(ctx context.Context, args []string, line func(bool, string)) error {
				if argAfter(args, "-show_entries") != "" {
					line(false, `{"streams":[{"width":1280,"height":720}],"format":{"duration":"5400.2"}}`)
					return nil
				}
				if argAfter(args, "-P") == "" {
					return nil // a look at the finished film: nothing to say
				}
				name := filepath.Base(strings.NewReplacer("%(title)s", "A film", " [%(id)s]", "", "%(ext)s", "mp4").Replace(argAfter(args, "-o")))
				line(false, "VCITEM NA|NA|x|not_live|A film")
				line(false, "VCFILM 5400|1080")
				line(false, "VCNAME NA|"+filepath.Join(outOf(args), name))
				if ctx.Err() != nil {
					return ctx.Err()
				}
				line(false, "VCFILE "+fakePP{args, line}.film(t, 1, name))
				return nil
			})
			data := t.TempDir()
			q := newQueue(r, newToolSet(data), func(string) bool { return true }, data, slog.New(slog.DiscardHandler))
			t.Cleanup(q.Close)
			o := testOptions(t)
			o.CleanNames = true
			old := filepath.Join(o.OutputDir, "Old", "A.film.720p.h264.mp4")
			if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(old, []byte("old"), 0o644); err != nil {
				t.Fatal(err)
			}
			j, err := q.Add("https://example.org/v", o, "window", "", "", "")
			if err != nil {
				t.Fatal(err)
			}
			waitFor(t, "the question", func() bool { return jobByID(q, j.ID).Status == jobConfirm })
			if got := jobByID(q, j.ID); got.There != old || got.ThereSize != 3 || got.ThereLines != 720 || got.OwnLines != 1080 || got.Own == "" {
				t.Fatalf("%+v", got)
			}
			if err := q.AnswerThere(j.ID, c.answer); err != nil {
				t.Fatal(err)
			}
			if c.answer != overLeave {
				waitFor(t, "the end", func() bool { return isFinished(jobByID(q, j.ID).Status) })
				if got := jobByID(q, j.ID); got.Status != jobDone || len(got.Files) != 1 {
					t.Errorf("%s %q %v", got.Status, got.Error, got.Files)
				}
			}
			var have []string
			err = filepath.WalkDir(o.OutputDir, func(p string, e fs.DirEntry, err error) error {
				if err != nil || e.IsDir() {
					return err
				}
				b, err := os.ReadFile(p)
				rel, _ := filepath.Rel(o.OutputDir, p) // ignore: it is below
				have = append(have, filepath.ToSlash(rel)+"="+string(b))
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			sort.Strings(have)
			if got := strings.Join(have, ", "); got != c.want {
				t.Errorf("in the folder: %s\nwant: %s", got, c.want)
			}
		})
	}
}

// With the real yt-dlp, a stream that says how long it is, and FFmpeg:
// YTDLP=<yt-dlp> go test -run TestAnotherVersionWithRealYtDlp
func TestAnotherVersionWithRealYtDlp(t *testing.T) {
	exe := os.Getenv("YTDLP")
	ff, err := exec.LookPath("ffmpeg")
	if exe == "" || err != nil {
		t.Skip("YTDLP is not set, or no ffmpeg")
	}
	film := func(size, seconds string, to ...string) {
		t.Helper()
		if out, err := exec.Command(ff, append([]string{"-v", "error", "-f", "lavfi", "-i", "testsrc=d=" + seconds + ":s=" + size, "-c:v", "libx264", "-g", "25"}, to...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	site := t.TempDir()
	film("640x360", "12", "-hls_time", "2", "-hls_list_size", "0", filepath.Join(site, "Sea.m3u8"))
	srv := httptest.NewServer(http.FileServer(http.Dir(site)))
	t.Cleanup(srv.Close)
	t.Setenv("no_proxy", "127.0.0.1")

	data := t.TempDir()
	ts := newToolSet(data)
	ts.YtDlp, ts.FFmpeg, ts.FFprobe, ts.Dir = exe, ff, filepath.Join(filepath.Dir(ff), "ffprobe"), filepath.Dir(ff)
	if ts.Plugins, err = installPlugin(data); err != nil {
		t.Fatal(err)
	}
	q := newQueue(execRunner{}, ts, func(tool string) bool { return tool != "deno" }, data, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	t.Cleanup(q.Close)
	o := testOptions(t)
	o.CleanNames = true
	if err := os.Mkdir(filepath.Join(o.OutputDir, "Old"), 0o755); err != nil {
		t.Fatal(err)
	}
	other, old := filepath.Join(o.OutputDir, "Old", "Sea.360p.h264.mp4"), filepath.Join(o.OutputDir, "Old", "Sea.180p.h264.mp4")
	film("320x180", "5", other) // another film of that name
	film("320x180", "12", old)
	j, err := q.Add(srv.URL+"/Sea.m3u8", o, "window", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	wait := func(ok func(Job) bool) Job {
		for end := time.Now().Add(40 * time.Second); !ok(jobByID(q, j.ID)) && time.Now().Before(end); {
			time.Sleep(50 * time.Millisecond)
		}
		return jobByID(q, j.ID)
	}
	if got := wait(func(j Job) bool { return j.Status == jobConfirm || isFinished(j.Status) }); got.Status != jobConfirm || got.There != old || got.ThereLines != 180 {
		t.Fatalf("not asked: %s %q %d %q %v", got.Status, got.There, got.ThereLines, got.Own, got.Details)
	}
	if err := q.AnswerThere(j.ID, overReplace); err != nil {
		t.Fatal(err)
	}
	if got := wait(func(j Job) bool { return isFinished(j.Status) }); got.Status != jobDone || fileExists(old) || !fileExists(other) || len(got.Files) != 1 || !fileExists(got.Files[0]) {
		t.Fatalf("%s %s %v, old there: %v", got.Status, got.Error, got.Files, fileExists(old))
	}
}
