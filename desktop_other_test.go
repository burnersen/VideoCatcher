// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !windows

package main

// The desktop of Linux, played by the test on a message bus of its own: the
// place of the tray icons, the messages, and logind. So the real calls of
// the program are looked at, without a desktop and without switching the
// computer off.

import (
	"bufio"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"
)

type fakeDesktop struct {
	mu       sync.Mutex
	conn     *dbus.Conn
	icon     string // the program that has put its icon there
	messages []string
	calls    []string
	hold     *os.File // our end of what logind gives out: read ends when it is let go
}

func (d *fakeDesktop) note(what string) {
	d.mu.Lock()
	d.calls = append(d.calls, what)
	d.mu.Unlock()
}

func (d *fakeDesktop) seen(what string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, c := range d.calls {
		if c == what {
			return true
		}
	}
	return false
}

type fakeWatcher struct{ d *fakeDesktop }

func (w fakeWatcher) RegisterStatusNotifierItem(service string, sender dbus.Sender) *dbus.Error {
	w.d.mu.Lock()
	w.d.icon = string(sender)
	w.d.mu.Unlock()
	return nil
}

type fakeNotes struct{ d *fakeDesktop }

func (n fakeNotes) Notify(app string, _ uint32, _, title, text string, _ []string, _ map[string]dbus.Variant, _ int32) (uint32, *dbus.Error) {
	n.d.mu.Lock()
	n.d.messages = append(n.d.messages, app+"|"+title+"|"+text)
	n.d.mu.Unlock()
	return 7, nil
}

type fakeLogind struct{ d *fakeDesktop }

func (fakeLogind) CanSuspend() (string, *dbus.Error)   { return "yes", nil }
func (fakeLogind) CanHibernate() (string, *dbus.Error) { return "na", nil }
func (fakeLogind) CanPowerOff() (string, *dbus.Error)  { return "yes", nil }
func (l fakeLogind) Suspend(bool) *dbus.Error          { l.d.note("suspend"); return nil }
func (l fakeLogind) PowerOff(bool) *dbus.Error         { l.d.note("off"); return nil }
func (l fakeLogind) Inhibit(what, _, _, mode string) (dbus.UnixFD, *dbus.Error) {
	var p [2]int
	if err := unix.Pipe2(p[:], unix.O_CLOEXEC); err != nil {
		return 0, dbus.MakeFailedError(err)
	}
	l.d.mu.Lock()
	l.d.hold = os.NewFile(uintptr(p[0]), "hold")
	l.d.mu.Unlock()
	l.d.note("inhibit " + what + " " + mode)
	time.AfterFunc(500*time.Millisecond, func() { unix.Close(p[1]) }) // ours goes, the program's copy stays
	return dbus.UnixFD(p[1]), nil
}

func startDesktop(t *testing.T) *fakeDesktop {
	t.Helper()
	daemon, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("no dbus-daemon here")
	}
	cmd := exec.Command(daemon, "--session", "--nofork", "--print-address")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() }) // ignore: the test ends
	address, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	address = strings.TrimSpace(address)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", address)
	t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", address)
	t.Setenv("DISPLAY", ":99")
	conn, err := dbus.Connect(address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() }) // ignore: the test ends
	d := &fakeDesktop{conn: conn}
	for _, x := range []struct {
		name, path, iface string
		v                 any
	}{
		{"org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher", "org.kde.StatusNotifierWatcher", fakeWatcher{d}},
		{notifyDest, notifyPath, notifyDest, fakeNotes{d}},
		{loginDest, loginPath, loginDest + ".Manager", fakeLogind{d}},
	} {
		if err := conn.Export(x.v, dbus.ObjectPath(x.path), x.iface); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.RequestName(x.name, dbus.NameFlagDoNotQueue); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("not seen: %s", what)
		}
	}
}

func TestDesktopTrayAndMessages(t *testing.T) {
	d := startDesktop(t)
	opened, copied, quit := make(chan bool, 4), make(chan bool, 4), make(chan bool, 4)
	tray, err := newTray(func() { opened <- true }, func() { copied <- true }, func() { quit <- true })
	if err != nil {
		t.Fatal(err)
	}
	defer tray.Close()
	tray.SetTexts(TrayTexts{Open: "Seite öffnen", Copy: "Adresse kopieren", Quit: "Beenden"})
	if err := tray.Show("VideoCatcher", false); err != nil {
		t.Fatal(err)
	}
	icon := func() string { d.mu.Lock(); defer d.mu.Unlock(); return d.icon }
	eventually(t, "the icon", func() bool { return icon() != "" })

	item := d.conn.Object(icon(), "/StatusNotifierItem")
	if err := item.Call("org.kde.StatusNotifierItem.Activate", 0, int32(0), int32(0)).Err; err != nil {
		t.Fatalf("a click on the icon: %v", err)
	}
	click := func(what string, ch chan bool) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(5 * time.Second):
			t.Fatalf("nothing happened: %s", what)
		}
	}
	click("a click on the icon", opened)

	// The menu, as the panel asks for it.
	menu := d.conn.Object(icon(), "/StatusNotifierItem/menu")
	// Not the library's answer for the whole menu (GetLayout): it reads its
	// counter without a lock, which "go test -race" reports.
	find := func(label string) (found int32) {
		eventually(t, label+" in the menu", func() bool {
			var all []struct {
				ID    int32
				Props map[string]dbus.Variant
			}
			if err := menu.Call("com.canonical.dbusmenu.GetGroupProperties", 0, []int32{1, 2, 3, 4, 5, 6}, []string{}).Store(&all); err != nil {
				t.Fatal(err)
			}
			for _, x := range all {
				if x.Props["label"].Value() == label {
					found = x.ID
				}
			}
			return found != 0
		})
		return found
	}
	for label, ch := range map[string]chan bool{"Seite öffnen": opened, "Adresse kopieren": copied, "Beenden": quit} {
		if err := menu.Call("com.canonical.dbusmenu.Event", 0, find(label), "clicked", dbus.MakeVariant(""), uint32(0)).Err; err != nil {
			t.Fatal(err)
		}
		click(label, ch)
	}

	tray.Notify("Fertig", "Ein <b>Film</b> & mehr")
	eventually(t, "the message", func() bool { d.mu.Lock(); defer d.mu.Unlock(); return len(d.messages) == 1 })
	if d.messages[0] != "VideoCatcher|Fertig|Ein &lt;b&gt;Film&lt;/b&gt; &amp; mehr" {
		t.Errorf("message: %s", d.messages[0])
	}
	for _, c := range []struct {
		id   uint32
		mine bool
	}{{8, false}, {7, true}} {
		eventually(t, "the number of the message", func() bool { tray.mu.Lock(); defer tray.mu.Unlock(); return tray.shown[7] })
		if err := d.conn.Emit(notifyPath, notifyDest+".ActionInvoked", c.id, "default"); err != nil {
			t.Fatal(err)
		}
		select {
		case <-opened:
			if !c.mine {
				t.Error("a click on the message of another program opened the page")
			}
		case <-time.After(map[bool]time.Duration{true: 5 * time.Second, false: 300 * time.Millisecond}[c.mine]):
			if c.mine {
				t.Error("a click on the message did nothing")
			}
		}
	}
}

func TestDesktopPower(t *testing.T) {
	d := startDesktop(t)
	if got := strings.Join(powerChoices(), " "); got != "sleep shutdown" {
		t.Errorf("offered: %q", got)
	}
	if err := suspendPC(false); err != nil || !d.seen("suspend") {
		t.Errorf("sleep: %v", err)
	}
	if err := shutdownPC(); err != nil || !d.seen("off") {
		t.Errorf("off: %v", err)
	}
	a := newAwake()
	a.Set(true)
	eventually(t, "the wish to stay awake", func() bool { return d.seen("inhibit idle block") })
	time.Sleep(700 * time.Millisecond) // only the program holds it now
	let := make(chan bool)
	go func() { d.hold.Read(make([]byte, 1)); close(let) }() // ends when nobody holds it any more
	select {
	case <-let:
		t.Fatal("let go while downloads run")
	case <-time.After(300 * time.Millisecond):
	}
	a.Set(false)
	select {
	case <-let:
	case <-time.After(5 * time.Second):
		t.Fatal("the computer stays awake for ever")
	}
}
