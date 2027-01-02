// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// The examples of RFC 6238, appendix B (its codes have eight digits, ours
// are the last six of them).
func TestTOTPCodes(t *testing.T) {
	secret := []byte("12345678901234567890")
	for at, want := range map[int64]string{59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130"} {
		if got := totpCode(secret, at/totpStep); got != want {
			t.Errorf("at %d: %s, want %s", at, got, want)
		}
		kept := totpSecrets.EncodeToString(secret)
		for late, ok := range map[int64]bool{-60: false, -30: true, 0: true, 30: true, 60: false} {
			if at+late < 0 {
				continue
			}
			if _, got := totpStepOf(kept, want, time.Unix(at+late, 0), 0); got != ok {
				t.Errorf("the code of %d, %d s later: %v", at, late, got)
			}
		}
	}
}

type secondAnswer struct {
	Code, Secret, Link, Picture string
	On                          bool
	Spare                       int
	Codes                       []string
}

func ask(t *testing.T, h http.Handler, v visit, body map[string]string, code int) (secondAnswer, *httptest.ResponseRecorder) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	v.body = string(raw)
	w := v.to(h)
	var a secondAnswer
	if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil || w.Code != code {
		t.Fatalf("%s %v: %d %s (%v)", v.path, body, w.Code, w.Body, err)
	}
	return a, w
}

// From switching on to switching off: signing in with a code, each once,
// with a spare one, and no way around it.
func TestSecondStep(t *testing.T) {
	const pw = "ein gutes Wort"
	_, d, in := farTest(t)
	h := d.handler()
	now := time.Now()
	d.in.now = func() time.Time { return now }
	other, second := cookieOf(t, in.to(h)), in
	second.path = "/api/second"
	ask(t, h, second, map[string]string{"what": "state"}, 401)
	second.cookie = cookieOf(t, in.to(h))
	if a, _ := ask(t, h, second, map[string]string{"what": "state"}, 200); a.On {
		t.Fatal("on from the start")
	}
	ask(t, h, second, map[string]string{"what": "begin", "password": "falsch"}, 403)
	if a, _ := ask(t, h, second, map[string]string{"what": "on", "code": "123456"}, 403); a.Code != "late" {
		t.Errorf("a code before the secret: %+v", a)
	}
	// The user's own in the place of the one offered, typed or as a picture of
	// its QR code; a wrong one, or from a page that does not show the one of
	// now, changes nothing.
	const own = "JBSWY3DPEHPK3PXP" // the one of every example, no secret
	was, _ := ask(t, h, second, map[string]string{"what": "begin", "password": pw}, 200)
	picture := base64.StdEncoding.EncodeToString(photo(t, "otpauth://totp/Other:me?secret="+own+"&issuer=Other", 9, false))
	other64 := base64.StdEncoding.EncodeToString(photo(t, "https://example.org", 9, false))
	for _, c := range []struct{ was, secret, picture, says string }{
		{was.Secret, "123456", "", "badkey"}, {was.Secret, "", "bm8gcGljdHVyZQ==", "noqr"}, {was.Secret, "", other64, "badqr"},
		{"", own, "", "late"}, {own, own, "", "late"},
	} {
		if a, _ := ask(t, h, second, map[string]string{"what": "own", "was": c.was, "secret": c.secret, "picture": c.picture}, 400); a.Code != c.says {
			t.Errorf("own key %+v: %+v", c, a)
		}
	}
	for _, c := range []struct{ secret, picture string }{{"jbsw y3dp ehpk 3pxp", ""}, {"", picture}} {
		if a, _ := ask(t, h, second, map[string]string{"what": "own", "was": was.Secret, "secret": c.secret, "picture": c.picture}, 200); a.Secret != own || !strings.Contains(a.Link, own) {
			t.Fatalf("a key of one's own: %+v", a)
		}
		// And back to one the program makes.
		if was, _ = ask(t, h, second, map[string]string{"what": "own", "was": own}, 200); len(was.Secret) != 32 {
			t.Fatalf("a new one instead: %+v", was)
		}
	}
	begun, _ := ask(t, h, second, map[string]string{"what": "begin", "password": pw}, 200)
	if !strings.HasPrefix(begun.Link, "otpauth://totp/VideoCatcher:videos.example.org?") || !strings.Contains(begun.Link, "secret="+begun.Secret) || !strings.HasPrefix(begun.Picture, "<svg") {
		t.Errorf("%+v", begun)
	}
	raw, err := totpSecrets.DecodeString(begun.Secret)
	if err != nil || len(raw) != 20 {
		t.Fatalf("secret %q: %v", begun.Secret, err)
	}
	code := func() string { return totpCode(raw, now.Unix()/totpStep) }
	wrong := func() string { return map[bool]string{true: "000001", false: "000000"}[code() == "000000"] }
	// Not on yet: the password alone still signs in.
	ask(t, h, in, map[string]string{"password": pw}, 200)
	if a, _ := ask(t, h, second, map[string]string{"what": "on", "code": wrong()}, 403); a.Code != "badcode" {
		t.Errorf("a wrong first code: %+v", a)
	}
	on, w := ask(t, h, second, map[string]string{"what": "on", "code": code()}, 200)
	if !on.On || len(on.Codes) != spareCodes {
		t.Fatalf("%+v", on)
	}
	call := in
	call.path, call.body = "/api/call/Jobs", "[]"
	for cookie, want := range map[string]int{other: 401, second.cookie: 401, cookieOf(t, w): 200} {
		call.cookie = cookie
		if got := call.to(h); got.Code != want {
			t.Errorf("a session after switching on: %d, want %d", got.Code, want)
		}
	}
	second.cookie = cookieOf(t, w)

	for _, c := range []struct {
		what, password, code string
		status               int
		says                 string
	}{
		{"no code", pw, "", 401, "code"},
		{"a wrong password says nothing of the code", "ein falsches", code(), 401, "wrong"},
		{"the code that switched it on", pw, code(), 401, "badcode"},
		{"a spare code", pw, on.Codes[0], 200, ""},
		{"the same again", pw, on.Codes[0], 401, "badcode"},
	} {
		if a, _ := ask(t, h, in, map[string]string{"password": c.password, "code": c.code}, c.status); a.Code != c.says {
			t.Errorf("%s: %+v", c.what, a)
		}
	}
	now = now.Add(time.Minute)
	ask(t, h, in, map[string]string{"password": pw, "code": code()[:3] + " " + code()[3:]}, 200)
	if a, _ := ask(t, h, second, map[string]string{"what": "state"}, 200); !a.On || a.Spare != spareCodes-1 {
		t.Errorf("%+v", a)
	}
	// A new password leaves it on, at the page and in the terminal.
	change := second
	change.path = "/api/password"
	_, w = ask(t, h, change, map[string]string{"old": pw, "new": pw + "!"}, 200)
	second.cookie = cookieOf(t, w)
	if a, _ := ask(t, h, in, map[string]string{"password": pw + "!"}, 401); a.Code != "code" {
		t.Errorf("after a new password: %+v", a)
	}
	ask(t, h, second, map[string]string{"what": "off", "password": pw + "!"}, 403)
	ask(t, h, second, map[string]string{"what": "off", "password": pw + "!", "code": on.Codes[1]}, 200)
	ask(t, h, in, map[string]string{"password": pw + "!"}, 200)
}

// Guessing codes is slowed down; asking without one is not a guess, and
// does not make the next guess free either.
func TestSecondStepIsSlowedDown(t *testing.T) {
	const pw = "ein gutes Wort"
	_, d, in := farTest(t)
	h := d.handler()
	d.in.mu.Lock()
	d.in.f.Second = secondStep{Secret: totpSecrets.EncodeToString([]byte("12345678901234567890"))}
	d.in.mu.Unlock()
	if err := d.in.switchOff(); err != nil { // reads the file: off
		t.Fatal(err)
	}
	d.in.f.Second = secondStep{Secret: totpSecrets.EncodeToString([]byte("12345678901234567890"))}
	for range 6 {
		ask(t, h, in, map[string]string{"password": pw}, 401)
	}
	waits := false
	for range 6 {
		in.body = `{"password":"` + pw + `","code":"000000 1"}` // seven digits: never right
		waits = waits || in.to(h).Code == http.StatusTooManyRequests
		in.body = `{"password":"` + pw + `"}`
		in.to(h)
	}
	if !waits {
		t.Error("codes can be guessed without a pause")
	}
}

// At the server itself a forgotten password is set anew, and the second step
// goes only when asked for.
func TestForgottenPassword(t *testing.T) {
	a, d, in := farTest(t)
	h := d.handler()
	if err := a.NewServerPassword("", "ein neues Wort", false); err == nil {
		t.Error("a program without a page for others takes a password")
	}
	a.signIn = d.in
	if err := d.in.switchOff(); err != nil {
		t.Fatal(err)
	}
	d.in.f.Second = secondStep{Secret: totpSecrets.EncodeToString([]byte("12345678901234567890"))}
	d.in.mu.Lock()
	err := d.in.saveLocked()
	d.in.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if err := a.NewServerPassword("", "kurz", true); err == nil {
		t.Error("a short one is taken")
	}
	if err := a.NewServerPassword("", "ein neues Wort", false); err != nil {
		t.Fatal(err)
	}
	if got, _ := ask(t, h, in, map[string]string{"password": "ein neues Wort"}, 401); got.Code != "code" {
		t.Errorf("%+v", got)
	}
	if err := a.NewServerPassword("", "ein neues Wort", true); err != nil {
		t.Fatal(err)
	}
	ask(t, h, in, map[string]string{"password": "ein neues Wort"}, 200)
	// The terminal does the same, also over a damaged file.
	if err := os.WriteFile(signInPath(a.paths.DataDir), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if setPassword(a.paths.DataDir, "noch ein Wort", false) == nil {
		t.Error("a damaged file is written over without a word about the second step")
	}
	if err := setPassword(a.paths.DataDir, "noch ein Wort", true); err != nil {
		t.Error(err)
	}
}

func TestSpareCodes(t *testing.T) {
	codes, hashes, err := newSpareCodes()
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range codes {
		if len(onlyDigits(c)) != 12 || hashToken(onlyDigits(c)) != hashes[i] || slices.Contains(codes[i+1:], c) {
			t.Errorf("%q", c)
		}
	}
}

// The user name: every one is taken until one is set, then only that one,
// and the answer does not say that it was the name.
func TestUserName(t *testing.T) {
	const pw = "ein gutes Wort"
	a, d, in := farTest(t)
	h := d.handler()
	_, w := ask(t, h, in, map[string]string{"user": "anybody", "password": pw}, 200)
	change := in
	change.path, change.cookie = "/api/password", cookieOf(t, w)
	if got, _ := ask(t, h, change, map[string]string{"user": strings.Repeat("x", maxUser+1), "old": pw, "new": pw}, 400); got.Code != "bad" {
		t.Errorf("%+v", got)
	}
	ask(t, h, change, map[string]string{"user": " Jörg ", "old": pw, "new": pw}, 200)
	for user, want := range map[string]int{"Jörg": 200, "jörg ": 200, "": 401, "anybody": 401} {
		if got, _ := ask(t, h, in, map[string]string{"user": user, "password": pw}, want); want == 401 && got.Code != "wrong" {
			t.Errorf("%q: %+v", user, got)
		}
	}
	// A new password in the terminal leaves the name.
	if err := setPassword(a.paths.DataDir, "ein neues Wort", false); err != nil || newSignIn(a.paths.DataDir).userName() != "Jörg" {
		t.Errorf("the name after a new password: %q %v", newSignIn(a.paths.DataDir).userName(), err)
	}
}

// A key the user brings along: however it is written, the codes are those
// of the other program; what gives other codes is refused.
func TestOwnSecret(t *testing.T) {
	const key = "JBSWY3DPEHPK3PXP"
	for _, typed := range []string{key, " jbsw y3dp-ehpk 3pxp ", key + "====",
		"otpauth://totp/Other:me?secret=" + key + "&issuer=Other",
		"otpauth://totp/x?secret=" + strings.ToLower(key) + "&algorithm=SHA1&digits=6&period=30"} {
		got, err := ownSecret(typed)
		if err != nil || got != key {
			t.Errorf("%q: %q %v", typed, got, err)
		}
	}
	for _, typed := range []string{"", "123456", "JBSWY3DP", "JBSWY3DPEHPK3PX1", key + "A", "my own secret", strings.Repeat(key, 9),
		"otpauth://hotp/x?secret=" + key, "otpauth://totp/x?secret=" + key + "&digits=8", "otpauth://totp/x?secret=" + key + "&period=60",
		"otpauth://totp/x?secret=" + key + "&algorithm=SHA256", "otpauth://totp/x"} {
		if got, err := ownSecret(typed); err != errBadSecret {
			t.Errorf("%q was taken: %q %v", typed, got, err)
		}
	}
	// 16 characters are enough for the whole way.
	now := time.Unix(1_800_000_000, 0)
	raw, err := totpSecrets.DecodeString(key)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := totpStepOf(key, totpCode(raw, now.Unix()/totpStep), now, 0); !ok {
		t.Fatal("its code is not taken")
	}
}
