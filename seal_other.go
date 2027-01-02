// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

//go:build !windows

package main

import "errors"

var errOnlyWindows = errors.New("only Windows can seal and open this")

func protectForUser([]byte, string) ([]byte, error)   { return nil, errOnlyWindows }
func unprotectForUser([]byte, string) ([]byte, error) { return nil, errOnlyWindows }
