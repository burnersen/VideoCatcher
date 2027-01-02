// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The login of a download lies sealed on the disk, before, between and after
// its runs; yt-dlp gets a plain copy for each, and what it changes is kept.
func TestLoginOfADownloadIsSealed(t *testing.T) {
	data, ram := t.TempDir(), t.TempDir()
	log := slog.New(slog.DiscardHandler)
	var got []string
	r := &fakeRunner{lines: func(args []string) []string {
		cookies, headers := argAfter(args, "--cookies"), argAfter(args, "--config-locations")
		if filepath.Dir(cookies) != ram || filepath.Dir(headers) != ram {
			t.Errorf("not in memory: %q %q", cookies, headers)
		}
		raw, err := os.ReadFile(cookies)
		head, err2 := os.ReadFile(headers)
		if err = errors.Join(err, err2); err != nil || !strings.Contains(string(head), "Bearer") {
			t.Errorf("%v %s", err, head)
		}
		got = append(got, string(raw))
		if err := os.WriteFile(cookies, []byte(string(raw)+"# new"), 0o600); err != nil {
			t.Error(err)
		}
		return nil
	}}
	q := newQueue(r, newToolSet(data), allTools, data, log)
	t.Cleanup(q.Close)
	q.plain = plainDirs{ram, q.cookieDir}
	in := newIntake(data, log)
	in.seal = &q.seal
	req := intakeRequest{URL: "https://site.example/v", Cookies: keptText, Headers: map[string]string{"Authorization": "Bearer geheim"}}
	in.unpack(&req)
	q.Hold()
	j, err := q.AddWith(req.URL, testOptions(t), "extension", "", "", req.CookieFile, jobExtras{HeaderFile: req.HeaderFile})
	if err != nil {
		t.Fatal(err)
	}
	onDisk := func(when string) {
		t.Helper()
		n := 0
		for _, f := range []string{req.CookieFile, req.HeaderFile} {
			raw, err := os.ReadFile(f)
			if err == nil && strings.HasPrefix(string(raw), sealMark) && !strings.Contains(string(raw), "kept") {
				n++
			}
		}
		left, err := os.ReadDir(ram)
		if files, err2 := os.ReadDir(q.cookieDir); n != 2 || len(files) != 2 || len(left) != 0 || errors.Join(err, err2) != nil {
			t.Errorf("%s: %d sealed, %v on the disk, %v in memory", when, n, files, left)
		}
	}
	onDisk("waiting")
	for range 2 {
		jp := jobPaths{}
		jp.Cookies, jp.Headers, _ = q.loginFilesOf(j.ID)
		done := q.openLogins(j.ID, &jp)
		r.lines([]string{"--cookies", jp.Cookies, "--config-locations", jp.Headers})
		done()
		onDisk("after a run")
	}
	if len(got) != 2 || got[0] != keptText || got[1] != keptText+"# new" {
		t.Errorf("%q", got)
	}
	// Removed while it runs: nothing comes back.
	jp := jobPaths{}
	jp.Cookies, jp.Headers, _ = q.loginFilesOf(j.ID)
	done := q.openLogins(j.ID, &jp)
	if err := os.WriteFile(jp.Cookies, []byte("# changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	q.Remove(j.ID)
	done()
	for _, dir := range []string{ram, q.cookieDir} {
		if left, err := os.ReadDir(dir); err != nil || len(left) != 0 {
			t.Errorf("left: %v %v", left, err)
		}
	}
}

// A download of before beta 26 is sealed at the start; a memory that is full
// stops nothing.
func TestOldLoginIsSealedAtTheStart(t *testing.T) {
	q, data := newTestQueue(t, &fakeRunner{})
	q.Hold()
	cookies, headers := loginFiles(t, q)
	j, err := q.AddWith("https://cdn.example/a.m3u8", testOptions(t), "extension", "", "T", cookies, jobExtras{HeaderFile: headers})
	if err != nil {
		t.Fatal(err)
	}
	q2 := newQueue(&fakeRunner{}, newToolSet(data), allTools, data, q.logger)
	t.Cleanup(q2.Close)
	q2.Hold()
	if err := q2.load(); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{cookies, headers} {
		if raw, err := os.ReadFile(f); err != nil || !strings.HasPrefix(string(raw), sealMark) {
			t.Errorf("%v %s", err, raw)
		}
	}
	full := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(full, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	q2.plain = plainDirs{full, q2.cookieDir}
	jp := jobPaths{}
	jp.Cookies, jp.Headers, _ = q2.loginFilesOf(j.ID)
	done := q2.openLogins(j.ID, &jp)
	if raw, err := os.ReadFile(jp.Cookies); err != nil || string(raw) != "# x\n" || jp.Cookies == cookies {
		t.Errorf("%v %s", err, raw)
	}
	done()
	if fileExists(jp.Cookies) || !fileExists(cookies) {
		t.Error("the copy stays, or the sealed one is gone")
	}
}
