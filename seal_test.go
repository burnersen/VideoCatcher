// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// asService hands a key over as systemd does.
func asService(t *testing.T, key byte) {
	t.Helper()
	dir := t.TempDir()
	text := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{key}, sealKeySize)) + "\n"
	if err := os.WriteFile(filepath.Join(dir, sealCred), []byte(text), 0o400); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CREDENTIALS_DIRECTORY", dir)
}

func TestSeal(t *testing.T) {
	const secret = "JBSWY3DPEHPK3PXPJBSWY3DP"
	s := newSealer(t.TempDir())
	inFile := s
	inFile.portable = true // Windows too
	try := func(name string, s sealer, by string) string {
		t.Helper()
		text, err := s.seal([]byte(secret), "a test")
		if err != nil || !strings.HasPrefix(text, sealMark+by+":") || strings.Contains(text, secret) || !s.upToDate(text) {
			t.Fatalf("%s: %q %v", name, text, err)
		}
		if got, err := s.open(text, "a test"); err != nil || string(got) != secret {
			t.Fatalf("%s: %q %v", name, got, err)
		}
		if _, err := s.open(text, "something else"); !errors.Is(err, errSealed) {
			t.Errorf("%s: opened as something else: %v", name, err)
		}
		again, err := s.seal([]byte(secret), "a test")
		if err != nil || again == text {
			t.Errorf("%s: the same text twice: %v", name, err)
		}
		return text
	}
	if by, err := s.holder(); err != nil || by == sealByWindows {
		try("Windows", s, sealByWindows)
	}
	kept := try("key file", inFile, sealByFile)
	if _, err := newSealer(t.TempDir()).open(kept, "a test"); !errors.Is(err, errSealed) {
		t.Errorf("another key file: %v", err)
	}
	if got, err := s.open(secret, "a test"); err != nil || string(got) != secret || s.upToDate(secret) {
		t.Errorf("a text of before: %q %v", got, err)
	}

	asService(t, 1)
	byService := try("service", s, sealByService)
	if got, err := s.open(kept, "a test"); err != nil || string(got) != secret || inFile.upToDate(kept) {
		t.Errorf("sealed before the service had a key: %q %v", got, err)
	}
	asService(t, 2)
	if _, err := s.open(byService, "a test"); !errors.Is(err, errSealed) {
		t.Errorf("another server: %v", err)
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("CREDENTIALS_DIRECTORY"), sealCred), []byte("x"), 0o600); err == nil {
		if _, err := s.seal([]byte(secret), "a test"); err == nil {
			t.Error("sealed with a damaged key")
		}
	}
}

// The second step of before beta 23 is sealed at the next start, goes on
// with the same app, and after a move the spare codes open the door.
func TestSecondStepIsSealed(t *testing.T) {
	const pw = "ein gutes Wort"
	a, d, in := farTest(t)
	h := d.handler()
	secret := totpSecrets.EncodeToString([]byte("12345678901234567890"))
	codes, hashes, err := newSpareCodes()
	if err != nil {
		t.Fatal(err)
	}
	if err := d.in.switchOff(); err != nil { // reads the file
		t.Fatal(err)
	}
	d.in.mu.Lock()
	d.in.f.Second = secondStep{Secret: secret, Spare: hashes}
	err = d.in.saveLocked()
	d.in.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	file := func() string {
		raw, err := os.ReadFile(signInPath(a.paths.DataDir))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	if !strings.Contains(file(), secret) {
		t.Fatal("the test does not begin as before beta 23")
	}
	asService(t, 1)
	if done, err := d.in.sealSecond(); !done || err != nil {
		t.Fatal(done, err)
	}
	if done, err := d.in.sealSecond(); done || err != nil {
		t.Error("sealed twice", err)
	}
	// "secret": the setup of before looks for it, and an older program must
	// not take the second step for switched off.
	if s := file(); strings.Contains(s, secret) || !strings.Contains(s, `"secret":"sealed:service:`) {
		t.Fatalf("%s", s)
	}
	raw, _ := totpSecrets.DecodeString(secret) // checked: made above
	ask(t, h, in, map[string]string{"password": pw, "code": totpCode(raw, time.Now().Unix()/totpStep)}, 200)

	asService(t, 2) // moved to another server
	if got, _ := ask(t, h, in, map[string]string{"password": pw, "code": totpCode(raw, time.Now().Unix()/totpStep+1)}, 401); got.Code != "badcode" {
		t.Errorf("%+v", got)
	}
	ask(t, h, in, map[string]string{"password": pw, "code": codes[0]}, 200)
	if _, err := d.in.sealSecond(); !errors.Is(err, errSealed) {
		t.Error(err)
	}
}

func TestLoginsAreSealed(t *testing.T) {
	const value = "very-private-value"
	line := ".example.org\tTRUE\t/\tTRUE\t4102444800\tsid\t" + value
	dir := t.TempDir()
	path := filepath.Join(dir, "logins.json")
	old, err := json.Marshal(map[string]any{"format": 1, "sites": map[string]login{"example.org": {Cookies: line, Saved: 7}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, old, 0o600); err != nil {
		t.Fatal(err)
	}
	asService(t, 1)
	s := newLoginStore(dir)
	if done, err := s.sealOld(); !done || err != nil {
		t.Fatal(done, err)
	}
	if done, err := s.sealOld(); done || err != nil {
		t.Error("sealed twice", err)
	}
	plain := func() bool {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return bytes.Contains(raw, []byte(value)) || bytes.Contains(raw, []byte("example.org"))
	}
	if plain() {
		t.Error("the logins of before stay in plain text")
	}
	if _, err := s.save(strings.ReplaceAll(line, "example.org", "example.net")); err != nil || plain() {
		t.Error("a new login is kept in plain text", err)
	}
	s.mu.Lock()
	sites, err := s.readLocked()
	s.mu.Unlock()
	if err != nil || len(sites) != 2 || sites["example.org"].Cookies != line || sites["example.org"].Saved != 7 {
		t.Errorf("%+v %v", sites, err)
	}

	asService(t, 2) // moved to another server
	if _, _, err := s.fileFor("https://example.org/film"); !errors.Is(err, errSealed) {
		t.Error(err)
	}
	if _, err := s.save(line); err != nil {
		t.Fatal(err)
	}
	if !fileExists(path + ".bak") {
		t.Error("what cannot be opened is gone")
	}
	if f, _, err := s.fileFor("https://example.org/film"); err != nil || f == "" {
		t.Error(f, err)
	}
	// Nothing kept: no file is made at a start.
	empty := t.TempDir()
	if done, err := newLoginStore(empty).sealOld(); done || err != nil || fileExists(filepath.Join(empty, "logins.json")) {
		t.Error(done, err)
	}
}
