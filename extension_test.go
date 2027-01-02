// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const goodMessage = `{"type":"add","url":"https://cdn.example.org/v/master.m3u8","pageUrl":"https://example.org/film","title":"Ein Film",
	"fileName":"Ein Film","referer":"https://example.org/film","height":720,
	"headers":{"User-Agent":"Mozilla/5.0 (X11) Test","Authorization":"Bearer abc"},
	"cookies":"# Netscape HTTP Cookie File\n.example.org\tTRUE\t/\tTRUE\t0\tsid\tgeheim\n"}`

func TestExtensionToServer(t *testing.T) {
	a, d, in := farTest(t)
	a.intake.peek = nil
	h := d.handler()
	cookie := cookieOf(t, in.to(h))
	v := in
	v.path, v.origin, v.body, v.cookie = "/api/extension", "chrome-extension://"+chromeExtensionID, goodMessage, cookie

	// Who gets through: our extension, or one of Firefox, in a signed in
	// browser; no web page, not even one of the same site.
	for what, c := range map[string]struct {
		change func(v *visit)
		code   int
	}{
		"not signed in":     {func(v *visit) { v.cookie = "" }, 401},
		"another extension": {func(v *visit) { v.origin = "chrome-extension://aaaabbbbccccddddeeeeffffgggghhhh" }, 403},
		"a web page":        {func(v *visit) { v.origin = "https://evil.example" }, 403},
		"a neighbour":       {func(v *visit) { v.origin = "https://other.example.org" }, 403},
		"no origin":         {func(v *visit) { v.origin = "" }, 403},
		"a form": {func(v *visit) {
			v.header = map[string]string{"X-Forwarded-Proto": "https", "Content-Type": "text/plain"}
		}, 415},
		"the page's own way":  {func(v *visit) { v.path = "/api/call/Jobs"; v.body = "[]" }, 403},
		"without HTTPS":       {func(v *visit) { v.header = nil }, 403},
		"no JSON":             {func(v *visit) { v.body = "x" }, 400},
		"asked before (CORS)": {func(v *visit) { v.method = "OPTIONS" }, 405},
	} {
		w := v
		c.change(&w)
		got := w.to(h)
		if got.Code != c.code || got.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s: %d, want %d", what, got.Code, c.code)
		}
	}
	if n := len(a.queue.List()); n != 0 {
		t.Fatalf("%d jobs from refused messages", n)
	}

	ask := func(body string) (r nativeReply) {
		t.Helper()
		w := v
		w.body = body
		got := w.to(h)
		if got.Code != 200 {
			t.Fatalf("%s: %d %s", body, got.Code, got.Body)
		}
		if err := json.Unmarshal(got.Body.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := ask(`{"type":"ping"}`); !r.OK || r.Version != version || r.Quality != "best" || strings.Join(r.Can, " ") != "check height others keep" {
		t.Errorf("ping: %+v", r)
	}
	if r := ask(goodMessage); !r.OK {
		t.Fatalf("add: %+v", r)
	}
	jobs := a.queue.List()
	if len(jobs) != 1 {
		t.Fatalf("%d jobs", len(jobs))
	}
	j := jobs[0]
	if j.URL != "https://cdn.example.org/v/master.m3u8" || j.Status == jobConfirm || j.Options.Quality != "720" || j.PageURL != "https://example.org/film" ||
		j.UserAgent != "Mozilla/5.0 (X11) Test" || j.Options.FileName != "Ein Film" || !within(a.cfg.DownloadDir, j.Options.OutputDir) {
		t.Errorf("job: %+v", j)
	}
	// The login is in files of its own, for this job only.
	files, err := os.ReadDir(a.intake.cookies)
	if err != nil || len(files) != 2 {
		t.Errorf("files of the login: %v %v", files, err)
	}
	if r := ask(goodMessage); !r.OK || len(a.queue.List()) != 1 {
		t.Errorf("the second click: %+v, %d jobs", r, len(a.queue.List()))
	}
	for body, code := range map[string]string{
		`{"type":"add","url":"file:///etc/passwd"}`:                                                  "bad-link",
		`{"type":"check","url":"javascript:1"}`:                                                      "bad-link",
		`{"type":"record","url":"https://example.org/"}`:                                             "bad-message",
		`{"type":"add","url":"https://example.org/x","list":"#EXTM3U\n#EXTINF:4,\nfile:///etc/x\n"}`: "refused",
	} {
		if r := ask(body); r.OK || r.Code != code || r.Error == "" {
			t.Errorf("%s: %+v", body, r)
		}
	}
	// A folder below the one for downloads, and nothing else.
	for _, n := range []string{"Serien", ".hidden"} {
		if err := os.Mkdir(filepath.Join(a.cfg.DownloadDir, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if r := ask(`{"type":"ping"}`); strings.Join(r.Folders, "|") != "Serien" {
		t.Errorf("folders: %q", r.Folders)
	}
	for _, n := range []string{"../data", ".hidden", "Serien/..", "/etc", "None"} {
		if r := ask(`{"type":"add","url":"https://example.org/f","folder":"` + n + `"}`); r.OK || r.Code != "no-folder" {
			t.Errorf("folder %s: %+v", n, r)
		}
	}
	if r := ask(`{"type":"add","url":"https://example.org/f","folder":"Serien"}`); !r.OK {
		t.Errorf("into a folder: %+v", r)
	} else if l := a.queue.List(); l[len(l)-1].Options.OutputDir != filepath.Join(a.cfg.DownloadDir, "Serien") && l[0].Options.OutputDir != filepath.Join(a.cfg.DownloadDir, "Serien") {
		t.Errorf("job not in the folder: %+v", l)
	}
	// Without yt-dlp the check says so (check_test.go tries the check itself).
	if r := ask(`{"type":"check","url":"https://example.org/x"}`); !r.OK || r.Check == nil || r.Check.Why != "tools" {
		t.Errorf("check: %+v", r)
	}
}
