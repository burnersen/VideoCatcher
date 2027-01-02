// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type passkeyAnswers struct {
	Code, Challenge, Host, User string
	Have, Second                bool
	Passkeys                    []passkeyInfo
	Exclude                     []string
}

func askPasskey(t *testing.T, h http.Handler, v visit, body any, code int) (passkeyAnswers, *httptest.ResponseRecorder) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	v.body = string(raw)
	w := v.to(h)
	var a passkeyAnswers
	if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil || w.Code != code {
		t.Fatalf("%s %s: %d %s (%v)", v.path, raw, w.Code, w.Body, err)
	}
	return a, w
}

// The whole way: made with the password, signed in with it alone, deleted.
func TestPasskeyDoor(t *testing.T) {
	const pw, host, origin = "ein gutes Wort", "videos.example.org", "https://videos.example.org"
	a, d, in := farTest(t)
	h := d.handler()
	now := time.Now()
	d.in.now = func() time.Time { return now }
	phone := func() *passkeyDevice {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return newPasskeyDevice(t, key)
	}
	door, set := in, in
	door.path, set.path = "/api/passkey", "/api/passkeys"
	begin := passkeyRequest{What: "begin", Password: pw}
	askPasskey(t, h, set, begin, 401) // nobody is signed in
	first := in.to(h)
	other := cookieOf(t, in.to(h))
	set.cookie = cookieOf(t, first)

	if got, _ := askPasskey(t, h, door, passkeyRequest{What: "have"}, 200); got.Have {
		t.Error("there is one from the start")
	}
	askPasskey(t, h, set, passkeyRequest{What: "begin", Password: "falsch"}, 403)
	q, _ := askPasskey(t, h, set, begin, 200)
	if q.Host != host || q.User == "" || q.Challenge == "" {
		t.Fatalf("%+v", q)
	}
	mine := phone()
	add := func(p *passkeyDevice, c string) passkeyRequest {
		return passkeyRequest{What: "add", Name: "Handy", Challenge: c, Answer: p.create(t, c, origin, host)}
	}
	if got, _ := askPasskey(t, h, set, add(mine, q.Challenge), 200); len(got.Passkeys) != 1 || got.Passkeys[0].Name != "Handy" {
		t.Fatalf("%+v", got)
	}
	if got, _ := askPasskey(t, h, set, add(phone(), q.Challenge), 400); got.Code != "late" { // counts once
		t.Errorf("%+v", got)
	}
	if got, _ := askPasskey(t, h, set, begin, 200); len(got.Exclude) != 1 {
		t.Errorf("the device is not told what it has: %+v", got)
	}
	if got, _ := askPasskey(t, h, door, passkeyRequest{What: "have"}, 200); !got.Have {
		t.Error("the page does not offer it")
	}

	sign := func(p *passkeyDevice, c string) passkeyRequest {
		return passkeyRequest{What: "answer", Challenge: c, Answer: p.get(t, c, origin, host)}
	}
	challenge := func() string {
		t.Helper()
		got, _ := askPasskey(t, h, door, passkeyRequest{What: "begin"}, 200)
		return got.Challenge
	}
	valid := func(cookie string) bool {
		page := in
		page.method, page.path, page.body, page.origin, page.cookie = "GET", "/app.js", "", "", cookie
		return page.to(h).Code == 200
	}
	// With the second step on, too: the passkey is enough, making one is not.
	d.in.mu.Lock()
	d.in.f.Second = secondStep{Secret: totpSecrets.EncodeToString([]byte("12345678901234567890")), Spare: []string{hashToken("123456789012")}}
	err := d.in.saveLocked()
	d.in.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := askPasskey(t, h, set, begin, 403); got.Code != "code" {
		t.Errorf("made without a code: %+v", got)
	}
	askPasskey(t, h, set, passkeyRequest{What: "begin", Password: pw, Code: "1234 5678 9012"}, 200)
	c := challenge()
	_, w := askPasskey(t, h, door, sign(mine, c), 200)
	came := cookieOf(t, w)
	if !valid(came) {
		t.Fatal("not signed in")
	}
	askPasskey(t, h, door, sign(mine, c), 401) // counts once
	askPasskey(t, h, door, sign(phone(), challenge()), 401)
	late := challenge()
	now = now.Add(PasskeyTime)
	askPasskey(t, h, door, sign(mine, late), 401)
	numbers := door
	numbers.host, numbers.origin = "203.0.113.1", "https://203.0.113.1"
	d.hosts = append(d.hosts, "203.0.113.1")
	if got, _ := askPasskey(t, h, numbers, passkeyRequest{What: "have"}, 200); got.Have {
		t.Error("offered at an address of numbers")
	}

	// A new password leaves it, a lost phone (at the server itself) does not.
	if err := setPassword(a.paths.DataDir, pw, false); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	_, w = askPasskey(t, h, door, sign(mine, challenge()), 200)
	came, set.cookie, other = cookieOf(t, w), cookieOf(t, w), ""
	_, w = askPasskey(t, h, door, sign(mine, challenge()), 200)
	other = cookieOf(t, w)
	if err := newSignIn(a.paths.DataDir).change("", pw, true); err != nil {
		t.Fatal(err)
	}
	askPasskey(t, h, door, sign(mine, challenge()), 401)

	// Deleting one signs every other device out, this one stays.
	now = now.Add(time.Hour)
	set.cookie, other = cookieOf(t, in.to(h)), cookieOf(t, in.to(h))
	q, _ = askPasskey(t, h, set, begin, 200)
	askPasskey(t, h, set, add(mine, q.Challenge), 200)
	got, w := askPasskey(t, h, set, passkeyRequest{What: "remove", ID: add(mine, "x").Answer.ID}, 200)
	if len(got.Passkeys) != 0 || valid(other) || valid(came) || !valid(cookieOf(t, w)) {
		t.Errorf("after deleting: %+v", got)
	}
	if raw := w.Body.String(); strings.Contains(raw, "key\"") {
		t.Errorf("the page gets the key: %s", raw)
	}
}
