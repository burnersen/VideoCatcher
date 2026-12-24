// Package repair of VideoCatcher, CryptBridge-v2 and ShrinkForge
// Copyright (C) 2026 burnersen (https://github.com/burnersen)
// SPDX-License-Identifier: GPL-3.0-only

package repair

// Films that stutter everywhere because the order of their pictures got
// lost.
//
// H.264 and H.265 store pictures in another order than they are shown in,
// and the container says for each one when it is shown. Some programs write
// a file without these times (an MP4 without its "ctts" list). A player then
// shows the pictures as they are stored: a few steps ahead, one back, again
// and again. Nothing is lost, because every picture carries its place in
// itself. FFmpeg's filter dts2pts reads it there, so the film is only
// wrapped anew, not encoded. One flaw stays: the filter may give the very
// last picture a time a few pictures too early.

import (
	"context"
	"path"
	"strconv"
	"strings"
	"time"
)

const (
	// OrderFilter is FFmpeg's bitstream filter that gives the times back.
	OrderFilter = "dts2pts"

	looked    = 300 // pictures: about ten seconds, read without decoding
	least     = 10  // fewer say nothing
	proof     = 3   // so many steps back are no accident
	orderTime = 2 * time.Minute
)

// MayLoseOrder says whether a file with this name can have the fault.
func MayLoseOrder(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".mp4", ".m4v", ".mov", ".mkv", ".ts", ".m2ts", ".flv":
		return true
	}
	return false
}

// OrderLost says whether the order of the pictures of src (a file or an address
// FFmpeg can read) got lost. It is true only when both hold: by the
// container every picture is shown right when it is stored, and by the
// pictures themselves that is wrong. So a sound film is never touched,
// whatever made it. An error of FFmpeg means "not proved", not "lost".
func OrderLost(ctx context.Context, run Runner, src string) bool {
	ctx, cancel := context.WithTimeout(ctx, orderTime)
	defer cancel()
	n, back := steps(ctx, run, src)
	if n < least || back > 0 {
		return false // the usual case: the times are there
	}
	n, back = steps(ctx, run, src, "-bsf:v", OrderFilter)
	return n >= least && back >= proof
}

// steps counts the pictures at the start of src, and how often one is shown
// before the one stored in front of it.
func steps(ctx context.Context, run Runner, src string, filter ...string) (n, back int) {
	args := []string{"-hide_banner", "-nostdin", "-loglevel", "error", "-i", src, "-map", "0:v:0", "-c", "copy"}
	args = append(args, filter...)
	args = append(args, "-frames:v", strconv.Itoa(looked), "-f", "framecrc", "-")
	last := int64(0)
	// The error is left out on purpose: what cannot be read is not proved,
	// and what came before it counts.
	_ = run(ctx, args, func(stderr bool, line string) {
		f := strings.Split(line, ",") // stream, dts, pts, duration, size, checksum
		if stderr || len(f) < 6 || strings.HasPrefix(line, "#") {
			return
		}
		pts, err := strconv.ParseInt(strings.TrimSpace(f[2]), 10, 64)
		if err != nil {
			return
		}
		if n > 0 && pts < last {
			back++
		}
		n, last = n+1, pts
	})
	return n, back
}
