// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// Finished videos on the way to the device that has the page open. A page
// asks for a link (FileLink); the link carries a random token and opens
// this one file for some hours. It needs no sign-in: on an iPhone the page
// on the home screen hands the download to Safari, which is not signed in.

import (
	"errors"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	linkIdle = 6 * time.Hour // since the last use: a long film over a slow line, paused in between
	maxLinks = 500
)

type fileLink struct {
	path string
	used time.Time
}

type fileLinks struct {
	mu  sync.Mutex
	by  map[string]*fileLink
	now func() time.Time
}

func newFileLinks() *fileLinks { return &fileLinks{by: map[string]*fileLink{}, now: time.Now} }

// add makes a link to path: "/file/<token>/<name>".
func (l *fileLinks) add(path string) (string, error) {
	token, err := randomKey()
	if err != nil {
		return "", err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	oldest := ""
	for t, x := range l.by {
		if l.now().Sub(x.used) > linkIdle {
			delete(l.by, t)
		} else if oldest == "" || x.used.Before(l.by[oldest].used) {
			oldest = t
		}
	}
	if len(l.by) >= maxLinks {
		delete(l.by, oldest)
	}
	l.by[token] = &fileLink{path: path, used: l.now()}
	return "/file/" + token + "/" + url.PathEscape(filepath.Base(path)), nil
}

func (l *fileLinks) find(token string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	x := l.by[token]
	if x == nil || l.now().Sub(x.used) > linkIdle {
		return ""
	}
	x.used = l.now()
	return x.path
}

// touch keeps a link alive while its file goes out.
func (l *fileLinks) touch(token string) {
	l.mu.Lock()
	if x := l.by[token]; x != nil {
		x.used = l.now()
	}
	l.mu.Unlock()
}

// inlineKinds are the files a browser may show itself (?play). The kind is
// said here: a site decides what a file is called, and nothing it made may
// run as a page of this address.
var inlineKinds = map[string]string{
	".mp4": "video/mp4", ".m4v": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm", ".mkv": "video/x-matroska",
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".opus": "audio/ogg", ".ogg": "audio/ogg", ".flac": "audio/flac", ".wav": "audio/wav", ".aac": "audio/aac",
}

func (l *fileLinks) serve(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	path := l.find(token)
	if path == "" {
		http.Error(w, "This link is no longer valid. Open the page again.\nDieser Link gilt nicht mehr. Öffne die Seite noch einmal.", http.StatusNotFound)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		http.Error(w, "The file is no longer there.\nDie Datei ist nicht mehr da.", http.StatusNotFound)
		return
	}
	defer f.Close() // read only
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		http.Error(w, "This is not a file.", http.StatusNotFound)
		return
	}
	defer l.touch(token)
	kind, inline := inlineKinds[strings.ToLower(filepath.Ext(path))]
	how := "attachment"
	if !inline {
		kind = "application/octet-stream"
	} else if r.URL.Query().Has("play") {
		how = "inline"
	}
	h := w.Header()
	h.Set("Content-Type", kind)
	h.Set("Content-Disposition", mime.FormatMediaType(how, map[string]string{"filename": filepath.Base(path)}))
	h.Set("Content-Security-Policy", "default-src 'none'; media-src 'self'; style-src 'unsafe-inline'; sandbox")
	h.Set("Cache-Control", "private, no-store")
	h.Set("ETag", `"`+hashToken(token)[:16]+`"`) // so an interrupted download goes on
	http.ServeContent(w, r, filepath.Base(path), st.ModTime(), f)
}

// FileLink is the way to a finished file for the browser: play it there
// (play) or save it on the device.
func (a *App) FileLink(id string, index int, play bool) (string, error) {
	path, err := a.jobFile(id, index)
	if err != nil {
		return "", a.uiError(err)
	}
	if _, err := os.Stat(path); err != nil {
		return "", a.uiError(userError(err, "The file is no longer there", "It was moved, renamed or deleted after the download."))
	}
	link, err := a.links.add(path)
	if err != nil {
		return "", a.uiError(err)
	}
	if play {
		if inlineKinds[strings.ToLower(filepath.Ext(path))] == "" {
			return "", a.uiError(userError(errors.New("not playable: "+filepath.Ext(path)), "A browser cannot play this file", "Download it to this device instead."))
		}
		link += "?play"
	}
	return link, nil
}

// DeleteFiles removes the files of a finished download from the disk and
// the download from the list. Only files the job itself reported.
func (a *App) DeleteFiles(id string) error {
	for _, j := range a.queue.List() {
		if j.ID != id {
			continue
		}
		if !isFinished(j.Status) {
			return a.uiError(userError(errors.New("job runs"), "This download still runs", "Stop it first."))
		}
		for _, f := range j.Files {
			if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
				return a.uiError(userError(err, "The file could not be deleted", f))
			}
		}
		a.logger.Info("files deleted", "job", id, "files", len(j.Files))
		a.queue.Remove(id)
		a.emit("space", a.Space())
		return nil
	}
	return a.uiError(userError(errors.New("unknown job "+id), "This download is no longer in the list", ""))
}
