// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeFFmpeg writes all its inputs one after the other into its output. The
// real one is in e2e/.
type fakeFFmpeg struct {
	mu     sync.Mutex
	calls  [][]string
	refuse string // an output with this ending fails
	ytdlp  func(ctx context.Context, args []string, onLine func(bool, string)) error
}

func (f *fakeFFmpeg) Run(ctx context.Context, exe string, args []string, onLine func(bool, string)) error {
	if strings.Contains(exe, "ffprobe") {
		return errors.New("not readable") // the films of these tests are no films
	}
	if f.ytdlp != nil && !strings.Contains(exe, "ffmpeg") {
		return f.ytdlp(ctx, args, onLine)
	}
	f.mu.Lock()
	f.calls = append(f.calls, args)
	f.mu.Unlock()
	out := args[len(args)-1]
	if out == "-" {
		return nil // a look at the pictures (package repair): nothing to say
	}
	if f.refuse != "" && strings.HasSuffix(out, f.refuse) {
		onLine(true, "cannot hold this")
		return errors.New("exit status 1")
	}
	var all []byte
	for i, a := range args {
		if a == "-i" {
			b, err := os.ReadFile(args[i+1])
			if err != nil {
				return err
			}
			all = append(all, b...)
		}
	}
	return os.WriteFile(out, all, 0o600)
}

func writeRecording(t *testing.T, data, id string, lines []recordLine, bodies [][]byte) string {
	t.Helper()
	r, err := newRecorder(data, id)
	if err != nil {
		t.Fatal(err)
	}
	for i, l := range lines {
		if err := r.add(l, bodies[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.close(); err != nil {
		t.Fatal(err)
	}
	return r.dir
}

var (
	testRecID = strings.Repeat("ab", 16)
	filler    = strings.Repeat("x", minKeepBytes)
)

func TestAssemble(t *testing.T) {
	dir := t.TempDir()
	video, sound := testStart(1000, "avc1"), testStart(1000, "mp4a")
	rec := writeRecording(t, dir, testRecID, []recordLine{
		{What: "track", Source: 1, Track: 1, Mime: "video/mp4"}, // an advert
		{What: "data", Source: 1, Track: 1}, {What: "data", Source: 1, Track: 1},
		{What: "track", Source: 2, Track: 1, Mime: "video/mp4"}, {What: "track", Source: 2, Track: 2, Mime: "audio/mp4"},
		{What: "data", Source: 2, Track: 1}, {What: "data", Source: 2, Track: 2},
		{What: "data", Source: 2, Track: 1}, {What: "data", Source: 2, Track: 1}, {What: "data", Source: 2, Track: 2},
		{What: "track", Source: 3, Track: 1}, // a player that never got anything
	}, [][]byte{
		nil, video, testPiece(0, 5, 1000, "advert"),
		nil, nil,
		video, sound,
		testPiece(30_000, 30, 1000, filler+"second"), testPiece(0, 30, 1000, "first"), testPiece(0, 60, 1000, "sound"),
		nil,
	})
	// The PC went off in the middle of a line.
	f, err := os.OpenFile(filepath.Join(rec, recordIndex), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(`{"w":"da`)
	f.Close()

	r := &fakeFFmpeg{}
	work, out := t.TempDir(), t.TempDir()
	var steps []int64
	a := &assembler{r: r, ffmpeg: "ffmpeg", work: work, logger: slog.New(slog.DiscardHandler), step: func(done, total int64) { steps = append(steps, done*100/total) }}
	files, gaps, err := a.assemble(context.Background(), rec, out, "Film")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || filepath.Base(files[0]) != "Film.mp4" || gaps != 0 {
		t.Fatalf("files %v, %d gaps (the advert has to stay out)", files, gaps)
	}
	got, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	first, second, snd := bytes.Index(got, []byte("first")), bytes.Index(got, []byte("second")), bytes.Index(got, []byte("sound"))
	if first < 0 || first > second || second > snd || bytes.Contains(got, []byte("advert")) {
		t.Errorf("order: %d %d %d", first, second, snd)
	}
	if len(steps) != 3 || steps[2] != 100 {
		t.Errorf("steps %v", steps)
	}

	// Nothing usable in it.
	empty := writeRecording(t, dir, strings.Repeat("cd", 16), []recordLine{{What: "track", Source: 1, Track: 1}}, [][]byte{nil})
	a = &assembler{r: r, ffmpeg: "ffmpeg", work: work, logger: slog.New(slog.DiscardHandler)}
	if _, _, err := a.assemble(context.Background(), empty, out, "Film"); !errors.Is(err, errEmptyRecording) {
		t.Errorf("empty recording: %v", err)
	}
}

// Players show an advert in the place of the film and feed the film anew
// after it, from its start or from where it was: that is one film. Two films
// of the same length are not.
func TestAssembleVideoFedAnew(t *testing.T) {
	video, sound := testStart(1000, "avc1"), testStart(1000, "mp4a")
	const long = 3430.74
	at := func(source, track int, length float64) recordLine {
		return recordLine{What: "data", Source: source, Track: track, Length: length}
	}
	kinds := func(source int) []recordLine {
		return []recordLine{{What: "track", Source: source, Track: 1, Mime: "audio/mp4"}, {What: "track", Source: source, Track: 2, Mime: "video/mp4"}}
	}
	part := func(n uint64, name string) []byte { return testPiece(n*30_000, 30, 1000, filler+name) }
	for _, tc := range []struct {
		name  string
		again [][]byte // the pictures of the third source
		snd   []byte
		long  float64
		want  [][]string // the marks in each file, in order
	}{
		{"from its start", [][]byte{part(0, "<one>"), part(1, "<two>"), part(2, "<three>")}, testPiece(0, 90, 1000, "<sound>"), long + 0.01,
			[][]string{{"<one>", "<two>", "<three>", "<sound>"}}},
		{"from where it was", [][]byte{part(2, "<three>"), part(3, "<four>")}, testPiece(60_000, 60, 1000, "<sound>"), long,
			[][]string{{"<one>", "<two>", "<three>", "<four>", "<begin>", "<sound>"}}},
		{"another film as long", [][]byte{part(0, "<other>"), part(1, "<other2>")}, testPiece(0, 60, 1000, "<sound>"), long,
			[][]string{{"<one>", "<two>", "<begin>"}, {"<other>", "<other2>", "<sound>"}}},
		{"another length", [][]byte{part(0, "<one>"), part(1, "<two>")}, testPiece(0, 60, 1000, "<sound>"), long + 1,
			[][]string{{"<one>", "<two>", "<begin>"}, {"<one>", "<two>", "<sound>"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lines, bodies := kinds(1), [][]byte{nil, nil}
			add := func(l recordLine, b []byte) { lines, bodies = append(lines, l), append(bodies, b) }
			add(at(1, 1, 0), sound) // the player has not said yet how long it is
			add(at(1, 2, 0), video)
			add(at(1, 2, long), part(0, "<one>"))
			add(at(1, 2, long), part(1, "<two>"))
			add(at(1, 1, long), testPiece(0, 60, 1000, "<begin>"))
			add(recordLine{What: "track", Source: 2, Track: 1, Mime: "video/mp4"}, nil) // the advert
			add(at(2, 1, 5), video)
			add(at(2, 1, 5), testPiece(0, 5, 1000, "<advert>"))
			for _, l := range kinds(3) {
				add(l, nil)
			}
			add(at(3, 1, tc.long), sound)
			add(at(3, 2, tc.long), video)
			for _, b := range tc.again {
				add(at(3, 2, tc.long), b)
			}
			add(at(3, 1, tc.long), tc.snd)
			rec := writeRecording(t, t.TempDir(), testRecID, lines, bodies)
			a := &assembler{r: &fakeFFmpeg{}, ffmpeg: "ffmpeg", work: t.TempDir(), logger: slog.New(slog.DiscardHandler)}
			files, gaps, err := a.assemble(context.Background(), rec, t.TempDir(), "Film")
			if err != nil || len(files) != len(tc.want) || gaps != 0 {
				t.Fatalf("files %v, %d gaps, %v; want %d files", files, gaps, err, len(tc.want))
			}
			for i, f := range files {
				got, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				if marks := regexp.MustCompile(`<\w+>`).FindAllString(string(got), -1); !slices.Equal(marks, tc.want[i]) {
					t.Errorf("file %d holds %v, want %v", i, marks, tc.want[i])
				}
			}
		})
	}
}

// The bytes of several files read as if they were one, also over an edge.
func TestRecordedBytes(t *testing.T) {
	dir := t.TempDir()
	var track *recTrack
	for i, b := range []string{"abc", "defgh", "ij"} {
		p := filepath.Join(dir, string(rune('0'+i)))
		if err := os.WriteFile(p, []byte(b), 0o600); err != nil {
			t.Fatal(err)
		}
		one := &recTrack{path: p, size: int64(len(b)), pieces: []recPiece{{Size: 1}}}
		if track == nil {
			track = one
		} else {
			track.add(one)
		}
	}
	if track.size != 10 || track.pieces[0].Size != 3 || track.pieces[1].Size != 5 || !track.pieces[1].Cut {
		t.Errorf("track %+v", track)
	}
	r, err := track.open()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for off := int64(0); off < 10; off++ {
		b := make([]byte, 6)
		n, err := r.ReadAt(b, off)
		if want := "abcdefghij"[off:min(10, off+6)]; string(b[:n]) != want || (n < 6) != errors.Is(err, io.EOF) {
			t.Errorf("at %d: %q, %v; want %q", off, b[:n], err, want)
		}
	}
	if n, err := r.ReadAt(make([]byte, 1), 10); n != 0 || !errors.Is(err, io.EOF) {
		t.Errorf("behind the end: %d, %v", n, err)
	}
}

// A change of quality has a new start in the middle: through MPEG-TS where
// that can hold it, else through FFmpeg's list.
func TestAssembleQualityChange(t *testing.T) {
	for codec, want := range map[string]string{"avc1": ".ts", "vp09": ".mkv"} {
		low, high := testStart(1000, codec+"low"), testStart(1000, codec+"high")
		rec := writeRecording(t, t.TempDir(), testRecID, []recordLine{
			{What: "data", Source: 1, Track: 1}, {What: "data", Source: 1, Track: 1}, {What: "data", Source: 1, Track: 1}, {What: "data", Source: 1, Track: 1},
		}, [][]byte{low, testPiece(0, 4, 1000, filler), high, testPiece(4000, 4, 1000, filler)})
		r := &fakeFFmpeg{}
		a := &assembler{r: r, ffmpeg: "ffmpeg", work: t.TempDir(), logger: slog.New(slog.DiscardHandler)}
		files, _, err := a.assemble(context.Background(), rec, t.TempDir(), "Film")
		if codec == "vp09" && errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		last := r.calls[len(r.calls)-1]
		if in := last[slices.Index(last, "-i")+1]; !strings.HasSuffix(in, want) {
			t.Errorf("%s: joined through %s, %v, %v", codec, in, files, err)
		}
	}
}

func TestRecorderLimits(t *testing.T) {
	r, err := newRecorder(t.TempDir(), testRecID)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range []recordLine{{What: "data", Source: 0, Track: 1}, {What: "data", Source: 1, Track: -4}, {What: "data", Source: maxRecSource + 1, Track: 1}, {What: "track", Source: 1, Track: maxRecTrack + 1}} {
		if err := r.add(l, []byte("x")); err == nil {
			t.Errorf("%+v taken", l)
		}
	}
	if err := r.add(recordLine{What: "data", Source: 1, Track: 1}, nil); err != nil || r.bytes != 0 {
		t.Errorf("an empty piece: %v", err)
	}
	if err := r.drop(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(r.dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("thrown away, but still there: %v", err)
	}
}

// From the browser's messages to the finished file.
func TestRecordingFromHelperToFile(t *testing.T) {
	h, started := testHost(t)
	r := &fakeFFmpeg{}
	q, data := newTestQueue(t, r)
	h.data, h.inbox = data, filepath.Join(data, "inbox")
	var in []byte
	for _, m := range []nativeMessage{
		{Type: "record-data", Source: 1, Track: 1, Data: []byte("early")},
		{Type: "record", URL: "https://example.org/watch", PageURL: "https://example.org/watch", Title: "A film", FileName: "A film"},
		{Type: "record", URL: "https://example.org/watch"},
		{Type: "record-track", Source: 1, Track: 1, Mime: "video/mp4"},
		{Type: "record-data", Source: 1, Track: 1, Data: testStart(1000, "avc1")},
		{Type: "record-data", Source: 1, Track: 1, Data: testPiece(0, 4, 1000, filler)},
		{Type: "record-data", Source: 1, Track: 99, Data: []byte("x")},
		{Type: "record-data", Source: 1, Track: 1, Data: testPiece(60_000, 4, 1000, "late")},
	} {
		in = append(in, message(t, m)...)
	}
	// No "record-end": the browser was closed. What is there counts.
	var out bytes.Buffer
	if err := h.serve(bytes.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	var ok string
	for _, x := range replies(t, out.Bytes()) {
		ok += map[bool]string{true: "+", false: "-"}[x.OK]
	}
	if ok != "-+-+++-+" || len(*started) != 1 {
		t.Fatalf("replies %s, started %v", ok, *started)
	}
	req, err := (&intake{inbox: h.inbox, cookies: filepath.Join(data, "cookies"), logger: h.logger}).readRequest((*started)[0])
	if err != nil || !recordingID.MatchString(req.Recording) {
		t.Fatalf("request %+v, %v", req, err)
	}
	j, err := q.AddWith(req.URL, testOptions(t), req.Source, req.Referer, req.Title, req.CookieFile, jobExtras{PageURL: req.PageURL, Recording: req.Recording})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the film", func() bool { return isFinished(jobByID(q, j.ID).Status) })
	got := jobByID(q, j.ID)
	if got.Status != jobDone || len(got.Files) != 1 || !strings.HasPrefix(filepath.Base(got.Files[0]), "A") || got.Missing != 1 || !strings.HasPrefix(got.Error, recGapsMsg) {
		t.Fatalf("%+v", got)
	}
	if left, err := os.ReadDir(recordingsDir(data)); err != nil || len(left) != 0 {
		t.Errorf("the recording is still there: %v, %v", left, err)
	}
}

// A recording has far more messages than a click; its end is no error.
func TestLongRecordingEndsQuietly(t *testing.T) {
	h, started := testHost(t)
	h.data = t.TempDir()
	in := message(t, nativeMessage{Type: "record", URL: "https://example.org/watch"})
	for range 2 * maxNativeMessages {
		in = append(in, message(t, nativeMessage{Type: "record-data", Source: 1, Track: 1, Data: []byte("x")})...)
	}
	in = append(in, message(t, nativeMessage{Type: "record-end"})...)
	if err := h.serve(bytes.NewReader(in), &bytes.Buffer{}); err != nil || len(*started) != 1 {
		t.Errorf("%v, started %v", err, *started)
	}
}

func TestRecordingCancelAndEmpty(t *testing.T) {
	h, started := testHost(t)
	h.data = t.TempDir()
	begin := nativeMessage{Type: "record", URL: "https://example.org/watch"}
	data := nativeMessage{Type: "record-data", Source: 1, Track: 1, Data: []byte("x")}
	for name, c := range map[string]struct {
		in   []nativeMessage
		want nativeReply
	}{
		"cancelled": {[]nativeMessage{begin, data, {Type: "record-cancel"}}, nativeReply{OK: true}},
		"empty":     {[]nativeMessage{begin, {Type: "record-end"}}, nativeReply{Error: "nothing was recorded", Code: "empty"}},
		"no link":   {[]nativeMessage{{Type: "record", URL: "file:///etc/passwd"}}, nativeReply{Code: "bad-link"}},
	} {
		var rep nativeReply
		for _, m := range c.in {
			rep = h.handle(m)
		}
		if rep.OK != c.want.OK || rep.Code != c.want.Code || h.rec != nil {
			t.Errorf("%s: %+v", name, rep)
		}
	}
	if left, _ := os.ReadDir(recordingsDir(h.data)); len(left) != 0 || len(*started) != 0 { // ignore the error: no folder is fine too
		t.Errorf("left behind: %v, started %v", left, *started)
	}
}

// A recording that cannot be made into a film stays, so "Try again" can.
func TestRecordingStaysWhenItFails(t *testing.T) {
	r := &fakeFFmpeg{refuse: ".mp4"}
	q, data := newTestQueue(t, r)
	dir := writeRecording(t, data, testRecID, []recordLine{{What: "data", Source: 1, Track: 1}, {What: "data", Source: 1, Track: 1}},
		[][]byte{testStart(1000, "avc1"), testPiece(0, 4, 1000, filler)})
	r.mu.Lock()
	r.refuse = "" // set below: both containers
	r.mu.Unlock()
	broken := &assembler{r: refuseAll{}, ffmpeg: "ffmpeg", work: t.TempDir(), logger: slog.New(slog.DiscardHandler)}
	if _, _, err := broken.assemble(context.Background(), dir, t.TempDir(), "Film"); err == nil {
		t.Fatal("no error")
	}
	if _, err := os.Stat(filepath.Join(dir, recordIndex)); err != nil {
		t.Fatalf("the recording is gone: %v", err)
	}
	j, err := q.AddWith("https://example.org/watch", testOptions(t), "extension", "", "Film", "", jobExtras{Recording: testRecID})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the film", func() bool { return jobByID(q, j.ID).Status == jobDone })
}

type refuseAll struct{}

func (refuseAll) Run(context.Context, string, []string, func(bool, string)) error {
	return errors.New("exit status 1")
}

func TestRecordingWithoutJobGoes(t *testing.T) {
	q, data := newTestQueue(t, &fakeRunner{})
	old, young := strings.Repeat("0a", 16), strings.Repeat("0b", 16)
	for _, id := range []string{old, young} {
		writeRecording(t, data, id, []recordLine{{What: "data", Source: 1, Track: 1}}, [][]byte{[]byte("x")})
	}
	past := time.Now().Add(-keepRecords - time.Hour)
	if err := os.Chtimes(filepath.Join(recordingsDir(data), old, recordIndex), past, past); err != nil {
		t.Fatal(err)
	}
	q.removeOrphans()
	left, err := os.ReadDir(recordingsDir(data))
	if err != nil || len(left) != 1 || left[0].Name() != young {
		t.Errorf("left %v, %v", left, err)
	}
}

// A recording that lacks a part: its film is made, the pieces stay, and the
// rest makes one longer film in the same place.
func TestRecordingGoesOn(t *testing.T) {
	h, started := testHost(t)
	r := &fakeFFmpeg{}
	q, data := newTestQueue(t, r)
	h.data, h.inbox = data, filepath.Join(data, "inbox")
	in := &intake{inbox: h.inbox, cookies: filepath.Join(data, "cookies"), logger: h.logger}
	o := testOptions(t)
	page := "https://example.org/watch"
	say := func(m nativeMessage) nativeReply {
		t.Helper()
		return h.handle(m)
	}
	part := func(n uint64, name string) nativeMessage {
		return nativeMessage{Type: "record-data", Source: 1, Track: 1, Length: 120, Data: testPiece(n*30_000, 30, 1000, filler+name)}
	}
	film := func() Job {
		t.Helper()
		req, err := in.readRequest((*started)[len(*started)-1])
		if err != nil {
			t.Fatal(err)
		}
		j, err := q.AddWith(req.URL, o, req.Source, "", req.Title, "", jobExtras{Recording: req.Recording, Partial: req.Partial, Continues: req.Continues})
		if err != nil {
			t.Fatal(err)
		}
		waitFor(t, "the film", func() bool { return isFinished(jobByID(q, j.ID).Status) })
		return jobByID(q, j.ID)
	}
	begin := func(from string) nativeReply {
		t.Helper()
		rep := say(nativeMessage{Type: "record", URL: page, Title: "A film", Continue: from})
		if rep.OK {
			say(nativeMessage{Type: "record-track", Source: 1, Track: 1, Mime: "video/mp4"})
			say(nativeMessage{Type: "record-data", Source: 1, Track: 1, Data: testStart(1000, "avc1")})
		}
		return rep
	}

	begin("")
	say(part(0, "<one>"))
	say(part(1, "<two>"))
	end := say(nativeMessage{Type: "record-end", Partial: true})
	if !end.OK || !recordingID.MatchString(end.Recording) {
		t.Fatalf("end %+v", end)
	}
	if rep := begin(end.Recording); rep.OK || rep.Code != "busy" {
		t.Fatalf("before the first film is made: %+v", rep)
	}
	first := film()
	if first.Status != jobDone || first.Kept != end.Recording || first.Recording != "" || len(first.Files) != 1 {
		t.Fatalf("first %+v", first)
	}
	// Nothing new came: it stays as it was.
	say(nativeMessage{Type: "record", URL: page, Continue: end.Recording})
	if rep := say(nativeMessage{Type: "record-end", Partial: true}); rep.Code != "empty" || rep.Recording != end.Recording {
		t.Fatalf("nothing new: %+v", rep)
	}
	if rep := begin(end.Recording); !rep.OK {
		t.Fatalf("going on: %+v", rep)
	}
	if rep := func() nativeReply {
		h2 := *h
		h2.rec = nil
		return h2.handle(nativeMessage{Type: "record", URL: page, Continue: end.Recording})
	}(); rep.Code != "gone" {
		t.Errorf("a second time at once: %+v", rep)
	}
	say(part(1, "<two>"))
	say(part(2, "<three>"))
	say(part(3, "<four>"))
	if rep := say(nativeMessage{Type: "record-end"}); !rep.OK || rep.Recording != "" {
		t.Fatalf("end of the rest: %+v", rep)
	}
	whole := film()
	if whole.Status != jobDone || whole.Missing != 0 || len(whole.Files) != 1 || whole.Files[0] != first.Files[0] {
		t.Fatalf("whole %+v, first %v", whole, first.Files)
	}
	body, err := os.ReadFile(whole.Files[0])
	if err != nil {
		t.Fatal(err)
	}
	last := -1
	for _, w := range []string{"<one>", "<two>", "<three>", "<four>"} {
		if at := strings.Index(string(body), w); at <= last || strings.Count(string(body), w) != 1 {
			t.Errorf("%s at %d after %d", w, at, last)
		} else {
			last = at
		}
	}
	if n := len(q.List()); n != 1 {
		t.Errorf("%d jobs, the first one should be gone", n)
	}
	if left, err := os.ReadDir(recordingsDir(data)); err != nil || len(left) != 0 {
		t.Errorf("left: %v, %v", left, err)
	}
	if films, err := os.ReadDir(filepath.Dir(first.Files[0])); err != nil || len(films) != 1 {
		t.Errorf("films: %v, %v", films, err)
	}
	if rep := begin("../../etc"); rep.OK || rep.Code != "gone" {
		t.Errorf("a path as a name: %+v", rep)
	}
}

// Removed from the list, its pieces go too.
func TestKeptRecordingGoesWithItsJob(t *testing.T) {
	q, data := newTestQueue(t, &fakeFFmpeg{})
	id := strings.Repeat("ab", 16)
	writeRecording(t, data, id, []recordLine{{What: "track", Source: 1, Track: 1, Mime: "video/mp4"}, {What: "data", Source: 1, Track: 1}, {What: "data", Source: 1, Track: 1}},
		[][]byte{nil, testStart(1000, "avc1"), testPiece(0, 4, 1000, filler)})
	j, err := q.AddWith("https://example.org/w", testOptions(t), "extension", "", "F", "", jobExtras{Recording: id, Partial: true})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the film", func() bool { return isFinished(jobByID(q, j.ID).Status) })
	if !fileExists(filepath.Join(recordingsDir(data), id, recordReady)) {
		t.Fatal("not kept")
	}
	q.Remove(j.ID)
	if fileExists(filepath.Join(recordingsDir(data), id)) {
		t.Error("still there")
	}
}
