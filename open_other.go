// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !windows

package main

// The file manager, the browser and the videocatcher:// link on Linux.

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"
)

// xdgOpen hands something to the desktop.
func xdgOpen(what string) error {
	if !hasDesktop() {
		return errors.New("no desktop")
	}
	cmd := exec.Command("xdg-open", what)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start xdg-open: %w", err)
	}
	go cmd.Wait() // ignore: what it opened runs on its own
	return nil
}

func openDefaultBrowser(u string) error { return xdgOpen(u) }
func openFile(path string) error        { return xdgOpen(path) }
func openFolder(dir string) error       { return xdgOpen(dir) }

// showInFolder asks the file manager to show the file marked in its folder;
// one that cannot do that opens the folder.
func showInFolder(path string) error {
	conn, err := dbus.ConnectSessionBus()
	if err == nil {
		defer conn.Close() // only for this call
		uri := (&url.URL{Scheme: "file", Path: path}).String()
		if busCall(conn, "org.freedesktop.FileManager1", "/org/freedesktop/FileManager1", "org.freedesktop.FileManager1.ShowItems", []string{uri}, "").Err == nil {
			return nil
		}
	}
	return openFolder(filepath.Dir(path))
}

// systemDownloads is the user's folder for downloads, by the name it has in
// the user's language (~/.config/user-dirs.dirs, written by the desktop).
func systemDownloads() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	raw, err := readLimited(filepath.Join(configHome(home), "user-dirs.dirs"), 64<<10)
	if err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			v, ok := strings.CutPrefix(strings.TrimSpace(line), "XDG_DOWNLOAD_DIR=")
			if !ok {
				continue
			}
			dir := filepath.Clean(strings.Replace(strings.Trim(v, `"`), "$HOME", home, 1))
			if filepath.IsAbs(dir) && dir != filepath.Clean(home) { // the home folder itself means "none"
				return dir
			}
		}
	}
	return filepath.Join(home, "Downloads")
}

func configHome(home string) string {
	if d := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(d) {
		return d
	}
	return filepath.Join(home, ".config")
}

func dataHome(home string) string {
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		return d
	}
	return filepath.Join(home, ".local", "share")
}

// desktopQuote writes a path for the Exec key of a desktop file (Desktop
// Entry Specification: in double quotes, a few characters with \ before;
// % stands for itself only doubled).
func desktopQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`, `%`, `%%`).Replace(s) + `"`
}

// The link: a desktop file of its own that takes this kind of link, chosen
// with xdg-mime, for this user only.
func protocolEntry(scheme, exe string) string {
	return "[Desktop Entry]\nType=Application\nName=" + displayName + "\nExec=" + desktopQuote(exe) + " %u\n" +
		"Icon=" + appID + "\nTerminal=false\nNoDisplay=true\nMimeType=x-scheme-handler/" + scheme + ";\n"
}

func protocolPath(scheme string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dataHome(home), "applications", scheme+"-link.desktop"), nil
}

func protocolRegistered() bool {
	p, err := protocolPath(protocolScheme)
	if err != nil {
		return false
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	raw, err := readLimited(p, 64<<10)
	return err == nil && string(raw) == protocolEntry(protocolScheme, exe)
}

// schemeKnown: this user has an entry for this kind of link.
func schemeKnown(scheme string) bool {
	p, err := protocolPath(scheme)
	return err == nil && fileExists(p)
}

func registerProtocol() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find own program: %w", err)
	}
	return registerScheme(protocolScheme, exe)
}

func registerScheme(scheme, exe string) error {
	p, err := protocolPath(scheme)
	if err != nil {
		return err
	}
	if err := writeFileAtomic(p, []byte(protocolEntry(scheme, exe)), 0o644); err != nil {
		return err
	}
	if out, err := exec.Command("xdg-mime", "default", filepath.Base(p), "x-scheme-handler/"+scheme).CombinedOutput(); err != nil {
		os.Remove(p) // ignore: cleanup after the error that is returned
		return fmt.Errorf("xdg-mime: %w: %s", err, clip(string(out), 200))
	}
	if tool, err := exec.LookPath("update-desktop-database"); err == nil {
		exec.Command(tool, filepath.Dir(p)).Run() // ignore: only helps desktops that keep a cache
	}
	return nil
}

func unregisterProtocol() error {
	for _, scheme := range []string{protocolScheme, oldScheme} {
		p, err := protocolPath(scheme)
		if err != nil {
			return err
		}
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil // the choice in mimeapps.list names a file that is gone, which desktops pass over
}

// escapeMarkup: the text of a message is a little HTML on many desktops.
func escapeMarkup(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// showFatal tells why the program cannot start: in the terminal it was
// started in, and as a message of the desktop.
func showFatal(what string, err error) {
	text := errorLine(err)
	fmt.Fprintf(os.Stderr, "%s %s.\n%s\n", displayName, what, text)
	conn, berr := dbus.ConnectSessionBus()
	if berr != nil || !hasDesktop() {
		return
	}
	defer conn.Close()                                                                         // only for this message
	busCall(conn, notifyDest, notifyPath, notifyDest+".Notify", displayName, uint32(0), appID, // ignore: the terminal has it too
		displayName+" "+what, escapeMarkup(text), []string{}, map[string]dbus.Variant{}, int32(0))
}

func diskSpace(dir string) (free, total int64, err error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), int64(st.Blocks) * int64(st.Bsize), nil
}
