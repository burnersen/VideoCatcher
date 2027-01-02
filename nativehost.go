// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// The helper for the browser extension (native messaging). The browser
// starts videocatcher.exe itself, only for the extension named in the
// manifest below, and talks to it through stdin and stdout: each message is
// 4 bytes of length (little endian, the order of x86 and ARM) and then JSON.
// There is no network port a web page could reach.
//
// The helper does not open a window. For a link it writes a request file
// into the inbox and starts "videocatcher.exe --request <name>"; a running
// window takes it over (single instance lock), otherwise the window starts.
// The request format is the one in intake.go and docs/browser-bridge.md.
//
// For a recording (record.go) the browser keeps one helper for as long as it
// takes and sends the pieces of the video to it. When the browser closes
// the way in the middle, what is there becomes a request all the same.
//
// How the browser starts it (no way to add our own argument):
//
//	Chrome, Edge:  videocatcher.exe chrome-extension://<id>/ [--parent-window=<n>]
//	Firefox:       videocatcher.exe <path of the manifest> videocatcher@burnersen.de

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	// nativeHostName is the name the extension asks for. Lower case letters,
	// digits, dots and underscores only (Chrome's rule).
	nativeHostName = "de.burnersen.videocatcher"
	// chromeExtensionID follows from the public key in the extension's
	// manifest ("key"), the same in Chrome and Edge. The test
	// TestExtensionIDMatchesKey checks that both still fit together.
	chromeExtensionID = "lmloindgceipinokjbodjgcbfmihmlhd"
	// firefoxExtensionID is browser_specific_settings.gecko.id.
	firefoxExtensionID = "videocatcher@burnersen.de"

	// Chrome allows at most 1 MB from the helper to the extension; to the
	// helper up to 64 MB, but a link, a title and the cookies of one site
	// fit in the size a request file may have.
	maxNativeMessage = maxRequestBytes
	// A browser sends one message per start (sendNativeMessage). More than
	// a few in one start is not the extension.
	maxNativeMessages = 20
)

// hostID is a name the helper has in the browsers, and the extensions that
// may use it there.
type hostID struct{ name, chrome, firefox string }

// hostIDs: the extension of today, and the one of before 1.0.0, which goes on
// until the user has the new one (CLAUDE.md, "The old name").
var hostIDs = []hostID{
	{nativeHostName, chromeExtensionID, firefoxExtensionID},
	{"de.burnersen.videocatcher_v2", "nkaiggjbpiodjfgfnndjfdfjaebmknkl", "videocatcher-v2@burnersen.de"},
}

// isNativeHostStart says whether a browser started this program as the
// extension's helper.
func isNativeHostStart(args []string) bool {
	for _, a := range args {
		if strings.HasPrefix(a, "chrome-extension://") || a == "--native-host" ||
			slices.ContainsFunc(hostIDs, func(id hostID) bool { return a == id.firefox }) {
			return true
		}
	}
	return false
}

// nativeMessage is what the extension sends.
type nativeMessage struct {
	Type     string `json:"type"` // ping, add, check; record, record-track, record-data, record-end, record-cancel
	URL      string `json:"url"`
	PageURL  string `json:"pageUrl"`
	Title    string `json:"title"`
	Referer  string `json:"referer"`
	FileName string `json:"fileName"` // a name for the file, from the page title; may be empty
	Cookies  string `json:"cookies"`  // Netscape format, only when the user asked for it
	// KeepLogin: the cookies are to be kept for later videos of their sites.
	KeepLogin bool `json:"keepLogin"`
	// Headers the browser sent for the video (headers.go); checked by the
	// window when it reads the request.
	Headers map[string]string `json:"headers"`
	// List is an HLS list the player built in the page's memory, as text
	// (memlist.go); URL is then the page of the player.
	List string `json:"list"`
	// Lists are the player's copies of the lists behind URL.
	Lists []knownList `json:"lists"`
	// SoundURL is the sound of a video whose picture and sound are two files.
	SoundURL string `json:"soundUrl"`
	// Height is the quality chosen for this video, Others are more links of
	// the same one (intake.go).
	Height int         `json:"height"`
	Others []videoLink `json:"others"`
	// Folder is one of the folders a server named (extension.go), not used here.
	Folder string `json:"folder"`
	// A recording: which player and which of its tracks, what the browser
	// called it, and the bytes (base64 in JSON).
	Source int     `json:"source"`
	Track  int     `json:"track"`
	Mime   string  `json:"mime"`
	File   bool    `json:"file"`
	Cut    bool    `json:"cut"`
	Offset float64 `json:"offset"`
	Length float64 `json:"length"` // seconds the whole video has, as the player says
	Data   []byte  `json:"data"`
	// Continue is the recording to go on with ("record"), Partial says that
	// the film is not whole ("record-end").
	Continue string `json:"continue"`
	Partial  bool   `json:"partial"`
}

// nativeReply is what the extension gets back.
type nativeReply struct {
	OK      bool   `json:"ok"`
	Version string `json:"version,omitempty"`
	Error   string `json:"error,omitempty"` // in English; the extension has its own words for the common cases
	Code    string `json:"code,omitempty"`  // bad-message, bad-link, inbox, start, disk, empty, busy, gone
	// Can says what this version knows beyond the first one, so a newer
	// extension asks an older program for nothing it cannot do; Quality is
	// the one from the settings, which counts when the user chooses none.
	Can     []string     `json:"can,omitempty"`
	Quality string       `json:"quality,omitempty"`
	Check   *checkResult `json:"check,omitempty"`
	// Folders are those a video can go to on a server (extension.go).
	Folders []string `json:"folders,omitempty"`
	// Recording is the name of a recording that is not whole and is kept,
	// so the user can go on with it.
	Recording string `json:"recording,omitempty"`
}

// hostCan is what "ping" answers in Can: check a video before it is sent,
// take a height for one video, take more links of the same video, go on with
// a recording.
var hostCan = []string{"check", "height", "others", "continue", "keep"}

type nativeHost struct {
	inbox  string
	data   string // the data folder, for recordings
	rec    *recorder
	recReq nativeMessage                  // the message a recording began with
	start  func(requestName string) error // starts videocatcher.exe --request <name>
	awake  *awake                         // keeps the PC from sleeping while it records; nil: made when needed
	checks *checker                       // nil: cannot check
	config func() DownloadOptions         // the settings of the window; nil: the defaults
	logger *slog.Logger
}

func (h *nativeHost) options() DownloadOptions {
	if h.config == nil {
		return defaultOptions()
	}
	return h.config()
}

// serve answers messages until the browser closes stdin.
func (h *nativeHost) serve(r io.Reader, w io.Writer) error {
	defer h.endRecording() // the browser went away in the middle: what is there counts
	for i := 0; i < maxNativeMessages || h.rec != nil; i++ {
		data, err := readNativeMessage(r)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			// The stream is out of step now; answer once and stop.
			writeNativeMessage(w, nativeReply{Error: err.Error(), Code: "bad-message"}) // ignore: the browser may be gone already
			return err
		}
		var m nativeMessage
		reply := nativeReply{}
		if err := json.Unmarshal(data, &m); err != nil {
			reply = nativeReply{Error: "the message is not JSON", Code: "bad-message"}
		} else if m.Type == "check" {
			// It takes a while, and nobody waits for it any more when the
			// browser closes the pipe (the tab or the browser is gone).
			ctx, cancel := context.WithCancel(context.Background())
			go func() {
				io.Copy(io.Discard, r) // ignore: only its end counts
				cancel()
			}()
			err := writeNativeMessage(w, h.checkReply(ctx, m))
			cancel()
			return err // one check per start
		} else {
			reply = h.handle(m)
		}
		if err := writeNativeMessage(w, reply); err != nil {
			return err
		}
	}
	if h.recReq.Type != "" {
		return nil // a recording has many messages; it has ended
	}
	return fmt.Errorf("more than %d messages in one start", maxNativeMessages)
}

func (h *nativeHost) handle(m nativeMessage) nativeReply {
	switch m.Type {
	case "ping":
		return nativeReply{OK: true, Version: version, Can: hostCan, Quality: h.options().Quality}
	case "add":
		name, err := h.add(m)
		if err != nil {
			h.logger.Warn("extension link refused", "err", err)
			var ne nativeError
			if errors.As(err, &ne) {
				return nativeReply{Error: ne.Error(), Code: ne.code}
			}
			return nativeReply{Error: err.Error(), Code: "inbox"}
		}
		h.logger.Info("extension link", "request", name)
		return nativeReply{OK: true, Version: version}
	case "record", "record-track", "record-data", "record-end", "record-cancel":
		return h.record(m)
	}
	return nativeReply{Error: fmt.Sprintf("unknown message type %q", m.Type), Code: "bad-message"}
}

type nativeError struct {
	code string
	err  error
}

func (e nativeError) Error() string { return e.err.Error() }
func (e nativeError) Unwrap() error { return e.err }

// record handles the messages of a recording.
func (h *nativeHost) record(m nativeMessage) nativeReply {
	fail := func(code string, err error) nativeReply {
		h.logger.Warn("recording", "what", m.Type, "err", err)
		return nativeReply{Error: err.Error(), Code: code}
	}
	if m.Type == "record" {
		if h.rec != nil {
			return fail("bad-message", errors.New("a recording is running already"))
		}
		if _, err := checkURL(m.URL); err != nil {
			return fail("bad-link", err)
		}
		id, err := randomName()
		if err != nil {
			return fail("disk", err)
		}
		if m.Continue != "" {
			h.rec, err = continueRecorder(h.data, m.Continue, id)
		} else {
			h.rec, err = newRecorder(h.data, id)
		}
		if err != nil {
			h.rec = nil
			switch {
			case errors.Is(err, errRecordBusy) || m.Continue != "" && errors.Is(err, fs.ErrPermission): // Windows: its files are open
				return fail("busy", err)
			case m.Continue != "" && errors.Is(err, fs.ErrNotExist):
				return fail("gone", err)
			}
			return fail("disk", err)
		}
		if h.awake == nil {
			h.awake = newAwake()
		}
		h.awake.Set(true) // until the recording ends, or this helper does
		h.recReq = m
		h.logger.Info("recording started", "host", hostOf(m.URL))
		return nativeReply{OK: true, Version: version}
	}
	if h.rec == nil {
		return fail("bad-message", errors.New("no recording is running"))
	}
	var err error
	switch m.Type {
	case "record-track":
		err = h.rec.add(recordLine{What: "track", Source: m.Source, Track: m.Track, Mime: m.Mime, File: m.File}, nil)
	case "record-data":
		err = h.rec.add(recordLine{What: "data", Source: m.Source, Track: m.Track, Offset: m.Offset, Length: m.Length, Cut: m.Cut}, m.Data)
	case "record-cancel":
		h.logger.Info("recording thrown away", "bytes", h.rec.bytes)
		err = h.rec.drop()
		h.rec = nil
		h.awake.Set(false)
	case "record-end":
		h.recReq.Partial = m.Partial
		return h.endRecording()
	}
	if err != nil {
		return fail("disk", err)
	}
	return nativeReply{OK: true}
}

// endRecording closes a running recording and hands it to the window.
func (h *nativeHost) endRecording() nativeReply {
	rec, m := h.rec, h.recReq
	if rec == nil {
		return nativeReply{OK: true}
	}
	h.rec = nil
	h.awake.Set(false)
	if rec.from != "" && rec.bytes == rec.begun {
		if err := rec.giveBack(); err != nil {
			h.logger.Warn("cannot put the recording back", "err", err)
		}
		return nativeReply{Error: "nothing was recorded", Code: "empty", Recording: rec.from}
	}
	if rec.bytes == 0 {
		if err := rec.drop(); err != nil {
			h.logger.Warn("cannot remove an empty recording", "err", err)
		}
		return nativeReply{Error: "nothing was recorded", Code: "empty"}
	}
	err := rec.close()
	if err == nil {
		m.Type, m.Data = "add", nil
		_, err = h.request(m, rec)
	}
	if err != nil {
		h.logger.Warn("recording not handed over", "err", err)
		var ne nativeError
		if errors.As(err, &ne) {
			return nativeReply{Error: ne.Error(), Code: ne.code}
		}
		return nativeReply{Error: err.Error(), Code: "inbox"}
	}
	h.logger.Info("recording done", "bytes", rec.bytes, "partial", m.Partial)
	reply := nativeReply{OK: true}
	if m.Partial {
		reply.Recording = rec.id
	}
	return reply
}

// add writes the request file and starts the window with it.
func (h *nativeHost) add(m nativeMessage) (string, error) { return h.request(m, nil) }

// request hands a link or a finished recording (rec, else nil) to the window.
func (h *nativeHost) request(m nativeMessage, rec *recorder) (string, error) {
	link, err := checkURL(m.URL)
	if err != nil {
		return "", nativeError{"bad-link", err}
	}
	req := m.asRequest(link)
	if rec != nil {
		req.Recording, req.Partial, req.Continues = rec.id, m.Partial, rec.from
	}
	data, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("encode request: %w", err)
	}
	if len(data) > maxRequestBytes {
		return "", nativeError{"bad-message", fmt.Errorf("request has %d bytes, at most %d", len(data), maxRequestBytes)}
	}
	if err := os.MkdirAll(h.inbox, 0o700); err != nil {
		return "", fmt.Errorf("create inbox: %w", err)
	}
	name, err := randomName()
	if err != nil {
		return "", err
	}
	name += ".json"
	// Atomic: the window watches the inbox and must never read half a file.
	if err := writeFileAtomic(filepath.Join(h.inbox, name), data, 0o600); err != nil {
		return "", err
	}
	if err := h.start(name); err != nil {
		// The file stays: a window that is already running, or the next
		// start, picks it up from the inbox (intake.watch).
		return "", nativeError{"start", fmt.Errorf("start %s: %w", appName, err)}
	}
	return name, nil
}

// asRequest is a message as a request; link is its checked URL.
func (m nativeMessage) asRequest(link string) intakeRequest {
	return intakeRequest{
		V: requestVersion, URL: link, Source: "extension",
		PageURL: optionalURL(m.PageURL), Referer: optionalURL(m.Referer),
		Title: clip(m.Title, maxTitleLen), FileName: clip(m.FileName, maxFileNameLen), Cookies: m.Cookies, KeepLogin: m.KeepLogin,
		Headers: m.Headers, List: m.List, Lists: m.Lists, SoundURL: optionalURL(m.SoundURL),
		Height: max(m.Height, 0), Others: m.Others,
	}
}

// randomName is a name nobody can guess, 32 letters and digits.
func randomName() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", fmt.Errorf("make a name: %w", err)
	}
	return hex.EncodeToString(id[:]), nil
}

// optionalURL keeps a page or referer link only if it is a web link.
func optionalURL(s string) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	u, err := checkURL(s)
	if err != nil {
		return ""
	}
	return u
}

func readNativeMessage(r io.Reader) ([]byte, error) {
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, errors.New("message cut off in its length")
		}
		return nil, err // io.EOF: the browser closed the pipe, the normal end
	}
	n := binary.LittleEndian.Uint32(head[:])
	if n == 0 || n > maxNativeMessage {
		return nil, fmt.Errorf("message of %d bytes, expected 1 to %d", n, maxNativeMessage)
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(r, data); err != nil {
		return nil, fmt.Errorf("message cut off: %w", err)
	}
	return data, nil
}

func writeNativeMessage(w io.Writer, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode reply: %w", err)
	}
	buf := make([]byte, 4+len(data))
	binary.LittleEndian.PutUint32(buf, uint32(len(data)))
	copy(buf[4:], data)
	if _, err := w.Write(buf); err != nil {
		return fmt.Errorf("write reply: %w", err)
	}
	return nil
}

// --- the manifests that tell the browsers where the helper is ---

type hostManifest struct {
	Name              string   `json:"name"`
	Description       string   `json:"description"`
	Path              string   `json:"path"`
	Type              string   `json:"type"`
	AllowedOrigins    []string `json:"allowed_origins,omitempty"`    // Chrome, Edge
	AllowedExtensions []string `json:"allowed_extensions,omitempty"` // Firefox
}

// nativeManifests returns the manifest for Chrome and Edge and the one for
// Firefox. Each allows exactly one extension of ours, nothing else.
func nativeManifests(id hostID, exe string) (chromium, firefox []byte, err error) {
	base := hostManifest{Name: id.name, Description: displayName + " helper for the browser extension", Path: exe, Type: "stdio"}
	c := base
	c.AllowedOrigins = []string{"chrome-extension://" + id.chrome + "/"}
	f := base
	f.AllowedExtensions = []string{id.firefox}
	if chromium, err = json.MarshalIndent(c, "", "  "); err != nil {
		return nil, nil, err
	}
	if firefox, err = json.MarshalIndent(f, "", "  "); err != nil {
		return nil, nil, err
	}
	return chromium, firefox, nil
}

// manifestFiles are where VideoCatcher keeps the two manifests of a name.
func manifestFiles(dataDir string, id hostID) (chromium, firefox string) {
	dir := filepath.Join(dataDir, "native")
	return filepath.Join(dir, id.name+".chromium.json"), filepath.Join(dir, id.name+".firefox.json")
}

// writeManifests writes both manifests of a name for exe.
func writeManifests(dataDir string, id hostID, exe string) error {
	c, f, err := nativeManifests(id, exe)
	if err != nil {
		return err
	}
	cp, fp := manifestFiles(dataDir, id)
	if err := writeFileAtomic(cp, append(c, '\n'), 0o644); err != nil {
		return err
	}
	return writeFileAtomic(fp, append(f, '\n'), 0o644)
}

// manifestPointsTo says whether the manifest at p is that of id and names exe.
func manifestPointsTo(p string, id hostID, exe string) bool {
	data, err := readLimited(p, 64<<10)
	if err != nil {
		return false
	}
	var m hostManifest
	if json.Unmarshal(data, &m) != nil || m.Name != id.name || !strings.EqualFold(filepath.Clean(m.Path), filepath.Clean(exe)) {
		return false
	}
	return slices.Contains(m.AllowedOrigins, "chrome-extension://"+id.chrome+"/") || slices.Contains(m.AllowedExtensions, id.firefox)
}

// runNativeHost is the whole program when a browser started it.
func runNativeHost(paths appPaths, stdin io.Reader, stdout io.Writer) int {
	logger := slog.New(slog.DiscardHandler)
	// A log of its own: the window may be writing (and rotating) its log
	// at the same time.
	if l, closeLog, err := openLog(filepath.Join(filepath.Dir(paths.LogFile), "native-host.log"), slog.LevelInfo); err == nil {
		logger = l
		defer closeLog()
	}
	exe, err := os.Executable()
	if err != nil {
		logger.Error("find own program", "err", err)
		writeNativeMessage(stdout, nativeReply{Error: "cannot find " + appName + " itself", Code: "start"}) // ignore: nothing else to tell
		return 1
	}
	ts := newToolSet(paths.DataDir)
	// The window writes the plugin at every start; a check only uses it.
	if p := pluginDir(paths.DataDir); fileExists(p) {
		ts.Plugins = p
	} else if p, err = installPlugin(paths.DataDir); err == nil {
		ts.Plugins = p
	} else {
		logger.Warn("checks run without the plugin", "err", err)
	}
	checks := newChecker(execRunner{}, ts, func(tool string) bool { return fileExists(filepath.Join(ts.Dir, exeName(tool))) }, paths.DataDir, logger)
	logins := newLoginStore(paths.DataDir)
	if ram := RamFolder(appID, paths.DataDir); ram != "" {
		checks.ram = filepath.Join(ram, "check")
		logins.dirs = append(plainDirs{checks.ram}, logins.dirs...)
	}
	checks.logins = logins.fileFor
	h := &nativeHost{
		checks: checks,
		config: func() DownloadOptions { return peekConfig(paths.ConfigFile).Defaults },
		inbox:  newIntake(paths.DataDir, logger).inbox,
		data:   paths.DataDir,
		start:  func(name string) error { return startDetached(exe, "--request", name) },
		logger: logger,
	}
	if err := h.serve(stdin, stdout); err != nil {
		logger.Warn("native host", "err", err)
		return 1
	}
	return 0
}
