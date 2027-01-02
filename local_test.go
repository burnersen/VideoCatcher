// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/netip"
	"strings"
	"testing"
)

// The plain address works in every browser of this user (the user's wish),
// over a real connection, with the tables of the system.
func TestPlainAddressInEveryBrowser(t *testing.T) {
	a := pageApp(t)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	g, err := loadGuard(t.TempDir()+"/page.key", ln.Addr().(*net.TCPAddr).Port)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: a.localHandler(g)}
	go srv.Serve(ln)  // ends with Close
	defer srv.Close() // ignore: the test ends
	get := func(c *http.Client, path, header string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, g.Address()+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if header != "" {
			req.Header.Set(header, "192.0.2.1")
		}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(body)
	}
	browser := func() *http.Client {
		jar, err := cookiejar.New(nil)
		if err != nil {
			t.Fatal(err)
		}
		return &http.Client{Jar: jar, Transport: &http.Transport{Proxy: nil}}
	}
	for range 2 { // two browsers that know nothing
		b := browser()
		if code, body := get(b, "", ""); code != 200 || !strings.Contains(body, "bridge.js") {
			t.Fatalf("the plain address: %d %s", code, body)
		}
		if code, _ := get(b, "api/events", ""); code == http.StatusUnauthorized {
			t.Error("the browser got no key")
		}
	}
	for _, h := range []string{"X-Forwarded-For", "Forwarded", "Via"} {
		if code, _ := get(browser(), "", h); code != http.StatusForbidden {
			t.Errorf("passed on by another program (%s): %d", h, code)
		}
	}
	g.mine = func(*http.Request) bool { return false }
	b := browser()
	if code, _ := get(b, "", ""); code != http.StatusForbidden {
		t.Errorf("another user: %d", code)
	}
	if code, _ := get(b, "api/events", ""); code != http.StatusUnauthorized {
		t.Errorf("another user has a key: %d", code)
	}
}

func TestSameUser(t *testing.T) {
	if sameUser(netip.MustParseAddrPort("127.0.0.1:1"), 2) {
		t.Error("a connection that does not exist is ours")
	}
}

func TestTidyBrowsers(t *testing.T) {
	got := tidyBrowsers([]Browser{{"b", "Vivaldi", "/v"}, {"a", "Firefox", "/f"}, {"c", "firefox", "/g"}, {"", "X", "/x"}, {"d", "Y", ""}})
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" {
		t.Errorf("%+v", got)
	}
	for in, want := range map[string]string{
		`"C:\Program Files\Mozilla Firefox\firefox.exe" -osint -url "%1"`: `C:\Program Files\Mozilla Firefox\firefox.exe`,
		`C:\Opera\opera.exe %1`: `C:\Opera\opera.exe`, `"broken`: "", `/usr/bin/x %u`: "/usr/bin/x",
	} {
		if exe := browserExe(in); exe != want {
			t.Errorf("%s: %q", in, exe)
		}
	}
}

// Without a browser a second start opens nothing, and the setting stays when
// another device saves the settings.
func TestNoBrowser(t *testing.T) {
	a := pageApp(t)
	s := a.Initial().Settings
	s.Browser = browserNone
	if err := a.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	s.Browser = "firefox"
	if err := (remotePage{a}).SaveSettings(s); err != nil || a.browser() != browserNone {
		t.Errorf("from afar: %v, %q", err, a.browser())
	}
	res, err := loadConfig(a.paths.ConfigFile)
	if err != nil || res.Config.Browser != browserNone {
		t.Errorf("kept: %v, %q", err, res.Config.Browser)
	}
	a.openURL = func() (string, error) { t.Error("a page opened"); return "", nil }
	a.showPage(true)
	a.showPage(false)
}
