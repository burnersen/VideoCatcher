// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// What can be done in a terminal, beside starting the program:
//
//	-version        name and version
//	password        the password of the page for other devices (signin.go)
//	status          does it run, and where
//	newest          the tag of a newer release, or nothing (for linux/setup.sh)
//	install, uninstall, setup, setup-script   Linux only (install_linux.go)

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"golang.org/x/term"
)

// commands by their first word; the answer is the exit code. The ones of
// Linux are added in install_other.go.
var commands = map[string]func(paths appPaths, args []string) int{
	"-version":  printVersion,
	"--version": printVersion,
	"version":   printVersion,
	"password":  passwordCommand,
	"status":    statusCommand,
	"set":       setCommand,
	"newest":    newestCommand,
}

func printVersion(appPaths, []string) int {
	fmt.Fprintln(console(), spokenName(os.Executable)+" "+version) // ignore: nobody listens
	return 0
}

// complain says what went wrong in the terminal.
func complain(err error) int {
	fmt.Fprintln(console(), errorLine(err)) // ignore: nobody listens
	return 1
}

// passwordCommand asks for the password of the page for other devices, or
// reads it from stdin (--password-stdin, for the setup). --second-off
// switches the second step off with it, for a phone that is gone.
func passwordCommand(paths appPaths, args []string) int {
	out := console()
	secondOff := slices.Contains(args, "--second-off")
	args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--second-off" })
	var pw string
	if len(args) == 1 && args[0] == "--password-stdin" {
		raw, err := io.ReadAll(io.LimitReader(os.Stdin, 4<<10))
		if err != nil {
			return complain(err)
		}
		pw = strings.TrimRight(string(raw), "\r\n")
	} else {
		ask := func(what string) (string, error) {
			fmt.Fprint(out, what+": ") // ignore: nobody listens
			fd := int(os.Stdin.Fd())
			if !term.IsTerminal(fd) {
				line, err := bufio.NewReader(os.Stdin).ReadString('\n')
				return strings.TrimRight(line, "\r\n"), err
			}
			raw, err := term.ReadPassword(fd)
			fmt.Fprintln(out) // ignore: nobody listens
			return string(raw), err
		}
		first, err := ask(fmt.Sprintf("New password for the page (at least %d characters)", minPassword))
		if err != nil {
			return complain(err)
		}
		second, err := ask("Once more")
		if err != nil {
			return complain(err)
		}
		if first != second {
			return complain(userError(nil, "The two passwords are not the same", "Nothing was changed. Try again."))
		}
		pw = first
	}
	if err := os.MkdirAll(paths.DataDir, 0o700); err != nil {
		return complain(fileError(err, "create the folder", paths.DataDir))
	}
	if err := setPassword(paths.DataDir, pw, secondOff); err != nil {
		return complain(err)
	}
	fmt.Fprintln(out, "The password is set. Every device has to sign in again.") // ignore: nobody listens
	if name := newSignIn(paths.DataDir).userName(); name != "" {
		fmt.Fprintln(out, "The user name is: "+name) // ignore: nobody listens
	}
	return 0
}

// running is the program of this user that runs now.
func running(paths appPaths) (instance, bool) {
	var in instance
	raw, err := readLimited(instanceFile(paths.DataDir), 4<<10)
	if err != nil || json.Unmarshal(raw, &in) != nil {
		return in, false
	}
	// A start by itself that brings nothing: the program only answers.
	_, err = handOver(paths.DataDir, []string{autostartFlag})
	return in, err == nil
}

// statusCommand: 0 when the program runs, else 3 (as systemctl).
func statusCommand(paths appPaths, _ []string) int {
	out := console()
	in, ok := running(paths)
	if !ok {
		fmt.Fprintln(out, displayName+" does not run.") // ignore: nobody listens
		return 3
	}
	fmt.Fprintf(out, "%s runs (process %d, page at http://127.0.0.1:%d).\n", displayName, in.PID, in.Port) // ignore: nobody listens
	if c := peekConfig(paths.ConfigFile); c.ServerAddress != "" {
		for _, h := range c.ServerHosts {
			fmt.Fprintf(out, "For other devices: https://%s\n", h) // ignore: nobody listens
		}
	}
	return 0
}

// newestCommand prints the tag of a newer release ("v1.2.3"), or nothing.
func newestCommand(appPaths, []string) int {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	v, err := newerApp(ctx, newHTTPClient(), version)
	if err != nil {
		return complain(err)
	}
	if v != "" {
		fmt.Fprintln(console(), "v"+v) // ignore: nobody listens
	}
	return 0
}

// setCommand changes settings in the file: "set serverHosts=videos.example.org
// serverFolder=/home/me/Videos". The setup of a server uses it, so only the
// program writes its file and every value is checked. It counts from the
// next start on.
func setCommand(paths appPaths, args []string) int {
	res, err := loadConfig(paths.ConfigFile)
	if err != nil {
		return complain(err)
	}
	if len(args) == 0 {
		return complain(userError(nil, "Nothing to set", "Example: "+appID+" set parallelDownloads=3"))
	}
	for _, a := range args {
		key, value, ok := strings.Cut(a, "=")
		s, known := findSetting(key)
		if !ok || !known {
			return complain(userError(nil, "There is no setting "+clip(key, 60), "They are listed in "+paths.ConfigFile))
		}
		if err := s.apply(&res.Config, value); err != nil {
			return complain(userError(err, s.key+" cannot be "+clip(value, 200), err.Error()))
		}
	}
	if err := saveConfig(paths.ConfigFile, res.Config); err != nil {
		return complain(err)
	}
	fmt.Fprintln(console(), "Saved in "+paths.ConfigFile) // ignore: nobody listens
	return 0
}
