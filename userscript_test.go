// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"strings"
	"testing"
)

func TestUserScriptVersion(t *testing.T) {
	for in, want := range map[string]string{"1.0.0-beta.10": "0.100.10", "1.2.3": "1.2.3", "dev": "0.0.0", "1.0": "0.0.0"} {
		if got := userScriptVersion(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

func TestUserScript(t *testing.T) {
	s := userScript("videos.example.org", "1.0.0-beta.10")
	head, _, ok := strings.Cut(s, "// ==/UserScript==\n")
	if !ok || !strings.HasPrefix(s, "// ==UserScript==\n") {
		t.Fatalf("no head: %.200s", s)
	}
	for _, line := range []string{"// @version      0.100.10\n", "// @updateURL    https://videos.example.org/videocatcher.user.js\n", "// @match        *://*/*\n"} {
		if !strings.Contains(head, line) {
			t.Errorf("the head lacks %q", line)
		}
	}
	// The button has to listen before page.js tells.
	home, button, page := strings.Index(s, `const vcHome = "https://videos.example.org/";`), strings.Index(s, "videocatcher-button"), strings.Index(s, "function hookFetch")
	if home < 0 || button < home || page < button {
		t.Errorf("order: %d %d %d", home, button, page)
	}
}
