// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// The second step of the sign-in (signin.go), only when the user switches it
// on: a code of six digits from an app on the phone (TOTP, RFC 6238, as
// every authenticator app does it), or one of eight spare codes that each
// work once. The secret of the app has to be kept readable, in signin.json
// that only this user can open; the spare codes are kept as hashes.
//
// Whoever has the server itself can always get in again: a new password at
// its own page or with "videocatcher-v2 setup password" can switch the
// second step off (NewServerPassword, passwordCommand).

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // what RFC 6238 and every app use; safe within HMAC
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"rsc.io/qr"
)

const (
	totpStep    = 30 // seconds a code is valid
	spareCodes  = 8
	minSecret   = 10               // bytes, 16 characters: what many programs give out
	pendingTime = 15 * time.Minute // to scan the picture and type the first code
)

var (
	errNeedsCode = errors.New("the second step is on")
	errWrongCode = errors.New("wrong code")
	errBadSecret = errors.New("this is no key for codes of six digits every 30 seconds")
	totpSecrets  = base32.StdEncoding.WithPadding(base32.NoPadding)
)

// secondStep is the part of signin.json for it; no secret: it is off.
type secondStep struct {
	Secret string   `json:"secret,omitempty"`
	Last   int64    `json:"last,omitempty"`  // the step of the last code: each works once
	Spare  []string `json:"spare,omitempty"` // hashes
}

// totpCode is the code of one step of 30 seconds.
func totpCode(secret []byte, step int64) string {
	mac := hmac.New(sha1.New, secret)
	mac.Write(binary.BigEndian.AppendUint64(nil, uint64(step))) // a hash never fails
	sum := mac.Sum(nil)
	at := sum[len(sum)-1] & 15
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[at:])&0x7fffffff%1000000)
}

// totpStepOf is the step the code belongs to, one early or late allowed for
// a clock that is not exact; only steps after last count.
func totpStepOf(secret string, code string, now time.Time, last int64) (int64, bool) {
	raw, err := totpSecrets.DecodeString(secret)
	if err != nil || len(raw) < minSecret {
		return 0, false
	}
	for step := now.Unix()/totpStep - 1; step <= now.Unix()/totpStep+1; step++ {
		if step > last && subtle.ConstantTimeCompare([]byte(totpCode(raw, step)), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

// onlyDigits lets people type a code with the gaps it is shown with.
func onlyDigits(code string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, code)
}

func newSpareCodes() (codes, hashes []string, err error) {
	for range spareCodes {
		n, err := rand.Int(rand.Reader, big.NewInt(1e12))
		if err != nil {
			return nil, nil, fmt.Errorf("make spare codes: %w", err)
		}
		c := fmt.Sprintf("%012d", n)
		codes, hashes = append(codes, c[:4]+" "+c[4:8]+" "+c[8:]), append(hashes, hashToken(c))
	}
	return codes, hashes, nil
}

// checkCode is the second step after the right password; nil when it is off.
// A code that was right is used up.
func (s *signIn) checkCode(code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.readLocked(); err != nil {
		return err
	}
	second := &s.f.Second
	if second.Secret == "" {
		return nil
	}
	if code = onlyDigits(code); code == "" {
		return errNeedsCode
	}
	if step, ok := totpStepOf(second.Secret, code, s.now(), second.Last); ok {
		second.Last = step
		return s.saveLocked()
	}
	for i, h := range second.Spare {
		if subtle.ConstantTimeCompare([]byte(h), []byte(hashToken(code))) == 1 {
			second.Spare = append(second.Spare[:i:i], second.Spare[i+1:]...)
			return s.saveLocked()
		}
	}
	return errWrongCode
}

// secondState says whether it is on and how many spare codes are left.
func (s *signIn) secondState() (on bool, spare int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	err = s.readLocked()
	return s.f.Second.Secret != "", len(s.f.Second.Spare), err
}

// ownSecret reads a key the user brings along (1.0.0-beta.22, the user's wish: one
// entry in the app for several programs; the same in CryptBridge-v2): typed with gaps and in small
// letters, or the whole otpauth link another program gave.
func ownSecret(typed string) (string, error) {
	typed = strings.TrimSpace(typed)
	if u, err := url.Parse(typed); err == nil && strings.EqualFold(u.Scheme, "otpauth") {
		q := u.Query()
		is := func(key, want string) bool { v := q.Get(key); return v == "" || strings.EqualFold(v, want) }
		if !strings.EqualFold(u.Host, "totp") || !is("algorithm", "SHA1") || !is("digits", "6") || !is("period", strconv.Itoa(totpStep)) {
			return "", errBadSecret
		}
		typed = q.Get("secret")
	}
	secret := strings.TrimRight(strings.ToUpper(strings.NewReplacer(" ", "", "-", "", "\u00a0", "").Replace(typed)), "=")
	raw, err := totpSecrets.DecodeString(secret)
	cut := strings.Contains("136", strconv.Itoa(len(secret)%8)) // no whole bytes: a character is missing or too many
	if err != nil || cut || len(raw) < minSecret || len(secret) > 128 || strings.ContainsAny(secret, "\r\n") {
		return "", errBadSecret
	}
	return secret, nil
}

// beginSecond makes a secret, or takes the user's own; it counts only after
// its first code came.
func (s *signIn) beginSecond(own string) (string, error) {
	raw := make([]byte, 20)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("make a secret: %w", err)
	}
	secret := totpSecrets.EncodeToString(raw)
	if own != "" {
		var err error
		if secret, err = ownSecret(own); err != nil {
			return "", err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending, s.pendingSince = secret, s.now()
	return s.pending, nil
}

// switchOn turns the second step on once the app shows the right code. Every
// session ends, as with a new password.
func (s *signIn) switchOn(code string) (spare []string, err error) {
	codes, hashes, err := newSpareCodes()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.readLocked(); err != nil {
		return nil, err
	}
	if s.pending == "" || s.now().Sub(s.pendingSince) > pendingTime || s.f.Second.Secret != "" {
		return nil, errNeedsCode
	}
	step, ok := totpStepOf(s.pending, onlyDigits(code), s.now(), 0)
	if !ok {
		return nil, errWrongCode
	}
	s.f.Second, s.f.Sessions = secondStep{Secret: s.pending, Last: step, Spare: hashes}, map[string]int64{}
	s.pending = ""
	return codes, s.saveLocked()
}

func (s *signIn) switchOff() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.readLocked(); err != nil {
		return err
	}
	s.f.Second = secondStep{}
	return s.saveLocked()
}

// second is what the page asks about the second step: "state", "begin"
// (with the password, and a key of one's own if wanted), "on" (with the first code), "off" (with the password
// and a code).
func (d *farDoor) second(w http.ResponseWriter, r *http.Request) {
	var ask struct{ What, Password, Code, Secret string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&ask); err != nil || len(ask.Password) > maxPassword || len(ask.Code) > 40 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "error"})
		return
	}
	fail := func(err error) {
		d.a.logger.Error("second step", "what", ask.What, "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"code": "error"})
	}
	on, spare, err := d.in.secondState()
	switch {
	case err != nil:
		fail(err)
	case ask.What == "state":
		writeJSON(w, http.StatusOK, map[string]any{"on": on, "spare": spare})
	case ask.What == "begin" && !on:
		if !d.knows(w, r, d.in.userName(), ask.Password, nil, http.StatusForbidden) {
			return
		}
		secret, err := d.in.beginSecond(ask.Secret)
		if errors.Is(err, errBadSecret) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"code": "badkey"})
			return
		}
		if err != nil {
			fail(err)
			return
		}
		link := totpLink(secret, r.Host)
		picture, err := qrPicture(link, qr.M)
		if err != nil {
			fail(err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"secret": secret, "link": link, "picture": picture})
	case ask.What == "on" && !on:
		codes, err := d.in.switchOn(ask.Code)
		if errors.Is(err, errWrongCode) || errors.Is(err, errNeedsCode) {
			writeJSON(w, http.StatusForbidden, map[string]string{"code": map[bool]string{true: "badcode", false: "late"}[errors.Is(err, errWrongCode)]})
			return
		}
		if err == nil {
			err = d.in.start(w)
		}
		if err != nil {
			fail(err)
			return
		}
		d.a.logger.Info("second step switched on, every other device is signed out", "client", d.client(r))
		writeJSON(w, http.StatusOK, map[string]any{"on": true, "codes": codes})
	case ask.What == "off" && on:
		if !d.knows(w, r, d.in.userName(), ask.Password, &ask.Code, http.StatusForbidden) {
			return
		}
		if err := d.in.switchOff(); err != nil {
			fail(err)
			return
		}
		d.a.logger.Info("second step switched off", "client", d.client(r))
		writeJSON(w, http.StatusOK, map[string]any{"on": false})
	default: // another page was faster
		writeJSON(w, http.StatusConflict, map[string]any{"code": "changed", "on": on, "spare": spare})
	}
}

// totpLink is what the picture says; a phone opens it in its app.
func totpLink(secret, host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return "otpauth://totp/" + url.PathEscape(displayName+":"+host) + "?" +
		strings.ReplaceAll(url.Values{"secret": {secret}, "issuer": {displayName}}.Encode(), "+", "%20")
}

// qrPicture draws the text as an SVG, dark on white in every theme. The less
// level can repair, the bigger are the squares of a long text.
func qrPicture(text string, level qr.Level) (string, error) {
	c, err := qr.Encode(text, level)
	if err != nil {
		return "", fmt.Errorf("draw the QR code: %w", err)
	}
	const quiet = 4 // the white edge a camera needs
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %[1]d %[1]d" shape-rendering="crispEdges"><path fill="#fff" d="M0 0h%[1]dv%[1]dH0z"/><path fill="#000" d="`, c.Size+2*quiet)
	for y := range c.Size {
		for x := range c.Size {
			if c.Black(x, y) {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x+quiet, y+quiet)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String(), nil
}
