// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// Names and version of the program, in one place for every file.

// version is set by the release build with -ldflags "-X main.version=1.2.3".
// Local builds say "dev". Never edit it by hand: the tag is the only source.
var version = "dev"

const (
	appName     = "VideoCatcher" // file and folder names
	appID       = "videocatcher" // lower case: log file name
	displayName = "VideoCatcher" // window title and texts for users
)

// Until 1.0.0 the program was called like this (oldname.go).
const (
	oldName    = "VideoCatcher-v2"
	oldID      = "videocatcher-v2"
	oldHomeEnv = "VIDEOCATCHER_V2_HOME"
)
