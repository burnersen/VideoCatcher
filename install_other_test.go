// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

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
		if slices.Contains(line, "VC_BINARY=/tmp/vc") != c.own || !slices.Contains(line, "VC_RELEASES="+appRepo+"/releases") {
			t.Errorf("%v: %v", c.args, line)
		}
	}
}
