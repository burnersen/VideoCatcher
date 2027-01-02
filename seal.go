// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// What the program has to read again by itself, without anybody typing a
// password (the key of the second step, totp.go; the kept logins of sites,
// logins.go), is never on the disk in plain text. Who holds the key:
//
//   - A server: systemd. The setup makes a random key once and keeps it as
//     an encrypted credential only root can open (LoadCredentialEncrypted=
//     in the unit, linux/setup.sh); it is handed to this service alone.
//   - Windows: the account of the user (DPAPI).
//   - A Linux desktop, and a stick with portable.txt: a key file beside the
//     settings, only for this user. That helps a copy of the data folder,
//     not against somebody who can read all files of the user.
//
// A password as in signin.go is kept as a hash instead, which nobody can
// open again.

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

const (
	sealMark    = "sealed:" // then who holds the key, and the sealed text
	sealKeySize = 32
	sealCred    = "seal" // the name of the credential, as in linux/setup.sh

	sealByService = "service"
	sealByWindows = "windows"
	sealByFile    = "file"
)

// errSealed: the key that opens it is not here (another computer or user).
var errSealed = errors.New("sealed with a key that is not here")

var keyFileMu sync.Mutex

type sealer struct {
	keyFile  string
	portable bool // may be used on another computer: not bound to this one
}

// newSealer is for the files in dataDir.
func newSealer(dataDir string) sealer {
	s := sealer{keyFile: filepath.Join(dataDir, "seal.key")}
	if p, err := defaultPaths(); err == nil && p.DataDir == dataDir {
		s.keyFile = filepath.Join(filepath.Dir(p.ConfigFile), "seal.key")
	}
	if exe, err := os.Executable(); err == nil {
		s.portable = fileExists(filepath.Join(filepath.Dir(exe), portableMarker))
	}
	return s
}

// serviceKey is the key systemd hands to the service, or nil.
func serviceKey() ([]byte, error) {
	dir := os.Getenv("CREDENTIALS_DIRECTORY")
	if dir == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(filepath.Join(dir, sealCred))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil // a server set up before beta 23, or another service
	}
	if err != nil {
		return nil, fmt.Errorf("read the key of the service: %w", err)
	}
	return decodeKey(raw)
}

func decodeKey(raw []byte) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(key) != sealKeySize {
		return nil, errors.New("the key for sealing is damaged")
	}
	return key, nil
}

// fileKey reads the key file; with create it makes one when there is none.
func (s sealer) fileKey(create bool) ([]byte, error) {
	keyFileMu.Lock() // two that make one at the same moment: the first would be lost
	defer keyFileMu.Unlock()
	raw, err := os.ReadFile(s.keyFile)
	if err == nil {
		return decodeKey(raw)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read the key for sealing: %w", err)
	}
	if !create {
		return nil, errSealed
	}
	key := make([]byte, sealKeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("make a key: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.keyFile), 0o700); err != nil {
		return nil, fmt.Errorf("save the key for sealing: %w", err)
	}
	if err := writeFileAtomic(s.keyFile, []byte(base64.StdEncoding.EncodeToString(key)+"\n"), 0o600); err != nil {
		return nil, fmt.Errorf("save the key for sealing: %w", err)
	}
	return key, nil
}

// holder says who holds the key for what is sealed now.
func (s sealer) holder() (string, error) {
	switch key, err := serviceKey(); {
	case err != nil:
		return "", err
	case key != nil:
		return sealByService, nil
	case runtime.GOOS == "windows" && !s.portable:
		return sealByWindows, nil
	}
	return sealByFile, nil
}

// upToDate reports whether text is sealed, and by who would seal it now.
func (s sealer) upToDate(text string) bool {
	by, err := s.holder()
	return err != nil || strings.HasPrefix(text, sealMark+by+":") // err: sealing would fail too
}

// seal closes plain; what says what it is, so nothing sealed can be put in
// the place of something else.
func (s sealer) seal(plain []byte, what string) (string, error) {
	by, err := s.holder()
	if err != nil {
		return "", err
	}
	var out []byte
	if by == sealByWindows {
		out, err = protectForUser(plain, what)
	} else {
		var box cipher.AEAD
		if box, err = s.box(by, true); err == nil {
			out = box.Seal(nil, nil, plain, []byte(what))
		}
	}
	if err != nil {
		return "", fmt.Errorf("seal %s: %w", what, err)
	}
	return sealMark + by + ":" + base64.StdEncoding.EncodeToString(out), nil
}

// open gives back what seal closed. A text without the mark is from before
// beta 23 and comes back as it is.
func (s sealer) open(text, what string) ([]byte, error) {
	rest, ok := strings.CutPrefix(text, sealMark)
	if !ok {
		return []byte(text), nil
	}
	by, body, _ := strings.Cut(rest, ":")
	raw, err := base64.StdEncoding.DecodeString(body)
	if err != nil {
		return nil, fmt.Errorf("%s is damaged: %w", what, err)
	}
	var plain []byte
	if by == sealByWindows {
		plain, err = unprotectForUser(raw, what)
	} else {
		var box cipher.AEAD
		if box, err = s.box(by, false); err == nil {
			plain, err = box.Open(nil, nil, raw, []byte(what))
		}
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w (%w)", what, errSealed, err)
	}
	return plain, nil
}

// box is AES-256-GCM with the key of by.
func (s sealer) box(by string, create bool) (cipher.AEAD, error) {
	var key []byte
	var err error
	switch by {
	case sealByService:
		key, err = serviceKey()
	case sealByFile:
		key, err = s.fileKey(create)
	}
	if err != nil {
		return nil, err
	}
	if key == nil {
		return nil, fmt.Errorf("no key of %q", by)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}
