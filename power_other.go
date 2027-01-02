// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !windows

package main

// Sleep, hibernate, shut down, and keeping the computer awake on Linux:
// through logind (systemd), which asks nobody for a password when the user
// sits at the computer. The desktops look at their own list of programs
// that do not want sleep, so these are told as well.

import (
	"context"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"
)

const (
	loginDest  = "org.freedesktop.login1"
	loginPath  = "/org/freedesktop/login1"
	loginIface = loginDest + ".Manager."
	busWait    = 3 * time.Second
)

var powerMethods = []struct{ choice, method string }{{"sleep", "Suspend"}, {"hibernate", "Hibernate"}, {"shutdown", "PowerOff"}}

// powerChoices: what this computer lets this user do without a password.
var powerChoices = sync.OnceValue(func() []string {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return nil // no systemd: only "quit" is offered
	}
	defer conn.Close() // only for these questions
	var out []string
	for _, p := range powerMethods {
		var can string
		if busCall(conn, loginDest, loginPath, loginIface+"Can"+p.method).Store(&can) == nil && can == "yes" {
			out = append(out, p.choice)
		}
	}
	return out
})

func busCall(conn *dbus.Conn, dest, path, method string, args ...any) *dbus.Call {
	ctx, cancel := context.WithTimeout(context.Background(), busWait)
	defer cancel()
	return conn.Object(dest, dbus.ObjectPath(path)).CallWithContext(ctx, method, 0, args...)
}

func power(method string) error {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return err
	}
	defer conn.Close() // only for this call
	return busCall(conn, loginDest, loginPath, loginIface+method, false).Err
}

func suspendPC(hibernate bool) error {
	if hibernate {
		return power("Hibernate")
	}
	return power("Suspend")
}

func shutdownPC() error { return power("PowerOff") }

// awake keeps the computer from sleeping by itself. Every wish belongs to a
// connection: closing them ends it, also when this program crashes.
type awake struct {
	mu    sync.Mutex
	on    bool
	conns []*dbus.Conn
	file  int // logind's answer; -1: none
	want  chan bool
}

func newAwake() *awake {
	a := &awake{want: make(chan bool, 1), file: -1}
	go func() {
		for on := range a.want {
			a.set(on)
		}
	}()
	return a
}

// Set never waits: the newest wish counts.
func (a *awake) Set(on bool) {
	for {
		select {
		case a.want <- on:
			return
		default:
		}
		select {
		case <-a.want: // an older wish nobody took yet
		default:
		}
	}
}

func (a *awake) set(on bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if on == a.on {
		return
	}
	a.on = on
	if !on {
		for _, c := range a.conns {
			c.Close() // ignore: gone is what it should be
		}
		a.conns = nil
		if a.file >= 0 {
			unix.Close(a.file) // ignore: gone is what it should be
			a.file = -1
		}
		return
	}
	const why = "Downloads are running"
	// Each one that is not there is no harm: the computer then sleeps as
	// it always did.
	if c, err := dbus.ConnectSystemBus(); err == nil {
		// The answer is a file that holds the wish as long as it is open.
		var fd dbus.UnixFD
		if busCall(c, loginDest, loginPath, loginIface+"Inhibit", "idle", displayName, why, "block").Store(&fd) == nil {
			unix.CloseOnExec(int(fd)) // else a running yt-dlp would hold it too
			a.file = int(fd)
		}
		c.Close() // ignore: the file is all that counts
	}
	if c, err := dbus.ConnectSessionBus(); err == nil {
		const suspend = uint32(4) // GNOME: no sleep; the screen may go off
		ok := busCall(c, "org.gnome.SessionManager", "/org/gnome/SessionManager", "org.gnome.SessionManager.Inhibit", appID, uint32(0), why, suspend).Err == nil
		if !ok {
			ok = busCall(c, "org.freedesktop.PowerManagement.Inhibit", "/org/freedesktop/PowerManagement/Inhibit", "org.freedesktop.PowerManagement.Inhibit.Inhibit", displayName, why).Err == nil
		}
		if ok {
			a.conns = append(a.conns, c)
		} else {
			c.Close() // ignore: not needed
		}
	}
}
