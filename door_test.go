// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// The two doors to the page: who gets in, and what each of them may do.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func pageApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(homeEnv, dir)
	a := NewApp(appPaths{ConfigFile: filepath.Join(dir, "x.ini"), LogFile: filepath.Join(dir, "x.log"), DataDir: filepath.Join(dir, "data")}, slog.New(slog.DiscardHandler))
	a.ctx = context.Background()
	a.cfg.DownloadDir = filepath.Join(dir, "films")
	if err := os.MkdirAll(a.cfg.DownloadDir, 0o755); err != nil {
		t.Fatal(err)
	}
	a.speed = newSpeedControl(100, 0, a.logger)
	a.phones = newPhoneWay(a.paths.DataDir, a.speed.OnlyIPv4)
	a.queue.Hold()
	close(a.ready)
	return a
}

// Every method the page calls is there, and every method of App that is
// there for the page is named: a typo would only show on a click.
func TestPageMethodsExist(t *testing.T) {
	for name, far := range pageMethods {
		if _, ok := reflect.TypeFor[*App]().MethodByName(name); !ok {
			t.Errorf("App has no method %s", name)
		}
		if _, ok := reflect.TypeFor[remotePage]().MethodByName(name); far && !ok {
			t.Errorf("remotePage has no method %s", name)
		}
	}
	for i := range reflect.TypeFor[*App]().NumMethod() {
		name := reflect.TypeFor[*App]().Method(i).Name
		if _, ok := pageMethods[name]; !ok && name != "Version" {
			t.Errorf("App.%s is not in pageMethods", name)
		}
	}
	js, err := os.ReadDir("frontend/dist")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range js {
		if filepath.Ext(f.Name()) != ".js" {
			continue
		}
		text, err := os.ReadFile(filepath.Join("frontend/dist", f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, part := range strings.Split(string(text), "backend().")[1:] {
			name := part[:strings.IndexFunc(part, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') })]
			if _, ok := pageMethods[name]; !ok {
				t.Errorf("%s calls %s, which is not in pageMethods", f.Name(), name)
			}
		}
	}
}

type visit struct {
	method, path, host, origin, cookie, body string
	header                                   map[string]string
}

func (v visit) to(h http.Handler) *httptest.ResponseRecorder {
	r := httptest.NewRequest(v.method, v.path, strings.NewReader(v.body))
	r.Host, r.RemoteAddr = v.host, "127.0.0.1:5555"
	if v.body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if v.origin != "" {
		r.Header.Set("Origin", v.origin)
	}
	if v.cookie != "" {
		r.Header.Set("Cookie", v.cookie)
	}
	for k, x := range v.header {
		r.Header.Set(k, x)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// cookieOf is the cookie an answer brought; a device that signed in gets one
// more, by which it is known later (knownOf).
func cookieOf(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	c := slices.DeleteFunc(w.Result().Cookies(), func(c *http.Cookie) bool { return c.Name == knownCookie })
	if len(c) != 1 || !c[0].HttpOnly {
		t.Fatalf("cookies: %v", c)
	}
	return c[0].Name + "=" + c[0].Value
}

func knownOf(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	for _, c := range w.Result().Cookies() {
		if c.Name == knownCookie && c.HttpOnly && c.Secure {
			return c.Name + "=" + c.Value
		}
	}
	t.Fatalf("no cookie of a known device: %v", w.Result().Cookies())
	return ""
}

func TestLocalDoor(t *testing.T) {
	a := pageApp(t)
	file := filepath.Join(t.TempDir(), "page.key")
	g, err := loadGuard(file, 4711)
	if err != nil {
		t.Fatal(err)
	}
	h, host, origin := a.localHandler(g), "127.0.0.1:4711", "http://127.0.0.1:4711"
	open, err := g.PageURL()
	if err != nil {
		t.Fatal(err)
	}
	ticket := strings.TrimPrefix(open, origin)
	first := visit{method: "GET", path: ticket, host: host}.to(h)
	cookie := cookieOf(t, first)
	if first.Code != http.StatusSeeOther || first.Header().Get("Location") != "/" {
		t.Fatalf("ticket: %d %s", first.Code, first.Header().Get("Location"))
	}
	if again := (visit{method: "GET", path: ticket, host: host}).to(h); len(again.Result().Cookies()) != 0 {
		t.Error("the ticket opened twice")
	}
	call := visit{method: "POST", path: "/api/call/Jobs", host: host, origin: origin, cookie: cookie, body: "[]"}
	for _, c := range []struct {
		what string
		v    func(v visit) visit
		want int
	}{
		{"the page itself", func(v visit) visit { return v }, 200},
		{"without the key", func(v visit) visit { v.cookie = ""; return v }, 401},
		{"with a wrong key", func(v visit) visit { v.cookie = "vc_4711=" + strings.Repeat("0", 64); return v }, 401},
		{"another web page", func(v visit) visit { v.origin = "https://evil.example"; return v }, 403},
		{"another port of this computer", func(v visit) visit { v.origin = "http://127.0.0.1:1"; return v }, 403},
		{"no origin at all", func(v visit) visit { v.origin = ""; return v }, 403},
		{"DNS rebinding", func(v visit) visit { v.host = "evil.example:4711"; return v }, 403},
		{"a form instead of JSON", func(v visit) visit { v.header = map[string]string{"Content-Type": "text/plain"}; return v }, 415},
		{"a method nobody named", func(v visit) visit { v.path = "/api/call/Version"; return v }, 400},
		{"too few arguments", func(v visit) visit { v.path = "/api/call/Cancel"; return v }, 400},
		{"an error with a text", func(v visit) visit { v.path, v.body = "/api/call/Cancel", `["nope"]`; return v }, 422},
	} {
		if w := c.v(call).to(h); w.Code != c.want {
			t.Errorf("%s: %d, want %d: %s", c.what, w.Code, c.want, w.Body)
		}
	}
	page := visit{method: "GET", path: "/", host: host, cookie: cookie}.to(h)
	if page.Code != 200 || !strings.Contains(page.Body.String(), "bridge.js") || page.Header().Get("Content-Security-Policy") == "" {
		t.Errorf("page: %d", page.Code)
	}
	if w := (visit{method: "GET", path: "/", host: host}).to(h); w.Code != 403 || strings.Contains(w.Body.String(), "bridge.js") {
		t.Errorf("a browser the program did not open: %d", w.Code)
	}
	// The key stays over a start: a bookmark goes on.
	if g2, err := loadGuard(file, 4711); err != nil || g2.key != g.key {
		t.Errorf("the key changed: %v", err)
	}
}

func farTest(t *testing.T) (*App, *farDoor, visit) {
	t.Helper()
	a := pageApp(t)
	if err := os.MkdirAll(a.paths.DataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := setPassword(a.paths.DataDir, "ein gutes Wort", false); err != nil {
		t.Fatal(err)
	}
	d := &farDoor{a: a, hosts: []string{"videos.example.org"}, in: newSignIn(a.paths.DataDir)}
	return a, d, visit{method: "POST", path: "/api/signin", host: "videos.example.org", origin: "https://videos.example.org",
		body: `{"password":"ein gutes Wort"}`, header: map[string]string{"X-Forwarded-Proto": "https", "X-Forwarded-For": "203.0.113.9"}}
}

func TestFarDoor(t *testing.T) {
	a, d, in := farTest(t)
	h := d.handler()
	page := in
	page.method, page.path, page.body, page.origin = "GET", "/", "", ""
	if w := page.to(h); w.Code != 401 || !strings.Contains(w.Body.String(), "signin.js") {
		t.Fatalf("the page without a sign-in: %d", w.Code)
	}
	for _, p := range []string{"/app.js", "/api/events"} {
		page.path = p
		if w := page.to(h); w.Code != 401 {
			t.Errorf("%s without a sign-in: %d", p, w.Code)
		}
	}
	call := in
	call.path, call.body = "/api/call/Jobs", "[]"
	if w := call.to(h); w.Code != 401 {
		t.Errorf("a call without a sign-in: %d", w.Code)
	}
	for what, change := range map[string]func(v *visit){
		"without HTTPS":      func(v *visit) { v.header = nil },
		"an unknown name":    func(v *visit) { v.host = "203.0.113.1" },
		"another web page":   func(v *visit) { v.origin = "https://evil.example" },
		"over HTTP outside":  func(v *visit) { v.origin = "http://videos.example.org" },
		"no origin (a form)": func(v *visit) { v.origin = "" },
	} {
		v := in
		change(&v)
		if w := v.to(h); w.Code != 403 {
			t.Errorf("%s: %d", what, w.Code)
		}
	}
	w := in.to(h)
	if w.Code != 200 {
		t.Fatalf("sign in: %d %s", w.Code, w.Body)
	}
	if c := w.Result().Cookies()[0]; !c.Secure || c.SameSite != http.SameSiteLaxMode {
		t.Errorf("cookie: %v", c)
	}
	call.cookie = cookieOf(t, w)
	kept, err := os.ReadFile(signInPath(a.paths.DataDir))
	if err != nil || strings.Contains(string(kept), strings.TrimPrefix(call.cookie, sessionCookie+"=")) || strings.Contains(string(kept), "gutes") {
		t.Errorf("the file holds the cookie or the password: %v", err)
	}
	for name, body := range map[string]string{"Jobs": "[]", "Space": "[]", "Logins": "[]"} {
		call.path, call.body = "/api/call/"+name, body
		if w := call.to(h); w.Code != 200 {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	// What only somebody at the computer may do.
	for name, far := range pageMethods {
		if far {
			continue
		}
		call.path, call.body = "/api/call/"+name, "[]"
		if w := call.to(h); w.Code != 400 {
			t.Errorf("%s from afar: %d", name, w.Code)
		}
	}
	// A new password ends every session, at once.
	if err := setPassword(a.paths.DataDir, "ein anderes Wort", false); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(signInPath(a.paths.DataDir), time.Now(), time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	call.path = "/api/call/Jobs"
	if w := call.to(h); w.Code != 401 {
		t.Errorf("the old session after a new password: %d", w.Code)
	}
}

// The password changes on the page: with the old one only, this device stays
// signed in, every other one is out, and guessing is slowed down here too.
func TestNewPasswordOnThePage(t *testing.T) {
	_, d, in := farTest(t)
	h := d.handler()
	other, mine := cookieOf(t, in.to(h)), cookieOf(t, in.to(h))
	change := in
	change.path, change.body = "/api/password", `{"old":"ein gutes Wort","new":"ein ganz neues Wort"}`
	if w := change.to(h); w.Code != 401 {
		t.Errorf("without a sign-in: %d", w.Code)
	}
	change.cookie = mine
	foreign := change
	foreign.origin = "chrome-extension://abcdefghijklmnopabcdefghijklmnop"
	if w := foreign.to(h); w.Code != 403 {
		t.Errorf("from an extension: %d", w.Code)
	}
	try := func(body string, code int, says string) {
		t.Helper()
		v := change
		v.body = body
		if w := v.to(h); w.Code != code || !strings.Contains(w.Body.String(), says) {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	try(`{"old":"ein anderes Wort","new":"ein ganz neues Wort"}`, 403, `"wrong"`)
	try(`{"old":"ein gutes Wort","new":"kurz"}`, 400, `"bad"`)
	call := in
	call.path, call.body, call.cookie = "/api/call/Jobs", "[]", other
	if w := call.to(h); w.Code != 200 {
		t.Fatalf("a refused change signed a device out: %d", w.Code)
	}
	w := change.to(h)
	if w.Code != 200 {
		t.Fatalf("change: %d %s", w.Code, w.Body)
	}
	for cookie, code := range map[string]int{other: 401, mine: 401, cookieOf(t, w): 200} {
		call.cookie = cookie
		if got := call.to(h); got.Code != code {
			t.Errorf("a session after the change: %d, want %d", got.Code, code)
		}
	}
	if got := in.to(h); got.Code != 401 {
		t.Errorf("the old password: %d", got.Code)
	}
	in.body = `{"password":"ein ganz neues Wort"}`
	if got := in.to(h); got.Code != 200 {
		t.Errorf("the new password: %d", got.Code)
	}
	change.cookie = cookieOf(t, w)
	for range 6 {
		change.to(h) // the old password is a wrong one now
	}
	try(`{"old":"ein ganz neues Wort","new":"noch ein neues Wort"}`, 429, `"wait"`)
}

func TestSignOutAndIdle(t *testing.T) {
	_, d, in := farTest(t)
	h := d.handler()
	now := time.Now()
	d.in.now = func() time.Time { return now }
	call := in
	call.path, call.body = "/api/call/Jobs", "[]"
	call.cookie = cookieOf(t, in.to(h))
	now = now.Add(29 * 24 * time.Hour)
	if w := call.to(h); w.Code != 200 {
		t.Fatalf("after 29 days: %d", w.Code)
	}
	now = now.Add(29 * 24 * time.Hour) // counted from the last use
	if w := call.to(h); w.Code != 200 {
		t.Fatalf("29 days after the last use: %d", w.Code)
	}
	now = now.Add(31 * 24 * time.Hour)
	if w := call.to(h); w.Code != 401 {
		t.Fatalf("31 days without use: %d", w.Code)
	}
	call.cookie = cookieOf(t, in.to(h))
	out := call
	out.path, out.body = "/api/signout", "{}"
	out.to(h)
	if w := call.to(h); w.Code != 401 {
		t.Fatalf("after signing out: %d", w.Code)
	}
}

// What the user asked for: whoever has the right password gets in, however
// many wrong ones came before, and nobody else can keep them out.
func TestRightPasswordAlwaysGetsIn(t *testing.T) {
	a, d, in := farTest(t)
	var log bytes.Buffer
	a.logger = slog.New(slog.NewTextHandler(&log, nil))
	now := time.Now()
	d.in.now = func() time.Time { return now }
	h := d.handler()
	from := func(ip, cookie, body string) visit {
		v := in
		v.cookie, v.body = cookie, body
		v.header = map[string]string{"X-Forwarded-Proto": "https", "X-Forwarded-For": "203.0.113.77, " + ip} // the first is made up by the visitor
		return v
	}
	const wrong, right, home = `{"password":"geraten geraten"}`, `{"password":"ein gutes Wort"}`, "203.0.113.9"
	// send waits as the page does, and says how long.
	send := func(v visit, code int) (w *httptest.ResponseRecorder, waited time.Duration) {
		t.Helper()
		for {
			if w = v.to(h); w.Code != 429 {
				break
			}
			var a struct{ Seconds int }
			if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil || a.Seconds < 1 {
				t.Fatalf("%v %s", err, w.Body)
			}
			waited += time.Duration(a.Seconds) * time.Second
			now = now.Add(time.Duration(a.Seconds) * time.Second)
		}
		if w.Code != code {
			t.Fatalf("%d %s, want %d", w.Code, w.Body, code)
		}
		return w, waited
	}

	w, _ := send(from(home, "", right), 200)
	known := knownOf(t, w)

	// A hundred wrong ones from the same connection: then the right one is in.
	for i := range 100 {
		if _, waited := send(from(home, "", wrong), 401); i < 4 && waited > 0 || waited > 31*time.Second {
			t.Fatalf("try %d waited %s", i+1, waited)
		}
	}
	if _, waited := send(from(home, known, right), 200); waited > 0 {
		t.Errorf("a known device waited %s for others at its connection", waited)
	}
	if _, waited := send(from("198.51.100.7", "", right), 200); waited > 0 {
		t.Errorf("another connection waited %s", waited)
	}
	if _, waited := send(from(home, "", right), 200); waited > 31*time.Second {
		t.Errorf("the right password waited %s", waited)
	}
	if _, waited := send(from(home, "", right), 200); waited > 0 {
		t.Errorf("and once more %s", waited)
	}

	// An attack from many addresses keeps nobody out. (The hundred above count
	// for it, so each of these takes a second.)
	for i := range 4 {
		send(from(fmt.Sprintf("10.1.0.%d", i), "", wrong), 401)
	}
	for what, v := range map[string]visit{"new": from("198.51.100.8", "", right), "known": from("198.51.100.9", known, right)} {
		if _, waited := send(v, 200); waited > 0 {
			t.Errorf("a %s device waited %s during the attack", what, waited)
		}
	}

	// The rule for fail2ban of before beta 26 finds nothing here any more, in
	// case the setup of the server is still the old one.
	if text := log.String(); strings.Contains(text, "sign-in refused client=") || !strings.Contains(text, "wrong password at the sign-in") || !strings.Contains(text, "client="+home) {
		t.Errorf("log: %.500s", text)
	}
	// A new password: the cookie of before is one of a stranger, and still in.
	if err := setPassword(a.paths.DataDir, "ein anderes Wort", false); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(signInPath(a.paths.DataDir), now, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Cookie", known)
	if d.in.line(r, home).known {
		t.Error("known by the old password")
	}
	send(from(home, known, `{"password":"ein anderes Wort"}`), 200)
}

// A device that signed in before there was the cookie gets it with the page,
// once.
func TestSignedInDeviceBecomesKnown(t *testing.T) {
	_, d, in := farTest(t)
	h := d.handler()
	page := in
	page.method, page.path, page.body, page.origin = "GET", "/", "", ""
	if w := page.to(h); len(w.Result().Cookies()) != 0 {
		t.Errorf("a stranger gets %v", w.Result().Cookies())
	}
	page.cookie = cookieOf(t, in.to(h))
	known := knownOf(t, page.to(h))
	page.cookie += "; " + known
	if w := page.to(h); len(w.Result().Cookies()) != 0 {
		t.Errorf("again: %v", w.Result().Cookies())
	}
	page.cookie = known
	if w := page.to(h); w.Code != 401 {
		t.Errorf("the cookie opens the page: %d", w.Code)
	}
	if raw, err := os.ReadFile(d.in.path); err != nil || !strings.Contains(string(raw), `"known":"sealed:`) {
		t.Errorf("the key: %v %s", err, raw)
	}
}

func TestPasswordRules(t *testing.T) {
	dir := t.TempDir()
	for _, bad := range []string{"", "kurz", "mit\nZeilenende", strings.Repeat("x", 201)} {
		if setPassword(dir, bad, false) == nil {
			t.Errorf("%q was taken", bad)
		}
	}
	if err := setPassword(dir, "zehnZeichn", false); err != nil {
		t.Error(err)
	}
	in := newSignIn(t.TempDir())
	if err := in.check("", "zehnZeichn"); err == nil {
		t.Error("a password without a file")
	}
}

// From afar only the folder of the downloads is reached, also not through a
// link that leads out.
func TestRemoteStaysInItsFolder(t *testing.T) {
	a := pageApp(t)
	p := remotePage{a}
	root := a.cfg.DownloadDir
	outside := t.TempDir()
	for _, d := range []string{filepath.Join(root, "Serien"), filepath.Join(outside, "secret")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	linked := os.Symlink(outside, filepath.Join(root, "out")) == nil // Windows allows it only sometimes
	v, err := p.Browse(outside, true)
	if err != nil || v.Path != root || v.Parent != "" || len(v.Folders) != 1 || v.Folders[0].Name != "Serien" || len(v.Places) != 1 {
		t.Errorf("Browse: %+v %v", v, err)
	}
	bad := []string{outside, filepath.Join(root, "..", "x"), root + "-other", "relative", filepath.Dir(root)}
	if linked {
		bad = append(bad, filepath.Join(root, "out"), filepath.Join(root, "out", "secret"), filepath.Join(root, "out", "new"))
	}
	for _, dir := range bad {
		if within(root, dir) {
			t.Errorf("%s counts as inside", dir)
		}
		if _, err := p.Add("https://example.org/a", DownloadOptions{OutputDir: dir, Template: "%(title)s.%(ext)s"}, ""); err == nil {
			t.Errorf("a download into %s", dir)
		}
		if _, err := p.MakeFolder(dir, "x"); err == nil {
			t.Errorf("a folder in %s", dir)
		}
		if _, err := p.RepairAdd([]string{filepath.Join(dir, "a.mp4")}); err == nil {
			t.Errorf("repairing in %s", dir)
		}
	}
	if v, err := p.MakeFolder(root, "Neu"); err != nil || v.Path != filepath.Join(root, "Neu") || v.Parent != root {
		t.Errorf("MakeFolder: %+v %v", v, err)
	}
	for _, name := range []string{"..", "a/b", "", ".hidden"} {
		if _, err := p.MakeFolder(root, name); err == nil {
			t.Errorf("a folder named %q", name)
		}
	}
	if err := p.SaveSettings(Settings{Defaults: a.cfg.Defaults, DownloadDir: outside, Parallel: 2, Language: "de"}); err == nil {
		t.Error("the folder for downloads moved from afar")
	}
	st := p.Initial()
	if !st.Remote || st.LogFile != "" || st.ConfigFile != "" || len(st.Choices.AfterAll) != 1 {
		t.Errorf("Initial: %+v", st)
	}
	if _, err := p.SetAfterAll("shutdown"); err == nil {
		t.Error("switched off from afar")
	}
}

func TestFileLinks(t *testing.T) {
	a := pageApp(t)
	film := filepath.Join(a.cfg.DownloadDir, "Übung 1.mp4")
	page := filepath.Join(a.cfg.DownloadDir, "x.html")
	for _, f := range []string{film, page} {
		if err := os.WriteFile(f, []byte("0123456789"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	a.links.now = func() time.Time { return now }
	mux := http.NewServeMux()
	mux.HandleFunc("GET /file/{token}/{name}", a.links.serve)
	link, err := a.links.add(film)
	if err != nil {
		t.Fatal(err)
	}
	w := visit{method: "GET", path: link}.to(mux)
	if w.Code != 200 || w.Body.String() != "0123456789" || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") ||
		!strings.Contains(w.Header().Get("Content-Disposition"), "%C3%9Cbung") {
		t.Errorf("download: %d %v", w.Code, w.Header())
	}
	part := visit{method: "GET", path: link + "?play", header: map[string]string{"Range": "bytes=4-", "If-Range": w.Header().Get("ETag")}}.to(mux)
	if part.Code != 206 || part.Body.String() != "456789" || !strings.HasPrefix(part.Header().Get("Content-Disposition"), "inline") {
		t.Errorf("the rest: %d %q", part.Code, part.Body)
	}
	other, err := a.links.add(page)
	if err != nil {
		t.Fatal(err)
	}
	if w := (visit{method: "GET", path: other + "?play"}).to(mux); w.Header().Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") {
		t.Errorf("a page of a site would be shown: %v", w.Header())
	}
	now = now.Add(linkIdle + time.Minute)
	if w := (visit{method: "GET", path: link}).to(mux); w.Code != 404 {
		t.Errorf("an old link: %d", w.Code)
	}
}

// Deleting takes only what the job itself made, and never while it runs.
func TestDeleteFiles(t *testing.T) {
	a := pageApp(t)
	film := filepath.Join(a.cfg.DownloadDir, "a.mp4")
	if err := os.WriteFile(film, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.queue.mu.Lock()
	a.queue.jobs = append(a.queue.jobs, &Job{ID: "d", Status: jobDone, Files: []string{film}}, &Job{ID: "r", Status: jobRunning, Files: []string{film}})
	a.queue.mu.Unlock()
	if a.DeleteFiles("r") == nil || a.DeleteFiles("nope") == nil || !fileExists(film) {
		t.Fatal("deleted what it must not")
	}
	if err := a.DeleteFiles("d"); err != nil || fileExists(film) || len(a.queue.List()) != 1 {
		t.Fatalf("not deleted: %v", err)
	}
}

// Events come in order with their numbers; a page that does not read is cut
// off instead of holding up the program.
func TestEvents(t *testing.T) {
	h := newHub()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h.serve(w, r, false, nil) }))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow() // ignore: the test ends
	read := func() event {
		_, raw, err := c.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var e event
		if err := json.Unmarshal(raw, &e); err != nil {
			t.Fatal(err)
		}
		return e
	}
	if e := read(); e.Name != "hello" || e.Data != version {
		t.Fatalf("first: %+v", e)
	}
	for !func() bool { h.mu.Lock(); defer h.mu.Unlock(); return len(h.pages) == 1 }() {
		time.Sleep(5 * time.Millisecond)
	}
	h.Emit("job", 1)
	h.Emit("job", 2)
	if a, b := read(), read(); a.Data != 1.0 || b.Data != 2.0 || b.Seq != a.Seq+1 || h.Seq() != b.Seq {
		t.Fatalf("%+v %+v", a, b)
	}
	if h.Seen() {
		t.Error("seen, though the page has not said so")
	}
	if err := c.Write(ctx, websocket.MessageText, []byte("visible")); err != nil {
		t.Fatal(err)
	}
	for !h.Seen() && ctx.Err() == nil {
		time.Sleep(5 * time.Millisecond)
	}
	slow := h.add(false)
	for range pageBacklog + 1 {
		h.Emit("x", nil)
	}
	select {
	case <-slow.gone:
	default:
		t.Error("a page that does not read is not cut off")
	}
	_, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"https://evil.example"}}})
	if err == nil || resp == nil || resp.StatusCode != 403 {
		t.Errorf("another web page listens: %v", err)
	}
}

// A second start hands its links over and gets the page.
func TestSecondStart(t *testing.T) {
	a := pageApp(t)
	a.openURL = func() (string, error) { return "http://127.0.0.1:1/?t=x", nil }
	srv := httptest.NewServer(a.serveStart("secret", http.NotFoundHandler()))
	defer srv.Close()
	if err := os.MkdirAll(a.paths.DataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	release, err := takeOver(a.paths.DataDir, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	port := srv.Listener.Addr().(interface{ String() string }).String()
	var in instance
	if err := json.Unmarshal([]byte(`{"key":"secret","port":`+port[strings.LastIndex(port, ":")+1:]+`}`), &in); err != nil {
		t.Fatal(err)
	}
	if err := saveInstance(a.paths.DataDir, in); err != nil {
		t.Fatal(err)
	}
	opened := ""
	if _, err := takeOver(a.paths.DataDir, nil, func(u, _ string) error { opened = u; return nil }); err != errAlreadyRuns || opened == "" {
		t.Errorf("a plain second start: %v, opened %q", err, opened)
	}
	if _, err := takeOver(a.paths.DataDir, []string{"--add", "https://example.org/v"}, func(string, string) error { t.Error("a page opened"); return nil }); err != errAlreadyRuns {
		t.Errorf("a link: %v", err)
	}
	if l := a.queue.List(); len(l) != 1 || l[0].URL != "https://example.org/v" {
		t.Errorf("jobs: %+v", l)
	}
	if resp, err := http.Post(srv.URL+"/start", "application/json", strings.NewReader("[]")); err != nil || resp.StatusCode != 403 {
		t.Errorf("without the key: %v", err)
	}
	release()
	if release, err = takeOver(a.paths.DataDir, nil, nil); err != nil {
		t.Fatalf("after the end: %v", err)
	}
	release()
}

func TestWatchdog(t *testing.T) {
	defer func(e, w time.Duration) { watchEvery, watchWait = e, w }(watchEvery, watchWait)
	watchEvery, watchWait = 20*time.Millisecond, 50*time.Millisecond
	hang := make(chan struct{})
	defer close(hang)
	good := httptest.NewServer(http.NotFoundHandler())
	defer good.Close()
	bad := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-hang }))
	bad.Start()
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	over := make(chan struct{})
	go watchdog(ctx, []string{good.Listener.Addr().String(), bad.Listener.Addr().String()}, dir, slog.New(slog.DiscardHandler), func() { close(over) })
	select {
	case <-over:
	case <-time.After(10 * time.Second):
		t.Fatal("it does not notice")
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "hang-report.txt")); err != nil || !strings.Contains(string(raw), "goroutine") {
		t.Errorf("report: %v", err)
	}
	fine, stop := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer stop()
	watchdog(fine, []string{good.Listener.Addr().String()}, dir, slog.New(slog.DiscardHandler), func() { t.Error("ended a program that answers") })
}

func TestAssetsHaveTheirKinds(t *testing.T) {
	for name, kind := range map[string]string{"/": "text/html", "/app.js": "text/javascript", "/style.css": "text/css", "/manifest.webmanifest": "application/manifest+json", "/icon-192.png": "image/png"} {
		w := httptest.NewRecorder()
		serveAsset(w, httptest.NewRequest("GET", name, nil))
		if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), kind) {
			t.Errorf("%s: %d %s", name, w.Code, w.Header().Get("Content-Type"))
		}
	}
	for _, name := range []string{"/../main.go", "/nothing.js", "/%2e%2e/config.go"} {
		w := httptest.NewRecorder()
		serveAsset(w, httptest.NewRequest("GET", name, nil))
		if b, _ := io.ReadAll(w.Body); w.Code != 404 { // ignore: from memory
			t.Errorf("%s: %d %.40s", name, w.Code, b)
		}
	}
}

// The folder chosen on the page counts for every way a link comes in, from
// afar too, and after the next start. Up to beta 18 only links added on that
// page went there, everything the browser sent to the usual folder.
func TestChosenFolderCountsForEveryWay(t *testing.T) {
	a := pageApp(t)
	a.cfg.ServerFolder = a.cfg.DownloadDir
	chosen := filepath.Join(a.cfg.DownloadDir, "Serien")
	s := a.Initial().Settings
	s.DownloadDir = chosen
	if err := (remotePage{a}).SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, err := a.take(intakeRequest{URL: "https://example.org/a", Source: "extension"}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Send(SentPage{Page: "https://example.org/b"}, "best"); err != nil {
		t.Fatal(err)
	}
	jobs := a.Jobs()
	if len(jobs) != 2 {
		t.Fatalf("%d jobs", len(jobs))
	}
	for _, j := range jobs {
		if j.Options.OutputDir != chosen {
			t.Errorf("%s goes to %s", j.URL, j.Options.OutputDir)
		}
	}
	res, err := loadConfig(a.paths.ConfigFile)
	if err != nil || res.Config.DownloadDir != chosen {
		t.Errorf("after the next start: %q %v", res.Config.DownloadDir, err)
	}
}

// A list of links: each takes the options kept as the standard, what is no
// link is counted, and from afar the folder has to be inside as well.
func TestAddList(t *testing.T) {
	a := pageApp(t)
	a.cfg.Defaults.Quality, a.cfg.Defaults.Container = "720", "mkv"
	links := []string{"https://example.org/1.mp4", "ftp://example.org/2.mp4", "https://example.org/3.mp4"}
	for name, add := range map[string]func([]string) ListAdded{"here": a.AddList, "from afar": remotePage{a}.AddList} {
		r := add(links)
		if r.Added != 2 || r.Failed != 1 || r.Error == "" {
			t.Errorf("%s: %+v", name, r)
		}
	}
	jobs := a.queue.List()
	if len(jobs) != 4 || jobs[0].Options.Quality != "720" || jobs[3].Options.Container != "mkv" || jobs[0].Options.OutputDir != a.cfg.DownloadDir {
		t.Errorf("jobs: %+v", jobs)
	}
	a.cfg.ServerFolder = t.TempDir() // the folder of the downloads is outside now
	if r := (remotePage{a}).AddList(links[:1]); r.Added != 0 || r.Failed != 1 {
		t.Errorf("outside: %+v", r)
	}
}

// The page hears of tries to get in, from afar and at the server itself.
func TestTriesOnThePage(t *testing.T) {
	a, d, in := farTest(t)
	now := time.Now()
	d.in.now = func() time.Time { return now }
	a.signIn = d.in
	h := d.handler()
	ask := in
	ask.path, ask.body = "/api/tries", "{}"
	if w := ask.to(h); w.Code != 401 {
		t.Fatalf("without a sign-in: %d", w.Code)
	}
	wrong := in
	wrong.body = `{"password":"falsch falsch"}`
	wrong.header = map[string]string{"X-Forwarded-Proto": "https", "X-Forwarded-For": "198.51.100.4"}
	for range tallyShow {
		if w := wrong.to(h); w.Code != 401 {
			t.Fatalf("a wrong password: %d %s", w.Code, w.Body)
		}
		now = now.Add(gateMost)
	}
	ask.cookie = cookieOf(t, in.to(h))
	var got struct {
		Notice *TallyNotice `json:"notice"`
		Second bool         `json:"second"`
	}
	read := func(w *httptest.ResponseRecorder) {
		t.Helper()
		got.Notice = nil
		if err := json.Unmarshal(w.Body.Bytes(), &got); w.Code != 200 || err != nil {
			t.Fatalf("%d %s: %v", w.Code, w.Body, err)
		}
	}
	read(ask.to(h))
	if got.Notice == nil || got.Notice.Wrong != tallyShow || got.Notice.Places != 1 || got.Notice.Own || got.Second {
		t.Fatalf("the notice: %+v", got.Notice)
	}
	ask.body = fmt.Sprintf(`{"until":%d}`, got.Notice.Until)
	if read(ask.to(h)); got.Notice != nil {
		t.Errorf("closed, and still there: %+v", got.Notice)
	}
	if _, err := os.Stat(filepath.Join(a.paths.DataDir, "signin-tries.json")); err != nil {
		t.Errorf("not kept: %v", err)
	}
}
