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
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// passkeyDevice plays a phone: a pair of keys and a counter.
type passkeyDevice struct {
	key   crypto.Signer
	id    []byte
	count uint32
	flags byte
}

func newPasskeyDevice(t *testing.T, key crypto.Signer) *passkeyDevice {
	t.Helper()
	id := make([]byte, 32)
	if _, err := rand.Read(id); err != nil {
		t.Fatal(err)
	}
	return &passkeyDevice{key: key, id: id, flags: flagPresent | flagVerified}
}

func (d *passkeyDevice) data(host string) []byte {
	sum := sha256.Sum256([]byte(host))
	return binary.BigEndian.AppendUint32(append(sum[:], d.flags), d.count)
}

func passkeyClient(t *testing.T, kind, challenge, origin string) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"type": kind, "challenge": challenge, "origin": origin, "crossOrigin": false})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func (d *passkeyDevice) create(t *testing.T, challenge, origin, host string) PasskeyAnswer {
	t.Helper()
	spki, err := x509.MarshalPKIXPublicKey(d.key.Public())
	if err != nil {
		t.Fatal(err)
	}
	d.flags |= 1 << 6 // with a new key
	data := append(d.data(host), make([]byte, 16)...)
	d.flags &^= 1 << 6
	data = append(binary.BigEndian.AppendUint16(data, uint16(len(d.id))), d.id...)
	return PasskeyAnswer{ID: base64.RawURLEncoding.EncodeToString(d.id), Client: passkeyClient(t, "webauthn.create", challenge, origin), Data: append(data, 0xa0), Key: spki}
}

func (d *passkeyDevice) get(t *testing.T, challenge, origin, host string) PasskeyAnswer {
	t.Helper()
	a := PasskeyAnswer{ID: base64.RawURLEncoding.EncodeToString(d.id), Client: passkeyClient(t, "webauthn.get", challenge, origin), Data: d.data(host)}
	sum := sha256.Sum256(a.Client)
	signed, opt := append(bytes.Clone(a.Data), sum[:]...), crypto.SignerOpts(crypto.Hash(0))
	if _, ok := d.key.(ed25519.PrivateKey); !ok {
		h := sha256.Sum256(signed)
		signed, opt = h[:], crypto.SHA256
	}
	var err error
	if a.Signature, err = d.key.Sign(rand.Reader, signed, opt); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestPasskey(t *testing.T) {
	const host, origin = "vault.example.org", "https://vault.example.org"
	now := time.Unix(1_800_000_000, 0)
	ec, err1 := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	_, ed, err2 := ed25519.GenerateKey(rand.Reader)
	rs, err3 := rsa.GenerateKey(rand.Reader, 2048)
	p384, err4 := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err := errors.Join(err1, err2, err3, err4); err != nil {
		t.Fatal(err)
	}
	for name, key := range map[string]crypto.Signer{"ES256": ec, "Ed25519": ed, "RS256": rs} {
		d := newPasskeyDevice(t, key)
		p, err := NewPasskey(nil, d.create(t, "c1", origin, host), " iPhone ", "c1", origin, host, now)
		if err != nil || p.Name != "iPhone" || p.Created != now.Unix() || p.Host != host {
			t.Fatalf("%s: %+v %v", name, p, err)
		}
		if _, err := NewPasskey([]Passkey{p}, d.create(t, "c1", origin, host), "again", "c1", origin, host, now); !errors.Is(err, ErrPasskey) {
			t.Errorf("%s: taken twice: %v", name, err)
		}
		if err := p.SignIn(d.get(t, "c2", origin, host), "c2", origin, host, now); err != nil || p.Used != now.Unix() {
			t.Errorf("%s: %v", name, err)
		}
		bad := d.get(t, "c2", origin, host)
		bad.Signature[len(bad.Signature)-1] ^= 1
		if err := p.SignIn(bad, "c2", origin, host, now); !errors.Is(err, ErrPasskey) {
			t.Errorf("%s: a wrong signature: %v", name, err)
		}
	}

	d := newPasskeyDevice(t, ec)
	p, err := NewPasskey(nil, d.create(t, "c1", origin, host), "iPhone", "c1", origin, host, now)
	if err != nil {
		t.Fatal(err)
	}
	other := newPasskeyDevice(t, p384)
	other.id = d.id
	otherID := d.create(t, "c1", origin, host)
	otherID.ID = base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{1}, 32))
	unverified := *d
	unverified.flags = flagPresent
	for name, err := range map[string]error{
		"another challenge":       p.SignIn(d.get(t, "c2", origin, host), "c3", origin, host, now),
		"no challenge":            p.SignIn(d.get(t, "", origin, host), "", origin, host, now),
		"a fake page":             p.SignIn(d.get(t, "c2", "https://vau1t.example.org", host), "c2", origin, host, now),
		"without HTTPS":           p.SignIn(d.get(t, "c2", "http://vault.example.org", host), "c2", origin, host, now),
		"for another address":     p.SignIn(d.get(t, "c2", origin, "example.org"), "c2", origin, host, now),
		"used at another address": p.SignIn(d.get(t, "c2", origin, host), "c2", origin, "other.example.org", now),
		"no face, no finger":      p.SignIn(unverified.get(t, "c2", origin, host), "c2", origin, host, now),
		"another key":             p.SignIn(other.get(t, "c2", origin, host), "c2", origin, host, now),
		"an answer of making one": p.SignIn(d.create(t, "c2", origin, host), "c2", origin, host, now),
		"nothing":                 p.SignIn(PasskeyAnswer{ID: p.ID}, "c2", origin, host, now),
	} {
		if !errors.Is(err, ErrPasskey) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if p.Used != 0 {
		t.Error("a refused one counts as used")
	}
	for name, a := range map[string]PasskeyAnswer{
		"another kind of key": other.create(t, "c1", origin, host), "another id": otherID, "of a sign-in": d.get(t, "c1", origin, host),
		"unverified": unverified.create(t, "c1", origin, host), "nothing": {},
	} {
		if _, err := NewPasskey(nil, a, "x", "c1", origin, host, now); !errors.Is(err, ErrPasskey) {
			t.Errorf("new, %s: %v", name, err)
		}
	}
	if _, err := NewPasskey(nil, d.create(t, "c1", origin, host), " ", "c1", origin, host, now); !errors.Is(err, ErrName) {
		t.Error(err)
	}
	if _, err := NewPasskey(make([]Passkey, maxPasskeys), d.create(t, "c1", origin, host), "x", "c1", origin, host, now); !errors.Is(err, ErrTooManyPasskeys) {
		t.Error(err)
	}

	// A device that counts: a copy of its key is noticed.
	d.count = 5
	if err := p.SignIn(d.get(t, "c2", origin, host), "c2", origin, host, now); err != nil || p.Count != 5 {
		t.Fatal(err)
	}
	if err := p.SignIn(d.get(t, "c4", origin, host), "c4", origin, host, now); !errors.Is(err, ErrPasskey) {
		t.Errorf("the counter stands still: %v", err)
	}
}
