// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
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

const (
	checkedInfo = checkMarker + `{"duration": 2530.4, "is_live": false}` + "\t" +
		`[{"width": 1920, "height": 800, "tbr": 5800.5}, {"width": 640, "height": 266, "tbr": 700}, {"width": 1920, "height": 800, "tbr": 4000}, {"height": 720, "vcodec": "none"}]`
	twoParts = "VCPROG downloading|700000|NA|900000000|1000000|5|2|400|hls-1"
)

func testChecker(t *testing.T, r runner) *checker {
	dir := t.TempDir()
	return newChecker(r, newToolSet(dir), func(tool string) bool { return tool == "yt-dlp" }, dir, slog.New(slog.DiscardHandler))
}

// writePart puts something like a video where yt-dlp would.
func writePart(t *testing.T, args []string, data string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(tempOf(args), "check.mp4.part"), []byte(data), 0o600); err != nil {
		t.Error(err)
	}
}

const videoBytes = "\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom and more"

// The answer comes as soon as the first parts are there, with the qualities
// and the length, and nothing of it stays on the disk.
func TestCheckSaysYes(t *testing.T) {
	var args []string
	r := &fakeRunner{wait: true, lines: func(a []string) []string {
		args = a
		writePart(t, a, videoBytes)
		return []string{checkedInfo, twoParts}
	}}
	c := testChecker(t, r)
	o := defaultOptions()
	o.Quality = "720"
	began := time.Now()
	res := c.check(context.Background(), intakeRequest{URL: "https://cdn.example/m.m3u8", Referer: "https://site.example/", Cookies: "# Netscape HTTP Cookie File\n.cdn.example\tTRUE\t/\tTRUE\t0\tsid\ts3cret\n"}, o)
	if res.State != "yes" || res.By != "link" || res.Why != "" || time.Since(began) > 10*time.Second {
		t.Fatalf("answer %+v after %v", res, time.Since(began))
	}
	if len(res.Qualities) != 2 || res.Qualities[0].Height != 800 || res.Qualities[0].Rate != 5800.5 || res.Qualities[1].Height != 266 || res.Duration != 2530.4 {
		t.Errorf("qualities %+v, %v s", res.Qualities, res.Duration)
	}
	if !slices.Contains(args, "res:720") && !strings.Contains(strings.Join(args, " "), "res:720") {
		t.Errorf("the quality of the settings is not asked for: %q", args)
	}
	if strings.Contains(strings.Join(args, " "), "s3cret") {
		t.Error("a login on the command line")
	}
	if left, _ := os.ReadDir(c.root); len(left) != 0 { // ignore: no folder is fine too
		t.Errorf("left on the disk: %v", left)
	}
}

func TestCheckSaysNoAndWhy(t *testing.T) {
	for name, c := range map[string]struct {
		req         intakeRequest
		lines       []string
		state, why  string
		runs        int
		partInstead string
	}{
		"gone":       {intakeRequest{URL: "https://cdn.example/v.mp4"}, []string{gone404}, "no", "gone", 1, ""},
		"expired":    {intakeRequest{URL: "https://cdn.example/v.mp4", PageURL: "https://site.example/w"}, []string{gone404}, "no", "expired", 2, ""},
		"drm":        {intakeRequest{URL: "https://cdn.example/v.mpd"}, []string{"ERROR: [generic] This video is DRM protected"}, "no", "drm", 1, ""},
		"login":      {intakeRequest{URL: "https://cdn.example/v"}, []string{"ERROR: [x] Login required"}, "no", "login", 1, ""},
		"no network": {intakeRequest{URL: "https://cdn.example/v"}, []string{"ERROR: [generic] Unable to download webpage: <urlopen error getaddrinfo failed>"}, "maybe", "connection", 1, ""},
		"busy":       {intakeRequest{URL: "https://cdn.example/v"}, []string{"ERROR: [x] HTTP Error 429: Too Many Requests"}, "maybe", "busy", 1, ""},
		"a page":     {intakeRequest{URL: "https://cdn.example/v"}, nil, "no", "nopicture", 1, "<!DOCTYPE html><html><body>Not here</body></html>"},
	} {
		r := &fakeRunner{err: errors.New("exit code 1"), lines: func(a []string) []string {
			if c.partInstead != "" {
				writePart(t, a, c.partInstead)
				return []string{twoParts}
			}
			if strings.HasPrefix(linkOf(a), "https://site.example/") {
				return []string{"ERROR: [generic] w: No video formats found!; please report"}
			}
			return c.lines
		}}
		res := testChecker(t, r).check(context.Background(), c.req, defaultOptions())
		if res.State != c.state || res.Why != c.why || res.Error == "" || len(r.calls) != c.runs {
			t.Errorf("%s: %+v after %d runs", name, res, len(r.calls))
		}
	}
}

// A link that opened once: the player's copy of its list still loads.
func TestCheckTakesTheListOfThePlayer(t *testing.T) {
	list := "#EXTM3U\n#EXT-X-TARGETDURATION:4\n#EXTINF:4,\nhttps://cdn.example/1.ts\n#EXT-X-ENDLIST\n"
	r := &stepRunner{steps: []func([]string) ([]string, error){
		func([]string) ([]string, error) { return []string{refused403}, errors.New("exit code 1") },
		func([]string) ([]string, error) { return []string{refused403}, errors.New("exit code 1") },
		func(a []string) ([]string, error) {
			if !strings.HasPrefix(linkOf(a), "file:") {
				t.Errorf("third try with %q", linkOf(a))
			}
			writePart(t, a, videoBytes)
			return []string{twoParts}, nil
		},
	}}
	c := testChecker(t, r)
	res := c.check(context.Background(), intakeRequest{URL: "https://cdn.example/once.m3u8", Lists: []knownList{{URL: "https://cdn.example/once.m3u8", Text: list}}}, defaultOptions())
	if res.State != "yes" || res.By != "list" {
		t.Errorf("answer %+v after %d runs", res, r.runs())
	}
}

func TestCheckGivesUpInTime(t *testing.T) {
	c := testChecker(t, &fakeRunner{wait: true})
	c.limit = 50 * time.Millisecond
	if res := c.check(context.Background(), intakeRequest{URL: "https://cdn.example/v"}, defaultOptions()); res.State != "maybe" || res.Why != "slow" {
		t.Errorf("answer %+v", res)
	}
	none := testChecker(t, &fakeRunner{})
	none.have = noTools
	if res := none.check(context.Background(), intakeRequest{URL: "https://cdn.example/v"}, defaultOptions()); res.State != "maybe" || res.Why != "tools" {
		t.Errorf("without yt-dlp: %+v", res)
	}
}

// The helper answers a check, and says in "ping" that it can.
func TestNativeHostChecks(t *testing.T) {
	h, started := testHost(t)
	r := &fakeRunner{lines: func(a []string) []string { writePart(t, a, videoBytes); return []string{twoParts} }}
	h.checks = testChecker(t, r)
	h.config = func() DownloadOptions { o := defaultOptions(); o.Quality = "1080"; return o }
	ask := func(m nativeMessage) nativeReply {
		var out bytes.Buffer
		if err := h.serve(bytes.NewReader(message(t, m)), &out); err != nil {
			t.Fatal(err)
		}
		return replies(t, out.Bytes())[0]
	}
	if p := ask(nativeMessage{Type: "ping"}); !slices.Contains(p.Can, "check") || !slices.Contains(p.Can, "height") || !slices.Contains(p.Can, "others") || p.Quality != "1080" {
		t.Errorf("ping %+v", p)
	}
	if bad := ask(nativeMessage{Type: "check", URL: "file:///etc/passwd"}); bad.OK || bad.Code != "bad-link" {
		t.Errorf("a file: %+v", bad)
	}
	if len(*started) != 0 {
		t.Error("a check started the window")
	}
}

// Closing the pipe ends the check: nobody waits for the answer any more.
func TestNativeHostCheckEndsWithTheBrowser(t *testing.T) {
	h, _ := testHost(t)
	h.checks = testChecker(t, &fakeRunner{wait: true})
	done := make(chan error, 1)
	go func() {
		var out bytes.Buffer
		done <- h.serve(bytes.NewReader(message(t, nativeMessage{Type: "check", URL: "https://cdn.example/v"})), &out)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the check goes on without the browser")
	}
}

// More links of one video: each with what belongs to it, a dead one hands
// over to the next, and the page comes after them.
func TestNextLinkOfTheSameVideo(t *testing.T) {
	r := &stepRunner{steps: []func([]string) ([]string, error){
		func(a []string) ([]string, error) { return []string{gone404}, errors.New("exit code 1") },
		func(a []string) ([]string, error) { return []string{gone404}, errors.New("exit code 1") },
		func(a []string) ([]string, error) {
			all := strings.Join(a, " ")
			if linkOf(a) != "https://two.example/v.mp4" || !strings.Contains(all, "https://player.example/2") || !strings.Contains(all, "UA two") || strings.Contains(all, "t0ken") {
				t.Errorf("third try %q", a)
			}
			return []string{"VCPROG finished|1000|1000|NA|NA|NA|NA|NA|0"}, nil
		},
	}}
	q, data := newTestQueue(t, r)
	in := &intake{cookies: filepath.Join(data, "cookies"), logger: q.logger}
	req := intakeRequest{URL: "https://dead.example/v.mp4", PageURL: "https://site.example/w", Others: []videoLink{
		{URL: "https://one.example/v.mp4"}, {URL: "ftp://no.example/v"},
		{URL: "https://two.example/v.mp4", Referer: "https://player.example/2", Headers: map[string]string{"User-Agent": "UA two", "X-Token": "t0ken"}},
	}}
	in.unpack(&req)
	if len(req.OtherLinks) != 2 || req.OtherLinks[1].headerFile == "" {
		t.Fatalf("other links %+v", req.OtherLinks)
	}
	j, err := q.AddWith(req.URL, testOptions(t), "extension", "", "", "", jobExtras{PageURL: req.PageURL, Others: req.OtherLinks})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "done", func() bool { return jobByID(q, j.ID).Status == jobDone })
	got := jobByID(q, j.ID)
	if got.OtherAt != 2 || got.ViaPage || got.URL != "https://dead.example/v.mp4" {
		t.Errorf("job %+v", got)
	}
	saved, err := os.ReadFile(filepath.Join(data, "queue.json"))
	if err != nil || strings.Contains(string(saved), "t0ken") {
		t.Errorf("a login in the list: %v", err)
	}
	if _, err := os.Stat(req.OtherLinks[1].headerFile); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the login of a link stays after the job: %v", err)
	}
}

// The order of the ways with other links: each link first gets what it
// needs, a clear word ends it for all of them.
func TestNextWayWithOtherLinks(t *testing.T) {
	j := &Job{URL: "https://a.net/m.m3u8", PageURL: "https://site.net/watch", Others: []otherLink{{URL: "https://b.net/m.m3u8", ListNames: []string{"l"}, ListLater: true}}}
	var got []string
	for i := 0; i < 10; i++ {
		w, ok := nextWay(j, &runResult{errLines: []string{refused403}})
		if !ok {
			break
		}
		got = append(got, w.follow)
	}
	want := []string{"as a browser", "the next link of the same video", "the list the player had", "the page the video was found on", "as another browser"}
	if !slices.Equal(got, want) {
		t.Errorf("ways %q", got)
	}
	j = &Job{URL: "https://a.net/v", Others: []otherLink{{URL: "https://b.net/v"}}}
	if w, ok := nextWay(j, &runResult{errLines: []string{"ERROR: [x] Private video"}}); ok {
		t.Errorf("a private video tries %q", w.follow)
	}
	j = &Job{URL: "https://a.net/v", CheckFormats: true, Others: []otherLink{{URL: "https://b.net/v"}}}
	if w, ok := nextWay(j, &runResult{errLines: []string{data403}}); !ok || j.OtherAt != 0 && w.follow != "the next link of the same video" {
		t.Errorf("refused data: %+v, %v", w, ok)
	}
}

// A height chosen in the browser counts for this video only.
func TestChosenHeight(t *testing.T) {
	for height, want := range map[int]string{0: "best", 534: "534", 1080: "1080", 7: "best", 99999: "best", -3: "best"} {
		if got := qualityFor(height); got != want {
			t.Errorf("%d lines: %q", height, got)
		}
	}
	o := testOptions(t)
	o.Quality = "534"
	if err := o.validate(); err != nil {
		t.Errorf("534 lines: %v", err)
	}
	o.Quality = "5; rm"
	if err := o.validate(); err == nil {
		t.Error("a quality that is none is taken")
	}
}

// The helper reads the settings while the window may be writing them.
func TestPeekConfigOnlyReads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "VideoCatcher.ini")
	if c := peekConfig(path); c.Defaults.Quality != "best" {
		t.Errorf("without a file: %q", c.Defaults.Quality)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Error("the helper made a settings file")
	}
	const text = "quality = 720\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if c := peekConfig(path); c.Defaults.Quality != "720" {
		t.Errorf("quality %q", c.Defaults.Quality)
	}
	if now, err := os.ReadFile(path); err != nil || string(now) != text {
		t.Errorf("the helper changed the settings: %q, %v", now, err)
	}
}
