// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// The program behind the page: what runs from its start to its end, and what
// it tells the pages and the icon. What a page may call is in page.go.
//
//   - nothing here blocks for long; long work runs in a goroutine and
//     reports with events: "tools" (the tools panel), "job" (one download
//     changed), "log" (a line for the activity log), "logcleared", "speed" (the speed
//     slider and what flows), "afterall" (when all downloads are done),
//     "update" (a newer VideoCatcher is out), "repair" (one video of the
//     window "Repair videos" changed), "title" (how far everything is),
//     "clipboard" (a copied link), "space" (free space of a server),
//     "settings" (changed in another page), "quit" (the program ends)

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// App is the bridge between the page and the parts below.
type App struct {
	ctx    context.Context
	paths  appPaths
	logger *slog.Logger
	tools  *toolbox
	queue  *queue
	run    runner
	intake *intake
	speed  *speedControl // nil until startup
	after  *finishWatch
	tray   *trayIcon // nil on a server or if the system has none
	news   *trayNews // what the icon tells while no page is in front
	awake  *awake    // keeps the PC from sleeping while downloads run
	client *http.Client
	films  *repairs // the videos of the window "Repair videos"
	checks *checker // looks at videos for the extension of another device (extension.go)

	pages     *hub                   // the open pages (events.go)
	links     *fileLinks             // finished files on the way to a device
	logins    *loginStore            // cookies of sites, given by the user
	exe       string                 // the file of this program
	address   string                 // of the page at this computer, for a bookmark
	openURL   func() (string, error) // an address that opens the page here; nil: there is none (tests)
	phones    *phoneWay              // phones with the address of this server (wireguard.go)
	signIn    *signIn                // password and devices of the page for others; nil without one
	service   bool                   // runs as a service of a server: no icon, no browser
	ended     chan struct{}          // closed when the program shall end
	endOnce   sync.Once
	toldOpen  atomic.Bool // the balloon "runs here" was shown in this run
	saveTimer *time.Timer // settings the program changes itself, saved a moment later

	mu      sync.Mutex
	cfg     config
	probes  map[string]MediaInfo // the last links looked up, for the preview
	order   []string             // probe IDs, oldest first
	logBuf  []logLine            // the last lines of the activity log, for a page that loads later
	update  UpdateState          // a newer VideoCatcher (selfupdate.go)
	restart bool                 // the new version takes over: the pages wait for it
	title   string               // the window title as it was last set
	ready   chan struct{}        // closed when startup is done
	second  sync.Mutex           // held while a second start is handled
}

// maxProbes: looked-up links kept for the file name preview.
// maxLogBuf: activity lines kept for the page (it shows 300, the log file has all).
const (
	maxProbes = 20
	maxLogBuf = 100
)

// logLine is one line of the activity log. Key and Vars let the page show
// the line in its own language (i18n.js, "log.*"); Text is the English
// line for the log file and for a page that does not know the key.
type logLine struct {
	Level string            `json:"level"`
	Text  string            `json:"text"`
	Time  string            `json:"time"`
	Key   string            `json:"key,omitempty"`
	Vars  map[string]string `json:"vars,omitempty"`
}

func NewApp(paths appPaths, logger *slog.Logger) *App {
	ts := newToolSet(paths.DataDir)
	plugins, err := installPlugin(paths.DataDir)
	if err != nil {
		logger.Warn("yt-dlp runs without the plugin", "err", err) // most sites do not need it
	} else {
		ts.Plugins = plugins
	}
	rt, err := loadRuntime()
	if err != nil {
		logger.Error("runtime.json", "err", err) // a build mistake; TestRuntimeJSONIsValid catches it
	}
	a := &App{exe: ownFile(logger), paths: paths, logger: logger, run: execRunner{}, probes: map[string]MediaInfo{}, ready: make(chan struct{}),
		news: newTrayNews(), awake: newAwake(), client: newHTTPClient(), title: displayName,
		pages: newHub(), links: newFileLinks(), logins: newLoginStore(paths.DataDir), ended: make(chan struct{})}
	a.tools = newToolbox(ts, a.client, logger, rt)
	a.queue = newQueue(a.run, ts, a.tools.Ready, paths.DataDir, logger)
	a.intake = newIntake(paths.DataDir, logger)
	a.checks = newChecker(a.run, ts, func(tool string) bool { return fileExists(filepath.Join(ts.Dir, exeName(tool))) }, paths.DataDir, logger)
	a.intake.seal = &a.queue.seal
	a.cfg = defaultConfig()
	a.after = newFinishWatch(a.afterAllDone)
	a.films = newRepairs(filmTools(a.run, ts), logger, func(f RepairItem) { a.emit("repair", f); a.workChanged() })
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	defer close(a.ready)
	a.queue.onChange = a.jobChanged
	a.queue.logins, a.checks.logins = a.logins.fileFor, a.logins.fileFor
	a.intake.keep = a.logins.save
	if ram := RamFolder(appID, a.paths.DataDir); ram != "" {
		// Only one program runs with this data folder (single.go); the checks
		// of the browser's helper are beside it.
		run := filepath.Join(ram, "run")
		EmptyFolder(run)
		a.queue.plain, a.logins.dirs = append(plainDirs{run}, a.queue.plain...), append(plainDirs{run}, a.logins.dirs...)
		a.checks.ram = filepath.Join(ram, "check")
		a.logger.Info("logins for yt-dlp go into memory")
	}
	sweepUnpacked(a.tools.ts.YtDlp)
	a.after.onChange = a.afterAllChanged
	a.tools.report = func(s []ToolStatus) {
		a.emit("tools", s)
		a.queue.Schedule() // a tool that became ready may let waiting jobs start
	}

	res, err := loadConfig(a.paths.ConfigFile)
	if err != nil {
		a.logError(err)
	} else {
		a.cfg = res.Config
		if res.Created {
			a.uiLogKey("info", "log.configCreated", "Settings file created: "+a.paths.ConfigFile, map[string]string{"path": a.paths.ConfigFile})
		}
		for _, w := range res.Warnings {
			a.uiLog("warn", w)
		}
	}
	a.speed = newSpeedControl(a.cfg.SpeedPercent, float64(a.cfg.MeasuredSpeed), a.logger)
	a.queue.proxy = a.speed.ProxyURL
	a.phones = newPhoneWay(a.paths.DataDir, a.speed.OnlyIPv4)
	go a.measureSpeed(ctx)
	if err := a.queue.load(); err != nil {
		a.logError(err)
	}
	a.queue.SetParallel(a.cfg.Parallel)
	go a.prepareTools(a.cfg.CheckUpdates)
	go a.intake.watch(ctx, func(r intakeRequest) { a.accept(r) })
	if a.cfg.WatchClipboard {
		go a.watchClipboard(ctx)
	}
	a.refreshNativeHost()
}

// showTray puts the icon into the notification area; it stays there while
// the program runs. tell: say once that it is there.
func (a *App) showTray(tell bool) {
	t, err := newTray(func() { a.showPage(true) }, a.copyAddress, a.quit)
	if err != nil {
		a.logger.Warn("no tray icon", "err", err)
		return
	}
	if x, ok := loadTrayTexts(a.paths.DataDir); ok {
		t.SetTexts(x)
	}
	if err := t.Show(a.trayTip(), tell); err != nil {
		a.logger.Warn("tray icon not shown", "err", err)
		t.Close()
		return
	}
	a.mu.Lock()
	a.tray = t
	a.mu.Unlock()
}

func (a *App) trayIcon() *trayIcon {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.tray
}

// refreshNativeHost: the browser extension was turned on for a copy of
// VideoCatcher in another folder (an update downloaded somewhere else).
// The browsers then start this copy from now on.
func (a *App) refreshNativeHost() {
	exe, err := os.Executable()
	if err != nil || nativeHostState(a.paths.DataDir, exe) != "moved" {
		return
	}
	if err := registerNativeHost(a.paths.DataDir, exe); err != nil {
		a.logger.Warn("browser extension helper not updated", "err", err)
		return
	}
	a.logger.Info("browser extension helper now points here", "exe", exe)
}

func (a *App) shutdown() {
	defer a.pages.Close()
	a.films.Stop()  // nothing half done stays beside a video
	a.queue.Close() // running downloads keep their parts and continue at the next start
	a.awake.Set(false)
	if a.speed != nil {
		a.speed.Close()
	}
	if t := a.trayIcon(); t != nil {
		t.Close()
	}
	a.mu.Lock()
	if a.saveTimer != nil && a.saveTimer.Stop() {
		a.mu.Unlock()
		a.saveNow() // a change from the last seconds must not get lost
	} else {
		a.mu.Unlock()
	}
	a.logger.Info("done")
}

// browser is the one the program opens its page in.
func (a *App) browser() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg.Browser
}

// copyAddress gives the address of the page to the clipboard, for the browser
// the user likes.
func (a *App) copyAddress() {
	t := a.trayIcon()
	if t == nil {
		return
	}
	x := a.texts()
	title := x.AddressTitle
	if !t.Copy(a.address) {
		title = x.BalloonTitle // no clipboard here: the message says the address all the same
	}
	t.Notify(title, strings.ReplaceAll(x.AddressText, "{a}", a.address))
}

// showPage opens the page in the browser the user chose. Without one it says
// where the page is; asked: by a click, then the address is copied too.
func (a *App) showPage(asked bool) {
	browser := a.browser()
	if browser == browserNone && !a.service {
		if asked {
			a.copyAddress()
		} else if t := a.trayIcon(); t != nil {
			x := a.texts()
			t.Notify(x.BalloonTitle, strings.ReplaceAll(x.AddressText, "{a}", a.address))
		}
		return
	}
	if a.openURL == nil || a.service {
		return
	}
	u, err := a.openURL()
	if err == nil {
		err = openBrowser(u, browser)
	}
	if err != nil {
		a.logger.Warn("page not opened", "err", err)
	}
}

// quit ends VideoCatcher. Running downloads go on at the next start.
func (a *App) quit() { a.endOnce.Do(func() { close(a.ended) }) }

// tell shows a message of the system when nobody has a page in front.
func (a *App) tell(title, text string) {
	if t := a.trayIcon(); t != nil && text != "" && !a.pages.Seen() {
		t.Notify(title, text)
	}
}

// texts are the words of the icon, in the language of the page.
func (a *App) texts() TrayTexts {
	if t := a.trayIcon(); t != nil {
		return t.Texts()
	}
	return defaultTrayTexts()
}

func (a *App) trayTip() string {
	n := a.queue.Active()
	if n == 0 {
		return displayName
	}
	return strings.ReplaceAll(a.texts().Running, "{n}", fmt.Sprint(n))
}

// working is the number of downloads that run or wait, and of videos that
// are still to be repaired.
func (a *App) working() int { return a.queue.Active() + a.films.Left() }

// workChanged: "when all are done" and keeping the PC awake look at the
// number.
func (a *App) workChanged() {
	n := a.working()
	a.after.Update(n)
	a.awake.Set(n > 0)
}

// jobChanged: a download changed. The pages get it; the tray icon, the
// title of the pages, "when all are done" and keeping the PC awake look at the
// numbers.
func (a *App) jobChanged(j Job) {
	a.emit("job", j)
	active := a.queue.Active()
	a.workChanged()
	a.showTitle()
	if t := a.trayIcon(); t != nil {
		t.SetTip(a.trayTip())
		a.tell(a.news.Update(j, active, t.Texts()))
	}
	if j.Status == jobDone && a.service {
		a.emit("space", a.Space())
	}
}

// windowTitle is the title of the page, which its tab in the browser shows:
// how far the running downloads are, and how many there are.
func windowTitle(running int, percent float64) string {
	switch {
	case running <= 0:
		return displayName
	case running == 1:
		return fmt.Sprintf("%d %% · %s", int(percent), displayName)
	}
	return fmt.Sprintf("%d %% · %d downloads · %s", int(percent), running, displayName)
}

// showTitle sends the title when it changed (progress comes several
// times a second, the title changes once per percent).
func (a *App) showTitle() {
	title := windowTitle(a.queue.Progress())
	a.mu.Lock()
	same := a.title == title
	a.title = title
	a.mu.Unlock()
	if !same {
		a.emit("title", title)
	}
}

// measureSpeed asks the relay once a second what flows and tells the
// window; a new fastest speed is saved (it is 100 % of the slider).
func (a *App) measureSpeed(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	var last SpeedState
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		st, rose := a.speed.Tick()
		if rose {
			a.mu.Lock()
			a.cfg.MeasuredSpeed = int64(st.Peak)
			a.mu.Unlock()
			a.saveSoon()
		}
		if st != last {
			a.emit("speed", st)
			last = st
		}
	}
}

// saveSoon saves the settings the program changes itself (slider, measured
// speed) a few seconds after the last change, not at every step.
func (a *App) saveSoon() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.saveTimer != nil {
		a.saveTimer.Stop()
	}
	a.saveTimer = time.AfterFunc(3*time.Second, a.saveNow)
}

func (a *App) saveNow() {
	a.mu.Lock()
	c := a.cfg
	a.mu.Unlock()
	if err := saveConfig(a.paths.ConfigFile, c); err != nil {
		a.logger.Warn("settings not saved", "err", err)
	}
}

func (a *App) afterAllChanged(st AfterAllState) {
	a.emit("afterall", st)
	if st.Seconds > 0 && !a.pages.Seen() {
		if a.browser() == browserNone {
			x := a.texts()
			a.tell(x.CountdownTitle, strings.ReplaceAll(x.CountdownText, "{a}", a.address))
			return
		}
		a.showPage(false) // whoever is at the PC sees the countdown and can stop it
	}
}

// afterAllDone carries out the choice after the countdown.
func (a *App) afterAllDone(action string) {
	a.logger.Info("all downloads done", "action", action)
	var err error
	switch action {
	case "quit":
		a.quit()
	case "sleep":
		err = suspendPC(false)
	case "hibernate":
		err = suspendPC(true)
	case "shutdown":
		err = shutdownPC()
	}
	if err != nil {
		a.logError(userError(err, "The computer did not do it", "Do it yourself, or check whether this PC allows it (sleep and hibernate can be turned off)."))
	}
}

// secondStart: VideoCatcher was started again (single.go), for example
// with "--add <link>", by the browser's extension or through a
// videocatcher:// link. This one takes the job. The answer says whether
// the page should open: for a plain start always, for a link only when it
// waits for an OK and nobody would see that.
func (a *App) secondStart(args []string) (open bool) {
	<-a.ready
	a.second.Lock() // one after the other: the same link twice is seen
	defer a.second.Unlock()
	links := 0
	a.intake.handleArgs(args, func(r intakeRequest) {
		links++
		if a.accept(r) && !a.pages.Seen() {
			open = true
		}
	})
	return open || links == 0 && !quietStart(args)
}

func (a *App) emit(name string, data any) { a.pages.Emit(name, data) }

// uiLog writes a line into the activity log of the window. level: info,
// ok, warn, error.
func (a *App) uiLog(level, text string) { a.uiLogKey(level, "", text, nil) }

// uiLogKey adds a line the page can translate: key names the text in
// i18n.js, vars fill its {placeholders}.
func (a *App) uiLogKey(level, key, text string, vars map[string]string) {
	l := logLine{Level: level, Text: text, Time: time.Now().Format("15:04:05"), Key: key, Vars: vars}
	a.mu.Lock()
	a.logBuf = append(a.logBuf, l)
	if len(a.logBuf) > maxLogBuf {
		a.logBuf = a.logBuf[len(a.logBuf)-maxLogBuf:]
	}
	a.mu.Unlock()
	a.emit("log", l)
}

// ClearLog empties the activity log: on every page, in memory and on the
// disk, because the log file knows the same downloads.
func (a *App) ClearLog() error {
	a.mu.Lock()
	a.logBuf = nil
	a.mu.Unlock()
	a.emit("logcleared", nil)
	file := a.paths.LogFile
	for i := 1; i <= logKeep; i++ {
		_ = os.Remove(fmt.Sprintf("%s.%d", file, i)) // ignore: there may be none
	}
	// Emptied, not removed: the program has it open and writes on at its end.
	if err := os.Truncate(file, 0); err != nil && !errors.Is(err, os.ErrNotExist) {
		return a.uiError(fileError(err, "empty the log file", file))
	}
	a.logger.Info("log cleared by the user")
	return nil
}

// logError shows an error from a background task in the activity log.
func (a *App) logError(err error) {
	a.uiLog("error", strings.ReplaceAll(a.uiError(err).Error(), "\n", " "))
}

func (a *App) prepareTools(check bool) {
	if check {
		go a.lookForNewVersion()
	}
	if err := a.tools.Prepare(a.ctx, check); err != nil {
		a.logger.Warn("tools", "err", err)
		a.uiLogKey("warn", "log.notReady", "Not all programs are ready. The tools panel says why.", nil)
		return
	}
	a.uiLogKey("ok", "log.ready", "yt-dlp, FFmpeg and Deno are ready.", nil)
}

// lookForNewVersion asks whether a newer VideoCatcher was released and
// tells the window. No answer is no news: the look for yt-dlp reports a
// connection that is down.
func (a *App) lookForNewVersion() {
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	v, err := newerApp(ctx, a.client, version)
	if err != nil {
		a.logger.Warn("look for a new version", "err", err)
		return
	}
	a.mu.Lock()
	known := a.update.Version == v
	a.update.Version = v
	a.mu.Unlock()
	if v == "" || known {
		return
	}
	a.logger.Info("a newer version is out", "version", v)
	a.tellUpdate()
	a.uiLogKey("info", "log.newVersion", displayName+" "+v+" is available. Update now is at the top of the page.", map[string]string{"v": v})
}

// accept is where links from outside the page arrive (intake.go). true: the
// link waits for an OK on the page.
func (a *App) accept(req intakeRequest) (waits bool) {
	waits, err := a.take(req)
	if err != nil {
		a.logError(err)
		a.tell(a.texts().FailedTitle, firstLine(errorText(err)))
	}
	return waits
}

// take is accept without a word about what went wrong.
func (a *App) take(req intakeRequest) (waits bool, err error) {
	if req.Problem != nil {
		return false, req.Problem
	}
	a.mu.Lock()
	o := a.cfg.Defaults
	o.OutputDir = a.downloadDirLocked()
	a.mu.Unlock()
	if req.outputDir != "" {
		o.OutputDir = req.outputDir
	}
	if o.Playlist != "all" {
		// A stream from the extension has no title of its own for yt-dlp
		// ("index-v1-a1"); the page's title is the better name.
		o.FileName = safeFileName(req.FileName)
	}
	if req.Height > 0 {
		o.Quality, o.FormatID = qualityFor(req.Height), ""
	}
	dropLogin := func() {
		for _, f := range req.secrets() {
			if f != "" {
				os.Remove(f) // ignore: a leftover is removed at the next start (removeOrphans)
			}
		}
	}
	// The same link again while it still waits or runs (a second click in
	// the browser): the one in the list is enough.
	if k, ok := a.queue.Pending(req, o.Quality); ok && req.Recording == "" {
		dropLogin() // the job in the list has its own
		a.uiLogKey("info", "log.duplicate", "This link is already in the list: "+k.URL, map[string]string{"url": k.URL})
		return false, nil
	}
	j, err := a.queue.AddWith(req.URL, o, req.Source, req.Referer, req.Title, req.CookieFile,
		jobExtras{PageURL: req.PageURL, UserAgent: req.UserAgent, Language: req.Language, HeaderFile: req.HeaderFile, ListFiles: req.ListFiles, ListLater: req.ListLater,
			SoundURL: req.SoundURL, ListMark: req.listMark, Recording: req.Recording, Partial: req.Partial, Continues: req.Continues, Others: req.OtherLinks})
	if err != nil {
		dropLogin() // the job that would have used it does not exist
		return false, err
	}
	if j.Status == jobConfirm {
		a.uiLogKey("warn", "log.webLink", "A web page sent a link. It waits in the list until you click OK: "+j.URL, map[string]string{"url": j.URL})
		return true, nil
	}
	a.uiLogKey("info", "log.received", "Link received: "+j.URL, map[string]string{"url": j.URL})
	if t := a.texts(); t.AddedTitle != "" {
		name := j.Title
		if name == "" {
			name = hostOf(j.URL)
		}
		a.tell(t.AddedTitle, name)
	}
	return false, nil
}
