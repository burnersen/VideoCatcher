// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// How links reach VideoCatcher from outside its window. There are three
// ways, and all end in the same function (App.accept):
//
//	videocatcher.exe --add <link>          a shortcut, a script, "Send to"
//	videocatcher.exe videocatcher://add?url=<link>&title=...
//	                                       a link on a web page or a
//	                                       bookmarklet (after the user turned
//	                                       browser links on in the settings)
//	videocatcher.exe --request <name>      the browser extension: its helper
//	                                       (nativehost.go) writes a request
//	                                       file into the inbox and starts
//	                                       VideoCatcher with the file's name
//
// If VideoCatcher already runs, the new start only hands its arguments to
// the running program (single.go) and ends. A request file
// keeps cookies off the command line, where other programs could read them
// (08 S3). Its format is described in docs/browser-bridge.md.
//
// Links from a web page are never trusted: they wait in the list until the
// user clicks OK (queue.go, jobConfirm).

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// intakeRequest is one link from outside, in the format of a request file
// (version 1).
type intakeRequest struct {
	V          int    `json:"v"`
	URL        string `json:"url"`
	PageURL    string `json:"pageUrl,omitempty"`
	Title      string `json:"title,omitempty"`
	Referer    string `json:"referer,omitempty"`
	FileName   string `json:"fileName,omitempty"`  // a name for the file (from the page title); cleaned in safeFileName
	Source     string `json:"source"`              // extension, cli, protocol
	Cookies    string `json:"cookies,omitempty"`   // Netscape cookie file text, only from the extension
	KeepLogin  bool   `json:"keepLogin,omitempty"` // keep them for later videos too (logins.go)
	CookieFile string `json:"-"`                   // where the cookies were written for yt-dlp
	// Headers are request headers the browser sent for the video (headers.go),
	// only from the extension. They are split on reading: the User-Agent
	// stays with the request, the others go into a file for yt-dlp.
	Headers    map[string]string `json:"headers,omitempty"`
	HeaderFile string            `json:"-"`
	UserAgent  string            `json:"-"`
	Language   string            `json:"-"`
	// List is an HLS list a player built in the page's memory (memlist.go),
	// only from the extension; URL is then the page of the player. On
	// reading it is checked and written into files for yt-dlp.
	List      string   `json:"list,omitempty"`
	ListFiles []string `json:"-"`
	listMark  string   // tells List from the list of another video on the same page (Job.ListMark)
	// Lists are the player's copies of the lists behind URL (the first one)
	// and of its qualities, only from the extension: a second way when the
	// link no longer works (ways.go).
	Lists     []knownList `json:"lists,omitempty"`
	ListLater bool        `json:"-"`
	// SoundURL is the sound of a video whose picture and sound are two
	// files, which only the player joins.
	SoundURL string `json:"soundUrl,omitempty"`
	// Recording is the name of a recording the helper wrote (record.go);
	// URL is then the page it was made on.
	Recording string `json:"recording,omitempty"`
	// Partial says that this recording lacks a part, Continues which earlier
	// one it goes on with: its film takes the place of that one's.
	Partial   bool   `json:"partial,omitempty"`
	Continues string `json:"continues,omitempty"`
	// Height is the quality chosen for this one video (lines), 0 for the one
	// from the settings.
	Height int `json:"height,omitempty"`
	// Others are more links of the same video, the best first, only from the
	// extension: the job goes on with them when a link does not work.
	Others     []videoLink `json:"others,omitempty"`
	OtherLinks []otherLink `json:"-"`
	// Problem: the request was read, but cannot become a download (its list
	// was refused). The window says why instead of staying silent after
	// the browser said "sent".
	Problem error `json:"-"`

	// outputDir is a folder chosen in the extension (extension.go); never
	// read from a request.
	outputDir string
}

// videoLink is one more link of the same video, as the extension sends it.
type videoLink struct {
	URL      string            `json:"url"`
	Referer  string            `json:"referer,omitempty"`
	Headers  map[string]string `json:"headers,omitempty"`
	List     string            `json:"list,omitempty"`
	Lists    []knownList       `json:"lists,omitempty"`
	SoundURL string            `json:"soundUrl,omitempty"`
}

const (
	maxOthers       = 6 // more links of one video only make a dead one fail for longer
	requestVersion  = 1
	maxRequestBytes = 4 << 20 // a link, a title, the cookies of one site and a list from memory
	maxTitleLen     = 300
	protocolScheme  = "videocatcher"
	oldScheme       = oldID // of before 1.0.0, in bookmarklets people made then
)

var requestName = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}\.json$`)

type intake struct {
	inbox   string                                      // request files of the browser helper
	cookies string                                      // cookie and header files for yt-dlp, one of each per job
	keep    func(cookies string) (sites int, err error) // keeps a login (loginStore.save); nil for a check
	logger  *slog.Logger
	seal    *sealer // for the logins of downloads; nil: they are used at once (a check)
	// peek reads the start of a part of a list (peekPart); nil: no look.
	peek func(link, referer, userAgent string) []byte

	mu    sync.Mutex
	stuck map[string]bool // requests that were taken, but could not be deleted yet
}

func newIntake(dataDir string, logger *slog.Logger) *intake {
	return &intake{inbox: filepath.Join(dataDir, "inbox"), cookies: filepath.Join(dataDir, "cookies"), logger: logger, peek: peekPart}
}

// handleArgs reads the arguments of a start (this one or a second one).
// Unknown arguments are ignored: a later version may know more.
func (in *intake) handleArgs(args []string, accept func(intakeRequest)) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case (arg == "--add" || arg == "-add") && i+1 < len(args):
			i++
			accept(intakeRequest{V: requestVersion, URL: args[i], Source: "cli"})
		case (arg == "--request" || arg == "-request") && i+1 < len(args):
			i++
			req, err := in.readRequest(args[i])
			if err != nil {
				in.refused(args[i], err)
				continue
			}
			accept(req)
		case hasScheme(arg):
			req, err := parseProtocolLink(arg)
			if err != nil {
				in.logger.Warn("protocol link refused", "err", err)
				continue
			}
			accept(req)
		}
	}
}

// hasScheme: one of our own links, under the name of today or of before.
func hasScheme(link string) bool {
	scheme, _, ok := strings.Cut(strings.ToLower(link), ":")
	return ok && (scheme == protocolScheme || scheme == oldScheme)
}

// parseProtocolLink reads videocatcher://add?url=...&title=...&referer=...
func parseProtocolLink(raw string) (intakeRequest, error) {
	if len(raw) > maxURLLen*2 {
		return intakeRequest{}, errors.New("link too long")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return intakeRequest{}, fmt.Errorf("read %s link: %w", protocolScheme, err)
	}
	action := strings.Trim(u.Host+u.Opaque+u.Path, "/")
	if !hasScheme(raw) || action != "add" {
		return intakeRequest{}, fmt.Errorf("unknown %s action %q", protocolScheme, action)
	}
	q := u.Query()
	return intakeRequest{V: requestVersion, URL: q.Get("url"), Title: clip(q.Get("title"), maxTitleLen),
		Referer: q.Get("referer"), Source: "protocol"}, nil
}

var errRequestTaken = errors.New("the request was taken already")

func (in *intake) refused(name string, err error) {
	if errors.Is(err, errRequestTaken) {
		in.logger.Info("request not there any more, taken already", "name", name)
		return
	}
	in.logger.Warn("request refused", "name", name, "err", err)
}

// take reads a request file and deletes it. A request is used once, but
// watch and a second start can both see it. Both run in this window, so one
// after the other is enough; the file alone would not settle it (Windows
// lets several delete the same file).
func (in *intake) take(name string) ([]byte, error) {
	in.mu.Lock()
	defer in.mu.Unlock()
	p := filepath.Join(in.inbox, name)
	if in.stuck[name] {
		if err := os.Remove(p); err == nil || errors.Is(err, fs.ErrNotExist) {
			delete(in.stuck, name)
		}
		return nil, errRequestTaken
	}
	data, err := readLimited(p, maxRequestBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errRequestTaken
	}
	rerr := os.Remove(p) // what could not be read is refused each time until it is gone
	if err != nil {
		return nil, err
	}
	if rerr != nil {
		if in.stuck == nil {
			in.stuck = map[string]bool{}
		}
		in.stuck[name] = true
	}
	return data, nil
}

// readRequest reads and removes one request file from the inbox. Only plain
// names inside the inbox are accepted, never a path.
func (in *intake) readRequest(name string) (intakeRequest, error) {
	if !requestName.MatchString(name) {
		return intakeRequest{}, fmt.Errorf("not a request name: %q", name)
	}
	data, err := in.take(name)
	if err != nil {
		return intakeRequest{}, err
	}
	var req intakeRequest
	if err := json.Unmarshal(data, &req); err != nil {
		return intakeRequest{}, fmt.Errorf("read request: %w", err)
	}
	if req.V != requestVersion {
		return intakeRequest{}, fmt.Errorf("request version %d, expected %d", req.V, requestVersion)
	}
	if req.Source != "extension" {
		req.Source = "protocol" // anything that does not say where it is from waits for the user
	}
	req.Title = clip(req.Title, maxTitleLen)
	if req.Recording != "" && !recordingID.MatchString(req.Recording) {
		return intakeRequest{}, fmt.Errorf("not a recording: %q", req.Recording)
	}
	if req.Recording == "" || !recordingID.MatchString(req.Continues) {
		req.Continues = ""
	}
	in.unpack(&req)
	return req, nil
}

// unpack puts what a request brings for yt-dlp (cookies, headers, lists)
// into files. A request that cannot become a download gets its Problem.
func (in *intake) unpack(req *intakeRequest) {
	var err error
	if req.KeepLogin && req.Cookies != "" && req.Source == "extension" && in.keep != nil {
		text := req.Cookies
		if ua, _, _ := splitHeaders(req.Headers); ua != "" {
			text = agentLine + ua + "\n" + text
		}
		if n, err := in.keep(text); err != nil {
			in.logger.Warn("login not kept", "err", err) // this download still has it
		} else {
			in.logger.Info("login kept for later downloads", "sites", n)
		}
	}
	if req.Cookies != "" {
		if req.CookieFile, err = in.writeCookies(req.Cookies); err != nil {
			in.logger.Warn("cookies not used", "err", err) // the link still goes, only without login
		}
		req.Cookies = ""
	}
	ua, lang, headers := splitHeaders(req.Headers)
	req.Headers, req.UserAgent, req.Language = nil, ua, lang
	if len(headers) > 0 {
		if req.HeaderFile, err = in.writeLogin("h-*.conf", headerConfig(headers)); err != nil {
			in.logger.Warn("request headers not used", "err", err) // the link still goes, only without them
		}
	}
	if req.List != "" {
		req.listMark = fmt.Sprintf("%x", sha256.Sum256([]byte(req.List)))
		files, lerr := writeList(req.List, req.URL, in.writeSecret)
		req.List = ""
		if lerr == nil && in.peek != nil {
			// A look at the first part saves loading all of them for nothing.
			if part := firstOpenPart(files); part != "" && looksLocked(in.peek(part, req.URL, req.UserAgent)) {
				lerr = errListLocked
			}
		}
		if lerr != nil {
			// Without its list the request is only the page of a player,
			// which is what did not work before: it ends here, with a word.
			for _, f := range append(files, req.CookieFile, req.HeaderFile) {
				if f != "" {
					os.Remove(f) // ignore: a leftover is removed at the next start (removeOrphans)
				}
			}
			req.CookieFile, req.HeaderFile = "", ""
			req.Problem = userError(lerr, "The video's list from the browser could not be used",
				"Reload the page, start the video and send it again. If it stays, copy a report in the extension's window and open an issue.")
			if errors.Is(lerr, errListKey) {
				req.Problem = userError(lerr, "The site keeps the key of this video in its player",
					"The parts of the video are locked, and the key never leaves the player. VideoCatcher does not take it from there.")
			}
			if errors.Is(lerr, errListLocked) {
				req.Problem = userError(lerr, lockedMsg, lockedHint)
			}
			return
		}
		req.ListFiles = files
	} else if len(req.Lists) > 0 {
		req.ListFiles = in.keepLists(req.Lists)
		req.ListLater = len(req.ListFiles) > 0
	}
	req.Lists = nil
	for _, o := range req.Others[:min(len(req.Others), maxOthers)] {
		if link, ok := in.unpackLink(o); ok {
			req.OtherLinks = append(req.OtherLinks, link)
		}
	}
	req.Others = nil
}

// keepLists writes the player's copies of the lists behind a link. They are
// only a second way: without them the link still goes.
func (in *intake) keepLists(lists []knownList) []string {
	files, err := writeKnownLists(lists, in.writeSecret)
	if err == nil {
		return files
	}
	in.logger.Info("player's lists not kept", "err", err)
	for _, f := range files {
		os.Remove(f) // ignore: a leftover is removed at the next start (removeOrphans)
	}
	return nil
}

// unpackLink does the same for one of the other links of a video. One that
// cannot be used is left out.
func (in *intake) unpackLink(v videoLink) (otherLink, bool) {
	link, err := checkURL(v.URL)
	if err != nil {
		return otherLink{}, false
	}
	o := otherLink{URL: link, Referer: optionalURL(v.Referer), SoundURL: optionalURL(v.SoundURL)}
	if v.List != "" {
		if o.listFiles, err = writeList(v.List, link, in.writeSecret); err != nil {
			for _, f := range o.listFiles {
				os.Remove(f) // ignore: a leftover is removed at the next start (removeOrphans)
			}
			return otherLink{}, false
		}
	} else if len(v.Lists) > 0 {
		o.listFiles = in.keepLists(v.Lists)
		o.ListLater = len(o.listFiles) > 0
	}
	var headers []header
	if o.UserAgent, o.Language, headers = splitHeaders(v.Headers); len(headers) > 0 {
		if o.headerFile, err = in.writeLogin("h-*.conf", headerConfig(headers)); err != nil {
			in.logger.Warn("request headers not used", "err", err) // the link still goes, only without them
		}
	}
	return o, true
}

// secrets are the files unpack wrote.
func (req *intakeRequest) secrets() []string {
	j := Job{cookieFile: req.CookieFile, headerFile: req.HeaderFile, listFiles: req.ListFiles, Others: req.OtherLinks}
	return j.secrets()
}

// writeCookies stores the cookies of one request in a file only this user
// may read; the job removes it when it ends.
func (in *intake) writeCookies(text string) (string, error) {
	if !strings.HasPrefix(text, "# Netscape HTTP Cookie File") && !strings.HasPrefix(text, "# HTTP Cookie File") {
		return "", errors.New("cookies are not in the Netscape format")
	}
	return in.writeLogin("c-*.txt", text)
}

// writeLogin stores cookies or request headers, sealed when they are for a
// download: it may wait for days (secretfile.go).
func (in *intake) writeLogin(pattern, text string) (string, error) {
	if in.seal != nil {
		sealed, err := in.seal.seal([]byte(text), loginFileWhat)
		if err == nil {
			text = sealed
		} else {
			in.logger.Error("a login is not sealed", "err", err) // the download still works
		}
	}
	return in.writeSecret(pattern, text)
}

// writeSecret stores what a request brings in a new file of the cookie folder.
func (in *intake) writeSecret(pattern, text string) (string, error) {
	if err := os.MkdirAll(in.cookies, 0o700); err != nil {
		return "", fmt.Errorf("create cookie folder: %w", err)
	}
	f, err := os.CreateTemp(in.cookies, pattern)
	if err != nil {
		return "", fmt.Errorf("create cookie file: %w", err)
	}
	if err := f.Chmod(0o600); err != nil && !errors.Is(err, errors.ErrUnsupported) {
		in.logger.Debug("chmod cookie file", "err", err) // Windows: the folder of the user protects it
	}
	_, werr := f.WriteString(text)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		os.Remove(f.Name()) // ignore: cleanup after the error that is returned
		return "", fmt.Errorf("write cookie file: %w", werr)
	}
	return f.Name(), nil
}

// watch handles request files that were left in the inbox (a start of
// VideoCatcher that did not reach the window), at start and then every few
// seconds. Old cookie files of jobs that never ran are removed at start.
func (in *intake) watch(ctx context.Context, accept func(intakeRequest)) {
	in.removeOldCookies()
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	for {
		entries, err := os.ReadDir(in.inbox)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			in.logger.Warn("cannot read the inbox", "err", err)
		}
		for _, e := range entries {
			if !e.Type().IsRegular() || !requestName.MatchString(e.Name()) {
				continue
			}
			req, err := in.readRequest(e.Name())
			if err != nil {
				in.refused(e.Name(), err)
				continue
			}
			accept(req)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// removeOldCookies deletes cookie files older than a day: their job is
// gone (VideoCatcher ended in between, or the job was removed).
func (in *intake) removeOldCookies() {
	entries, err := os.ReadDir(in.cookies)
	if err != nil {
		return // no folder, nothing to do
	}
	for _, e := range entries {
		info, err := e.Info()
		if err == nil && time.Since(info.ModTime()) > 24*time.Hour {
			os.Remove(filepath.Join(in.cookies, e.Name())) // ignore: tried again next start
		}
	}
}

func readLimited(p string, limit int64) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close() // read only: a close error changes nothing
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", p, err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s is larger than %d bytes", p, limit)
	}
	return data, nil
}

// clip shortens s to at most n bytes, without cutting a character in half.
func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "..."
}
