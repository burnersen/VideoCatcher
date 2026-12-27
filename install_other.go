// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

//go:build !windows

package main

// One file per system, on Linux with these commands:
//
//	videocatcher-v2 setup [...]  a server: the setup carried inside (linux/setup.sh)
//	videocatcher-v2 install      a desktop: into ~/.local/bin and the start menu
//	videocatcher-v2 uninstall    takes back whichever of the two was done

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/burnersen/videocatcher-v2/linux"
)

const (
	serverBinary = "/usr/local/bin/" + appID // where the setup puts the program
	serverUnit   = "/etc/systemd/system/" + appID + ".service"
	installMark  = "X-VideoCatcher-v2-Installed=true"
)

func init() {
	commands["setup"] = setupCommand
	commands["install"] = installCommand
	commands["uninstall"] = uninstallCommand
	commands["icon"] = iconCommand
}

// programFile is this program, links followed.
func programFile() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", userError(err, "The program cannot find its own file", "")
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return exe, nil
}

// iconCommand writes the icon to stdout, for the setup.
func iconCommand(appPaths, []string) int {
	raw, err := assets.ReadFile("frontend/dist/icon-512.png")
	if err == nil {
		_, err = os.Stdout.Write(raw)
	}
	if err != nil {
		return complain(err)
	}
	return 0
}

// setupLine is the command that runs the script as root. It gets this
// program's file, so it installs what was started and downloads nothing,
// and the port of this SSH connection, which the firewall must leave open.
func setupLine(script, exe string, euid int, sshConnection string, args []string) []string {
	line := []string{"env", "VC2_RELEASES=" + appRepo + "/releases"}
	if len(args) == 0 || args[0] != "update" && args[0] != "helper" { // these two fetch the newest
		line = append(line, "VC2_BINARY="+exe)
	}
	if f := strings.Fields(sshConnection); len(f) == 4 {
		line = append(line, "VC2_SSH_PORT="+f[3])
	}
	line = append(append(line, "bash", script), args...)
	if euid != 0 {
		line = append([]string{"sudo"}, line...)
	}
	return line
}

func setupCommand(_ appPaths, args []string) int {
	if err := runSetup(args); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return ee.ExitCode() // the setup has told what went wrong itself
		}
		return complain(err)
	}
	return 0
}

func runSetup(args []string) error {
	exe, err := programFile()
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", appID+"-setup-") // 0700
	if err != nil {
		return userError(err, "The setup could not be prepared", "")
	}
	defer os.RemoveAll(dir) // only the copies of the scripts
	script := filepath.Join(dir, "setup.sh")
	if err := os.WriteFile(script, linux.Setup, 0o700); err != nil {
		return userError(err, "The setup could not be prepared", "")
	}
	if err := os.WriteFile(filepath.Join(dir, "wireguard.sh"), linux.WireGuard, 0o600); err != nil {
		return userError(err, "The setup could not be prepared", "")
	}
	line := setupLine(script, exe, os.Geteuid(), os.Getenv("SSH_CONNECTION"), args)
	cmd := exec.Command(line[0], line[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return err
		}
		return userError(err, "The setup could not be started", strings.Join(line, " "))
	}
	return nil
}

// desktopPlaces are the files of an installation for one user.
type desktopPlaces struct{ bin, entry, icon string }

func installPlaces() (desktopPlaces, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return desktopPlaces{}, userError(err, "Your home folder was not found", "")
	}
	data := dataHome(home)
	return desktopPlaces{bin: filepath.Join(home, ".local", "bin", appID),
		entry: filepath.Join(data, "applications", appID+".desktop"),
		icon:  filepath.Join(data, "icons", "hicolor", "512x512", "apps", appID+".png")}, nil
}

func menuEntry(p desktopPlaces) string {
	return "[Desktop Entry]\nVersion=1.0\nType=Application\nName=" + displayName +
		"\nGenericName=Video downloads\nGenericName[de]=Videos herunterladen" +
		"\nComment=Catch videos from almost any site\nComment[de]=Videos von fast jeder Seite laden" +
		"\nExec=" + desktopQuote(p.bin) + "\nIcon=" + p.icon +
		"\nTerminal=false\nCategories=AudioVideo;Network;\nKeywords=video;download;yt-dlp;\nStartupNotify=false\n" + installMark + "\n"
}

func installCommand(paths appPaths, _ []string) int {
	p, err := installPlaces()
	if err != nil {
		return complain(err)
	}
	switch {
	case os.Geteuid() == 0:
		return complain(userError(nil, "Please install without sudo: the program is installed for your user", "For a server: ./"+appID+" setup"))
	case fileExists(serverUnit):
		return complain(userError(nil, "This computer is set up as a server", "The setup installs and updates the program here: "+appID+" setup"))
	}
	exe, err := programFile()
	if err != nil {
		return complain(err)
	}
	_, ran := running(paths)
	if err := placeProgram(exe, p.bin); err != nil {
		return complain(userError(err, "The program could not be put into "+filepath.Dir(p.bin), ""))
	}
	icon, err := assets.ReadFile("frontend/dist/icon-512.png")
	if err == nil {
		err = writeFileAtomic(p.icon, icon, 0o644)
	}
	if err == nil {
		err = writeFileAtomic(p.entry, []byte(menuEntry(p)), 0o644)
	}
	if err != nil {
		return complain(userError(err, "The start menu entry could not be written", p.entry))
	}
	refreshMenu(p)
	fmt.Printf("Installed: %s\nIn the start menu: %s\nTo remove it again: %s uninstall\n", p.bin, displayName, p.bin)
	if ran {
		if exe != p.bin {
			fmt.Println("The program still runs in its old version. End it once (its icon, or Settings > Quit) and start it from the start menu.")
		}
		return 0
	}
	if !hasDesktop() {
		return 0
	}
	if err := startDetached(p.bin); err != nil {
		return complain(userError(err, "The program could not be started", "Start it from the start menu."))
	}
	fmt.Println("Started: the page opens in the browser.")
	return 0
}

// refreshMenu only helps desktops that keep a cache of their menu.
func refreshMenu(p desktopPlaces) {
	if tool, err := exec.LookPath("update-desktop-database"); err == nil {
		exec.Command(tool, filepath.Dir(p.entry)).Run() // ignore: see above
	}
}

// placeProgram copies the program into place; the one of before stays as
// .bak. (The downloaded file stays where it is: it is the user's.)
func placeProgram(exe, bin string) error {
	if exe == bin {
		return nil
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	old, err := os.ReadFile(bin)
	switch {
	case err == nil && bytes.Equal(old, data):
		return nil
	case err == nil:
		if err := os.Rename(bin, bin+".bak"); err != nil {
			return err
		}
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	return writeFileAtomic(bin, data, 0o755)
}

func uninstallCommand(paths appPaths, args []string) int {
	if fileExists(serverUnit) {
		return setupCommand(paths, []string{"uninstall"})
	}
	p, err := installPlaces()
	if err != nil {
		return complain(err)
	}
	raw, err := os.ReadFile(p.entry)
	if err != nil || !strings.Contains(string(raw), installMark) {
		return complain(userError(err, displayName+" is not installed for this user", "A file that was only downloaded is removed by deleting it."))
	}
	if _, runs := running(paths); runs {
		return complain(userError(nil, "The program still runs", "End it first (its icon, or Settings > Quit on the page)."))
	}
	if len(args) != 1 || args[0] != "--yes" {
		fmt.Printf("Removes the program, its start menu entry, the start with the computer and the link to the browsers.\nStays: your videos and settings (%s, %s).\nUninstall %s? [y/N]: ",
			filepath.Dir(paths.ConfigFile), paths.DataDir, displayName)
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n') // ignore: no answer means no
		if a := strings.ToLower(strings.TrimSpace(line)); a != "y" && a != "yes" && a != "j" && a != "ja" {
			return 0
		}
	}
	errs := []error{setAutostart("", false), unregisterNativeHost()}
	if protocolFile, err := protocolPath(); err == nil && fileExists(protocolFile) {
		errs = append(errs, unregisterProtocol())
	}
	for _, f := range []string{p.entry, p.icon, p.bin, p.bin + ".bak"} {
		if err := os.Remove(f); !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	refreshMenu(p)
	if err := errors.Join(errs...); err != nil {
		return complain(userError(err, "Not everything could be removed", err.Error()))
	}
	fmt.Println(displayName + " removed.")
	return 0
}
