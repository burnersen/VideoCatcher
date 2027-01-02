// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// What a phone and a cookies.txt bring: input from outside.

import (
	"os"
	"strings"
	"testing"
)

const sampleCookies = "# Netscape HTTP Cookie File\r\n# User-Agent: Mozilla/5.0 (iPhone)\r\n" +
	".example.org\tTRUE\t/\tTRUE\t4102444800\tsession\tgeheim\r\n" +
	"#HttpOnly_www.example.org\tFALSE\t/\tTRUE\t0\tid\t7\r\n" +
	".login.example.net\tTRUE\t/\tFALSE\t100\told\tx\r\n" +
	"no cookie at all\r\n"

func TestLogins(t *testing.T) {
	a := pageApp(t)
	saved, err := a.SaveLogins(sampleCookies, "")
	list := saved.Logins
	if err != nil || len(list) != 2 || list[1].Site != "example.org" || list[1].Cookies != 2 || list[1].Expired || !list[0].Expired {
		t.Fatalf("%+v %v", list, err)
	}
	file, agent, err := a.logins.fileFor("https://video.example.org/watch?v=1")
	if err != nil || file == "" || agent != "Mozilla/5.0 (iPhone)" {
		t.Fatalf("%q %q %v", file, agent, err)
	}
	raw, err := os.ReadFile(file)
	if err != nil || !strings.HasPrefix(string(raw), "# Netscape") || !strings.Contains(string(raw), "geheim") || !strings.Contains(string(raw), "login.example.net") {
		t.Errorf("file: %v\n%s", err, raw)
	}
	if file, _, err := a.logins.fileFor("https://other.example/"); file != "" || err != nil {
		t.Errorf("cookies for a site without a login: %q %v", file, err)
	}
	for _, bad := range []string{"", `[{"name":"a"}]`, strings.Repeat("x", maxCookiesText+1)} {
		if _, err := a.SaveLogins(bad, "example.org"); err == nil {
			t.Errorf("%.20q was taken", bad)
		}
	}
	if list, err = a.DeleteLogin("example.org"); err != nil || len(list) != 1 {
		t.Errorf("%+v %v", list, err)
	}
}

// Cookies that do not say their site: the page asks for it.
func TestLoginsNeedASite(t *testing.T) {
	a := pageApp(t)
	if saved, err := a.SaveLogins("sid=1; lang=de", ""); err != nil || !saved.NeedSite || saved.Logins != nil {
		t.Fatalf("%+v %v", saved, err)
	}
	saved, err := a.SaveLogins("sid=1; lang=de", "https://www.example.org/watch")
	if err != nil || len(saved.Logins) != 1 || saved.Logins[0].Site != "example.org" || saved.Logins[0].Cookies != 2 {
		t.Fatalf("%+v %v", saved, err)
	}
}

func TestSiteOf(t *testing.T) {
	for in, want := range map[string]string{".example.org": "example.org", "www.zdf.de": "zdf.de", "news.bbc.co.uk": "bbc.co.uk", "a.b.example.com": "example.com", "localhost": "localhost"} {
		if got := siteOf(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

func TestSentPage(t *testing.T) {
	page := "https://site.example/watch"
	s := SentPage{Page: page, Title: "  A film ", Links: []string{"https://cdn.example/a.m3u8", "javascript:alert(1)", "file:///etc/passwd", page, "https://cdn.example/a.mp4"},
		Frames: []string{"https://player.example/e/1"}, Agent: "Mozilla/5.0 (iPhone)", Language: "de-DE,de;q=0.9"}
	r, err := s.request()
	if err != nil || r.URL != "https://cdn.example/a.m3u8" || r.Referer != page || r.PageURL != page || r.FileName != "A film" || len(r.OtherLinks) != 2 ||
		r.OtherLinks[0].URL != "https://cdn.example/a.mp4" || r.OtherLinks[1].UserAgent != s.Agent {
		t.Errorf("%+v %v", r, err)
	}
	// A link found in a frame belongs to that frame; what is no address counts as the page.
	s.Refs = []string{"https://player.example/e/1", "", "", "", "javascript:1"}
	if r, err = s.request(); err != nil || r.Referer != "https://player.example/e/1" || r.PageURL != page || r.OtherLinks[0].Referer != page {
		t.Errorf("with frames: %+v %v", r, err)
	}
	s.Links, s.Refs = nil, nil
	if r, err = s.request(); err != nil || r.URL != page || r.FileName != "" || len(r.OtherLinks) != 1 {
		t.Errorf("without a link: %+v %v", r, err)
	}
	s.Agent, s.Language = "x\r\nCookie: a", "de\r\nX: y"
	if r, err = s.request(); err != nil || r.UserAgent != "" || r.Language != "" {
		t.Errorf("headers slipped through: %+v %v", r, err)
	}
	for _, bad := range []string{"", "file:///etc/passwd", "videocatcher://pair?v=x"} {
		if _, err := (SentPage{Page: bad}).request(); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
	a := pageApp(t)
	j, err := a.Send(SentPage{Page: page, Title: "A film", Links: []string{"https://cdn.example/a.m3u8"}}, "720")
	if err != nil || j.Source != "bookmark" || j.Options.Quality != "720" || j.Options.OutputDir != a.cfg.DownloadDir {
		t.Errorf("%+v %v", j, err)
	}
	if _, err := a.Send(SentPage{Page: page}, "; rm"); err == nil {
		t.Error("a quality nobody offers")
	}
}

// What an app copies as text comes through a clipboard: the tabs may be
// spaces then, and a tab at the end may be gone.
func TestPastedLogins(t *testing.T) {
	a := pageApp(t)
	pasted := "# Netscape HTTP Cookie File\n" +
		".example.org  true / TRUE 4102444800 session ge heim\n" +
		".example.org\tTRUE\t/\tfalse\t0\tempty\n" +
		"#HttpOnly_.example.org TRUE / TRUE 0 id 7\n" +
		"this is no cookie at all, only a line of text\n"
	saved, err := a.SaveLogins(pasted, "")
	list := saved.Logins
	if err != nil || len(list) != 1 || list[0].Cookies != 3 {
		t.Fatalf("%+v %v", list, err)
	}
	file, _, err := a.logins.fileFor("https://example.org/")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		".example.org\tTRUE\t/\tTRUE\t4102444800\tsession\tge heim\n",
		".example.org\tTRUE\t/\tFALSE\t0\tempty\t\n",
		"#HttpOnly_.example.org\tTRUE\t/\tTRUE\t0\tid\t7\n",
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("%q is missing in\n%s", want, raw)
		}
	}
}
