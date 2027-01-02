// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// A stream whose list never had a link: some players build their HLS list
// in the page's memory (the list of qualities as a blob, each quality
// written into it as a "data:" link) and only the parts are loaded from the
// net. The browser extension passes such a list along as text. Here it is
// checked and written into files yt-dlp can read (--enable-file-urls).
//
// The text comes out of a web page, so nothing in it is trusted. What comes
// out names only two kinds of links: web links (http, https), and files
// this code wrote itself for this one job. A list that names anything else
// (a file of this PC, another program's protocol) is refused as a whole.
//
// What this does not do: read a key out of a player. A list whose parts are
// locked with a key the player keeps to itself (a "blob:" link, or a key
// the site only hands to its own script) stays locked.

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	maxListBytes = 2 << 20 // a list of qualities with each quality written into it
	maxListFiles = 12      // qualities and keys of one list
	maxKeyBytes  = 64      // an AES-128 key has 16
)

// errListKey: the parts are locked and the key is not something a
// downloader can ask for.
var errListKey = errors.New("the key of this stream is kept in the player's memory")

var (
	listURI  = regexp.MustCompile(`URI="([^"]*)"`)
	listHead = regexp.MustCompile(`^\x{FEFF}?\s*#EXTM3U`)
)

// What a link in a list stands for; it decides what the link may be.
const (
	refPart = iota // a piece of the video, or the start of one (EXT-X-MAP)
	refList        // another list: a quality, an audio track
	refKey         // the key the parts are locked with
)

type listWriter struct {
	write func(pattern, text string) (string, error)
	files []string
	known map[string]string // lists the player had, by their link
}

// knownList is the player's own copy of a list that has a link.
type knownList struct {
	URL  string `json:"url"`
	Text string `json:"text"`
}

// writeKnownLists writes the player's copies of the lists behind a link,
// the first one being the one the link leads to. The rules are the same as
// for a list from memory. A live stream gives an error: its list names only
// the last seconds and is of no use later.
func writeKnownLists(lists []knownList, write func(pattern, text string) (string, error)) ([]string, error) {
	known, bytes := map[string]string{}, 0
	for _, l := range lists[:min(len(lists), maxListFiles)] {
		if u, err := checkURL(l.URL); err == nil && listHead.MatchString(l.Text) {
			known[u] = l.Text
			bytes += len(l.Text)
		}
	}
	first, err := checkURL(lists[0].URL)
	if err != nil {
		return nil, err
	}
	text, ok := known[first]
	switch {
	case !ok:
		return nil, errors.New("not an HLS list")
	case bytes > maxListBytes:
		return nil, fmt.Errorf("lists have %d bytes, at most %d", bytes, maxListBytes)
	}
	for _, t := range known {
		if strings.Contains(t, "#EXT-X-TARGETDURATION") && !strings.Contains(t, "#EXT-X-ENDLIST") {
			return nil, errors.New("a live stream")
		}
	}
	b, err := url.Parse(first)
	if err != nil {
		return nil, err
	}
	return writeMain(&listWriter{write: write, known: known}, text, b)
}

// writeList checks the list of a request and writes it for yt-dlp. The
// first file is the one to hand to yt-dlp; all of them belong to the job
// and are deleted with its cookies. base is the page of the player: links
// without a host are read against it.
func writeList(text, base string, write func(pattern, text string) (string, error)) ([]string, error) {
	if len(text) > maxListBytes {
		return nil, fmt.Errorf("list has %d bytes, at most %d", len(text), maxListBytes)
	}
	if !listHead.MatchString(text) {
		return nil, errors.New("not an HLS list")
	}
	b, err := url.Parse(base)
	if err != nil || (b.Scheme != "http" && b.Scheme != "https") || b.Host == "" {
		return nil, errors.New("the list has no page it belongs to")
	}
	return writeMain(&listWriter{write: write}, text, b)
}

// writeMain writes a list and what it names; its own file comes first.
func writeMain(w *listWriter, text string, base *url.URL) ([]string, error) {
	out, err := w.list(text, base, 0)
	if err == nil {
		var main string
		if main, err = w.add("l-*.m3u8", out); err == nil {
			// The list to start with goes first.
			return append([]string{main}, w.files[:len(w.files)-1]...), nil
		}
	}
	return w.files, err // the caller removes what was written
}

func (w *listWriter) add(pattern, text string) (string, error) {
	if len(w.files) >= maxListFiles {
		return "", fmt.Errorf("list names more than %d lists and keys", maxListFiles)
	}
	name, err := w.write(pattern, text)
	if err != nil {
		return "", err
	}
	w.files = append(w.files, name)
	return name, nil
}

// list rewrites one list: every link in it becomes a web link or a file of
// this job. depth 0 is the list from the page, 1 a list written into it.
func (w *listWriter) list(text string, base *url.URL, depth int) (string, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	master := strings.Contains(text, "#EXT-X-STREAM-INF")
	lines := strings.Split(text, "\n")
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		switch {
		case line == "":
		case strings.HasPrefix(line, "#"):
			kind := refList
			switch {
			case strings.HasPrefix(line, "#EXT-X-KEY"), strings.HasPrefix(line, "#EXT-X-SESSION-KEY"):
				kind = refKey
			case strings.HasPrefix(line, "#EXT-X-MAP"), strings.HasPrefix(line, "#EXT-X-PART"), strings.HasPrefix(line, "#EXT-X-PRELOAD-HINT"):
				kind = refPart
			}
			var err error
			lines[i] = listURI.ReplaceAllStringFunc(line, func(m string) string {
				ref, rerr := w.ref(listURI.FindStringSubmatch(m)[1], base, kind, depth)
				if rerr != nil {
					err = rerr
					return m
				}
				return `URI="` + ref + `"`
			})
			if err != nil {
				return "", err
			}
		default:
			kind := refPart
			if master {
				kind = refList
			}
			ref, err := w.ref(line, base, kind, depth)
			if err != nil {
				return "", err
			}
			lines[i] = ref
		}
	}
	return strings.Join(lines, "\n"), nil
}

// ref turns one link of a list into what yt-dlp gets instead.
func (w *listWriter) ref(ref string, base *url.URL, kind, depth int) (string, error) {
	low := strings.ToLower(ref)
	switch {
	case strings.HasPrefix(low, "data:"):
		data, err := dataOf(ref)
		if err != nil {
			return "", err
		}
		switch {
		case kind == refList && depth == 0 && listHead.Match(data):
			sub, err := w.list(string(data), base, 1)
			if err != nil {
				return "", err
			}
			name, err := w.add("l-*.m3u8", sub)
			return fileURL(name), err
		case kind == refKey && len(data) > 0 && len(data) <= maxKeyBytes:
			name, err := w.add("k-*.key", string(data))
			return fileURL(name), err
		}
		return "", errors.New("the list holds data that is neither a list nor a key")
	case strings.HasPrefix(low, "blob:") && kind == refKey:
		return "", errListKey
	}
	u, err := base.Parse(ref)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		if kind == refKey {
			return "", errListKey
		}
		return "", errors.New("the list names something that is no web link")
	}
	if text, ok := w.known[u.String()]; ok && kind == refList && depth == 0 {
		sub, err := w.list(text, u, 1)
		if err != nil {
			return "", err
		}
		name, err := w.add("l-*.m3u8", sub)
		return fileURL(name), err
	}
	return u.String(), nil
}

// dataOf reads what a "data:" link holds.
func dataOf(link string) ([]byte, error) {
	meta, body, ok := strings.Cut(link[len("data:"):], ",")
	if !ok {
		return nil, errors.New("a data link without data")
	}
	if !strings.Contains(strings.ToLower(meta), ";base64") {
		s, err := url.PathUnescape(body)
		if err != nil {
			return nil, fmt.Errorf("read a data link: %w", err)
		}
		return []byte(s), nil
	}
	body = strings.TrimRight(strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, body), "=")
	data, err := base64.RawStdEncoding.DecodeString(body)
	if err != nil {
		if data, err = base64.RawURLEncoding.DecodeString(body); err != nil {
			return nil, fmt.Errorf("read a data link: %w", err)
		}
	}
	return bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), nil
}

// fileURL is the link of a file on this PC, as yt-dlp reads it.
func fileURL(p string) string {
	p = filepath.ToSlash(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // "C:/Users/..." becomes "/C:/Users/..."
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

// errListLocked: the parts are scrambled in a way the list does not tell,
// and only the player of the site can undo it.
var errListLocked = errors.New("the parts of this stream are locked by the player")

const (
	lockedMsg  = "The parts of this video are locked"
	lockedHint = "The site scrambles the parts and hands the key only to its own player. VideoCatcher does not take it from there, so this video cannot be downloaded."
	peekBytes  = 4096
	peekTime   = 8 * time.Second
)

// firstOpenPart is the first part of a written list that says its parts
// are not locked, or "". Lists with a key are left to yt-dlp.
func firstOpenPart(files []string) string {
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil || !strings.HasSuffix(f, ".m3u8") {
			continue
		}
		t := string(b)
		if strings.Contains(t, "#EXT-X-STREAM-INF") || strings.Contains(t, "#EXT-X-KEY") || strings.Contains(t, "#EXT-X-MAP") {
			continue
		}
		for _, line := range strings.Split(t, "\n") {
			if line = strings.TrimSpace(line); strings.HasPrefix(line, "http") {
				return line
			}
		}
	}
	return ""
}

// peekPart reads the start of a part the way the player asks for it. Any
// trouble gives nil: then yt-dlp simply tries.
func peekPart(link, referer, userAgent string) []byte {
	ctx, cancel := context.WithTimeout(context.Background(), peekTime)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil
	}
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	if userAgent != "" {
		req.Header.Set("User-Agent", userAgent)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, peekBytes))
	if err != nil {
		return nil
	}
	return b
}

// looksLocked says that the start of a part is certainly not video: no
// MPEG-TS packets, no MP4 box, no audio. Too little data, or a page of
// text (an error of the server), is not enough to say so.
func looksLocked(b []byte) bool {
	if len(b) < 3*188 || bytes.HasPrefix(bytes.TrimLeft(b[:16], " \r\n\t\xef\xbb\xbf"), []byte("<")) {
		return false
	}
	for i := 0; i+376 < len(b); i++ {
		if b[i] == 0x47 && b[i+188] == 0x47 && b[i+376] == 0x47 {
			return false
		}
	}
	switch string(b[4:8]) {
	case "ftyp", "styp", "moof", "moov", "sidx", "free", "emsg", "prft":
		return false
	}
	return !bytes.HasPrefix(b, []byte("ID3")) && !(b[0] == 0xFF && b[1]&0xF0 == 0xF0) &&
		!bytes.HasPrefix(b, []byte("WEBVTT")) && !bytes.HasPrefix(b, []byte("#EXTM3U"))
}
