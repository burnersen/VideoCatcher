// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

//go:build !windows

package main

import (
	"slices"
	"testing"
)

// The setup installs the file it was started from; an update, also one the
// page asked for, fetches the newest release instead.
func TestSetupLine(t *testing.T) {
	for _, c := range []struct {
		args []string
		own  bool
	}{{nil, true}, {[]string{"status"}, true}, {[]string{"update"}, false}, {[]string{"helper"}, false}} {
		line := setupLine("/tmp/s.sh", "/tmp/vc", 0, "", c.args)
		if slices.Contains(line, "VC2_BINARY=/tmp/vc") != c.own || !slices.Contains(line, "VC2_RELEASES="+appRepo+"/releases") {
			t.Errorf("%v: %v", c.args, line)
		}
	}
}
