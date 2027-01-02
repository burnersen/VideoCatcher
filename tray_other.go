// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !windows

package main

// The icon in the notification area of a Linux desktop and its messages.
// The icon goes through StatusNotifierItem, which KDE, XFCE, Cinnamon, MATE
// and Ubuntu's GNOME show; a bare GNOME needs an extension for it. Messages
// come through the notification service every desktop has, so they work
// without the icon too.

import (
	_ "embed"
	"errors"
	"os"
	"sync"
	"time"

	"fyne.io/systray"
	"github.com/godbus/dbus/v5"
)

//go:embed frontend/dist/icon-tray.png
var trayPNG []byte

type trayIcon struct {
	mu      sync.Mutex
	texts   TrayTexts
	tip     string
	balloon bool
	conn    *dbus.Conn // for messages; nil: the desktop has no such service
	shown   map[uint32]bool
	open    *systray.MenuItem
	copy    *systray.MenuItem
	quit    *systray.MenuItem
	onOpen  func()
	end     func()
}

// hasDesktop says whether this program was started inside a desktop.
func hasDesktop() bool { return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "" }

// noPanic: the library panics when the message bus of the desktop is gone
// (the user signs out). An icon is no reason to end downloads.
func noPanic() { recover() }

func newTray(onOpen, onCopy, onQuit func()) (*trayIcon, error) {
	if !hasDesktop() {
		return nil, errors.New("no desktop")
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	t := &trayIcon{texts: defaultTrayTexts(), conn: conn, shown: map[uint32]bool{}, onOpen: onOpen}
	ready := make(chan struct{})
	start, end := systray.RunWithExternalLoop(func() {
		defer noPanic()
		systray.SetIcon(trayPNG)
		systray.SetTitle(displayName)
		systray.SetTooltip(displayName)
		systray.SetOnTapped(func() { go onOpen() })
		t.open = systray.AddMenuItem(t.texts.Open, "")
		t.copy = systray.AddMenuItem(t.texts.Copy, "")
		systray.AddSeparator()
		t.quit = systray.AddMenuItem(t.texts.Quit, "")
		close(ready)
		go func() {
			for {
				select {
				case _, ok := <-t.open.ClickedCh:
					if !ok {
						return
					}
					go onOpen()
				case _, ok := <-t.copy.ClickedCh:
					if !ok {
						return
					}
					go onCopy()
				case _, ok := <-t.quit.ClickedCh:
					if !ok {
						return
					}
					go onQuit()
				}
			}
		}()
	}, func() {})
	t.end = end
	start()
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		return nil, errors.New("the notification area does not answer")
	}
	go t.clicks()
	return t, nil
}

const (
	notifyDest = "org.freedesktop.Notifications"
	notifyPath = "/org/freedesktop/Notifications"
)

// clicks opens the page when a message is clicked.
func (t *trayIcon) clicks() {
	if err := t.conn.AddMatchSignal(dbus.WithMatchInterface(notifyDest), dbus.WithMatchMember("ActionInvoked")); err != nil {
		return // the messages still show
	}
	ch := make(chan *dbus.Signal, 8)
	t.conn.Signal(ch)
	for s := range ch {
		if len(s.Body) == 0 {
			continue
		}
		id, ok := s.Body[0].(uint32) // the service tells every program about every message
		t.mu.Lock()
		mine := ok && t.shown[id]
		delete(t.shown, id)
		t.mu.Unlock()
		if mine {
			go t.onOpen()
		}
	}
}

// SetTexts changes the words of menu, tooltip and messages.
func (t *trayIcon) SetTexts(x TrayTexts) {
	defer noPanic()
	t.mu.Lock()
	t.texts = x
	t.mu.Unlock()
	t.open.SetTitle(x.Open)
	t.copy.SetTitle(x.Copy)
	t.quit.SetTitle(x.Quit)
}

// Show sets the tooltip of the icon, which is there already; tell: say once
// that the program runs here.
func (t *trayIcon) Show(tip string, tell bool) error {
	t.SetTip(tip)
	if x := t.Texts(); tell && x.BalloonText != "" {
		t.Notify(x.BalloonTitle, x.BalloonText)
	}
	return nil
}

func (t *trayIcon) SetTip(tip string) {
	defer noPanic()
	t.mu.Lock()
	same := t.tip == tip
	t.tip = tip
	t.mu.Unlock()
	if !same {
		systray.SetTooltip(tip)
	}
}

// Notify shows a message of the desktop. It never waits long for it.
func (t *trayIcon) Notify(title, text string) {
	go func() {
		call := t.conn.Object(notifyDest, notifyPath).Go(notifyDest+".Notify", 0, make(chan *dbus.Call, 1),
			displayName, uint32(0), appID, title, escapeMarkup(text), []string{"default", t.Texts().Open},
			map[string]dbus.Variant{"desktop-entry": dbus.MakeVariant(appID)}, int32(-1))
		select {
		case <-call.Done:
		case <-time.After(5 * time.Second):
			return
		}
		var id uint32
		if call.Store(&id) != nil {
			return // no such service: the list on the page says the same
		}
		t.mu.Lock()
		if len(t.shown) > 100 {
			t.shown = map[uint32]bool{}
		}
		t.shown[id] = true
		t.mu.Unlock()
	}()
}

func (t *trayIcon) Texts() TrayTexts {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.texts
}

// Close removes the icon.
func (t *trayIcon) Close() {
	t.end()
	t.conn.Close() // ignore: the program ends
}
