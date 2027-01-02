// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// testWAL is a log as SQLite writes it: every change is a list of pages, the
// last page of a change says how many pages the database has then.
type testWAL struct {
	b      []byte
	s0, s1 uint32
}

func (w *testWAL) sum(b []byte) {
	for i := 0; i < len(b); i += 8 {
		w.s0 += binary.LittleEndian.Uint32(b[i:]) + w.s1
		w.s1 += binary.LittleEndian.Uint32(b[i+4:]) + w.s0
	}
}

func newTestWAL(page int) *testWAL {
	w := &testWAL{}
	for _, v := range []uint32{0x377f0682, 3007000, uint32(page), 0, 11, 22} {
		w.b = binary.BigEndian.AppendUint32(w.b, v)
	}
	w.sum(w.b)
	w.b = binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(w.b, w.s0), w.s1)
	return w
}

func (w *testWAL) frame(number, size int, data []byte) {
	head := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, uint32(number)), uint32(size))
	w.sum(head)
	w.sum(data)
	for _, v := range []uint32{11, 22, w.s0, w.s1} {
		head = binary.BigEndian.AppendUint32(head, v)
	}
	w.b = append(append(w.b, head...), data...)
}

func TestWithWAL(t *testing.T) {
	const page = 512
	fill := func(c byte) []byte { return bytes.Repeat([]byte{c}, page) }
	first := append([]byte("SQLite format 3\x00"), fill('a')[16:]...)
	db := func() []byte { return append(bytes.Clone(first), fill('b')...) }
	look := func(b []byte) string {
		s := ""
		for i := page - 1; i < len(b); i += page {
			s += string(b[i])
		}
		return s
	}
	w := newTestWAL(page)
	w.frame(2, 0, fill('c'))
	w.frame(3, 3, fill('d'))
	whole := bytes.Clone(w.b)
	w.frame(2, 0, fill('x')) // a change that is not finished
	open := bytes.Clone(w.b)
	w.frame(3, 3, fill('y'))
	broken := bytes.Clone(w.b)
	broken[len(broken)-1] = 'z'
	for _, c := range []struct {
		name string
		wal  []byte
		want string
	}{
		{"no log", nil, "ab"}, {"an empty log", make([]byte, 32), "ab"}, {"a finished change", whole, "acd"},
		{"an unfinished one behind it", open, "acd"}, {"a damaged one behind it", broken, "acd"},
		{"cut off in the middle", w.b[:len(w.b)-7], "acd"}, {"two finished changes", w.b, "axy"},
	} {
		got, err := withWAL(db(), c.wal)
		if err != nil || look(got) != c.want || got[18] != 1 || got[19] != 1 {
			t.Errorf("%s: %q, want %q (%v)", c.name, look(got), c.want, err)
		}
	}
	if _, err := withWAL([]byte("<html>"), nil); err == nil {
		t.Error("something else is taken for a database")
	}
}

func mozLz4(size int, block string) []byte {
	return append(binary.LittleEndian.AppendUint32([]byte("mozLz40\x00"), uint32(size)), block...)
}

func TestUnpackMozLz4(t *testing.T) {
	// "ab", then 6 bytes from 2 back (into itself), then "!".
	if got, err := unpackMozLz4(mozLz4(9, "\x22ab\x02\x00\x10!")); err != nil || string(got) != "abababab!" {
		t.Errorf("%q %v", got, err)
	}
	long := strings.Repeat("k", 300)
	if got, err := unpackMozLz4(mozLz4(300, "\xf0\xff\x1e"+long)); err != nil || string(got) != long {
		t.Errorf("a long piece: %d bytes, %v", len(got), err)
	}
	for _, bad := range [][]byte{nil, []byte("{}"), mozLz4(9, "\x22ab\x03\x00\x10!"), mozLz4(9, "\x22ab\x00\x00"), mozLz4(9, "\x22ab\x02"),
		mozLz4(9, "\xf0"), mozLz4(9, "\x90ab"), mozLz4(8, "\x20ab"), mozLz4(3, "\x2fab\x02\x00\xff\xff\xff\x00"), mozLz4(1<<31, "\x10a")} {
		if got, err := unpackMozLz4(bad); err == nil {
			t.Errorf("%q was taken: %q", bad, got)
		}
	}
}

// fakeFirefox makes the folder of Firefox as Ubuntu's Snap has it.
func fakeFirefox(t *testing.T) (profile string) {
	home := t.TempDir()
	root := filepath.Join(home, "snap", "firefox", "common", ".mozilla", "firefox")
	if runtime.GOOS == "windows" {
		t.Setenv("APPDATA", home)
		t.Setenv("LOCALAPPDATA", home)
		root = filepath.Join(home, "Mozilla", "Firefox", "Profiles")
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	write := func(p, s string) {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	db := "SQLite format 3\x00" + strings.Repeat("\x02", 496)
	old, profile := filepath.Join(root, "old.default"), filepath.Join(root, "now.default-release")
	// The one in use has the older file, but a log that is newer.
	write(filepath.Join(old, "cookies.sqlite"), db)
	write(filepath.Join(profile, "cookies.sqlite"), db)
	write(filepath.Join(profile, "cookies.sqlite-wal"), "")
	for p, ago := range map[string]time.Duration{filepath.Join(old, "cookies.sqlite"): time.Hour, filepath.Join(profile, "cookies.sqlite"): 2 * time.Hour} {
		if at := time.Now().Add(-ago); os.Chtimes(p, at, at) != nil {
			t.Fatal("no times")
		}
	}
	state := `{"windows":[],"cookies":[{"host":".site.example","path":"/","name":"sid","value":"s1","secure":true,"originAttributes":{"userContextId":0}},` +
		`{"host":"site.example","path":"/","name":"box","value":"other container","originAttributes":{"userContextId":2}},` +
		`{"host":"site.example","path":"/","name":"bad","value":"a\tb"}]}`
	block := "\xf0" // one piece without copies
	n := len(state) - 15
	for ; n >= 255; n -= 255 {
		block += "\xff"
	}
	write(filepath.Join(profile, "sessionstore-backups", "recovery.jsonlz4"), string(mozLz4(len(state), block+string([]byte{byte(n)})+state)))
	return profile
}

func TestFirefoxLoginIsCopied(t *testing.T) {
	profile, dir := fakeFirefox(t), filepath.Join(t.TempDir(), "cookies")
	if got := newestFirefoxProfile(firefoxRoots()); got != profile {
		t.Fatalf("profile %q, want %q", got, profile)
	}
	l := openBrowserLogin("firefox", plainDirs{dir}, slog.New(slog.DiscardHandler))
	copied := strings.TrimPrefix(l.Spec, "firefox:")
	if filepath.Dir(copied) != dir || !fileExists(filepath.Join(copied, "cookies.sqlite")) {
		t.Fatalf("%+v", l)
	}
	raw, err := os.ReadFile(l.File)
	if err != nil {
		t.Fatal(err)
	}
	if want := cookiesHead + ".site.example\tTRUE\t/\tTRUE\t0\tsid\ts1\n"; string(raw) != want {
		t.Errorf("%q, want %q", raw, want)
	}
	l.close()
	if _, err := os.Stat(copied); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the copy is still there:", err)
	}
}

func TestFirefoxLoginOtherwise(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	profile := fakeFirefox(t)
	if l := openBrowserLogin("chrome", plainDirs{t.TempDir()}, log); l != (browserLogin{Spec: "chrome"}) {
		t.Errorf("chrome: %+v", l)
	}
	if err := os.WriteFile(filepath.Join(profile, "cookies.sqlite"), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if l := openBrowserLogin("firefox", plainDirs{dir}, log); l != (browserLogin{Spec: "firefox"}) {
		t.Errorf("a damaged file: %+v", l)
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) > 0 {
		t.Errorf("left behind: %v %v", left, err)
	}
}

// A download gets the copy for as long as yt-dlp runs, and one that brings a
// login of its own does not get it.
func TestDownloadUsesFirefoxLogin(t *testing.T) {
	fakeFirefox(t)
	data := t.TempDir()
	spec, there := "", false
	r := &fakeRunner{lines: func(args []string) []string {
		if i := slices.Index(args, "--cookies-from-browser"); i >= 0 {
			spec = args[i+1]
			there = fileExists(filepath.Join(strings.TrimPrefix(spec, "firefox:"), "cookies.sqlite")) && slices.Contains(args, "--cookies")
		}
		return nil
	}}
	q := newQueue(r, newToolSet(data), allTools, data, slog.New(slog.DiscardHandler))
	o := testOptions(t)
	o.Cookies = "firefox"
	q.wg.Add(1)
	q.run(t.Context(), "x", Job{ID: "x", URL: "https://site.example/v", Options: o})
	if !strings.HasPrefix(spec, "firefox:"+q.cookieDir) || !there {
		t.Errorf("yt-dlp got %q, copy there: %v", spec, there)
	}
	if left, err := os.ReadDir(q.cookieDir); err != nil || len(left) > 0 {
		t.Errorf("left behind: %v %v", left, err)
	}
	a := buildArgs(o, "https://site.example/v", newToolSet(data), allTools, jobPaths{Cookies: "own.txt"}, "", "")
	if slices.Contains(a, "--cookies-from-browser") {
		t.Error("a video with a login of its own gets Firefox's too")
	}
}

// A copy a crash left behind goes at the next start.
func TestLeftBrowserLoginGoes(t *testing.T) {
	data := t.TempDir()
	left := filepath.Join(data, "cookies", browserLoginStart+"1")
	if err := os.MkdirAll(left, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(left, "cookies.sqlite"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	newQueue(&fakeRunner{}, newToolSet(data), noTools, data, slog.New(slog.DiscardHandler)).load()
	if _, err := os.Stat(left); !errors.Is(err, fs.ErrNotExist) {
		t.Error("still there:", err)
	}
}

func TestSignInAgain(t *testing.T) {
	login := explainYtDlp([]string{"ERROR: This video is only available for registered users"}, nil)
	for browser, want := range map[string]string{"firefox": signInAgainMsg, "none": "The site only shows this video"} {
		if got := errorText(withBrowserLogin(login, browser)); !strings.HasPrefix(got, want) {
			t.Errorf("%s: %q", browser, got)
		}
	}
	other := explainYtDlp([]string{"ERROR: This video is DRM protected"}, nil)
	if got := withBrowserLogin(other, "firefox"); got != other {
		t.Errorf("another fault: %v", got)
	}
	none := explainYtDlp([]string{"ERROR: could not find firefox cookies database in '/home/x'"}, nil)
	if !strings.HasPrefix(errorText(none), noFirefoxMsg) {
		t.Errorf("%v", none)
	}
}

// The page knows some messages in German by their exact words.
func TestGermanErrors(t *testing.T) {
	js, err := os.ReadFile("frontend/dist/i18n.js")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := os.ReadFile("docs/troubleshooting.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{noFirefoxMsg, signInAgainMsg, "The site only shows this video to logged-in users"} {
		if !strings.Contains(string(js), `"`+m+`":`) || !strings.Contains(string(doc), "| "+m+" |") {
			t.Errorf("i18n.js or docs/troubleshooting.md lacks %q", m)
		}
	}
}
