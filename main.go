// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

// VideoCatcher is a download manager for yt-dlp: paste a link or send it
// from the browser, choose quality and subtitles, watch the queue. The
// program runs in the background, its page opens in the browser: on Windows
// and Linux, and on a server for other devices.
//
// Where things are:
//
//	main.go      start and end; a failed start is said in a message
//	commands.go  what can be done in a terminal (password, status, install, setup)
//	single.go    one program per user; a second start hands over (lock_*.go)
//	server.go    the local page: which methods it may call, its files
//	guard.go     who may use the page at this computer
//	signin.go    the page for other devices: password, sessions
//	gate.go      how wrong tries there are slowed down, and why nobody is shut out
//	tally.go     what was tried at the sign-in, for a notice on the page
//	wireguard.go  phones with the address of the server, over WireGuard
//	passkeydoor.go  its passkeys (Face ID, Windows Hello); passkey.go checks them
//	totp.go      its second step, a code from an app (only when switched on)
//	ownkey.go    the user's own key for it, typed or from a QR code
//	userscript.go  the button for Safari on an iPhone, made for this server
//	extension.go  videos the extension of another device sends to this server
//	watchdog.go  a service that does not answer any more starts again
//	events.go    what the program tells the open pages
//	app.go       what runs from start to end, and what it tells
//	page.go      everything the page may call; small methods, one job each
//	remotepage.go  the same for another device, with narrower limits
//	folders.go   choosing folders on the page
//	filelinks.go finished videos on their way to the device with the page
//	logins.go    cookies of sites, given by the user
//	seal*.go     what the program must read again by itself is sealed on the disk
//	secretfile.go  the logins of one download: sealed while it waits, plain while it runs
//	ramdir.go    a folder in memory for these plain copies
//	cookieformats.go  the forms cookies are copied in
//	joblogin.go  which login a run of yt-dlp gets, and the next one when the site wants another
//	browserlogin.go  the logins of this computer's Firefox, for one run of yt-dlp
//	browsers*.go the browsers of this computer, and which one gets the page
//	peer_*.go    whose program asks for the page (guard.go)
//	oldsettings.go  the settings of the first VideoCatcher
//	appinfo.go   name and version
//	intake.go    links from outside: --add, videocatcher://, request files
//	headers.go   request headers a download borrows from the browser
//	memlist.go   a stream list a player built in memory, checked and written for yt-dlp
//	nativehost*.go  the helper the browser extension talks to
//	record.go    recordings from the browser: written by the helper, made into a film
//	mediaparts.go  the pieces of a recording (MP4, WebM), brought into order
//	queue.go     the download manager: jobs, parallel runs, queue.json
//	ways.go      what a download tries next when a link does not work
//	check.go     can this video be loaded, and in which quality (asked by the extension)
//	keep.go      a finished file from parts that were left behind (live streams)
//	mend.go      repairs downloads with a fault of their own (package repair)
//	there.go     a video the folder has already: the user is asked first
//	versions.go  the same for a film that is there in another version
//	place.go     a finished film goes into the download folder once, whole and named
//	repairs.go   the dialog "Repair videos": the same for videos on the disk
//	plugin.go    VideoCatcher's own part of yt-dlp (plugin/)
//	options.go   the settings of a download and yt-dlp's argument list
//	probe.go     what is behind a link (yt-dlp -J), file name preview
//	progress.go  reading yt-dlp's output
//	ytdlp_errors.go  yt-dlp's errors in plain words
//	proc*.go     starting yt-dlp (no console window, job object or process group)
//	unpack.go    where yt-dlp unpacks itself, and that nothing of it stays
//	speed.go     the speed slider: a local relay that limits all downloads
//	names.go     tidy file names (letters and digits, dots between)
//	afterall.go  when all downloads are done: quit, sleep, shut down
//	power_*.go   sleep, hibernate, shut down; keeping the PC awake
//	tray_*.go    the icon in the notification area (traytexts.go: its words)
//	notify.go    what that icon tells while no page is in front
//	clipboard_*.go  noticing copied links
//	autostart*.go  start with the computer
//	appupdate.go is a newer VideoCatcher out?
//	selfupdate.go  installing it, on a click or by itself
//	toolbox.go   yt-dlp, FFmpeg, Deno: status and preparation
//	tools.go     pinned FFmpeg and Deno (runtime.json), tools.json
//	ytdlp.go     newest yt-dlp, checked with its signed checksum list
//	pgp.go       the OpenPGP signature check (standard library only)
//	download.go  checked downloads
//	config.go    settings (INI) from one table
//	open_*.go    file manager, browser, the videocatcher:// registration
//	errors.go    UserError and how errors reach the page
//	logging.go   log file with rotation       (same as template go-cli)
//	oldname.go, goon_*.go, rename.go  the move from VideoCatcher-v2, the name before 1.0.0
//	paths.go     where settings and log live  (same as template go-cli)
//	files.go     atomic writes                (same as template go-cli)
//	e2e/         the whole way tested: pages, a real browser, a finished film
//	linux/       the setup of a server (carried inside the program)
//	frontend/    plain HTML, CSS and JavaScript, no npm, no build step
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// serviceFlag: runs as the service of a server (linux/setup.sh): no icon, no
// browser, and the watchdog.
const serviceFlag = "--service"

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	paths, err := defaultPaths()
	// Started by a browser for the extension: no page, only stdin and
	// stdout (nativehost.go). A message box would hang the browser's call.
	if isNativeHostStart(args) {
		if err != nil {
			writeNativeMessage(os.Stdout, nativeReply{Error: err.Error(), Code: "start"}) // ignore: nothing else to tell
			return 1
		}
		return runNativeHost(commandPaths(paths), os.Stdin, os.Stdout)
	}
	if err != nil {
		showFatal("could not find its folders", err)
		return 1
	}
	if len(args) > 0 {
		if cmd, ok := commands[args[0]]; ok {
			return cmd(commandPaths(paths), args[1:])
		}
	}
	service := len(args) == 1 && args[0] == serviceFlag
	if service {
		args = nil
	} else if !hasDesktop() && !quietStart(args) {
		// In a terminal of a server: nobody would see a page or an icon.
		// (A running program still gets links: "--add" goes on below.)
		if len(args) == 0 {
			fmt.Fprintf(os.Stderr, "%s has no desktop here.\nTo set up this computer as a server: %s setup\n", displayName, os.Args[0])
			return 1
		}
	}

	paths, notes, again, err := takeOverOldName(paths, args, service)
	if err != nil {
		showFatal("could not start", err)
		return 1
	}
	logger := slog.New(slog.DiscardHandler)
	if l, closeLog, err := openLog(paths.LogFile, slog.LevelInfo); err == nil {
		logger = l
		defer closeLog()
	}
	for _, n := range notes {
		logger.Info("the new name", "note", n)
	}
	if again != "" {
		err := goOnAs(again, args)
		if err == nil {
			return 0
		}
		logger.Warn("start under the new file name", "err", err) // this process goes on
	}
	release, err := takeOver(paths.DataDir, args, openBrowser)
	if errors.Is(err, errAlreadyRuns) {
		return 0
	}
	if err != nil {
		logger.Error("start", "err", err)
		showFatal("could not start", err)
		return 1
	}
	defer release()
	logger.Info("start", "version", version, "service", service)
	if !service {
		dropOldBackup(ownFile(logger), logger)
	}
	if err := serve(paths, logger, args, service); err != nil {
		logger.Error("start", "err", err)
		showFatal("could not start", err)
		return 1
	}
	return 0
}

// serve runs the program until it is ended.
func serve(paths appPaths, logger *slog.Logger, args []string, service bool) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	app := NewApp(paths, logger)
	app.service = service
	app.startup(ctx)
	defer app.shutdown()

	ln, port, err := listenLocal(app.cfg.Port, logger)
	if err != nil {
		return err
	}
	g, err := loadGuard(keyFile(paths.DataDir), port)
	if err != nil {
		return err
	}
	app.openURL, app.address = g.PageURL, g.Address()
	key, err := randomKey()
	if err != nil {
		return err
	}
	for what, seal := range map[string]func() (bool, error){secondWhat: newSignIn(paths.DataDir).sealSecond, loginsWhat: app.logins.sealOld} {
		if done, err := seal(); err != nil {
			logger.Error("not sealed", "what", what, "err", err)
		} else if done {
			logger.Info("sealed now", "what", what)
		}
	}
	if app.cfg.ServerAddress != "" {
		app.signIn = newSignIn(paths.DataDir) // before the first page asks for it
	}
	local := newHTTPServer(app.serveStart(key, app.localHandler(g)), logger)
	failed := make(chan error, 2)
	run := func(s *http.Server, l net.Listener) {
		if err := s.Serve(l); !errors.Is(err, http.ErrServerClosed) {
			failed <- fmt.Errorf("the page stopped: %w", err)
		}
	}
	go run(local, ln)
	defer local.Close() // whoever still loads a film gets the end of the program
	watched := []string{ln.Addr().String()}

	if addr := app.cfg.ServerAddress; addr != "" {
		far, err := net.Listen("tcp", addr)
		if err != nil {
			// The page of this computer still works and shows why.
			app.logError(userError(err, "The page for other devices could not open "+addr, "Another program uses this address. Change serverAddress in the settings file."))
		} else {
			door := &farDoor{a: app, hosts: app.cfg.ServerHosts, in: app.signIn}
			s := newHTTPServer(door.handler(), logger)
			go run(s, far)
			defer s.Close() // see above
			watched = append(watched, far.Addr().String())
			logger.Info("page for other devices", "address", far.Addr().String())
		}
	}
	if err := saveInstance(paths.DataDir, instance{Port: port, Key: key, PID: os.Getpid(), Version: version}); err != nil {
		return err
	}
	defer os.Remove(instanceFile(paths.DataDir)) // ignore: a leftover is written over at the next start

	if service {
		go watchdog(ctx, watched, paths.DataDir, logger, func() { failed <- errHangs })
	} else {
		app.showTray(!quietStart(args))
	}
	go app.keepCurrent(ctx)
	if app.secondStart(args) {
		app.showPage(false)
	}
	select {
	case <-ctx.Done():
	case <-app.ended:
	case err := <-failed:
		return err
	}
	if !app.restarting() {
		app.emit("quit", nil) // else the page waits for the new version
	}
	time.Sleep(300 * time.Millisecond) // the pages hear it before the line is cut
	return nil
}
