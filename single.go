// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// One program per user. The running one holds a lock the system takes away
// when it ends, also after a crash, so nothing is ever left locked. A second
// start hands its arguments to the running one and ends.
//
// The running one says in a file only this user can read where it is
// (instance.json: port and key); the second start calls POST /start there.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// startWait: how long a start waits for one that is just starting or ending
// (a stopped yt-dlp and a slow disk take a few seconds).
const startWait = 25 * time.Second

type instance struct {
	Port    int    `json:"port"`
	Key     string `json:"key"`
	PID     int    `json:"pid"`
	Version string `json:"version"` // since 1.0.0 (oldname.go)
}

func instanceFile(dataDir string) string { return filepath.Join(dataDir, "instance.json") }

func saveInstance(dataDir string, in instance) error {
	raw, err := json.Marshal(in)
	if err != nil {
		return fmt.Errorf("encode instance.json: %w", err)
	}
	return writeFileAtomic(instanceFile(dataDir), raw, 0o600)
}

func loadInstance(dataDir string) (instance, error) {
	var in instance
	raw, err := readLimited(instanceFile(dataDir), 4<<10)
	if err != nil {
		return in, err
	}
	if err := json.Unmarshal(raw, &in); err != nil || in.Port <= 0 || in.Key == "" {
		return in, fmt.Errorf("instance.json is not complete: %w", err)
	}
	return in, nil
}

func keyFile(dataDir string) string { return filepath.Join(dataDir, "page.key") }

type startReply struct {
	Open    string `json:"open"`    // the page to open, or ""
	Browser string `json:"browser"` // in which browser (browsers.go)
}

var errAlreadyRuns = errors.New("the program runs already")

// takeOver gets the lock, or hands args to the program that has it
// (errAlreadyRuns). The lock is held until release.
func takeOver(dataDir string, args []string, open func(url, browser string) error) (release func(), err error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fileError(err, "create the folder", dataDir)
	}
	path := filepath.Join(dataDir, "run.lock")
	last := errors.New("no answer")
	wait, updated := startWait, slices.Contains(args, afterUpdateFlag)
	if updated {
		wait = 2 * time.Minute // the version before ends first (selfupdate.go)
	}
	for until := time.Now().Add(wait); ; time.Sleep(200 * time.Millisecond) {
		release, err := lockFile(path)
		if err == nil {
			return release, nil
		}
		if !errors.Is(err, errLocked) {
			return nil, fmt.Errorf("lock %s: %w", path, err)
		}
		var reply startReply
		if updated {
			last = errors.New("the version before still runs")
		} else if reply, last = handOver(dataDir, args); last == nil {
			if reply.Open != "" {
				if err := open(reply.Open, reply.Browser); err != nil {
					return nil, fmt.Errorf("open the browser: %w", err)
				}
			}
			return nil, errAlreadyRuns
		}
		if time.Now().After(until) {
			return nil, userError(last, displayName+" runs already, but does not answer", "End it (Task Manager, or: pkill "+appID+") and start it again.")
		}
	}
}

func handOver(dataDir string, args []string) (startReply, error) {
	var reply startReply
	in, err := loadInstance(dataDir)
	if err != nil {
		return reply, err
	}
	if args == nil {
		args = []string{}
	}
	body, err := json.Marshal(args)
	if err != nil {
		return reply, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/start", in.Port), bytes.NewReader(body))
	if err != nil {
		return reply, err
	}
	req.Header.Set("X-Start-Key", in.Key)
	// Straight to this computer, whatever proxy the system has.
	resp, err := (&http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}).Do(req)
	if err != nil {
		return reply, err
	}
	defer resp.Body.Close() // read below
	if resp.StatusCode != http.StatusOK {
		return reply, fmt.Errorf("the running program says %s", resp.Status)
	}
	return reply, json.NewDecoder(resp.Body).Decode(&reply)
}

// serveStart answers a second start; everything else goes on to next.
func (a *App) serveStart(key string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/start" {
			next.ServeHTTP(w, r)
			return
		}
		k := r.Header.Get("X-Start-Key") // a web page cannot send this header without being asked first (CORS)
		if r.Method != http.MethodPost || !sameKey(k, key) {
			http.Error(w, "Forbidden.", http.StatusForbidden)
			return
		}
		var args []string
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&args); err != nil {
			http.Error(w, "Send JSON.", http.StatusBadRequest)
			return
		}
		var reply startReply
		page := a.secondStart(args) && a.openURL != nil
		if page && a.browser() == browserNone && !a.service {
			a.showPage(false)
		} else if page {
			u, err := a.openURL()
			if err != nil {
				http.Error(w, "No address.", http.StatusInternalServerError)
				return
			}
			reply.Open, reply.Browser = u, a.browser()
		}
		writeJSON(w, http.StatusOK, reply)
	})
}
