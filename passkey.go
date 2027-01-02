// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Passkeys (WebAuthn, level 2): a device signs in with the face, the finger
// or its own code instead of a password. The device makes a pair of keys for
// this one address and keeps the private one; here lies only the public one,
// which is no secret. A page with another address gets nothing it could use.
//
// The same file is in CryptCentral (internal/access/passkey.go): a change
// goes into both.
//
// Only what a program of one's own needs: no attestation (who built the
// device does not matter), and the browser hands the public key over as SPKI
// (getPublicKey), so nothing here reads CBOR.

const (
	maxPasskeys    = 20
	maxPasskeyName = 60
	// PasskeyTime is how long a device may take to answer.
	PasskeyTime = 5 * time.Minute

	flagPresent  = 1 << 0 // somebody touched it
	flagVerified = 1 << 2 // and proved to be its owner (face, finger, code)
)

// PasskeyAlgorithms are the ones asked for, by their COSE numbers: ES256
// (every phone and computer), Ed25519, RS256 (Windows Hello with older TPMs).
var PasskeyAlgorithms = []int{-7, -8, -257}

// Why a passkey is refused.
var (
	ErrPasskey         = errors.New("the passkey does not fit")
	ErrTooManyPasskeys = errors.New("there are too many passkeys")
)

// Passkey is one device or password store that may sign in.
type Passkey struct {
	ID      string `json:"id"`      // the name the device gave it, base64url
	Key     []byte `json:"key"`     // the public key, SPKI
	Host    string `json:"host"`    // the address it is for (RP ID)
	Name    string `json:"name"`    // what the user calls it
	Created int64  `json:"created"` //
	Used    int64  `json:"used,omitempty"`
	Count   uint32 `json:"count,omitempty"` // the device's own counter; most say 0 always
}

// ClonePasskeys is a deep copy.
func ClonePasskeys(list []Passkey) []Passkey {
	list = slices.Clone(list)
	for i := range list {
		list[i].Key = bytes.Clone(list[i].Key)
	}
	return list
}

// PasskeysFor are the ones for the address host.
func PasskeysFor(list []Passkey, host string) []Passkey {
	return slices.DeleteFunc(slices.Clone(list), func(p Passkey) bool { return !strings.EqualFold(p.Host, host) })
}

// PasskeyAnswer is what the browser sends: of a new passkey (Key and Data
// of the authenticator, no Signature) or of a sign-in.
type PasskeyAnswer struct {
	ID        string `json:"id"`
	Client    []byte `json:"client"` // clientDataJSON
	Data      []byte `json:"data"`   // authenticatorData
	Key       []byte `json:"key"`
	Signature []byte `json:"signature"`
}

// check looks at what is the same for both: that the answer is of the right
// kind, for this challenge, from this page, and of a verified owner.
func (a PasskeyAnswer) check(kind, challenge, origin, host string) (count uint32, err error) {
	var c struct {
		Type        string `json:"type"`
		Challenge   string `json:"challenge"`
		Origin      string `json:"origin"`
		CrossOrigin bool   `json:"crossOrigin"`
	}
	if err := json.Unmarshal(a.Client, &c); err != nil {
		return 0, fmt.Errorf("%w: %w", ErrPasskey, err)
	}
	want := sha256.Sum256([]byte(host))
	switch {
	case c.Type != kind:
		return 0, fmt.Errorf("%w: it is a %.40q", ErrPasskey, c.Type)
	case challenge == "" || subtle.ConstantTimeCompare([]byte(c.Challenge), []byte(challenge)) != 1:
		return 0, fmt.Errorf("%w: another challenge", ErrPasskey)
	case !strings.EqualFold(c.Origin, origin) || c.CrossOrigin:
		return 0, fmt.Errorf("%w: from another page", ErrPasskey)
	case len(a.Data) < 37 || !bytes.Equal(a.Data[:32], want[:]):
		return 0, fmt.Errorf("%w: for another address", ErrPasskey)
	case a.Data[32]&flagPresent == 0 || a.Data[32]&flagVerified == 0:
		return 0, fmt.Errorf("%w: nobody proved to be its owner", ErrPasskey)
	}
	return binary.BigEndian.Uint32(a.Data[33:37]), nil
}

// NewPasskey takes a new one; challenge is the one of its page, origin and
// host are the address of that page ("https://name", "name").
func NewPasskey(have []Passkey, a PasskeyAnswer, name, challenge, origin, host string, now time.Time) (Passkey, error) {
	name = strings.TrimSpace(name)
	if len(have) >= maxPasskeys {
		return Passkey{}, ErrTooManyPasskeys
	}
	if name == "" || utf8.RuneCountInString(name) > maxPasskeyName || strings.ContainsFunc(name, unicode.IsControl) {
		return Passkey{}, ErrName
	}
	count, err := a.check("webauthn.create", challenge, origin, host)
	if err != nil {
		return Passkey{}, err
	}
	raw, err := base64.RawURLEncoding.DecodeString(a.ID)
	if err != nil || len(raw) < 16 || len(raw) > 1023 {
		return Passkey{}, fmt.Errorf("%w: its id", ErrPasskey)
	}
	// The id stands in the signed-in page's answer twice, both must be one.
	if n := 37 + 16; len(a.Data) < n+2+len(raw) || int(binary.BigEndian.Uint16(a.Data[n:])) != len(raw) || !bytes.Equal(a.Data[n+2:n+2+len(raw)], raw) {
		return Passkey{}, fmt.Errorf("%w: its id is another one", ErrPasskey)
	}
	if _, err := publicKey(a.Key); err != nil {
		return Passkey{}, err
	}
	for _, p := range have {
		if p.ID == a.ID {
			return Passkey{}, fmt.Errorf("%w: it is there already", ErrPasskey)
		}
	}
	return Passkey{ID: a.ID, Key: a.Key, Host: host, Name: name, Created: now.Unix(), Count: count}, nil
}

// publicKey reads an SPKI key and lets only the kinds of PasskeyAlgorithms in.
func publicKey(spki []byte) (crypto.PublicKey, error) {
	key, err := x509.ParsePKIXPublicKey(spki)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrPasskey, err)
	}
	switch k := key.(type) {
	case *ecdsa.PublicKey:
		if k.Curve == elliptic.P256() {
			return k, nil
		}
	case ed25519.PublicKey:
		return k, nil
	case *rsa.PublicKey:
		if k.N.BitLen() >= 2048 && k.N.BitLen() <= 4096 {
			return k, nil
		}
	}
	return nil, fmt.Errorf("%w: a kind of key that is not taken", ErrPasskey)
}

// SignIn checks an answer to challenge against this passkey and notes its
// use, so p has to be saved afterwards.
func (p *Passkey) SignIn(a PasskeyAnswer, challenge, origin, host string, now time.Time) error {
	if p.ID != a.ID || !strings.EqualFold(p.Host, host) {
		return fmt.Errorf("%w: another one", ErrPasskey)
	}
	count, err := a.check("webauthn.get", challenge, origin, host)
	if err != nil {
		return err
	}
	key, err := publicKey(p.Key)
	if err != nil {
		return err
	}
	client := sha256.Sum256(a.Client)
	signed := append(bytes.Clone(a.Data), client[:]...)
	sum := sha256.Sum256(signed)
	ok := false
	switch k := key.(type) {
	case *ecdsa.PublicKey:
		ok = ecdsa.VerifyASN1(k, sum[:], a.Signature)
	case ed25519.PublicKey:
		ok = ed25519.Verify(k, signed, a.Signature)
	case *rsa.PublicKey:
		ok = rsa.VerifyPKCS1v15(k, crypto.SHA256, sum[:], a.Signature) == nil
	}
	if !ok {
		return fmt.Errorf("%w: wrong signature", ErrPasskey)
	}
	// A counter that goes back: a copy of the key is in use somewhere.
	if (count != 0 || p.Count != 0) && count <= p.Count {
		return fmt.Errorf("%w: its counter went back", ErrPasskey)
	}
	p.Count, p.Used = count, now.Unix()
	return nil
}
