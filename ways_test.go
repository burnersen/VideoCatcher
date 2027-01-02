// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

const (
	refused403 = "ERROR: [generic] Unable to download webpage: HTTP Error 403: Forbidden (caused by <HTTPError 403: Forbidden>)"
	data403    = "ERROR: unable to download video data: HTTP Error 403: Forbidden"
	gone404    = "ERROR: [generic] Unable to download webpage: HTTP Error 404: Not Found (caused by <HTTPError 404: Not Found>)"
)

// The order of the tries, each one once, for a link with everything to it.
func TestNextWayOrder(t *testing.T) {
	j := &Job{URL: "https://cdn.net/m.m3u8", PageURL: "https://site.net/watch", ListNames: []string{"l"}, ListLater: true}
	var got []string
	for i := 0; i < 10; i++ {
		w, ok := nextWay(j, &runResult{errLines: []string{refused403}})
		if !ok {
			break
		}
		got = append(got, w.follow)
	}
	want := []string{"as a browser", "the list the player had", "the page the video was found on", "as another browser"}
	if !slices.Equal(got, want) {
		t.Errorf("ways %q", got)
	}
	// Data that is refused, though the page is not: another quality, too.
	j = &Job{URL: "https://site.net/watch"}
	got = nil
	for i := 0; i < 10; i++ {
		w, ok := nextWay(j, &runResult{errLines: []string{data403}})
		if !ok {
			break
		}
		got = append(got, w.follow)
	}
	if !slices.Contains(got, "another quality") || len(got) != 3 || got[2] != "as another browser" {
		t.Errorf("ways for refused data %q", got)
	}
	if w, ok := nextWay(&Job{URL: "https://site.net/x"}, &runResult{errLines: []string{"ERROR: [youtube] abc: Private video"}}); ok {
		t.Errorf("a private video tries %q", w.follow)
	}
	for ua, want := range map[string]string{"": "firefox", "Mozilla/5.0 Chrome/150.0 Edg/150.0": "firefox", "Mozilla/5.0 (X11; rv:150.0) Gecko/20100101 Firefox/150.0": "chrome"} {
		if got := otherTarget(ua); got != want {
			t.Errorf("another browser than %q: %q", ua, got)
		}
	}
	j = &Job{}
	if w, ok := nextWay(j, &runResult{gap: true}); !ok || !j.SkipGaps || w.follow != "without the missing parts" {
		t.Errorf("a gap: %+v, %v", w, ok)
	}
	if _, ok := nextWay(j, &runResult{gap: true}); ok {
		t.Error("a gap is left out only once")
	}
}

func TestPartsWatch(t *testing.T) {
	w := partsWatch{}
	for _, l := range []string{
		"[hlsnative] Total fragments: 100",
		"[download] Got error: HTTP Error 503: Busy. Retrying fragment 7 (9/10)...",
		"[download] Got error: HTTP Error 404: Not Found. Retrying fragment 7 (1/10)...",
		"[download] Got error: HTTP Error 404: Not Found. Retrying fragment 7 (2/10)...",
	} {
		if w.line(l) {
			t.Fatalf("stopped at %q", l)
		}
	}
	if !w.line("[download] Got error: HTTP Error 404: Not Found. Retrying fragment 7 (3/10)...") {
		t.Error("a part that is gone does not stop the run")
	}
	w = partsWatch{skipping: true}
	w.line("[hlsnative] Total fragments: 100")
	for i := 1; i <= 5; i++ {
		if w.line("[download] fragment not found; Skipping fragment 9 ...") {
			t.Fatalf("stopped at %d missing of 100", i)
		}
	}
	w.line("[hlsnative] Total fragments: 100") // the sound
	if w.line("[download] fragment not found; Skipping fragment 9 ...") || w.all() != 6 {
		t.Errorf("counted %d", w.all())
	}
	stopped := false
	for i := 0; i < 5; i++ {
		stopped = w.line("[download] fragment not found; Skipping fragment 9 ...")
	}
	if !stopped || !strings.Contains(tooManyMissing(&w), "6 of 100") {
		t.Errorf("too many: %v, %s", stopped, tooManyMissing(&w))
	}
}

// yt-dlp for the tests below: what a run says and leaves behind depends on
// its arguments.
type scripted struct {
	fakeFFmpeg
	mu   sync.Mutex
	runs [][]string
}

func newScripted(run func(n int, ctx context.Context, args []string, say func(string)) error) *scripted {
	s := &scripted{}
	s.ytdlp = func(ctx context.Context, args []string, onLine func(bool, string)) error {
		s.mu.Lock()
		s.runs = append(s.runs, args)
		n := len(s.runs)
		s.mu.Unlock()
		return run(n, ctx, args, func(l string) { onLine(strings.HasPrefix(l, "ERROR"), l) })
	}
	return s
}

func (s *scripted) all() [][]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.runs)
}

// A stream with a part missing: the first run stops, the second goes on
// without it, and the window says so.
func TestMissingPartIsLeftOut(t *testing.T) {
	r := newScripted(func(n int, ctx context.Context, args []string, say func(string)) error {
		say("[hlsnative] Total fragments: 60")
		if n == 1 {
			for _, x := range []string{"1", "2", "3"} {
				say("[download] Got error: HTTP Error 404: Not Found. Retrying fragment 7 (" + x + "/10)...")
			}
			<-ctx.Done()
			return ctx.Err()
		}
		say("[download] fragment not found; Skipping fragment 7 ...")
		f := filepath.Join(filepath.Dir(tempOf(args)), "film.mp4")
		if err := os.WriteFile(f, []byte("film"), 0o600); err != nil {
			return err
		}
		say("VCFILE " + f)
		return nil
	})
	q, _ := newTestQueue(t, r)
	j, err := q.Add("https://cdn.net/m.m3u8", testOptions(t), "extension", "", "Film", "")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the end", func() bool { return isFinished(jobByID(q, j.ID).Status) })
	got, runs := jobByID(q, j.ID), r.all()
	if got.Status != jobDone || got.Missing != 1 || got.Error == "" || len(got.Files) != 1 || len(runs) != 2 {
		t.Fatalf("%+v, %d runs", got, len(runs))
	}
	if tempOf(runs[0]) != tempOf(runs[1]) {
		t.Error("the parts that are there are loaded again")
	}
	if slices.Equal(runs[0], runs[1]) {
		t.Error("the second run is told nothing about missing parts")
	}
}

// Stopping a live stream keeps what was recorded.
func TestStoppedLiveStreamIsKept(t *testing.T) {
	ready := make(chan struct{})
	r := newScripted(func(_ int, ctx context.Context, args []string, say func(string)) error {
		say("VCITEM NA|NA|abc|is_live|Show")
		for name, size := range map[string]int{"Show [abc].f1.mp4.part": minKeepBytes * 2, "Show [abc].f2.m4a.part": minKeepBytes, "Show [abc].f1.mp4.ytdl": 10, "x.mp4.part-Frag1": minKeepBytes} {
			if err := os.WriteFile(filepath.Join(tempOf(args), name), make([]byte, size), 0o600); err != nil {
				return err
			}
		}
		close(ready)
		<-ctx.Done()
		return ctx.Err()
	})
	q, _ := newTestQueue(t, r)
	j, err := q.Add("https://site.net/live", testOptions(t), "window", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	<-ready
	if !jobByID(q, j.ID).Live {
		t.Fatal("not seen as live")
	}
	if err := q.Cancel(j.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the end", func() bool { return isFinished(jobByID(q, j.ID).Status) })
	got := jobByID(q, j.ID)
	if got.Status != jobDone || len(got.Files) != 1 {
		t.Fatalf("%+v", got)
	}
	info, err := os.Stat(got.Files[0])
	if err != nil || info.Size() != minKeepBytes*3 {
		t.Errorf("picture and sound in one file: %v, %v", info, err)
	}
	if len(r.calls) != 1 || !strings.HasSuffix(r.calls[0][slices.Index(r.calls[0], "-i")+1], ".f1.mp4.part") {
		t.Errorf("ffmpeg calls %v", r.calls)
	}
}

// A site that answers with a page instead of the video: no success, and no
// rubbish in the download folder.
func TestPageInsteadOfAVideo(t *testing.T) {
	var file string
	r := newScripted(func(_ int, _ context.Context, args []string, say func(string)) error {
		file = filepath.Join(filepath.Dir(tempOf(args)), "film.mp4")
		if err := os.WriteFile(file, []byte("\n<!DOCTYPE html><title>Please sign in</title>"), 0o600); err != nil {
			return err
		}
		say("VCFILE " + file)
		return nil
	})
	q, _ := newTestQueue(t, r)
	j, err := q.Add("https://cdn.net/film.mp4", testOptions(t), "extension", "", "Film", "")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the end", func() bool { return isFinished(jobByID(q, j.ID).Status) })
	if got := jobByID(q, j.ID); got.Status != jobFailed || got.Error == "" || len(got.Files) != 0 {
		t.Errorf("%+v", got)
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("the page is still there as film.mp4")
	}
}

func TestNotMedia(t *testing.T) {
	dir := t.TempDir()
	for name, c := range map[string]struct {
		data string
		want bool
	}{
		"a.mp4":           {"\x00\x00\x00\x18ftypisom", false},
		"b.mp4":           {"#EXTM3U\n#EXTINF:4,\n", true},
		"c.ts":            {"\ufeff <html><body>", true},
		"d.mp4":           {"", true},
		"e.json":          {`{"a":1}`, false},
		"f.mp4":           {`{"error":"expired"}`, true},
		"g.srt":           {"", false},
		"h.unknown_video": {"<?xml version='1.0'?>", true},
	} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(c.data), 0o600); err != nil {
			t.Fatal(err)
		}
		if notMedia(p) != c.want {
			t.Errorf("%s %q: %v", name, c.data, !c.want)
		}
	}
}

func TestJoinPartsTakesMKVWhenMP4CannotHoldIt(t *testing.T) {
	work, out := t.TempDir(), t.TempDir()
	in := filepath.Join(work, "a.webm")
	if err := os.WriteFile(in, make([]byte, minKeepBytes), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "Show.mp4"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := joinParts(context.Background(), &fakeFFmpeg{refuse: ".mp4"}, "ffmpeg", []string{in}, work, out, "Show")
	if err != nil || filepath.Base(f) != "Show (2).mkv" {
		t.Errorf("%s, %v (an existing file must stay)", f, err)
	}
}

func TestFreeName(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"Film.mp4", "film (2).mkv"} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if n := freeName(dir, "Film", map[string]bool{"film (3)": true}); n != "Film (4)" {
		t.Errorf("got %q", n)
	}
	if n := freeName(filepath.Join(dir, "none"), "Film", nil); n != "Film" {
		t.Errorf("got %q", n)
	}
}

func TestPluginIsInstalledAndKept(t *testing.T) {
	data := t.TempDir()
	dir, err := installPlugin(data)
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "videocatcher", "yt_dlp_plugins", "extractor", "videocatcher.py")
	want, err := os.ReadFile(f)
	if err != nil || len(want) == 0 {
		t.Fatalf("%d bytes, %v", len(want), err)
	}
	if err := os.WriteFile(f, []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := installPlugin(data); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(f); string(got) != string(want) {
		t.Error("a changed plugin is not put right")
	}
	if _, err := checkURL(pairLink("https://a.net/v", "https://a.net/a")); err == nil {
		t.Error("the plugin's own link is let in from outside")
	}
}

func TestWriteKnownLists(t *testing.T) {
	dir := t.TempDir()
	write := func(pattern, text string) (string, error) {
		f, err := os.CreateTemp(dir, pattern)
		if err != nil {
			return "", err
		}
		defer f.Close()
		_, err = f.WriteString(text)
		return f.Name(), err
	}
	master := knownList{"https://cdn.net/a/m.m3u8?t=1", "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1000000,RESOLUTION=640x360\nq/high.m3u8?t=2\n"}
	media := knownList{"https://cdn.net/a/q/high.m3u8?t=2", "#EXTM3U\n#EXT-X-TARGETDURATION:4\n#EXTINF:4,\n1.ts?k=3\n#EXT-X-ENDLIST\n"}
	files, err := writeKnownLists([]knownList{master, media}, write)
	if err != nil || len(files) != 2 {
		t.Fatalf("%v, %v", files, err)
	}
	all := ""
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all += string(b)
	}
	if !strings.Contains(all, "https://cdn.net/a/q/1.ts?k=3") {
		t.Errorf("the parts have no full link:\n%s", all)
	}
	live := media
	live.Text = strings.Replace(live.Text, "#EXT-X-ENDLIST\n", "", 1)
	for name, l := range map[string][]knownList{"live": {master, live}, "no list": {{"https://cdn.net/a", "<html>"}}, "no link": {{"file:///etc/passwd", media.Text}}} {
		if _, err := writeKnownLists(l, write); err == nil {
			t.Errorf("%s: taken", name)
		}
	}
}

// Two downloads at the same time whose videos have the same name: each gets
// a file of its own, none is mixed up with the other. The second is told to
// stop; it may also be faster than that, and end with its film in place, or
// take the finished film of the first for its own.
func TestSameNameAtTheSameTime(t *testing.T) {
	for _, second := range []string{"stops", "is faster", "takes the other"} {
		t.Run(second, func(t *testing.T) { sameName(t, second) })
	}
}

func sameName(t *testing.T, second string) {
	started, ended := make(chan struct{}), make(chan struct{})
	o := testOptions(t)
	o.CleanNames = false
	r := newScripted(func(n int, ctx context.Context, args []string, say func(string)) error {
		name := args[slices.Index(args, "-o")+1]
		if strings.Contains(name, "%(title)s") {
			name = filepath.Join("Site", "Film [film].mp4")
		}
		name = strings.ReplaceAll(name, "%(ext)s", "mp4")
		f, part := filepath.Join(o.OutputDir, name), filepath.Join(tempOf(args), name)
		link := args[len(args)-1]
		say("VCNAME NA|" + f)
		save := func() error { // as yt-dlp: into the folder for parts, then in place unless the name is taken
			for _, p := range []string{part, f} {
				if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
					return err
				}
			}
			if err := os.WriteFile(strings.TrimSuffix(part, "mp4")+"de.srt", []byte(link), 0o600); err != nil {
				return err
			}
			if err := os.WriteFile(part, []byte(link), 0o600); err != nil {
				return err
			}
			if _, err := os.Stat(f); err != nil {
				for _, x := range []string{"mp4", "de.srt"} {
					if err := os.Rename(strings.TrimSuffix(part, "mp4")+x, strings.TrimSuffix(f, "mp4")+x); err != nil {
						return err
					}
				}
			}
			say("VCFILE " + f)
			return nil
		}
		switch {
		case n == 1 && second == "takes the other":
			if err := save(); err != nil {
				return err
			}
			close(started)
			<-ended
			return nil
		case n == 1:
			close(started)
			<-ended
		case n == 2:
			defer close(ended)
			<-ctx.Done() // told to stop
			switch second {
			case "is faster":
				if err := save(); err != nil {
					return err
				}
			case "takes the other":
				say("[download] " + f + " has already been downloaded")
				say("VCFILE " + f)
			}
			return ctx.Err()
		}
		return save()
	})
	q, _ := newTestQueue(t, r)
	links := []string{"https://a.net/film", "https://b.net/film"}
	var ids []string
	for i, l := range links {
		j, err := q.Add(l, o, "window", "", "", "")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, j.ID)
		if i == 0 {
			<-started
		}
	}
	want := []string{"Film [film]", "Film [film] (2)"}
	if second == "is faster" {
		slices.Reverse(want)
	}
	for i := range links {
		if i == 1 && second == "takes the other" {
			// The film of the first is in the folder by then: asked, and both are wanted.
			waitFor(t, "the question", func() bool { return jobByID(q, ids[i]).Status == jobConfirm })
			if err := q.AnswerThere(ids[i], overKeep); err != nil {
				t.Fatal(err)
			}
		}
		waitFor(t, "the end", func() bool { return isFinished(jobByID(q, ids[i]).Status) })
		got := jobByID(q, ids[i])
		if len(got.Files) == 1 && strings.HasSuffix(got.Files[0], "Film [film] (3).mp4") {
			want[i] = "Film [film] (3)" // (2) was still kept for the other one: any free number will do
		}
		base := filepath.Join(o.OutputDir, "Site", want[i])
		if got.Status != jobDone || len(got.Files) != 1 || got.Files[0] != base+".mp4" {
			t.Fatalf("job %d: %s %q %v", i+1, got.Status, got.Error, got.Files)
		}
		for _, x := range []string{".mp4", ".de.srt"} {
			if data, err := os.ReadFile(base + x); err != nil || string(data) != links[i] {
				t.Errorf("job %d, %s: the one of %q (%v)", i+1, x, data, err)
			}
		}
	}
}
