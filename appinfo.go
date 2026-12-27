// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// Names and version of the program, in one place for every file.

// version is set by the release build with -ldflags "-X main.version=1.2.3".
// Local builds say "dev". Never edit it by hand: the tag is the only source.
var version = "dev"

const (
	appName     = "VideoCatcher-v2" // file and folder names
	appID       = "videocatcher-v2" // lower case: log file name
	displayName = "VideoCatcher-v2" // window title and texts for users
)
