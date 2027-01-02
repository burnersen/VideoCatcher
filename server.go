// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// The page and how it talks to the program. There are two doors with the
// same page behind them:
//
//   - the page of this computer: 127.0.0.1:<port>, opened by the program
//     itself (guard.go). It may do everything.
//   - the page for other devices, only on a server: behind a web server with
//     HTTPS, with a password (signin.go). It may do what makes sense from
//     afar and is safe there: no programs are opened, nothing is switched
//     off, and only the folder of the downloads is reached (pageMethods).
//
// The page calls the methods of App through POST /api/call/<Method> with
// its arguments as a JSON list (bridge.js), and hears events through
// /api/events (events.go).

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"path"
	"reflect"
	"strings"
	"time"
)

//go:embed all:frontend/dist
var assets embed.FS

const maxCallBytes = 6 << 20 // the largest is a cookies.txt (logins.go)

// pageMethods is every method a page may call; true: also the page of
// another device. A method that is not here cannot be reached at all.
var pageMethods = map[string]bool{
	"Initial": true, "Probe": true, "Preview": true, "Add": true, "AddList": true, "Known": true, "Jobs": true,
	"StartNext": true, "RetryFailed": true, "Cancel": true, "Pause": true, "Resume": true, "PauseAll": true, "ResumeAll": true,
	"Retry": true, "Confirm": true, "AnswerThere": true, "Remove": true, "ClearFinished": true, "JobReport": true,
	"SaveSettings": true, "SetSpeed": true, "CheckUpdates": true, "SetAfterAll": true, "AbortAfterAll": true,
	"RepairList": true, "RepairAdd": true, "RepairStart": true, "RepairStop": true, "RepairClear": true,
	"Browse": true, "MakeFolder": true, "FileLink": true, "DeleteFiles": true, "Space": true,
	"InstallUpdate": true, "Send": true, "ClearLog": true, "Restart": true, "Logins": true, "SaveLogins": true, "DeleteLogin": true,

	"ShowFile": false, "OpenFile": false, "OpenFolder": false, "RepairShow": false,
	"BrowserLinks": false, "SetBrowserLinks": false, "BrowserExtension": false, "SetBrowserExtension": false,
	"Autostart": false, "SetAutostart": false, "OldSettings": false, "TakeOldSettings": false,
	"SetTrayTexts": false, "Quit": false, "NewServerPassword": false,
}

// callMethod calls one method of target with the JSON list args.
func callMethod(target any, remote bool, name string, args []byte) (any, error) {
	far, known := pageMethods[name]
	if !known || remote && !far {
		return nil, errNoMethod
	}
	m := reflect.ValueOf(target).MethodByName(name)
	if !m.IsValid() {
		return nil, errNoMethod // TestPageMethodsExist
	}
	var raw []json.RawMessage
	if err := json.Unmarshal(args, &raw); err != nil {
		return nil, fmt.Errorf("%w: %w", errBadCall, err)
	}
	t := m.Type()
	if len(raw) != t.NumIn() {
		return nil, fmt.Errorf("%w: %d arguments, %d expected", errBadCall, len(raw), t.NumIn())
	}
	in := make([]reflect.Value, t.NumIn())
	for i := range in {
		v := reflect.New(t.In(i))
		if err := json.Unmarshal(raw[i], v.Interface()); err != nil {
			return nil, fmt.Errorf("%w: argument %d: %w", errBadCall, i+1, err)
		}
		in[i] = v.Elem()
	}
	var value any
	for _, out := range m.Call(in) {
		if err, ok := out.Interface().(error); ok {
			return nil, pageError{err}
		} else if out.Type() != reflect.TypeFor[error]() {
			value = out.Interface()
		}
	}
	return value, nil
}

var (
	errNoMethod = errors.New("no such method")
	errBadCall  = errors.New("wrong arguments")
)

// pageError is an error of a method, with a text for the user (uiError).
type pageError struct{ error }

// serveCall answers POST /api/call/{method}.
func serveCall(target any, remote bool, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("method")
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxCallBytes))
		if err != nil {
			http.Error(w, "The request is too large.", http.StatusRequestEntityTooLarge)
			return
		}
		value, err := callMethod(target, remote, name, body)
		var pe pageError
		switch {
		case errors.As(err, &pe):
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": pe.Error()})
		case err != nil:
			logger.Warn("call refused", "method", clip(name, 40), "remote", remote, "err", err)
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "The page and the program do not fit together.\nReload the page."})
		default:
			writeJSON(w, http.StatusOK, map[string]any{"value": value})
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v) // ignore: the browser may be gone
}

// pageHeaders: what the browser is told with every answer. Pictures come
// from the video sites; scripts and everything else only from here, so a
// title that slipped through as markup still could do nothing.
func pageHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' https: data:; style-src 'self' 'unsafe-inline'; "+
			"object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// publicAssets need no key and no password: a bookmark, the home screen of
// a phone and the page with the password ask for them.
var publicAssets = map[string]bool{
	"/favicon.ico": true, "/icon-192.png": true, "/icon-512.png": true, "/icon-maskable-512.png": true, "/apple-touch-icon.png": true,
	"/manifest.webmanifest": true, "/signin.js": true, "/signin.css": true, "/passkey.js": true,
}

func publicAsset(r *http.Request) bool {
	return publicAssets[r.URL.Path] && (r.Method == http.MethodGet || r.Method == http.MethodHead)
}

// serveAsset gives the files of the page. They are asked for anew each
// time (no-cache with the version as mark), so an update shows at once.
func serveAsset(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}
	serveFileOfPage(w, r, name, http.StatusOK)
}

func serveFileOfPage(w http.ResponseWriter, r *http.Request, name string, status int) {
	data, err := fs.ReadFile(assets, "frontend/dist/"+name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	kinds := map[string]string{".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8",
		".png": "image/png", ".ico": "image/x-icon", ".svg": "image/svg+xml", ".webmanifest": "application/manifest+json"}
	kind := kinds[path.Ext(name)]
	if kind == "" {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", kind) // said here: Windows can have other ideas about .js in its registry
	h.Set("Cache-Control", "no-cache")
	if version != "dev" && status == http.StatusOK {
		mark := `"` + version + `"`
		h.Set("ETag", mark)
		if r.Header.Get("If-None-Match") == mark {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	w.WriteHeader(status)
	w.Write(data) // ignore: the browser may be gone
}

// serveClosedDoor is what a browser sees that was not let in by the program.
func serveClosedDoor(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	fmt.Fprintf(w, `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">`+ // ignore: the browser may be gone
		`<title>%[1]s</title><link rel="icon" href="/favicon.ico"><link rel="stylesheet" href="/signin.css"></head><body><main><h1>%[1]s</h1>`+
		`<p>%[1]s could not see that this browser is yours. Choose this browser in the settings and click the icon of %[1]s, or start %[1]s again: it opens the page itself.</p>`+
		`<p lang="de">%[1]s konnte nicht erkennen, dass dieser Browser dir gehört. Wähl diesen Browser in den Einstellungen und klick auf das Symbol von %[1]s, oder starte %[1]s noch einmal: Dann öffnet es die Seite selbst.</p>`+
		`</main></body></html>`, displayName)
}

// localHandler is the page of this computer.
func (a *App) localHandler(g *guard) http.Handler {
	mux := http.NewServeMux()
	call := requireJSON(serveCall(a, false, a.logger))
	mux.HandleFunc("POST /api/call/{method}", func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r, false) {
			http.Error(w, "Forbidden.", http.StatusForbidden)
			return
		}
		call(w, r)
	})
	mux.HandleFunc("POST /api/tries", requireJSON(func(w http.ResponseWriter, r *http.Request) {
		if a.signIn == nil || !sameOrigin(r, false) {
			http.Error(w, "Forbidden.", http.StatusForbidden)
			return
		}
		a.signIn.serveTries(w, r, GateLine{})
	}))
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) { a.pages.serve(w, r, false, nil) })
	mux.HandleFunc("GET /file/{token}/{name}", a.links.serve)
	mux.HandleFunc("GET /", serveAsset)
	return pageHeaders(g.wrap(mux))
}

// newHTTPServer: no limit for the whole answer (films take their time), but
// for everything a slow or broken visitor could hold open.
func newHTTPServer(h http.Handler, logger *slog.Logger) *http.Server {
	return &http.Server{Handler: oldCookies(h), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute,
		MaxHeaderBytes: 32 << 10, ErrorLog: slog.NewLogLogger(logger.Handler(), slog.LevelDebug)}
}

// listenLocal takes the port of the settings, or any free one when another
// program has it: the page then still opens, only a bookmark does not fit.
func listenLocal(port int, logger *slog.Logger) (net.Listener, int, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		logger.Warn("port taken, using another one", "port", port, "err", err)
		if ln, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			return nil, 0, fmt.Errorf("open a port for the page: %w", err)
		}
	}
	return ln, ln.Addr().(*net.TCPAddr).Port, nil
}
