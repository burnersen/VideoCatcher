// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// The page for other devices: a second address (setting serverAddress) for
// a server. It is only ever on this computer itself (127.0.0.1); a web
// server in front of it (Caddy, set up by linux/setup.sh) brings HTTPS.
//
// The checks, from the outside in:
//
//   - The request comes from this computer's web server and says that the
//     device used HTTPS. The password never goes over an open line.
//   - The Host is one of the names in serverHosts.
//   - One password, kept as Argon2id hash. Wrong tries are slowed down, per
//     device and in all, and written to the log for fail2ban
//     ("sign-in refused client=...").
//   - Or a passkey in the place of password and second step (passkeydoor.go).
//   - A session: a random cookie (HttpOnly, Secure, SameSite=Lax: the
//     bookmark of a phone comes from another site and only opens the page,
//     send.go), kept here only as SHA-256; it ends after 30 days without use, by signing
//     out, or when the password changes.
//   - Changing requests come from the page itself (Origin) and are JSON; one
//     address is for the browser extension (extension.go).
//   - Only the methods marked for it (pageMethods), and only the folder of
//     the downloads (folders.go).

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const (
	sessionCookie  = "vc2_session"
	sessionIdle    = 30 * 24 * time.Hour
	maxSessions    = 100
	minPassword    = 10
	maxPassword    = 200
	maxUser        = 60
	argonTime      = 3
	argonMemory    = 64 << 10 // KB
	argonThreads   = 2
	signInFormat   = 1
	sessionSaveGap = time.Hour // how often "last used" is written to the disk
)

// signInFile is what is kept: the password as hash, the signed-in devices
// as hashes of their cookies with the time of their last use.
type signInFile struct {
	Format   int              `json:"format"`
	User     string           `json:"user,omitempty"` // empty: every name is taken (before beta 9 none was asked for)
	Salt     string           `json:"salt"`
	Hash     string           `json:"hash"`
	Sessions map[string]int64 `json:"sessions"`
	Second   secondStep       `json:"second"`             // totp.go
	Passkeys []Passkey        `json:"passkeys,omitempty"` // passkeydoor.go; public keys, no secrets
}

type signIn struct {
	path   string
	seal   sealer
	mu     sync.Mutex
	f      signInFile
	stamp  time.Time // of the file as it was read, so a new password counts at once
	saved  time.Time
	now    func() time.Time
	brakes map[string]*brake
	all    *brake
	hash1  chan struct{} // one Argon2 at a time: each takes 64 MB

	pending      string // the secret of a second step that is being set up (totp.go)
	pendingSince time.Time

	challenges map[string]passkeyChallenge // passkeydoor.go
}

func signInPath(dataDir string) string { return filepath.Join(dataDir, "signin.json") }

func newSignIn(dataDir string) *signIn {
	s := &signIn{path: signInPath(dataDir), seal: newSealer(dataDir), now: time.Now, brakes: map[string]*brake{}, all: newBrake(100), hash1: make(chan struct{}, 1)}
	return s
}

func hashPassword(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, 32)
}

// setPassword keeps a new password; every device has to sign in again. The
// second step stays, unless secondOff says that it goes.
func setPassword(dataDir, password string, secondOff bool) error {
	return newSignIn(dataDir).change("", password, secondOff)
}

// newSignInFile is a file with this password and nobody signed in.
func newSignInFile(password string) (signInFile, error) {
	n := utf8.RuneCountInString(password)
	if n < minPassword || len(password) > maxPassword || strings.ContainsAny(password, "\r\n\x00") {
		return signInFile{}, userError(fmt.Errorf("password of %d characters", n), fmt.Sprintf("The password must have at least %d characters", minPassword), "A few words in a row are easy to remember and hard to guess.")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return signInFile{}, fmt.Errorf("make a salt: %w", err)
	}
	return signInFile{Format: signInFormat, Salt: base64.StdEncoding.EncodeToString(salt),
		Hash: base64.StdEncoding.EncodeToString(hashPassword(password, salt)), Sessions: map[string]int64{}}, nil
}

func saveSignIn(path string, f signInFile) error {
	raw, err := json.Marshal(f)
	if err != nil {
		return fmt.Errorf("encode sign-in: %w", err)
	}
	return writeFileAtomic(path, raw, 0o600)
}

// readLocked takes the file when it is new: "videocatcher-v2 password"
// writes it while the program runs.
func (s *signIn) readLocked() error {
	st, err := os.Stat(s.path)
	if err != nil {
		s.f, s.stamp = signInFile{}, time.Time{}
		return err
	}
	if st.ModTime().Equal(s.stamp) {
		return nil
	}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}
	var f signInFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return fmt.Errorf("read %s: %w", s.path, err)
	}
	if f.Format != signInFormat {
		return fmt.Errorf("%s has format %d", s.path, f.Format)
	}
	if f.Sessions == nil {
		f.Sessions = map[string]int64{}
	}
	s.f, s.stamp = f, st.ModTime()
	return nil
}

func (s *signIn) saveLocked() error {
	if err := saveSignIn(s.path, s.f); err != nil {
		return err
	}
	if st, err := os.Stat(s.path); err == nil {
		s.stamp = st.ModTime()
	}
	s.saved = s.now()
	return nil
}

// userName is the name to sign in with, or "" when every one is taken.
func (s *signIn) userName() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.readLocked() // ignore: without a file there is no name, and signing in says what is wrong
	return s.f.User
}

// check compares name and password. The answer does not tell which of the
// two was wrong, not by its time either.
func (s *signIn) check(user, password string) error {
	s.mu.Lock()
	err := s.readLocked()
	known := s.f.User == "" || strings.EqualFold(s.f.User, strings.TrimSpace(user))
	salt, err1 := base64.StdEncoding.DecodeString(s.f.Salt)
	want, err2 := base64.StdEncoding.DecodeString(s.f.Hash)
	s.mu.Unlock()
	if err = errors.Join(err, err1, err2); err != nil || len(want) != 32 || len(salt) < 8 {
		return errors.Join(errNoPassword, err)
	}
	s.hash1 <- struct{}{}
	got := hashPassword(password, salt)
	<-s.hash1
	if subtle.ConstantTimeCompare(got, want) != 1 || !known {
		return errWrongPassword
	}
	return nil
}

var (
	errNoPassword    = errors.New("no password is set")
	errWrongPassword = errors.New("wrong password")
)

func hashToken(t string) string {
	sum := sha256.Sum256([]byte(t))
	return hex.EncodeToString(sum[:])
}

// change keeps a new password, and a new name unless user is empty. Every session ends, also the one that asks:
// the caller starts a new one for it.
func (s *signIn) change(user, password string, secondOff bool) error {
	user = strings.TrimSpace(user)
	if utf8.RuneCountInString(user) > maxUser || strings.ContainsFunc(user, unicode.IsControl) {
		return userError(errors.New("bad user name"), fmt.Sprintf("The user name may have at most %d characters", maxUser), "Choose a shorter one.")
	}
	s.hash1 <- struct{}{}
	f, err := newSignInFile(password)
	<-s.hash1
	if err != nil {
		return err
	}
	// Under the lock, or the note of a last use writes the old one back.
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.readLocked(); err != nil && !errors.Is(err, fs.ErrNotExist) && !secondOff {
		return err // a damaged file: only who gives up the second step writes over it
	}
	if !secondOff {
		f.Second, f.Passkeys = s.f.Second, s.f.Passkeys // else the phone is gone: its passkey goes too
	}
	if f.User = user; user == "" {
		f.User = s.f.User
	}
	s.f = f
	return s.saveLocked()
}

func (s *signIn) start(w http.ResponseWriter) error {
	token, err := randomKey()
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.readLocked(); err != nil {
		return err
	}
	oldest, when := "", int64(math.MaxInt64)
	for h, last := range s.f.Sessions {
		if s.now().Sub(time.Unix(last, 0)) > sessionIdle {
			delete(s.f.Sessions, h)
		} else if last < when {
			oldest, when = h, last
		}
	}
	if len(s.f.Sessions) >= maxSessions {
		delete(s.f.Sessions, oldest)
	}
	s.f.Sessions[hashToken(token)] = s.now().Unix()
	if err := s.saveLocked(); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/", HttpOnly: true, Secure: true,
		SameSite: http.SameSiteLaxMode, MaxAge: int(sessionIdle / time.Second)})
	return nil
}

func (s *signIn) valid(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	h := hashToken(c.Value)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readLocked() != nil {
		return false
	}
	last, ok := s.f.Sessions[h]
	if !ok || s.now().Sub(time.Unix(last, 0)) > sessionIdle {
		return false
	}
	s.f.Sessions[h] = s.now().Unix()
	if s.now().Sub(s.saved) > sessionSaveGap {
		_ = s.saveLocked() // ignore: only the time of the last use; written again in an hour
	}
	return true
}

func (s *signIn) end(w http.ResponseWriter, r *http.Request) error {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: -1})
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return nil // nobody was signed in
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.readLocked(); err != nil {
		return err
	}
	delete(s.f.Sessions, hashToken(c.Value))
	return s.saveLocked()
}

// brakeFor is the brake of one device.
func (s *signIn) brakeFor(client string) *brake {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.brakes) > 10000 { // never grows without end
		s.brakes = map[string]*brake{}
	}
	b := s.brakes[client]
	if b == nil {
		b = newBrake(4)
		s.brakes[client] = b
	}
	return b
}

// brake slows down guessing: after some free tries each wrong one doubles
// the wait, up to five minutes. A try counts as wrong until it proved right
// (take), so many at the same moment get no further than one after the other.
type brake struct {
	mu    sync.Mutex
	free  int
	fails int
	until time.Time
	now   func() time.Time
}

func newBrake(free int) *brake { return &brake{free: free, now: time.Now} }

// take is one try; wait > 0: not yet.
func (b *brake) take() (wait time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if d := b.until.Sub(b.now()); d > 0 {
		return d
	}
	b.fails++
	if over := b.fails - b.free; over > 0 {
		b.until = b.now().Add(min(5*time.Minute, time.Duration(1<<min(over, 10))*time.Second))
	}
	return 0
}

// undo takes one try back that was not wrong.
func (b *brake) undo() {
	b.mu.Lock()
	b.fails, b.until = max(0, b.fails-1), time.Time{}
	b.mu.Unlock()
}

func (b *brake) right() {
	b.mu.Lock()
	b.fails, b.until = 0, time.Time{}
	b.mu.Unlock()
}

// farDoor is the page for other devices.
type farDoor struct {
	a     *App
	hosts []string
	in    *signIn
}

func (d *farDoor) hostOK(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	for _, name := range d.hosts {
		if strings.EqualFold(strings.TrimSuffix(host, "."), name) {
			return true
		}
	}
	return false
}

// client is the address of the device as the web server in front says it:
// the last entry, the only one a visitor cannot make up.
func (d *farDoor) client(r *http.Request) string {
	parts := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	if ip := net.ParseIP(strings.TrimSpace(parts[len(parts)-1])); ip != nil {
		return ip.String()
	}
	return "unknown"
}

func (d *farDoor) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/signin", requireJSON(d.signIn))
	mux.HandleFunc("POST /api/signout", requireJSON(func(w http.ResponseWriter, r *http.Request) {
		if err := d.in.end(w, r); err != nil {
			d.a.logger.Warn("sign out", "err", err)
		}
		writeJSON(w, http.StatusOK, map[string]any{})
	}))
	mux.HandleFunc("POST /api/passkey", requireJSON(d.signInPasskey))
	mux.HandleFunc("POST /api/passkeys", d.signedIn(requireJSON(d.passkeys)))
	mux.HandleFunc("POST /api/second", d.signedIn(requireJSON(d.second)))
	mux.HandleFunc("POST /api/password", d.signedIn(requireJSON(d.newPassword)))
	mux.HandleFunc("POST /api/phones", d.signedIn(requireJSON(d.phones)))
	mux.HandleFunc("GET /file/{token}/{name}", d.a.links.serve) // the token is the key (filelinks.go)
	mux.HandleFunc("POST /api/call/{method}", d.signedIn(requireJSON(serveCall(remotePage{d.a}, true, d.a.logger))))
	mux.HandleFunc("POST /api/extension", d.signedIn(requireJSON(d.a.serveExtension)))
	mux.HandleFunc("GET /api/events", d.signedIn(func(w http.ResponseWriter, r *http.Request) {
		d.a.pages.serve(w, r, true, func() bool { return d.in.valid(r) })
	}))
	mux.HandleFunc("GET "+userScriptPath, serveUserScript) // without the sign-in
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if !publicAsset(r) && !d.in.valid(r) {
			w.Header().Set("Cache-Control", "no-store")
			if r.URL.Path != "/" {
				http.Error(w, "Please sign in.", http.StatusUnauthorized)
				return
			}
			serveFileOfPage(w, r, "signin.html", http.StatusUnauthorized)
			return
		}
		serveAsset(w, r)
	})
	return pageHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case !isLoopback(r.RemoteAddr) || !strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"):
			http.Error(w, "This address works only through a web server with HTTPS on the same computer.", http.StatusForbidden)
		case !d.hostOK(r.Host):
			http.Error(w, "Forbidden: unknown host name.", http.StatusForbidden)
		case r.Method != http.MethodGet && r.Method != http.MethodHead && !sameOrigin(r, true) && !(r.URL.Path == "/api/extension" && fromExtension(r)):
			http.Error(w, "Forbidden.", http.StatusForbidden)
		default:
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
			mux.ServeHTTP(w, r)
		}
	}))
}

func (d *farDoor) signedIn(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !d.in.valid(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Please sign in."})
			return
		}
		next(w, r)
	}
}

func (d *farDoor) signIn(w http.ResponseWriter, r *http.Request) {
	var ask struct {
		User     string `json:"user"`
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&ask); err != nil || len(ask.Password) > maxPassword || len(ask.Code) > 40 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "wrong"})
		return
	}
	if !d.knows(w, r, ask.User, ask.Password, &ask.Code, http.StatusUnauthorized) {
		return
	}
	if err := d.in.start(w); err != nil {
		d.a.logger.Error("sign-in", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"code": "error"})
		return
	}
	d.a.logger.Info("signed in", "client", d.client(r))
	writeJSON(w, http.StatusOK, map[string]any{})
}

// newPassword changes the password from the page. The old one is asked for
// again, with the same brakes: a device left open must not be enough.
func (d *farDoor) newPassword(w http.ResponseWriter, r *http.Request) {
	var ask struct {
		User string `json:"user"`
		Old  string `json:"old"`
		New  string `json:"new"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&ask); err != nil || len(ask.Old) > maxPassword {
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "wrong"})
		return
	}
	// Not 401: the page takes that for the end of its session.
	if !d.knows(w, r, d.in.userName(), ask.Old, nil, http.StatusForbidden) {
		return
	}
	err := d.in.change(ask.User, ask.New, false)
	if ue := (*UserError)(nil); errors.As(err, &ue) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "bad"})
		return
	}
	if err == nil {
		err = d.in.start(w)
	}
	if err != nil {
		d.a.logger.Error("new password", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"code": "error"})
		return
	}
	d.a.logger.Info("password changed, every other device is signed out", "client", d.client(r))
	writeJSON(w, http.StatusOK, map[string]any{})
}

// knows checks the name and the password a device gives and, unless code is nil, the
// second step (totp.go), slowed down after wrong tries; if something is not
// right, the answer is written, with status for a wrong one.
func (d *farDoor) knows(w http.ResponseWriter, r *http.Request, user, password string, code *string, status int) bool {
	client := d.client(r)
	mine := d.in.brakeFor(client)
	wait := mine.take()
	if wait == 0 {
		wait = d.in.all.take()
	}
	if wait > 0 {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"code": "wait", "seconds": int(wait.Seconds()) + 1})
		return false
	}
	err := d.in.check(user, password)
	if err == nil && code != nil {
		err = d.in.checkCode(*code)
	}
	switch {
	case errors.Is(err, errNeedsCode):
		// Not a wrong try, but none that proves anything either.
		mine.undo()
		d.in.all.undo()
		writeJSON(w, status, map[string]string{"code": "code"})
		return false
	case errors.Is(err, errWrongCode):
		if errors.Is(err, errSealed) {
			d.a.logger.Error("the second step takes only spare codes", "err", err)
		}
		d.a.logger.Warn("sign-in refused client=" + client)
		writeJSON(w, status, map[string]string{"code": "badcode"})
		return false
	case errors.Is(err, errWrongPassword):
		d.a.logger.Warn("sign-in refused client=" + client)
		writeJSON(w, status, map[string]string{"code": "wrong"})
		return false
	case err != nil:
		if !errors.Is(err, fs.ErrNotExist) {
			d.a.logger.Error("sign-in", "err", err)
		}
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"code": "none"})
		return false
	}
	mine.right()
	d.in.all.right()
	return true
}
