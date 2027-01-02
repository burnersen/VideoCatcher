// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const keptText = "# Netscape HTTP Cookie File\n.site.example\tTRUE\t/\tTRUE\t0\tsid\tkept\n"

// The site turns every login away: each there is gets one run, in order, and
// the job says at the end which site wants one.
func TestEveryLoginIsTried(t *testing.T) {
	fakeFirefox(t)
	a := pageApp(t)
	if _, err := a.SaveLogins(keptText, ""); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(a.paths.DataDir, "cookies", "c-own.txt")
	if err := os.WriteFile(own, []byte("# Netscape HTTP Cookie File\n"), 0o600); err != nil {
		if err = os.MkdirAll(filepath.Dir(own), 0o700); err == nil {
			err = os.WriteFile(own, []byte("# Netscape HTTP Cookie File\n"), 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	j := &Job{ID: "x", URL: "https://cdn.example/v.m3u8", PageURL: "https://www.site.example/film", Options: testOptions(t)}
	j.Options.Cookies = "firefox"
	var got []string
	for {
		jp := jobPaths{Cookies: own}
		l, _ := j.openLogin(&jp, "", a.logins.fileFor, plainDirs{a.queue.cookieDir}, slog.New(slog.DiscardHandler))
		switch {
		case jp.Browser != "":
			got = append(got, "browser")
		case jp.Cookies == own:
			got = append(got, "own")
		default:
			raw, err := os.ReadFile(jp.Cookies)
			if err != nil || !strings.Contains(string(raw), "kept") {
				t.Fatalf("%v %s", err, raw)
			}
			got = append(got, "kept")
		}
		l.close()
		if left, err := os.ReadDir(a.queue.cookieDir); err != nil || len(left) != 1 {
			t.Fatalf("left behind: %v %v", left, err)
		}
		r := runResult{errLines: []string{"ERROR: [x] login required"}, logins: l.ways}
		if _, ok := nextWay(j, &r); !ok {
			break
		}
	}
	if !slices.Equal(got, []string{"own", "browser", "kept"}) {
		t.Errorf("tried %v", got)
	}
}

func TestLoginMissing(t *testing.T) {
	needs := explainYtDlp([]string{"ERROR: [x] login required"}, nil)
	for err, want := range map[error]bool{needs: true, withBrowserLogin(needs, "firefox"): true, explainYtDlp([]string{"HTTP Error 404"}, nil): false, errors.New("x"): false} {
		if loginMissing(err) != want {
			t.Errorf("%v: not %v", err, want)
		}
	}
	for link, want := range map[string]string{"https://youtu.be/x": "youtube.com", "https://m.youtube.com/x": "youtube.com", "https://www.zdf.de/x": "zdf.de", "": ""} {
		if got := loginSite(link); got != want {
			t.Errorf("%s: %s", link, got)
		}
	}
}

// Kept only when the message says so, with the name of its browser.
func TestExtensionKeepsLogin(t *testing.T) {
	a := pageApp(t)
	a.intake.keep = a.logins.save
	send := func(keep bool) {
		req := nativeMessage{Cookies: keptText, KeepLogin: keep, Headers: map[string]string{"User-Agent": "Mozilla/5.0 (X11) Test"}}.asRequest("https://site.example/v")
		a.intake.unpack(&req)
		if req.CookieFile == "" {
			t.Fatal("the download has no login")
		}
	}
	send(false)
	if list, err := a.Logins(); err != nil || len(list) != 0 {
		t.Fatalf("kept without being asked: %v %v", list, err)
	}
	send(true)
	file, agent, err := a.logins.fileFor("https://cdn.example/x", "https://site.example/v")
	if err != nil || file == "" || agent != "Mozilla/5.0 (X11) Test" {
		t.Errorf("%q %q %v", file, agent, err)
	}
}

func TestLogHasNoTokens(t *testing.T) {
	if got := forLog([]string{"ERROR: https://a.example/v.m3u8?token=geheim refused\nmore"}); strings.Contains(got, "geheim") || !strings.Contains(got, "a.example/v.m3u8?...") {
		t.Error(got)
	}
}
