// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// Who may use the page at this computer (kit 08 S6, the block "webguard",
// in the form of CryptCentral). The page can start downloads and change
// settings, so no other web page and no other user of this computer may
// reach it:
//
//   - The server listens on 127.0.0.1 only, and the Host header must say so
//     (against DNS rebinding).
//   - Every request needs the key: 32 random bytes in a file only this user
//     can read, kept by the browser in a cookie (HttpOnly, SameSite=Strict).
//     It survives restarts, so a bookmark or the installed app goes on.
//   - The browser gets the cookie with a ticket in the address the program
//     opens. A ticket works once and for a minute: what stays in the history
//     or can be seen in the list of processes opens nothing.
//   - A browser without the key gets it when it opens the page itself and
//     belongs to this user: the system says whose program made the
//     connection (peer_*.go). So the plain address works in every browser
//     (the user's wish), as a bookmark too. Such a program could read the
//     file with the key anyway; other users and other web pages stay out.
//   - Changing requests are POST with JSON from this very page.

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	keyBytes   = 32
	cookieDays = 400 // the longest Chrome keeps one
	ticketTime = time.Minute
)

type guard struct {
	port   int
	key    string
	cookie string
	mine   func(r *http.Request) bool // a program of this user asks (tests set their own)

	mu      sync.Mutex
	tickets map[string]time.Time
}

func randomKey() (string, error) {
	b := make([]byte, keyBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("make a key: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// loadGuard reads the key from keyFile, or makes one and saves it.
func loadGuard(keyFile string, port int) (*guard, error) {
	raw, err := os.ReadFile(keyFile)
	key := strings.TrimSpace(string(raw))
	switch {
	case errors.Is(err, fs.ErrNotExist) || err == nil && len(key) != 2*keyBytes:
		if key, err = randomKey(); err != nil {
			return nil, err
		}
		if err := writeFileAtomic(keyFile, []byte(key), 0o600); err != nil {
			return nil, fmt.Errorf("save the key of the page: %w", err)
		}
	case err != nil:
		return nil, fmt.Errorf("read the key of the page: %w", err)
	}
	g := &guard{port: port, key: key, cookie: fmt.Sprintf("vc_%d", port), tickets: map[string]time.Time{}}
	g.mine = g.fromThisUser
	return g, nil
}

// Address is the page as a bookmark: it stays the same.
func (g *guard) Address() string { return fmt.Sprintf("http://127.0.0.1:%d/", g.port) }

// fromThisUser: the request comes straight from a program of this user. What
// another program passes on (a proxy) is not from its user.
func (g *guard) fromThisUser(r *http.Request) bool {
	for _, h := range []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Real-Ip", "Via"} {
		if r.Header.Get(h) != "" {
			return false
		}
	}
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	return err == nil && peer.Addr().Unmap().IsLoopback() && sameUser(peer, g.port)
}

func (g *guard) giveKey(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: g.cookie, Value: g.key, Path: "/", MaxAge: cookieDays * 24 * 3600,
		HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

// PageURL is an address that opens the page once, within a minute.
func (g *guard) PageURL() (string, error) {
	t, err := randomKey()
	if err != nil {
		return "", err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for k, until := range g.tickets {
		if time.Now().After(until) {
			delete(g.tickets, k)
		}
	}
	g.tickets[t] = time.Now().Add(ticketTime)
	return fmt.Sprintf("http://127.0.0.1:%d/?t=%s", g.port, t), nil
}

func (g *guard) useTicket(t string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	until, ok := g.tickets[t]
	delete(g.tickets, t)
	return ok && time.Now().Before(until)
}

func (g *guard) hostOK(host string) bool {
	return host == fmt.Sprintf("127.0.0.1:%d", g.port) || host == fmt.Sprintf("localhost:%d", g.port)
}

func (g *guard) keyOK(k string) bool { return sameKey(k, g.key) }

func sameKey(a, b string) bool {
	return b != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// wrap stands in front of the whole mux, so no route can be forgotten.
func (g *guard) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !g.hostOK(r.Host) {
			http.Error(w, "Forbidden: unknown host name.", http.StatusForbidden)
			return
		}
		if t := r.URL.Query().Get("t"); t != "" && r.Method == http.MethodGet && r.URL.Path == "/" {
			if g.useTicket(t) {
				g.giveKey(w)
			}
			// Without the ticket in the address. A used one (the page
			// loaded again) is no harm when the cookie is there.
			w.Header().Set("Cache-Control", "no-store")
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		c, err := r.Cookie(g.cookie)
		if (err != nil || !g.keyOK(c.Value)) && !publicAsset(r) {
			w.Header().Set("Cache-Control", "no-store")
			if r.URL.Path == "/" {
				if r.Method == http.MethodGet && g.mine(r) {
					g.giveKey(w)
					next.ServeHTTP(w, r)
					return
				}
				serveClosedDoor(w)
				return
			}
			http.Error(w, "Open the page from the program.", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// sameOrigin: a changing request must come from the page at this address.
// secure says whether the browser came over HTTPS.
func sameOrigin(r *http.Request, secure bool) bool {
	o := r.Header.Get("Origin")
	if o == "" || o == "null" {
		return r.Header.Get("Sec-Fetch-Site") == "same-origin"
	}
	scheme := "http://"
	if secure {
		scheme = "https://"
	}
	return strings.EqualFold(o, scheme+r.Host)
}

// requireJSON lets changing requests through only as POST with JSON.
func requireJSON(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
			http.Error(w, "Send JSON.", http.StatusUnsupportedMediaType)
			return
		}
		next(w, r)
	}
}

func isLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
