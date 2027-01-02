// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// The logins a download brings with it (cookies and request headers, from the
// browser extension) lie sealed in the cookie folder while it waits (seal.go).
// For the time yt-dlp runs it gets a plain copy, in memory where there is a
// folder in memory (ramdir.go). yt-dlp writes its cookie file anew at the end,
// so a changed one is sealed again for the next try.

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

const loginFileWhat = "the login of a download"

// plainDirs are the folders for plain copies, the best one first.
type plainDirs []string

// make tries write with one folder after the other; a full memory must not
// stop a download.
func (d plainDirs) make(logger *slog.Logger, write func(dir string) error) (err error) {
	for i, dir := range d {
		if err = os.MkdirAll(dir, 0o700); err == nil {
			err = write(dir)
		}
		if err == nil {
			return nil
		}
		if i+1 < len(d) && logger != nil {
			logger.Warn("a login did not go into memory, it goes into the data folder", "err", err)
		}
	}
	return err
}

// writeNew writes text into a new file only this user may read.
func writeNew(dir, pattern, text string) (string, error) {
	f, err := os.CreateTemp(dir, pattern) // 0600
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(text)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Name()) // ignore: cleanup after the error that is returned
		return "", err
	}
	return f.Name(), nil
}

// sealFile seals the content of file in its place, when it is not sealed yet.
func sealFile(seal sealer, file string) error {
	raw, err := os.ReadFile(file)
	if err != nil || strings.HasPrefix(string(raw), sealMark) && seal.upToDate(string(raw)) {
		return err
	}
	plain, err := seal.open(string(raw), loginFileWhat)
	if err != nil {
		return err
	}
	return writeSealed(seal, file, plain)
}

func writeSealed(seal sealer, file string, plain []byte) error {
	text, err := seal.seal(plain, loginFileWhat)
	if err != nil {
		return err
	}
	return writeFileAtomic(file, []byte(text), 0o600)
}

// plainCopy is a plain copy for one run.
type plainCopy struct {
	sealed, plain string
	was           []byte
}

// openSealed makes a plain copy of file; one that is not sealed (sealing did
// not work) is used as it is.
func openSealed(seal sealer, file string, dirs plainDirs, logger *slog.Logger) (o plainCopy, err error) {
	if file == "" {
		return o, nil
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return o, fmt.Errorf("read a login: %w", err)
	}
	if !strings.HasPrefix(string(raw), sealMark) {
		return plainCopy{plain: file}, nil
	}
	o = plainCopy{sealed: file}
	if o.was, err = seal.open(string(raw), loginFileWhat); err != nil {
		return plainCopy{}, err
	}
	err = dirs.make(logger, func(dir string) (err error) {
		o.plain, err = writeNew(dir, "r-*"+filepath.Ext(file), string(o.was))
		return err
	})
	return o, err
}

// close removes the copy and keeps what yt-dlp changed in it. The caller sees
// to it that nobody removes the sealed file meanwhile.
func (o plainCopy) close(seal sealer) error {
	if o.sealed == "" {
		return nil
	}
	now, err := os.ReadFile(o.plain)
	if rerr := os.Remove(o.plain); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
		err = errors.Join(err, rerr)
	}
	if err != nil || len(now) == 0 || bytes.Equal(now, o.was) || !fileExists(o.sealed) {
		return err
	}
	return writeSealed(seal, o.sealed, now)
}
