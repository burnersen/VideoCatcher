// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// protectForUser lets Windows seal data for the account of this user (DPAPI).
func protectForUser(data []byte, what string) ([]byte, error) {
	return dpapi(data, displayName+" "+what, func(in, extra, out *windows.DataBlob) error {
		return windows.CryptProtectData(in, nil, extra, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, out)
	})
}

func unprotectForUser(data []byte, what string) ([]byte, error) {
	open := func(in, extra, out *windows.DataBlob) error {
		return windows.CryptUnprotectData(in, nil, extra, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, out)
	}
	plain, err := dpapi(data, displayName+" "+what, open)
	if err != nil {
		// Sealed before 1.0.0. This stays for good: old files must open.
		if old, oldErr := dpapi(data, oldName+" "+what, open); oldErr == nil {
			return old, nil
		}
	}
	return plain, err
}

func dpapi(data []byte, label string, call func(in, extra, out *windows.DataBlob) error) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("nothing to seal or open")
	}
	name := []byte(label)
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	extra := windows.DataBlob{Size: uint32(len(name)), Data: &name[0]}
	var out windows.DataBlob
	if err := call(&in, &extra, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data))) // ignore: frees the copy of Windows
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}
