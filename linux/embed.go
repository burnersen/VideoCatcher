// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

// Package linux carries the setup of a server inside the program, so one
// file sets up a server (install_other.go).
package linux

import _ "embed" // the scripts below

// Setup is setup.sh as it was when the program was built.
//
//go:embed setup.sh
var Setup []byte

// WireGuard is the part of the setup that connects phones, beside it.
//
//go:embed wireguard.sh
var WireGuard []byte
