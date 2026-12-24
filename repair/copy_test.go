// Package repair of VideoCatcher, CryptBridge-v2 and ShrinkForge
// Copyright (C) 2026 burnersen (https://github.com/burnersen)
// SPDX-License-Identifier: GPL-3.0-only

package repair

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
)

// TestCopyIsSealed: this folder is the same in three programs. A change
// here must raise VERSION (compare.sh), or the others never hear of it.
func TestCopyIsSealed(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, e := range entries { // sorted by name, as the list is
		if e.Name() == "SHA256SUMS" || !e.Type().IsRegular() {
			continue
		}
		data, err := os.ReadFile(e.Name())
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "%x  %s\n", sha256.Sum256(bytes.ReplaceAll(data, []byte("\r"), nil)), e.Name())
	}
	list, err := os.ReadFile("SHA256SUMS")
	if err != nil {
		t.Fatal(err)
	}
	if string(bytes.ReplaceAll(list, []byte("\r"), nil)) != b.String() {
		t.Error("This folder changed. VideoCatcher, CryptBridge-v2 and ShrinkForge have the same: " +
			"see the top of repair.go, then run \"bash compare.sh --seal\" here and take it over there.")
	}
}
