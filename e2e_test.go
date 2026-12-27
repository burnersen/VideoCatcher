// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// The end to end test (e2e/run.mjs) runs this whole program with its page in
// a real browser. The only difference to the released one: with
// VIDEOCATCHER_E2E=1 a download tries again after a second instead of
// minutes.
// Everything lies below VIDEOCATCHER_V2_HOME; yt-dlp and FFmpeg are in its bin
// folder (run.mjs puts them there).

import (
	"os"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if os.Getenv("VIDEOCATCHER_E2E") != "" {
		retryDelays = []time.Duration{time.Second}
		os.Exit(run(os.Args[1:]))
	}
	os.Exit(m.Run())
}
