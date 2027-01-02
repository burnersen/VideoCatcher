// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// The watchdog of a service, as CryptCentral has it: every half minute the
// program asks its own pages for an answer, as the web server in front
// would. After three asks without one it writes what every part of the
// program waits for into hang-report.txt in the data folder and ends;
// systemd starts it again and the downloads go on. Only a service: on a
// desktop somebody is there who sees it.

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime/pprof"
	"time"
)

const watchMisses = 3

var (
	watchEvery = 30 * time.Second // variables for the tests
	watchWait  = 20 * time.Second

	errHangs = errors.New("the page does not answer any more")
)

func watchdog(ctx context.Context, addrs []string, dataDir string, logger *slog.Logger, restart func()) {
	client := &http.Client{Timeout: watchWait, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}
	answers := func(addr string) bool {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/", nil)
		if err != nil {
			return true // not an address to ask
		}
		resp, err := client.Do(req)
		if err != nil {
			return false
		}
		resp.Body.Close() // ignore: any answer counts, a refusal too
		return true
	}
	t := time.NewTicker(watchEvery)
	defer t.Stop()
	for misses := 0; ; {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		bad := ""
		for _, a := range addrs {
			if !answers(a) {
				bad = a
				break
			}
		}
		if ctx.Err() != nil {
			return
		}
		if bad == "" {
			misses = 0
			continue
		}
		misses++
		logger.Warn("watchdog: no answer", "address", bad, "times", misses)
		if misses < watchMisses {
			continue
		}
		if f, err := os.OpenFile(filepath.Join(dataDir, "hang-report.txt"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600); err == nil {
			pprof.Lookup("goroutine").WriteTo(f, 2) // ignore: only helps to find the cause
			f.Close()                               // ignore: same
		}
		restart()
		return
	}
}
