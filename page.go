// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// Everything the page may call, from the list pageMethods (server.go).
// Rules:
//
//   - one job per method; the page shows, Go decides
//   - every error goes through uiError: the page gets text a user can act
//     on, the log gets the technical cause
//
// The page of another device gets remotePage: the same methods, only some
// with narrower limits (remotepage.go).

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"time"
)

// Version is shown in the footer.
func (a *App) Version() string { return version }

// Choices are the lists the menus are built from (same lists as the checks).
type Choices struct {
	Quality      []string `json:"quality"`
	Container    []string `json:"container"`
	AudioFormat  []string `json:"audioFormat"`
	AudioQuality []string `json:"audioQuality"`
	SubMode      []string `json:"subMode"`
	Playlist     []string `json:"playlist"`
	SponsorBlock []string `json:"sponsorBlock"`
	Cookies      []string `json:"cookies"`
	AfterAll     []string `json:"afterAll"`
}

// Settings are the app settings as the settings dialog edits them.
type Settings struct {
	Defaults       DownloadOptions `json:"defaults"`
	DownloadDir    string          `json:"downloadDir"` // "" = default
	Parallel       int             `json:"parallel"`
	CheckUpdates   bool            `json:"checkUpdates"`
	AutoUpdate     bool            `json:"autoUpdate"`
	Language       string          `json:"language"`
	WatchClipboard bool            `json:"watchClipboard"`
	Browser        string          `json:"browser"` // which one the program opens: "", "none" or an ID of Browsers
	LinkTo         string          `json:"linkTo"`  // a page of the user's the top bar leads to
}

// Initial is everything the page needs to draw itself.
type Initial struct {
	Version    string        `json:"version"`
	Settings   Settings      `json:"settings"`
	DefaultDir string        `json:"defaultDir"`
	Choices    Choices       `json:"choices"`
	Tools      []ToolStatus  `json:"tools"`
	Jobs       []Job         `json:"jobs"`
	Log        []logLine     `json:"log"`
	LogFile    string        `json:"logFile"`
	ConfigFile string        `json:"configFile"`
	Speed      SpeedState    `json:"speed"`
	AfterAll   AfterAllState `json:"afterAll"`
	Title      string        `json:"title"`
	Seq        uint64        `json:"seq"`        // events up to this number are part of this answer (events.go)
	Remote     bool          `json:"remote"`     // the page of another device: no Explorer, but downloads to the device
	Service    bool          `json:"service"`    // runs without a desktop: it cannot open a file for the page
	Server     bool          `json:"server"`     // has a page for other devices, with a password (signin.go)
	ServerUser string        `json:"serverUser"` // the name to sign in with there, or ""
	CanWatch   bool          `json:"canWatch"`   // copied links can be noticed here
	Space      SpaceState    `json:"space"`
	Address    string        `json:"address"`  // the page at this computer, for every browser
	Browsers   []Browser     `json:"browsers"` // of this computer
	Update     UpdateState   `json:"update"`
}

func (a *App) Initial() Initial {
	<-a.ready
	seq := a.pages.Seq() // first: what changes from here on comes as an event
	browsers := []Browser{}
	if !a.service {
		browsers = listBrowsers()
	}
	can := a.canUpdate()
	user := ""
	if a.signIn != nil {
		user = a.signIn.userName()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.update.Can = can
	s := Settings{Defaults: a.cfg.Defaults, DownloadDir: a.cfg.DownloadDir, Parallel: a.cfg.Parallel,
		CheckUpdates: a.cfg.CheckUpdates, AutoUpdate: a.cfg.AutoUpdate, Language: a.cfg.Language, WatchClipboard: a.cfg.WatchClipboard, Browser: a.cfg.Browser, LinkTo: a.cfg.LinkTo}
	s.Defaults.OutputDir = a.downloadDirLocked()
	return Initial{Version: version, Settings: s, DefaultDir: defaultDownloadDir(), Tools: a.tools.Statuses(),
		Jobs: a.queue.List(), Log: append([]logLine{}, a.logBuf...), LogFile: a.paths.LogFile, ConfigFile: a.paths.ConfigFile,
		Choices: Choices{qualityChoices, containerChoices, audioFormatChoices, audioQualityChoices,
			subModeChoices, playlistChoices, sponsorChoices, cookieChoices, a.afterAllHere()},
		Speed: a.speed.State(), AfterAll: a.after.State(), Update: a.update, Title: a.title, Seq: seq, Service: a.service, Server: a.signIn != nil, ServerUser: user, Address: a.address, Browsers: browsers, CanWatch: canWatchClipboard()}
}

// downloadDirLocked is the folder downloads go to; a.mu is held.
func (a *App) downloadDirLocked() string {
	if a.cfg.DownloadDir != "" {
		return a.cfg.DownloadDir
	}
	return defaultDownloadDir()
}

func (a *App) downloadDir() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.downloadDirLocked()
}

// defaultDownloadDir is VideoCatcher-v2 in the user's folder for downloads.
func defaultDownloadDir() string {
	dir := systemDownloads()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, appName)
}

// afterAllHere: what this computer can do when all downloads are done.
func (a *App) afterAllHere() []string {
	if a.service {
		return []string{"none"}
	}
	return append([]string{"none", "quit"}, powerChoices()...)
}

// Probe asks yt-dlp what is behind a link.
func (a *App) Probe(link, playlist, cookies string) (MediaInfo, error) {
	u, err := checkURL(link)
	if err != nil {
		return MediaInfo{}, a.uiError(err)
	}
	if !a.tools.Ready("yt-dlp") {
		return MediaInfo{}, a.uiError(userError(errors.New("yt-dlp not ready"),
			"yt-dlp is not ready yet", "Wait until the tools panel shows it as ready."))
	}
	ps := probeSettings{Playlist: playlist, Cookies: cookies}
	if oneOf("playlist", playlist, playlistChoices) != nil || oneOf("cookies", cookies, cookieChoices) != nil {
		return MediaInfo{}, a.uiError(userError(fmt.Errorf("probe %q %q", playlist, cookies), "A setting is not valid", "Choose a value from the list."))
	}
	ctx, cancel := context.WithTimeout(a.ctx, 3*time.Minute)
	defer cancel()
	login := openBrowserLogin(cookies, a.queue.plain, a.logger)
	defer login.close()
	ask := ps
	ask.Cookies = login.Spec
	info, err := probe(ctx, a.run, a.tools.ts.YtDlp, probeArgs(u, ask, a.tools.ts, a.tools.Ready, login.File, ""))
	if err != nil && ctx.Err() == nil && wantsBrowser([]string{err.Error()}) {
		// Once more, answering like a browser, then like another one; the
		// download finds out the same by itself. If that fails too, the
		// first answer counts.
		for _, browser := range []string{browserTarget(""), otherTarget("")} {
			again, err2 := probe(ctx, a.run, a.tools.ts.YtDlp, probeArgs(u, ask, a.tools.ts, a.tools.Ready, login.File, browser))
			if err2 == nil {
				info, err = again, nil
				break
			}
			if ctx.Err() != nil || !wantsBrowser([]string{err2.Error()}) {
				break
			}
		}
	}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			err = userError(err, "The site took too long to answer", "Try again later.")
		}
		err = withBrowserLogin(err, cookies)
		return MediaInfo{}, a.uiError(err)
	}
	if info.URL == "" {
		info.URL = u
	}
	info.Options = ps
	a.mu.Lock()
	info.ProbeID = fmt.Sprintf("p%d", time.Now().UnixNano())
	a.probes[info.ProbeID] = info
	a.order = append(a.order, info.ProbeID)
	if len(a.order) > maxProbes {
		delete(a.probes, a.order[0])
		a.order = a.order[1:]
	}
	a.mu.Unlock()
	a.logger.Info("probed", "host", hostOf(u), "playlist", info.IsPlaylist, "formats", len(info.Formats))
	return info, nil
}

// NewServerPassword sets the password of the page for other devices without
// the old one: only at the computer itself, whose user could write the file
// anyway. With secondOff the second step goes too (a lost phone).
func (a *App) NewServerPassword(user, password string, secondOff bool) error {
	if a.signIn == nil {
		return a.uiError(userError(errors.New("no server address"), "There is no page for other devices here", "It is set up with: videocatcher-v2 setup"))
	}
	if err := a.signIn.change(user, password, secondOff); err != nil {
		return a.uiError(err)
	}
	a.logger.Info("password changed at the computer, every device is signed out", "second step off", secondOff)
	return nil
}

// Preview gives the full path a download would get. For a playlist it is
// only the template with the folder: the entries are not known in detail.
func (a *App) Preview(probeID string, o DownloadOptions) (string, error) {
	if err := o.validate(); err != nil {
		return "", a.uiError(err)
	}
	a.mu.Lock()
	info, ok := a.probes[probeID]
	a.mu.Unlock()
	if !ok || info.IsPlaylist {
		return filepath.Join(o.OutputDir, o.outputTemplate()), nil
	}
	dir := filepath.Join(a.paths.DataDir, "partial")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", a.uiError(fileError(err, "create the folder", dir))
	}
	f, err := os.CreateTemp(dir, "preview-*.info.json")
	if err != nil {
		return "", a.uiError(fileError(err, "create a file in", dir))
	}
	defer os.Remove(f.Name()) // ignore: a temporary file, gone either way soon
	_, werr := f.Write(info.Raw)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return "", a.uiError(fileError(werr, "write", f.Name()))
	}
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	var name string
	var errs []string
	err = a.run.Run(ctx, a.tools.ts.YtDlp, previewArgs(f.Name(), o), func(isErr bool, line string) {
		if l := parseLine(line); l.Kind == lineError {
			errs = append(errs, l.Text)
		} else if !isErr && line != "" && l.Kind == lineOther {
			name = line
		}
	})
	if err != nil || name == "" {
		return "", a.uiError(explainYtDlp(errs, err))
	}
	name = finalExtension(name, o)
	if o.CleanNames {
		name = tidyPath(name) // the name the file gets after the download (names.go)
	}
	return name, nil
}

// Add puts a download into the list.
func (a *App) Add(link string, o DownloadOptions, title string) (Job, error) {
	j, err := a.queue.Add(link, o, "window", "", title, "")
	if err != nil {
		return Job{}, a.uiError(err)
	}
	if !a.tools.Ready("yt-dlp") {
		a.uiLogKey("info", "log.waitTools", "The download starts as soon as yt-dlp is ready.", nil)
	}
	return j, nil
}

// ListAdded is what became of a list of links.
type ListAdded struct {
	Added  int    `json:"added"`
	Failed int    `json:"failed"`
	Error  string `json:"error"` // why, of the first that failed: message and hint
}

// AddList puts many links into the list at once, each with the options the
// user keeps as the usual ones. One call: a phone that goes to sleep in the
// middle does not leave half of them behind.
func (a *App) AddList(links []string) ListAdded {
	a.mu.Lock()
	o := a.cfg.Defaults
	o.OutputDir = a.downloadDirLocked()
	a.mu.Unlock()
	return addAll(links, o, a.Add)
}

func addAll(links []string, o DownloadOptions, add func(string, DownloadOptions, string) (Job, error)) ListAdded {
	var r ListAdded
	for _, link := range links {
		if _, err := add(link, o, ""); err == nil {
			r.Added++
		} else if r.Failed++; r.Error == "" {
			r.Error = err.Error()
		}
	}
	return r
}

// Known says whether a link is in the list already, and how: "" (no), or
// the state of its job (waiting, running, paused, confirm, done). The
// window asks before it adds a link a second time.
func (a *App) Known(link string) string {
	if j, ok := a.queue.Known(link); ok {
		return j.Status
	}
	return ""
}

func (a *App) StartNext(id string) error { return a.uiErr(a.queue.StartNext(id)) }
func (a *App) RetryFailed() int          { return a.queue.RetryFailed() }

func (a *App) Cancel(id string) error  { return a.uiErr(a.queue.Cancel(id)) }
func (a *App) Pause(id string) error   { return a.uiErr(a.queue.Pause(id)) }
func (a *App) Resume(id string) error  { return a.uiErr(a.queue.Resume(id)) }
func (a *App) PauseAll()               { a.queue.PauseAll() }
func (a *App) ResumeAll()              { a.queue.ResumeAll() }
func (a *App) Retry(id string) error   { return a.uiErr(a.queue.Retry(id)) }
func (a *App) Confirm(id string) error { return a.uiErr(a.queue.Confirm(id)) }

// AnswerThere says what happens with a video whose name the folder has
// already: "leave", "replace" or "keep" (there.go).
func (a *App) AnswerThere(id, answer string) error { return a.uiErr(a.queue.AnswerThere(id, answer)) }

func (a *App) Remove(id string)     { a.queue.Remove(id) }
func (a *App) ClearFinished() []Job { a.queue.Remove(a.queue.FinishedIDs()...); return a.queue.List() }
func (a *App) Jobs() []Job          { return a.queue.List() }

func (a *App) uiErr(err error) error {
	if err == nil {
		return nil
	}
	return a.uiError(err)
}

// ShowFile opens the folder of the downloaded file of a job. Only files the
// job itself reported can be opened (08: paths only from a known list).
func (a *App) ShowFile(id string, index int) error {
	path, err := a.jobFile(id, index)
	if err != nil {
		return a.uiError(err)
	}
	if err := showInFolder(path); err != nil {
		return a.uiError(userError(err, "The folder could not be opened", "Open the download folder yourself."))
	}
	return nil
}

// jobFile is a file a job itself reported (08: paths only from a known list).
func (a *App) jobFile(id string, index int) (string, error) {
	for _, j := range a.queue.List() {
		if j.ID == id && index >= 0 && index < len(j.Files) {
			return j.Files[index], nil
		}
	}
	return "", userError(fmt.Errorf("job %s file %d", id, index), "This file is not in the list", "")
}

// playable: the endings OpenFile hands to Windows. A download is opened
// with the program Windows has for it, and that must be a player: a site
// decides what a file is called, and a file that is a program or a script
// is only ever shown in its folder.
var playable = map[string]bool{
	".mp4": true, ".mkv": true, ".webm": true, ".mov": true, ".avi": true, ".flv": true, ".m4v": true,
	".ts": true, ".3gp": true, ".wmv": true, ".mpg": true, ".mpeg": true, ".ogv": true,
	".mp3": true, ".m4a": true, ".opus": true, ".ogg": true, ".oga": true, ".flac": true, ".wav": true,
	".aac": true, ".wma": true, ".mka": true, ".weba": true,
}

// OpenFile plays a downloaded file with the program Windows opens it with.
// A file that is no video or audio file is shown in its folder instead.
func (a *App) OpenFile(id string, index int) error {
	path, err := a.jobFile(id, index)
	if err != nil {
		return a.uiError(err)
	}
	if _, err := os.Stat(path); err != nil {
		return a.uiError(userError(err, "The file is no longer there", "It was moved, renamed or deleted after the download."))
	}
	if !playable[strings.ToLower(filepath.Ext(path))] {
		return a.ShowFile(id, index)
	}
	if err := openFile(path); err != nil {
		return a.uiError(userError(err, "The file could not be opened", "Open it from the folder: \"Show in folder\"."))
	}
	return nil
}

// JobReport is everything a bug report needs about a job: what
// VideoCatcher-v2 said, and what yt-dlp said. The page copies it.
func (a *App) JobReport(id string) (string, error) {
	for _, j := range a.queue.List() {
		if j.ID == id {
			return jobReport(j), nil
		}
	}
	return "", a.uiError(userError(errors.New("unknown job "+id), "This download is no longer in the list", ""))
}

// jobReport is the text of "Copy details". The link is in it: whoever
// reports a problem needs it, and decides before pasting whether it may
// be seen. Logins are never part of a job.
func jobReport(j Job) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s (%s/%s)\n", displayName, version, goruntime.GOOS, goruntime.GOARCH)
	if j.Title != "" {
		fmt.Fprintf(&b, "Title: %s\n", j.Title)
	}
	fmt.Fprintf(&b, "Link: %s\nState: %s (%s)\n", j.URL, j.Status, j.Stage)
	if j.Error != "" {
		fmt.Fprintf(&b, "Message: %s\n", strings.ReplaceAll(j.Error, "\n", " "))
	}
	if len(j.Details) > 0 {
		b.WriteString("yt-dlp said:\n")
		for _, d := range j.Details {
			b.WriteString("  " + d + "\n")
		}
	}
	return b.String()
}

// OpenFolder opens the download folder, or the folder of the log file.
func (a *App) OpenFolder(which string) error {
	a.mu.Lock()
	dir := a.downloadDirLocked()
	a.mu.Unlock()
	if which == "log" {
		dir = filepath.Dir(a.paths.LogFile)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return a.uiError(fileError(err, "create the folder", dir))
	}
	if err := openFolder(dir); err != nil {
		return a.uiError(userError(err, "The folder could not be opened", dir))
	}
	return nil
}

// RepairAdd looks for faults in videos on the disk, chosen on the page
// (folders.go); a folder stands for everything below it. The answer is the
// whole list, what is found comes with the event "repair".
func (a *App) RepairAdd(paths []string) ([]RepairItem, error) {
	if len(paths) > 0 {
		if !a.tools.Ready("ffmpeg") {
			return nil, a.uiError(userError(errors.New("ffmpeg not ready"), "FFmpeg is not ready yet", "Wait until it is marked as ready at the top, then try again."))
		}
		if err := a.films.Add(paths); err != nil {
			return nil, a.uiError(err)
		}
	}
	return a.films.List(), nil
}

// RepairList is what the window "Repair videos" shows.
func (a *App) RepairList() []RepairItem { return a.films.List() }

// RepairStart repairs these videos of the list, each into a new file beside
// it. word is the page's word for "repaired" in the new name.
func (a *App) RepairStart(ids []string, word string) []RepairItem {
	a.films.Start(ids, word)
	return a.films.List()
}

// RepairStop ends what runs; the videos stay as they are.
func (a *App) RepairStop() []RepairItem {
	a.films.Stop()
	a.workChanged()
	return a.films.List()
}

// RepairClear empties the list.
func (a *App) RepairClear() []RepairItem {
	a.films.Stop()
	a.films.Clear()
	a.workChanged()
	return a.films.List()
}

// RepairShow opens the folder of a video of the list, at the repaired one if
// there is one.
func (a *App) RepairShow(id string) error {
	path, err := a.films.File(id)
	if err != nil {
		return a.uiError(err)
	}
	if err := showInFolder(path); err != nil {
		return a.uiError(userError(err, "The folder could not be opened", "Open the folder yourself."))
	}
	return nil
}

// SaveSettings stores the settings and uses them from now on.
func (a *App) SaveSettings(s Settings) error {
	c := config{Defaults: s.Defaults, DownloadDir: s.DownloadDir, Parallel: s.Parallel,
		CheckUpdates: s.CheckUpdates, AutoUpdate: s.AutoUpdate, Language: s.Language, WatchClipboard: s.WatchClipboard, Browser: strings.TrimSpace(s.Browser)}
	if strings.ContainsAny(c.Browser, "\r\n") {
		c.Browser = browserDefault // one line in the settings file
	}
	if link := strings.TrimSpace(s.LinkTo); link != "" {
		u, err := checkURL(link)
		if err != nil {
			return a.uiError(userError(err, "The link for the top bar is not a web address", "For example https://server.example.org, or leave it empty."))
		}
		c.LinkTo = u
	}
	c.Defaults.OutputDir = ""
	a.mu.Lock()
	// The slider and the measured speed are not in the dialog; they stay.
	c.SpeedPercent, c.MeasuredSpeed = a.cfg.SpeedPercent, a.cfg.MeasuredSpeed
	c.Port, c.ServerAddress, c.ServerHosts, c.ServerFolder = a.cfg.Port, a.cfg.ServerAddress, a.cfg.ServerHosts, a.cfg.ServerFolder
	a.mu.Unlock()
	if err := saveConfig(a.paths.ConfigFile, c); err != nil {
		return a.uiError(err)
	}
	a.mu.Lock()
	watchBefore := a.cfg.WatchClipboard
	a.cfg = c
	a.mu.Unlock()
	a.queue.SetParallel(c.Parallel)
	if c.WatchClipboard && !watchBefore {
		go a.watchClipboard(a.ctx)
	}
	a.emit("settings", nil)
	a.logger.Info("settings saved")
	return nil
}

// SetSpeed moves the speed slider (1 to 100 %). It counts at once, also for
// running downloads; the setting is saved a moment later.
func (a *App) SetSpeed(percent int) SpeedState {
	a.speed.SetPercent(percent)
	st := a.speed.State()
	a.mu.Lock()
	a.cfg.SpeedPercent = st.Percent
	a.mu.Unlock()
	a.saveSoon()
	return st
}

// SetAfterAll chooses what happens when all downloads are done.
func (a *App) SetAfterAll(action string) (AfterAllState, error) {
	if oneOf("action", action, a.afterAllHere()) != nil {
		return a.after.State(), a.uiError(userError(errors.New("after all: "+action), "This is not possible on this computer", ""))
	}
	if err := a.after.Set(action, a.working()); err != nil {
		return a.after.State(), a.uiError(err)
	}
	a.logger.Info("after all downloads", "action", action)
	return a.after.State(), nil
}

// AbortAfterAll stops the countdown and the choice.
func (a *App) AbortAfterAll() AfterAllState {
	a.after.Abort()
	return a.after.State()
}

// SetTrayTexts: the page tells the words for the icon, in its language.
// They are kept: the next start may be without a page.
func (a *App) SetTrayTexts(t TrayTexts) {
	saveTrayTexts(a.paths.DataDir, t, a.logger)
	if icon := a.trayIcon(); icon != nil {
		icon.SetTexts(t)
		icon.SetTip(a.trayTip())
	}
}

// Restart ends the program and starts it again, also for the page of another
// device: nobody should need a terminal for that. What loads goes on
// afterwards, as after any end. On a server systemd starts it again
// (Restart=always in linux/setup.sh).
func (a *App) Restart() error {
	a.mu.Lock()
	busy, already := a.update.Busy, a.restart
	if !busy {
		a.restart = true // the pages wait for it
	}
	a.mu.Unlock()
	if already {
		return nil // a second click
	}
	if busy {
		return a.uiError(userError(nil, "An update is being installed", "It starts the program again by itself."))
	}
	if !a.service {
		if err := a.startAgain(); err != nil {
			a.mu.Lock()
			a.restart = false
			a.mu.Unlock()
			return a.uiError(userError(err, "The program could not be started again", "It runs on. End it in the settings and start it yourself."))
		}
	}
	a.logger.Info("restart from the page")
	time.AfterFunc(300*time.Millisecond, a.quit) // the page gets its answer first
	return nil
}

// Quit ends the program from the page.
func (a *App) Quit() {
	a.logger.Info("quit from the page")
	time.AfterFunc(300*time.Millisecond, a.quit) // the page gets its answer first
}

// CheckUpdates looks for a new yt-dlp now. It refuses while downloads run:
// yt-dlp is replaced, and a running one must not lose its program.
func (a *App) CheckUpdates() error {
	if a.queue.Hold() {
		a.queue.Release()
		return a.uiError(userError(errors.New("downloads running"),
			"Downloads are running right now", "Check for updates when they are done."))
	}
	go func() {
		defer a.queue.Release()
		a.prepareTools(true)
	}()
	return nil
}

// watchClipboard offers links that are copied while VideoCatcher-v2 runs. The
// page decides what to do with them (it shows them, nothing starts).
func (a *App) watchClipboard(ctx context.Context) {
	last := copiedLink()
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		a.mu.Lock()
		on := a.cfg.WatchClipboard
		a.mu.Unlock()
		if !on {
			return
		}
		if u := copiedLink(); u != "" && u != last && (a.address == "" || !strings.HasPrefix(u, a.address)) {
			last = u
			a.emit("clipboard", u)
			a.tell(a.texts().CopiedTitle, u)
		}
	}
}

// copiedLink returns the text of the clipboard if it is a web link, else "".
func copiedLink() string {
	text := clipboardText()
	if text == "" || len(text) > maxURLLen {
		return ""
	}
	if u, err := checkURL(text); err == nil {
		return u
	}
	return ""
}

// BrowserLinks says whether videocatcher-v2:// links open VideoCatcher-v2.
func (a *App) BrowserLinks() bool { return protocolRegistered() }

// BrowserExtension says whether the browsers know VideoCatcher-v2's helper
// for the extension (nativehost.go).
func (a *App) BrowserExtension() bool {
	exe, err := os.Executable()
	return err == nil && nativeHostState(a.paths.DataDir, exe) == "on"
}

// SetBrowserExtension tells Firefox, Chrome and Edge where the helper is,
// or makes them forget it.
func (a *App) SetBrowserExtension(on bool) error {
	exe, err := os.Executable()
	if err == nil {
		if on {
			err = registerNativeHost(a.paths.DataDir, exe)
		} else {
			err = unregisterNativeHost()
		}
	}
	if err != nil {
		return a.uiError(userError(err, "The browser extension could not be connected", "Try again. The log file has the details."))
	}
	a.logger.Info("browser extension helper", "on", on)
	return nil
}

// SetBrowserLinks turns videocatcher-v2:// links on or off for this user.
func (a *App) SetBrowserLinks(on bool) error {
	var err error
	if on {
		err = registerProtocol()
	} else {
		err = unregisterProtocol()
	}
	if err != nil {
		return a.uiError(userError(err, "Browser links could not be changed", "Try again. The log file has the details."))
	}
	a.logger.Info("browser links", "on", on)
	return nil
}
