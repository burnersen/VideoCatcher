// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// Videos the browser extension sends straight to a server ("My server" in
// its window) instead of to the program on the same computer: the same
// messages and answers as over native messaging (nativehost.go), as JSON
// over HTTPS. The server then loads the video itself.
//
// The extension holds no key. Its browser has to be signed in at the page of
// the server (signin.go); the session cookie of that page is what counts.
// Another web page cannot use it: browsers name the origin of a request, and
// only extensions get through here.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// farCan is what "ping" answers in Can (hostCan is that of the helper).
// A recording needs the helper: its pieces are written while it runs.
var farCan = []string{"check", "height", "others", "keep"}

const maxFarFolders = 200

// fromExtension says whether a request comes from an extension. Chrome names
// ours; Firefox gives every installation an ID of its own that nobody knows
// before. An extension without the right for the address of this server gets
// no further either way: the browser asks here first whether it may send JSON
// (CORS), and nobody says yes.
func fromExtension(r *http.Request) bool {
	o := r.Header.Get("Origin")
	return strings.HasPrefix(o, "moz-extension://") ||
		slices.ContainsFunc(hostIDs, func(id hostID) bool { return o == "chrome-extension://"+id.chrome })
}

// serveExtension answers one message of the extension. The caller has checked
// where it comes from and that its browser is signed in.
func (a *App) serveExtension(w http.ResponseWriter, r *http.Request) {
	var m nativeMessage
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxNativeMessage)).Decode(&m); err != nil {
		writeJSON(w, http.StatusBadRequest, nativeReply{Error: "the message is not JSON or too long", Code: "bad-message"})
		return
	}
	writeJSON(w, http.StatusOK, a.answerExtension(r.Context(), m))
}

func (a *App) answerExtension(ctx context.Context, m nativeMessage) nativeReply {
	defaults := func() DownloadOptions {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.cfg.Defaults
	}
	switch m.Type {
	case "ping":
		return nativeReply{OK: true, Version: version, Can: farCan, Quality: defaults().Quality, Folders: a.foldersInside()}
	case "check", "add":
	default:
		return nativeReply{Error: fmt.Sprintf("not possible on a server: %q", clip(m.Type, 40)), Code: "bad-message"}
	}
	link, err := checkURL(m.URL)
	if err != nil {
		return nativeReply{Error: err.Error(), Code: "bad-link"}
	}
	req := m.asRequest(link)
	if m.Type == "check" {
		began := time.Now()
		res := a.checks.check(ctx, req, defaults())
		a.logger.Info("check for the extension", "host", hostOf(link), "state", res.State, "by", res.By, "why", res.Why, "took", fmt.Sprintf("%.1fs", time.Since(began).Seconds()))
		return nativeReply{OK: true, Version: version, Check: &res}
	}
	if m.Folder != "" {
		// Only one of those "ping" named: a name, never a path.
		if !slices.Contains(a.foldersInside(), m.Folder) {
			return nativeReply{Error: "no such folder: " + clip(m.Folder, 100), Code: "no-folder"}
		}
		req.outputDir = filepath.Join(a.downloadDir(), m.Folder)
	}
	a.intake.unpack(&req)
	if _, err := a.take(req); err != nil {
		a.logError(err) // on the page of the server too
		return nativeReply{Error: firstLine(errorText(err)), Code: "refused"}
	}
	a.logger.Info("sent by the extension", "host", hostOf(link))
	return nativeReply{OK: true, Version: version}
}

// foldersInside are the folders right below the one for downloads, for the
// choice in the extension.
func (a *App) foldersInside() []string {
	root := a.downloadDir()
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil // not made yet, or not there: then there is no choice
	}
	var names []string
	for _, e := range entries {
		// A real folder; a link could lead anywhere.
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && len(names) < maxFarFolders {
			names = append(names, e.Name())
		}
	}
	return names
}
