// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// What can be done in a terminal, beside starting the program:
//
//	-version        name and version
//	password        the password of the page for other devices (signin.go)
//	status          does it run, and where
//	install, uninstall, setup, setup-script   Linux only (install_linux.go)

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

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
}

func printVersion(appPaths, []string) int {
	fmt.Fprintln(console(), displayName+" "+version) // ignore: nobody listens
	return 0
}

// complain says what went wrong in the terminal.
func complain(err error) int {
	fmt.Fprintln(console(), errorLine(err)) // ignore: nobody listens
	return 1
}

// passwordCommand asks for the password of the page for other devices, or
// reads it from stdin (--password-stdin, for the setup).
func passwordCommand(paths appPaths, args []string) int {
	out := console()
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
	if err := setPassword(paths.DataDir, pw); err != nil {
		return complain(err)
	}
	fmt.Fprintln(out, "The password is set. Every device has to sign in again.") // ignore: nobody listens
	return 0
}

// statusCommand: 0 when the program runs, else 3 (as systemctl).
func statusCommand(paths appPaths, _ []string) int {
	out := console()
	raw, err := readLimited(instanceFile(paths.DataDir), 4<<10)
	var in instance
	if err == nil {
		err = json.Unmarshal(raw, &in)
	}
	if err == nil {
		// A start by itself that brings nothing: the program only answers.
		_, err = handOver(paths.DataDir, []string{autostartFlag})
	}
	if err != nil {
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
