// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// Explorer, the browser and the videocatcher:// link, on Windows.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// showInFolder opens Explorer with the file selected. Explorer reads its
// command line itself, so the argument is passed as it must look there.
func showInFolder(path string) error {
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: fmt.Sprintf(`explorer.exe /select,"%s"`, path)}
	// Explorer ends with exit code 1 even when it worked.
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start explorer: %w", err)
	}
	go cmd.Wait() // ignore: its exit code means nothing, see above
	return nil
}

// openFile opens a file with the program Windows has for its kind, like a
// double click in Explorer. The caller decides which kinds (app.go,
// playable).
func openFile(path string) error {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	verb, _ := windows.UTF16PtrFromString("open") // ignore: constant text without NUL
	if err := windows.ShellExecute(0, verb, p, nil, nil, windows.SW_SHOWNORMAL); err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	return nil
}

// openDefaultBrowser opens a page in the default browser.
func openDefaultBrowser(u string) error { return openFile(u) }

// systemDownloads is the user's folder for downloads, also when it was moved
// to another drive.
func systemDownloads() string {
	if dir, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0); err == nil {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Downloads")
}

func diskSpace(dir string) (free, total int64, err error) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, 0, err
	}
	var mine, all, any uint64
	if err := windows.GetDiskFreeSpaceEx(p, &mine, &all, &any); err != nil {
		return 0, 0, err
	}
	return int64(mine), int64(all), nil
}

// hasDesktop: Windows always has one.
func hasDesktop() bool { return true }

// showFatal tells why the program cannot start. It has no console: a log
// line alone would end it without a word.
func showFatal(what string, err error) {
	text := fmt.Sprintf("%s %s.\n\n%s\n\nIf it stays: %s/issues", displayName, what, errorLine(err), appRepo)
	title, _ := syscall.UTF16PtrFromString(displayName) // ignore: constant text without NUL
	body, perr := syscall.UTF16PtrFromString(text)
	if perr != nil {
		body, _ = syscall.UTF16PtrFromString(displayName + " " + what + ".") // ignore: constant text
	}
	const mbIconError = 0x10
	windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW").Call(0,
		uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), mbIconError)
}

func openFolder(dir string) error {
	cmd := exec.Command("explorer.exe", dir)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start explorer: %w", err)
	}
	go cmd.Wait() // ignore: its exit code means nothing, see above
	return nil
}

// The videocatcher:// link is registered for the current user only
// (HKEY_CURRENT_USER, no administrator rights, 08 S9), and only when the
// user turns it on in the settings.
func protocolKey(scheme string) string { return `Software\Classes\` + scheme }

func protocolRegistered() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, protocolKey(protocolScheme)+`\shell\open\command`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close() // read only: a close error changes nothing
	v, _, err := k.GetStringValue("")
	if err != nil {
		return false
	}
	exe, err := os.Executable()
	return err == nil && v == protocolCommand(exe)
}

func protocolCommand(exe string) string { return `"` + exe + `" "%1"` }

func registerProtocol() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find own program: %w", err)
	}
	return registerScheme(protocolScheme, exe)
}

// schemeKnown: somebody takes this kind of link, this program or another.
func schemeKnown(scheme string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, protocolKey(scheme), registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	k.Close() // read only
	return true
}

func registerScheme(scheme, exe string) error {
	key := protocolKey(scheme)
	root, _, err := registry.CreateKey(registry.CURRENT_USER, key, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("create %s: %w", key, err)
	}
	defer root.Close() // written values are kept either way
	if err := root.SetStringValue("", "URL:"+displayName); err != nil {
		return fmt.Errorf("write %s: %w", key, err)
	}
	if err := root.SetStringValue("URL Protocol", ""); err != nil {
		return fmt.Errorf("write %s: %w", key, err)
	}
	cmd, _, err := registry.CreateKey(registry.CURRENT_USER, key+`\shell\open\command`, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("create %s command: %w", key, err)
	}
	defer cmd.Close() // written values are kept either way
	return cmd.SetStringValue("", protocolCommand(exe))
}

func unregisterProtocol() error {
	return errors.Join(unregisterScheme(protocolScheme), unregisterScheme(oldScheme))
}

func unregisterScheme(scheme string) error {
	key := protocolKey(scheme)
	for _, k := range []string{`\shell\open\command`, `\shell\open`, `\shell`, ``} {
		err := registry.DeleteKey(registry.CURRENT_USER, key+k)
		if err != nil && !errors.Is(err, registry.ErrNotExist) && !errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) {
			return fmt.Errorf("remove %s%s: %w", key, k, err)
		}
	}
	return nil
}
