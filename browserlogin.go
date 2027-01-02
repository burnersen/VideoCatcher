// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// The logins of the Firefox of this computer, when the user chose it at
// "Logins from browser". yt-dlp can read them itself, but only what is in
// cookies.sqlite: while Firefox runs (or after it was killed), what is new
// stands in cookies.sqlite-wal beside it, and a login without "stay signed
// in" is only in the notes Firefox keeps to restore its windows. So yt-dlp
// gets a copy of its own with all of it, for one run, in a folder only this
// user can read. Nothing of Firefox is changed. If the copy cannot be made,
// yt-dlp reads Firefox as before.

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	maxCookieDB       = 256 << 20 // Firefox's own limits keep it far below
	maxSessionStore   = 128 << 20 // unpacked; many hundred tabs
	browserLoginStart = "browser-"
)

// browserLogin is what yt-dlp is told about the logins of a browser.
type browserLogin struct {
	Spec string // for --cookies-from-browser
	File string // for --cookies: what only lives until the browser closes, or ""
	dir  string
}

// openBrowserLogin makes the logins of the chosen browser ready for one run
// of yt-dlp; the copy goes below one of dirs. close removes it.
func openBrowserLogin(choice string, dirs plainDirs, logger *slog.Logger) browserLogin {
	plain := browserLogin{Spec: choice}
	if choice != "firefox" {
		return plain
	}
	profile := newestFirefoxProfile(firefoxRoots())
	if profile == "" {
		return plain // yt-dlp says so, in its own words (ytdlp_errors.go)
	}
	var l browserLogin
	err := dirs.make(logger, func(dir string) (err error) {
		if l, err = copyFirefoxLogin(profile, dir); err != nil {
			l.close()
		}
		return err
	})
	if err != nil {
		logger.Warn("Firefox's logins not copied, yt-dlp reads them itself", "err", err)
		return plain
	}
	return l
}

func (l browserLogin) close() {
	if l.dir != "" {
		os.RemoveAll(l.dir) // ignore: a leftover is removed at the next start (queue.load)
	}
}

// firefoxRoots are the folders with Firefox's profiles, the same as yt-dlp's
// (_firefox_browser_dirs): the usual one, Snap (Ubuntu), Flatpak, the Store.
func firefoxRoots() []string {
	if runtime.GOOS == "windows" {
		return []string{
			filepath.Join(os.Getenv("APPDATA"), "Mozilla", "Firefox", "Profiles"),
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Packages", "Mozilla.Firefox_n80bbvh6b1yt2", "LocalCache", "Roaming", "Mozilla", "Firefox", "Profiles"),
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(home, ".config")
	}
	flatpak := filepath.Join(home, ".var", "app", "org.mozilla.firefox")
	return []string{
		filepath.Join(config, "mozilla", "firefox"),
		filepath.Join(home, ".mozilla", "firefox"),
		filepath.Join(flatpak, "config", "mozilla", "firefox"),
		filepath.Join(flatpak, ".mozilla", "firefox"),
		filepath.Join(home, "snap", "firefox", "common", ".mozilla", "firefox"),
	}
}

// newestFirefoxProfile is the profile whose cookies changed last, or "".
func newestFirefoxProfile(roots []string) string {
	best, bestTime := "", time.Time{}
	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue // not installed in this way
		}
		for _, e := range entries {
			db := filepath.Join(root, e.Name(), "cookies.sqlite")
			info, err := os.Stat(db)
			if err != nil {
				continue
			}
			changed := info.ModTime()
			if wal, err := os.Stat(db + "-wal"); err == nil && wal.ModTime().After(changed) {
				changed = wal.ModTime()
			}
			if best == "" || changed.After(bestTime) {
				best, bestTime = filepath.Dir(db), changed
			}
		}
	}
	return best
}

func copyFirefoxLogin(profile, dir string) (l browserLogin, err error) {
	db, err := readCookieDB(filepath.Join(profile, "cookies.sqlite"))
	if err != nil {
		return l, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return l, err
	}
	if l.dir, err = os.MkdirTemp(dir, browserLoginStart+"*"); err != nil { // 0700
		return l, err
	}
	if err := os.WriteFile(filepath.Join(l.dir, "cookies.sqlite"), db, 0o600); err != nil {
		return l, err
	}
	l.Spec = "firefox:" + l.dir
	// Without the session cookies the lasting ones still help.
	if lines, err := sessionCookies(profile); err == nil && lines != "" {
		file := filepath.Join(l.dir, "session.txt")
		if err := os.WriteFile(file, []byte(cookiesHead+lines), 0o600); err != nil {
			return l, err
		}
		l.File = file
	}
	return l, nil
}

// readCookieDB reads a SQLite file together with its write-ahead log. When
// Firefox moves the log into the file in that moment, it reads once more.
func readCookieDB(path string) ([]byte, error) {
	state := func() string {
		s := ""
		for _, p := range []string{path, path + "-wal"} {
			if info, err := os.Stat(p); err == nil {
				s += fmt.Sprint(info.Size(), info.ModTime().UnixNano(), ";")
			}
		}
		return s
	}
	for range 5 {
		before := state()
		db, err := readLimited(path, maxCookieDB)
		if err != nil {
			return nil, err
		}
		wal, err := readLimited(path+"-wal", maxCookieDB)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if state() == before {
			return withWAL(db, wal)
		}
		time.Sleep(200 * time.Millisecond)
	}
	return nil, errors.New("the cookies of Firefox change all the time")
}

// withWAL puts the finished changes of a write-ahead log into the database,
// as SQLite does it (https://www.sqlite.org/fileformat2.html#walformat).
func withWAL(db, wal []byte) ([]byte, error) {
	const headLen, frameLen = 32, 24
	if len(db) < 100 || !bytes.HasPrefix(db, []byte("SQLite format 3\x00")) {
		return nil, errors.New("cookies.sqlite is no SQLite database")
	}
	// The copy has no log beside it any more: say so in its head.
	defer func() { db[18], db[19] = 1, 1 }()
	if len(wal) < headLen {
		return db, nil
	}
	var order binary.ByteOrder = binary.LittleEndian
	switch binary.BigEndian.Uint32(wal) {
	case 0x377f0682:
	case 0x377f0683:
		order = binary.BigEndian
	default:
		return db, nil // no log SQLite would read either
	}
	page := int(binary.BigEndian.Uint32(wal[8:]))
	if page < 512 || page > 65536 || page&(page-1) != 0 {
		return db, nil
	}
	var s0, s1 uint32
	sum := func(b []byte) {
		for i := 0; i+8 <= len(b); i += 8 {
			s0 += order.Uint32(b[i:]) + s1
			s1 += order.Uint32(b[i+4:]) + s0
		}
	}
	matches := func(b []byte) bool {
		return binary.BigEndian.Uint32(b) == s0 && binary.BigEndian.Uint32(b[4:]) == s1
	}
	if sum(wal[:24]); !matches(wal[24:]) {
		return db, nil
	}
	// The frames up to the last one that ends a change and is whole; what
	// comes behind is from an older round of the log or half written.
	pages, waiting, size := map[int][]byte{}, map[int][]byte{}, 0
	for at := headLen; at+frameLen+page <= len(wal); at += frameLen + page {
		head, data := wal[at:at+frameLen], wal[at+frameLen:at+frameLen+page]
		sum(head[:8])
		sum(data)
		number := int(binary.BigEndian.Uint32(head))
		if !bytes.Equal(head[8:16], wal[16:24]) || !matches(head[16:]) || number < 1 || number > maxCookieDB/page {
			break
		}
		waiting[number] = data
		if n := int(binary.BigEndian.Uint32(head[4:])); n > 0 {
			if n > maxCookieDB/page {
				return nil, fmt.Errorf("the log makes the database %d pages long", n)
			}
			size = n
			for number, data := range waiting {
				pages[number] = data
			}
			clear(waiting)
		}
	}
	if size == 0 {
		return db, nil
	}
	whole := make([]byte, size*page)
	copy(whole, db)
	for number, data := range pages {
		if number <= size {
			copy(whole[(number-1)*page:], data)
		}
	}
	db = whole
	return db, nil
}

// sessionCookies are the cookies Firefox only keeps until it closes, as
// lines of a cookies.txt. It notes them every few seconds to restore its
// windows, never those of a private window.
func sessionCookies(profile string) (string, error) {
	var raw []byte
	err := os.ErrNotExist
	// The first is there while Firefox runs, the second after it closed.
	for _, p := range []string{filepath.Join("sessionstore-backups", "recovery.jsonlz4"), "sessionstore.jsonlz4"} {
		if raw, err = readLimited(filepath.Join(profile, p), maxSessionStore); err == nil {
			break
		}
	}
	if err != nil {
		return "", err
	}
	if raw, err = unpackMozLz4(raw); err != nil {
		return "", err
	}
	var state struct {
		Cookies []struct {
			Host, Path, Name, Value string
			Secure                  bool
			Origin                  struct {
				PartitionKey      string
				UserContextID     int
				PrivateBrowsingID int
			} `json:"originAttributes"`
		}
	}
	if err := json.Unmarshal(raw, &state); err != nil {
		return "", err
	}
	yes := map[bool]string{true: "TRUE", false: "FALSE"}
	var b strings.Builder
	for _, c := range state.Cookies {
		if c.Host == "" || c.Name == "" || c.Origin.PartitionKey != "" || c.Origin.UserContextID != 0 || c.Origin.PrivateBrowsingID != 0 ||
			strings.ContainsAny(c.Host+c.Path+c.Name+c.Value, "\t\r\n\x00") {
			continue
		}
		b.WriteString(strings.Join([]string{c.Host, yes[strings.HasPrefix(c.Host, ".")], c.Path, yes[c.Secure], "0", c.Name, c.Value}, "\t") + "\n")
	}
	return b.String(), nil
}

// unpackMozLz4 unpacks Firefox's own frame around one LZ4 block.
func unpackMozLz4(b []byte) ([]byte, error) {
	bad := errors.New("not a whole mozLz4 file")
	if len(b) < 12 || string(b[:8]) != "mozLz40\x00" {
		return nil, bad
	}
	size := int64(binary.LittleEndian.Uint32(b[8:]))
	if size > maxSessionStore {
		return nil, fmt.Errorf("%d bytes are too many", size)
	}
	b = b[12:]
	var out []byte
	// more reads the rest of a length that did not fit into its four bits.
	more := func(n int) (int, bool) {
		for n >= 15 {
			if len(b) == 0 {
				return 0, false
			}
			c := b[0]
			b = b[1:]
			if n += int(c); c != 255 {
				break
			}
		}
		return n, true
	}
	for len(b) > 0 {
		token := b[0]
		b = b[1:]
		n, ok := more(int(token >> 4))
		if !ok || n > len(b) {
			return nil, bad
		}
		out, b = append(out, b[:n]...), b[n:]
		if len(b) == 0 {
			break // the last piece has no copy behind it
		}
		if len(b) < 2 {
			return nil, bad
		}
		back := int(b[0]) | int(b[1])<<8
		b = b[2:]
		n, ok = more(int(token & 15))
		if n += 4; !ok || back == 0 || back > len(out) || int64(len(out)+n) > size {
			return nil, bad
		}
		for range n { // byte by byte: a copy may reach into itself
			out = append(out, out[len(out)-back])
		}
	}
	if int64(len(out)) != size {
		return nil, bad
	}
	return out, nil
}
