// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// Passkeys at the page for other devices (beta 24, the user's wish; the
// checks are in passkey.go, the same file as in CryptCentral): Face ID, a
// finger or Windows Hello in the place of name, password and code. Device and
// face are two steps already, so making one asks for the password and, when
// the second step is on, for a code. The password stays as the other way in.
//
// Every answer belongs to a challenge that was given out here; it counts once
// and only for some minutes.

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

// What a challenge was given out for (Challenges in gate.go).
const (
	toSignIn  = "sign in"
	toMakeOne = "new passkey"
)

// ErrName: passkey.go says it for a name that cannot be used.
var ErrName = errors.New("the name of the passkey is empty or too long")

// passkeyInfo is what the page may know about one.
type passkeyInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Host    string `json:"host"`
	Created int64  `json:"created"`
	Used    int64  `json:"used"` // 0: never
}

func (s *signIn) passkeys() ([]passkeyInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.readLocked()
	out := []passkeyInfo{}
	for _, p := range s.f.Passkeys {
		out = append(out, passkeyInfo{ID: p.ID, Name: p.Name, Host: p.Host, Created: p.Created, Used: p.Used})
	}
	return out, err
}

func (s *signIn) addPasskey(a PasskeyAnswer, name, challenge, origin, host string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.readLocked(); err != nil {
		return err
	}
	if !s.challenges.Good(challenge, toMakeOne) || !s.challenges.Use(challenge) {
		return errNeedsCode
	}
	p, err := NewPasskey(s.f.Passkeys, a, name, challenge, origin, host, s.now())
	if err != nil {
		return err
	}
	s.f.Passkeys = append(s.f.Passkeys, p)
	return s.saveLocked()
}

// removePasskey takes one back; every session ends, whoever came in with it
// is out. The caller starts a new one for the device that asks.
func (s *signIn) removePasskey(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.readLocked(); err != nil {
		return err
	}
	s.f.Passkeys = slices.DeleteFunc(s.f.Passkeys, func(p Passkey) bool { return p.ID == id })
	s.f.Sessions = map[string]int64{}
	return s.saveLocked()
}

// checkPasskey lets a device in that proves to have one of them.
func (s *signIn) checkPasskey(a PasskeyAnswer, challenge, origin, host string) (name string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.readLocked(); err != nil {
		return "", err
	}
	if !s.challenges.Good(challenge, toSignIn) {
		return "", fmt.Errorf("%w: its challenge is not one of now", ErrPasskey)
	}
	for i := range s.f.Passkeys {
		if p := &s.f.Passkeys[i]; p.ID == a.ID {
			if err := p.SignIn(a, challenge, origin, host, s.now()); err != nil {
				return "", err
			}
			if !s.challenges.Use(challenge) {
				return "", fmt.Errorf("%w: its challenge was used", ErrPasskey)
			}
			return p.Name, s.saveLocked()
		}
	}
	return "", fmt.Errorf("%w: nobody has it", ErrPasskey)
}

// passkeyHost is the name passkeys of this address are for, "" at an
// address of numbers, where browsers know none.
func passkeyHost(r *http.Request) string {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if _, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		return ""
	}
	return strings.ToLower(strings.TrimSuffix(host, "."))
}

// passkeyAsk is what the browser hands to the device.
func passkeyAsk(challenge, host string) map[string]any {
	return map[string]any{"challenge": challenge, "host": host, "algorithms": PasskeyAlgorithms, "timeout": PasskeyTime.Milliseconds()}
}

type passkeyRequest struct {
	What      string        `json:"what"`
	Challenge string        `json:"challenge"`
	Answer    PasskeyAnswer `json:"answer"`
	Password  string        `json:"password"`
	Code      string        `json:"code"`
	Name      string        `json:"name"`
	ID        string        `json:"id"`
}

func readPasskeyRequest(w http.ResponseWriter, r *http.Request) (ask passkeyRequest, ok bool) {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&ask); err != nil || len(ask.Password) > maxPassword || len(ask.Code) > 40 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "error"})
		return ask, false
	}
	return ask, true
}

// signInPasskey is asked by the page with the password: "have" (is there one
// for this address), "begin", and the answer of the device.
func (d *farDoor) signInPasskey(w http.ResponseWriter, r *http.Request) {
	ask, ok := readPasskeyRequest(w, r)
	if !ok {
		return
	}
	host := passkeyHost(r)
	fail := func(err error) {
		d.a.logger.Error("passkey", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"code": "error"})
	}
	switch ask.What {
	case "have":
		list, _ := d.in.passkeys() // ignore: without a password set there is none either
		writeJSON(w, http.StatusOK, map[string]bool{"have": host != "" && slices.ContainsFunc(list, func(p passkeyInfo) bool { return p.Host == host })})
		return
	case "begin":
		c, err := d.in.challenges.Give(toSignIn)
		if err != nil {
			fail(err)
			return
		}
		writeJSON(w, http.StatusOK, passkeyAsk(c, host))
		return
	}
	client := d.client(r)
	name, err := d.in.checkPasskey(ask.Answer, ask.Challenge, "https://"+r.Host, host)
	if errors.Is(err, ErrPasskey) {
		// Nobody can guess one, so nobody waits; a device goes on offering a
		// deleted one.
		d.a.logger.Info("a passkey was not taken", "client", client, "err", err)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"code": "nopasskey"})
		return
	}
	if err == nil {
		err = d.in.start(w)
	}
	if err != nil {
		fail(err)
		return
	}
	d.in.tally.Right(LineOf(client), TallyOwner, true)
	d.a.logger.Info("signed in with a passkey", "name", name, "client", client)
	writeJSON(w, http.StatusOK, map[string]any{})
}

// passkeys is what the settings ask: "list", "begin" (with the password, and
// a code when the second step is on), "add" (the answer of the device and a
// name), "remove".
func (d *farDoor) passkeys(w http.ResponseWriter, r *http.Request) {
	ask, ok := readPasskeyRequest(w, r)
	if !ok {
		return
	}
	host := passkeyHost(r)
	list, err := d.in.passkeys()
	var out map[string]any
	switch {
	case err != nil:
	case ask.What == "list":
	case ask.What == "remove":
		if err = d.in.removePasskey(ask.ID); err == nil {
			err = d.in.start(w)
		}
		d.a.logger.Info("passkey deleted, every other device is signed out", "client", d.client(r))
	case host == "":
		err = ErrPasskey
	case ask.What == "begin":
		if !d.knows(w, r, d.in.userName(), ask.Password, &ask.Code, http.StatusForbidden) {
			return
		}
		var c string
		if c, err = d.in.challenges.Give(toMakeOne); err == nil {
			// The same person again: a device then replaces its passkey.
			user := sha256.Sum256([]byte(displayName + " " + host))
			out = passkeyAsk(c, host)
			out["user"] = base64.RawURLEncoding.EncodeToString(user[:])
			if out["name"] = d.in.userName(); out["name"] == "" {
				out["name"] = host
			}
			exclude := []string{}
			for _, p := range list {
				if p.Host == host {
					exclude = append(exclude, p.ID)
				}
			}
			out["exclude"] = exclude
		}
	case ask.What == "add":
		if err = d.in.addPasskey(ask.Answer, ask.Name, ask.Challenge, "https://"+r.Host, host); err == nil {
			d.a.logger.Info("passkey added", "client", d.client(r))
		}
	}
	for why, code := range map[error]string{ErrTooManyPasskeys: "manypasskeys", ErrPasskey: "badpasskey", ErrName: "badname", errNeedsCode: "late"} {
		if errors.Is(err, why) {
			d.a.logger.Warn("passkey not taken", "err", err)
			writeJSON(w, http.StatusBadRequest, map[string]string{"code": code})
			return
		}
	}
	if err == nil && out == nil { // how it stands now
		out = map[string]any{}
		if out["passkeys"], err = d.in.passkeys(); err == nil {
			out["second"], _, err = d.in.secondState()
		}
		out["host"] = host
	}
	if err != nil {
		d.a.logger.Error("passkeys", "what", ask.What, "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"code": "error"})
		return
	}
	writeJSON(w, http.StatusOK, out)
}
