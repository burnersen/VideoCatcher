// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// protectForUser lets Windows seal data for the account of this user (DPAPI).
func protectForUser(data []byte, what string) ([]byte, error) {
	return dpapi(data, what, func(in, extra, out *windows.DataBlob) error {
		return windows.CryptProtectData(in, nil, extra, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, out)
	})
}

func unprotectForUser(data []byte, what string) ([]byte, error) {
	return dpapi(data, what, func(in, extra, out *windows.DataBlob) error {
		return windows.CryptUnprotectData(in, nil, extra, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, out)
	})
}

func dpapi(data []byte, what string, call func(in, extra, out *windows.DataBlob) error) ([]byte, error) {
	if len(data) == 0 || what == "" {
		return nil, errors.New("nothing to seal or open")
	}
	name := []byte(displayName + " " + what)
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	extra := windows.DataBlob{Size: uint32(len(name)), Data: &name[0]}
	var out windows.DataBlob
	if err := call(&in, &extra, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data))) // ignore: frees the copy of Windows
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}
