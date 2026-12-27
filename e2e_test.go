// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// The end to end test (e2e/run.mjs) needs this program without its window:
// the helper a browser starts, and the part that takes links and downloads
// them. The test program plays both, told by an environment variable:
//
//	VIDEOCATCHER_E2E=host  what the browser starts for the extension
//	VIDEOCATCHER_E2E=app   inbox, queue and yt-dlp, until stdin closes
//
// Everything lies below VIDEOCATCHER_V2_HOME; yt-dlp and FFmpeg are expected in
// its bin folder (run.mjs puts links there).

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	switch os.Getenv("VIDEOCATCHER_E2E") {
	case "host":
		if len(os.Args) > 1 && os.Args[1] == "--request" {
			os.Exit(0) // the window: it runs already (VIDEOCATCHER_E2E=app) and looks into the inbox itself
		}
		paths, err := defaultPaths()
		if err != nil {
			os.Exit(1)
		}
		os.Exit(runNativeHost(paths, os.Stdin, os.Stdout))
	case "app":
		os.Exit(e2eApp())
	}
	os.Exit(m.Run())
}

// e2eApp is the program without its window. Orders come as lines on stdin
// ("add LINK", "cancel ID"); the state is queue.json.
func e2eApp() int {
	paths, err := defaultPaths()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: e2eLevel()}))
	a := NewApp(paths, logger)
	ts := a.tools.ts
	a.queue = newQueue(execRunner{}, ts, func(tool string) bool { return tool != "deno" }, paths.DataDir, logger)
	a.queue.delays = []time.Duration{time.Second}
	a.queue.SetParallel(4)
	a.cfg.DownloadDir = os.Getenv("VIDEOCATCHER_E2E_OUT")
	a.cfg.Defaults.EmbedMetadata = false
	a.speed = newSpeedControl(100, 0, logger)
	defer a.speed.Close()
	a.queue.proxy = a.speed.ProxyURL
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.ctx = nil // no window: nothing to tell
	if err := a.queue.load(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	go a.intake.watch(ctx, a.accept)
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		what, id, _ := strings.Cut(in.Text(), " ")
		switch what {
		case "add": // a link pasted into the window
			o := a.cfg.Defaults
			o.OutputDir = a.cfg.DownloadDir
			_, err = a.queue.Add(id, o, "window", "", "", "")
		case "cancel":
			err = a.queue.Cancel(id)
		default:
			err = fmt.Errorf("unknown order %q", what)
		}
		if err != nil {
			logger.Error("order", "err", err)
		}
	}
	a.queue.Close()
	return 0
}

// e2eLevel: VIDEOCATCHER_E2E_DEBUG=1 logs every line of yt-dlp.
func e2eLevel() slog.Level {
	if os.Getenv("VIDEOCATCHER_E2E_DEBUG") != "" {
		return slog.LevelDebug
	}
	return slog.LevelInfo
}
