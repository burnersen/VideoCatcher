// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// The download manager: a list of jobs, of which at most "parallel" run at
// the same time. Each job is one run of yt-dlp. The list is saved in
// queue.json after every change of state, so it survives a restart.
//
// Unfinished parts live in a folder of the job below the program's data
// folder, never in the download folder (README promise: no half files in
// your folder). The folder stays while a job is paused, and when
// VideoCatcher-v2 ends during a download: the next run of yt-dlp continues
// the parts where they stopped. It goes when the job is done, failed,
// stopped or removed (sweep). A finished film leaves it whole and with its
// name (place.go).

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Job states.
const (
	jobConfirm   = "confirm" // came from outside (a web page); waits for the user's OK
	jobWaiting   = "waiting"
	jobRunning   = "running"
	jobPaused    = "paused" // stopped by the user, parts kept; waits for "Continue"
	jobDone      = "done"
	jobFailed    = "failed"
	jobCancelled = "cancelled"
)

// Job is one download, as the window shows it and queue.json keeps it.
type Job struct {
	ID        string          `json:"id"`
	URL       string          `json:"url"`
	Title     string          `json:"title"`
	Source    string          `json:"source"` // window, clipboard, cli, protocol, extension
	Referer   string          `json:"referer,omitempty"`
	Options   DownloadOptions `json:"options"`
	Status    string          `json:"status"`
	Stage     string          `json:"stage"` // what happens right now, in words
	Percent   float64         `json:"percent"`
	Done      int64           `json:"done"`
	Total     int64           `json:"total"`
	Estimated bool            `json:"estimated"`
	Speed     float64         `json:"speed"`
	ETA       int64           `json:"eta"`
	Item      int64           `json:"item"`  // position in a playlist, 0 if none
	Items     int64           `json:"items"` // entries of the playlist
	ItemTitle string          `json:"itemTitle"`
	Files     []string        `json:"files"`
	Error     string          `json:"error"`   // message and hint
	Details   []string        `json:"details"` // yt-dlp's own error and warning lines
	Added     time.Time       `json:"added"`
	Started   time.Time       `json:"started,omitempty"`
	Began     time.Time       `json:"began,omitzero"` // the first run of this download; a pause and further tries do not change it
	Ended     time.Time       `json:"ended,omitempty"`
	Resumable bool            `json:"resumable,omitempty"` // parts of an earlier run are kept; yt-dlp continues them
	Size      int64           `json:"size,omitempty"`      // bytes of the downloaded files, when the job is done
	Elapsed   float64         `json:"elapsed,omitempty"`   // seconds the job ran, all runs together
	Skipped   int             `json:"skipped,omitempty"`   // a playlist that is done: entries yt-dlp could not download
	Next      bool            `json:"next,omitempty"`      // waiting, and the user wants it before the other waiting ones
	Tries     int             `json:"tries,omitempty"`     // runs that ended with trouble on the way to the site
	RetryAt   time.Time       `json:"retryAt,omitzero"`    // waiting, but not before this time (a new try by itself)
	// CookieName is the name of the job's cookie file in the cookie folder,
	// so a paused job still has its login after a restart. Only the name:
	// the cookies themselves never go into queue.json.
	CookieName string `json:"cookieName,omitempty"`
	// HeaderName is the same for the file with the request headers of the
	// browser (headers.go).
	HeaderName string `json:"headerName,omitempty"`
	// ListNames are the files of a list the player built in memory
	// (memlist.go), in the same folder; the first is the one yt-dlp gets
	// instead of the link.
	ListNames []string `json:"listNames,omitempty"`
	// PageURL is the page a video link was found on, UserAgent the browser
	// that found it (both from the extension). A link with a token in it
	// is only good for a while: when the site refuses it, the job tries
	// the page instead, once (ViaPage).
	PageURL   string `json:"pageUrl,omitempty"`
	UserAgent string `json:"userAgent,omitempty"`
	// Language is what that browser asked with (Accept-Language): a link
	// can be made for this browser and its language only.
	Language string `json:"language,omitempty"`
	ViaPage  bool   `json:"viaPage,omitempty"`
	// AsBrowser: the site turned yt-dlp away where it lets a browser in (a
	// bot wall like Cloudflare's, or a plain 403). The job then runs once
	// more with yt-dlp answering like a browser (--impersonate). NoBrowser:
	// this yt-dlp cannot do that, so it is not asked again.
	AsBrowser bool `json:"asBrowser,omitempty"`
	NoBrowser bool `json:"noBrowser,omitempty"`
	// OtherBrowser: not even that one was let in, so yt-dlp answers like
	// another browser (otherTarget), without the name of the first.
	OtherBrowser bool `json:"otherBrowser,omitempty"`
	// More ways a job can go (ways.go). ListLater: the files in ListNames
	// are the player's copy of the list behind the link; they are used
	// only when the link itself fails (UseList). SkipGaps: go on without
	// parts the server does not have; Missing counts them. CheckFormats:
	// take a quality that really loads.
	ListLater    bool `json:"listLater,omitempty"`
	UseList      bool `json:"useList,omitempty"`
	SkipGaps     bool `json:"skipGaps,omitempty"`
	CheckFormats bool `json:"checkFormats,omitempty"`
	Missing      int  `json:"missing,omitempty"`
	// Live: a live stream. It has no end to wait for; stopping it keeps
	// what was recorded (keep.go).
	Live bool `json:"live,omitempty"`
	// RunName is the file name this job uses: Options.FileName, or that
	// with a number when another file or job has it. It stays the same
	// over all tries, so parts continue.
	RunName string `json:"runName,omitempty"`
	// There is the file of the same name the download folder has already,
	// with its size; the job waits (jobConfirm) until the user says what to
	// do about it (Over; there.go).
	There     string `json:"there,omitempty"`
	ThereSize int64  `json:"thereSize,omitempty"`
	Over      string `json:"over,omitempty"`
	// Own is set when There is another version of the film (versions.go):
	// the file this job would write. The lines are those of the pictures,
	// 0 when not known.
	Own        string `json:"own,omitempty"`
	OwnLines   int    `json:"ownLines,omitempty"`
	ThereLines int    `json:"thereLines,omitempty"`
	// ListMark is the checksum of a list built in memory (memlist.go). URL is
	// then only the page of the player, the same for all of its videos.
	ListMark string `json:"listMark,omitempty"`
	// SoundURL is the sound of a video whose picture and sound are two
	// files (from the extension).
	SoundURL string `json:"soundUrl,omitempty"`
	// Recording is the name of a recording made in the browser (record.go):
	// nothing is downloaded, the film is made of what is there.
	Recording string `json:"recording,omitempty"`
	// Partial says that the recording lacks a part. It is kept for a day
	// after its film is made, under the name in Kept; a job that goes on
	// with it (Continues) puts its longer film in the place of that one.
	Partial   bool   `json:"partial,omitempty"`
	Kept      string `json:"kept,omitempty"`
	Continues string `json:"continues,omitempty"`
	// Others are more links of the same video, the best first (from the
	// extension); OtherAt says which one is being tried, 0 for the job's own
	// link (ways.go).
	Others  []otherLink `json:"others,omitempty"`
	OtherAt int         `json:"otherAt,omitempty"`
	// LoginAt counts the logins that were tried (joblogin.go). LoginSite is
	// set when the job failed for want of one: the page then leads there.
	LoginAt   int    `json:"loginAt,omitempty"`
	LoginSite string `json:"loginSite,omitempty"`

	writes string // the file yt-dlp loads right now, as it names it (nameTaken)

	follow string   // set for a try the job starts by itself: what it tries; the details of the tries before stay
	before []string // yt-dlp's error lines of those tries, for the message at the end

	cookieFile string // from the browser extension; deleted when the job ends
	headerFile string // the same, for the request headers
	listFiles  []string
}

// otherLink is one more link of a job's video, with what belongs to its
// request. The names are those of files in the cookie folder, as in Job.
type otherLink struct {
	URL        string   `json:"url"`
	Referer    string   `json:"referer,omitempty"`
	UserAgent  string   `json:"userAgent,omitempty"`
	Language   string   `json:"language,omitempty"`
	SoundURL   string   `json:"soundUrl,omitempty"`
	HeaderName string   `json:"headerName,omitempty"`
	ListNames  []string `json:"listNames,omitempty"`
	ListLater  bool     `json:"listLater,omitempty"`

	headerFile string
	listFiles  []string
}

// jobExtras is what the browser extension knows beyond the link.
type jobExtras struct {
	PageURL    string // the page the link was found on
	UserAgent  string // the browser's own name for itself
	Language   string // the languages it asks for (Accept-Language)
	HeaderFile string // request headers for yt-dlp, written by intake.go
	ListFiles  []string
	ListLater  bool // the list is the player's copy of what is behind the link
	ListMark   string
	SoundURL   string
	Recording  string
	Partial    bool
	Continues  string
	Others     []otherLink
}

// Limits (05 K9).
const (
	maxDetails     = 40                     // yt-dlp lines kept per job; the log has all
	maxHistory     = 500                    // finished jobs kept in the list
	updateInterval = 250 * time.Millisecond // progress to the window, per job
	queueFormat    = 1

	goneStart  = "gone-"         // a part folder that is being deleted
	sweepSoon  = 5 * time.Second // parts in use: tried again after this, then after longer times
	sweepEvery = time.Hour
)

// retryDelays: after trouble on the way to the site (the connection
// dropped), a download waits this long and tries again, once per entry.
// yt-dlp has tried ten times itself by then, so the trouble lasts; more
// tries than these only keep a dead link in the list for longer.
var retryDelays = []time.Duration{30 * time.Second, 2 * time.Minute}

type queue struct {
	r         runner
	ts        toolSet
	have      func(tool string) bool
	tempRoot  string // parts of unfinished downloads
	recRoot   string // recordings from the browser (nativehost.go writes them)
	cookieDir string // cookie files from the extension (intake.go writes them)
	seal      sealer
	plain     plainDirs // for the plain copies of logins while yt-dlp runs (secretfile.go)
	file      string    // queue.json
	logger    *slog.Logger
	onChange  func(Job)     // the window; may be nil
	proxy     func() string // the relay for the speed limit (speed.go); may be nil
	logins    keptLogin     // the kept logins (logins.go); may be nil

	mu       sync.Mutex
	jobs     []*Job
	cancel   map[string]context.CancelFunc
	parallel int
	hold     bool            // no new starts, e.g. while yt-dlp is being replaced
	delays   []time.Duration // retryDelays; a field so tests need not wait
	counter  int
	lastSent map[string]time.Time
	wg       sync.WaitGroup
	closing  bool            // stopping because VideoCatcher-v2 ends: running jobs wait for the next start
	pausing  map[string]bool // running jobs the user paused; they end as paused, not stopped
	closed   bool

	sweeping   sync.Mutex    // one sweep at a time
	sweepWait  time.Duration // 0: nothing was left
	sweepTimer *time.Timer
}

func newQueue(r runner, ts toolSet, have func(string) bool, dataDir string, logger *slog.Logger) *queue {
	return &queue{r: r, ts: ts, have: have, logger: logger, parallel: 2, delays: retryDelays,
		seal: newSealer(dataDir), plain: plainDirs{filepath.Join(dataDir, "cookies")},
		tempRoot: filepath.Join(dataDir, "partial"), recRoot: recordingsDir(dataDir), cookieDir: filepath.Join(dataDir, "cookies"),
		file: filepath.Join(dataDir, "queue.json"), cancel: map[string]context.CancelFunc{},
		lastSent: map[string]time.Time{}, pausing: map[string]bool{}}
}

type queueFile struct {
	Format int    `json:"format"`
	Jobs   []*Job `json:"jobs"`
}

// load reads queue.json. Running jobs of the last session wait again and
// continue their parts. Part folders and cookie files no job needs any
// more (a crash, an old version) are removed.
func (q *queue) load() error {
	defer q.removeOrphans()
	data, err := os.ReadFile(q.file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fileError(err, "read the download list", q.file)
	}
	var f queueFile
	if err := json.Unmarshal(data, &f); err != nil {
		// Keep the broken file for a look, start with an empty list (05 K10).
		os.Rename(q.file, q.file+".broken") // ignore: if it fails, the next save replaces it
		q.logger.Warn("download list unreadable, starting empty", "file", q.file, "err", err)
		return nil
	}
	if f.Format > queueFormat {
		return userError(fmt.Errorf("%s has format %d", q.file, f.Format),
			"The download list was made by a newer version of VideoCatcher-v2",
			"Please update VideoCatcher-v2. The list was not changed.")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range f.Jobs {
		if j == nil || j.ID == "" {
			continue
		}
		if j.Status == jobRunning {
			j.Status, j.Stage, j.Resumable = jobWaiting, "interrupted, continues", true
		}
		j.RetryAt = time.Time{} // the wait belonged to the last session; a new start tries at once

		if !isFinished(j.Status) {
			j.cookieFile, j.headerFile = q.sealedFile(j.CookieName), q.sealedFile(j.HeaderName)
			for _, n := range j.ListNames {
				j.listFiles = append(j.listFiles, q.loginFile(n))
			}
			for i := range j.Others {
				o := &j.Others[i]
				o.headerFile = q.sealedFile(o.HeaderName)
				for _, n := range o.ListNames {
					o.listFiles = append(o.listFiles, q.loginFile(n))
				}
			}
			j.OtherAt = min(max(j.OtherAt, 0), len(j.Others)) // the file may have been edited
		}
		q.jobs = append(q.jobs, j)
	}
	return nil
}

// loginFile is the path of a cookie or header file by the name a job
// keeps, or "" if there is none any more.
func (q *queue) loginFile(name string) string {
	if p := filepath.Join(q.cookieDir, name); name != "" && filepath.Base(name) == name && fileExists(p) {
		return p
	}
	return ""
}

// saveLocked writes queue.json; q.mu is held.
func (q *queue) saveLocked() {
	if q.closed {
		return
	}
	data, err := json.MarshalIndent(queueFile{Format: queueFormat, Jobs: q.jobs}, "", " ")
	if err == nil {
		err = writeFileAtomic(q.file, data, 0o600) // links can be private: only for this user
	}
	if err != nil {
		// The downloads go on; only the list would not survive a restart.
		q.logger.Warn("cannot save the download list", "err", err)
	}
}

// List is a copy of all jobs, oldest first.
func (q *queue) List() []Job {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]Job, 0, len(q.jobs))
	for _, j := range q.jobs {
		out = append(out, copyJob(j))
	}
	return out
}

func copyJob(j *Job) Job {
	c := *j
	c.Files = append([]string{}, j.Files...)
	c.Details = append([]string{}, j.Details...)
	c.Others = append([]otherLink(nil), j.Others...)
	return c
}

// Add puts a new download into the list. Links from outside (a web page)
// wait for the user's OK: a page must not be able to start downloads.
func (q *queue) Add(link string, o DownloadOptions, source, referer, title, cookieFile string) (Job, error) {
	return q.AddWith(link, o, source, referer, title, cookieFile, jobExtras{})
}

// AddWith is Add for a link from the browser extension, with what it knows
// about the page and the request.
func (q *queue) AddWith(link string, o DownloadOptions, source, referer, title, cookieFile string, x jobExtras) (Job, error) {
	u, err := checkURL(link)
	if err != nil {
		return Job{}, err
	}
	if referer != "" {
		if referer, err = checkURL(referer); err != nil {
			referer = "" // a broken referer is not worth refusing the link for
		}
	}
	if err := o.validate(); err != nil {
		return Job{}, err
	}
	q.mu.Lock()
	q.counter++
	j := &Job{ID: fmt.Sprintf("%x-%d", time.Now().UnixNano(), q.counter), URL: u, Title: title,
		Source: source, Referer: referer, Options: o, Status: jobWaiting, Stage: "waiting",
		Added: time.Now(), Files: []string{}, Details: []string{}, ETA: -1, cookieFile: cookieFile,
		headerFile: x.HeaderFile, UserAgent: x.UserAgent, Language: x.Language, ListMark: x.ListMark}
	if recordingID.MatchString(x.Recording) {
		j.Recording, j.Partial, j.Continues = x.Recording, x.Partial, x.Continues
	} else if sound, serr := checkURL(x.SoundURL); serr == nil {
		j.SoundURL = sound
	}
	if cookieFile != "" && filepath.Dir(cookieFile) == q.cookieDir {
		j.CookieName = filepath.Base(cookieFile)
	}
	if x.HeaderFile != "" && filepath.Dir(x.HeaderFile) == q.cookieDir {
		j.HeaderName = filepath.Base(x.HeaderFile)
	}
	for _, f := range x.ListFiles {
		if filepath.Dir(f) == q.cookieDir {
			j.listFiles, j.ListNames = append(j.listFiles, f), append(j.ListNames, filepath.Base(f))
		}
	}
	j.ListLater = x.ListLater && len(j.ListNames) > 0
	for _, o := range x.Others {
		if link, oerr := checkURL(o.URL); oerr == nil {
			o.URL = link
			o.HeaderName, o.ListNames = q.secretName(o.headerFile), nil
			for _, f := range o.listFiles {
				o.ListNames = append(o.ListNames, q.secretName(f))
			}
			j.Others = append(j.Others, o)
		}
	}
	if page, perr := checkURL(x.PageURL); perr == nil && page != u {
		j.PageURL = page
	}
	if source == "protocol" {
		j.Status, j.Stage = jobConfirm, "waiting for your OK"
	}
	q.jobs = append(q.jobs, j)
	q.trimLocked()
	q.saveLocked()
	c := copyJob(j)
	q.mu.Unlock()
	q.logger.Info("job added", "id", j.ID, "source", source, "host", hostOf(u))
	q.notify(c)
	q.Schedule()
	return c, nil
}

// sealedFile is loginFile; a file of before beta 26 is sealed now.
func (q *queue) sealedFile(name string) string {
	file := q.loginFile(name)
	if file != "" {
		if err := sealFile(q.seal, file); err != nil {
			q.logger.Error("a login is not sealed", "err", err) // the download tells whether it can be used
		}
	}
	return file
}

// secretName is the name a job keeps for a file in the cookie folder, or "".
func (q *queue) secretName(file string) string {
	if file == "" || filepath.Dir(file) != q.cookieDir {
		return ""
	}
	return filepath.Base(file)
}

// secrets are the files with logins and lists a job has in the cookie folder.
func (j *Job) secrets() []string {
	files := append([]string{j.cookieFile, j.headerFile}, j.listFiles...)
	for _, o := range j.Others {
		files = append(append(files, o.headerFile), o.listFiles...)
	}
	return files
}

// trimLocked drops the oldest finished jobs beyond maxHistory.
func (q *queue) trimLocked() {
	finished := 0
	for _, j := range q.jobs {
		if isFinished(j.Status) {
			finished++
		}
	}
	keep := q.jobs[:0]
	for _, j := range q.jobs {
		if finished > maxHistory && isFinished(j.Status) {
			finished--
			continue
		}
		keep = append(keep, j)
	}
	q.jobs = keep
}

func isFinished(s string) bool { return s == jobDone || s == jobFailed || s == jobCancelled }

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// removeOrphans deletes part folders of jobs that are gone or finished, and
// cookie files no unfinished job uses. The extension's newest cookie files
// may belong to a request that is still on its way (intake.go), so only
// files older than a minute go.
func (q *queue) removeOrphans() {
	q.mu.Lock()
	keepCookies := map[string]bool{}
	for _, j := range q.jobs {
		if !isFinished(j.Status) {
			for _, f := range j.secrets() {
				if f != "" {
					keepCookies[filepath.Base(f)] = true
				}
			}
		}
	}
	q.mu.Unlock()
	q.sweep()
	if entries, err := os.ReadDir(q.cookieDir); err == nil {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), browserLoginStart) {
				os.RemoveAll(filepath.Join(q.cookieDir, e.Name())) // ignore: tried again next start; no job runs yet
				continue
			}
			info, err := e.Info()
			if err != nil || keepCookies[e.Name()] || time.Since(info.ModTime()) < time.Minute {
				continue
			}
			os.Remove(filepath.Join(q.cookieDir, e.Name())) // ignore: tried again next start
		}
	}
}

// removeOldRecordings deletes recordings no job needs any more. One that is
// being made right now has a young index, and one that lacks a part stays
// for a day, so the user can go on with it.
func (q *queue) removeOldRecordings() {
	q.mu.Lock()
	keep := map[string]bool{}
	for _, j := range q.jobs {
		keep[j.Recording] = true // also of a job that failed: it can try again
	}
	q.mu.Unlock()
	entries, err := os.ReadDir(q.recRoot)
	if err != nil {
		return // there was no recording yet
	}
	for _, e := range entries {
		info, err := os.Stat(filepath.Join(q.recRoot, e.Name(), recordIndex))
		if keep[e.Name()] || err == nil && time.Since(info.ModTime()) < keepRecords {
			continue
		}
		os.RemoveAll(filepath.Join(q.recRoot, e.Name())) // ignore: tried again next start
	}
}

func (q *queue) notify(j Job) {
	if q.onChange != nil {
		q.onChange(j)
	}
}

// SetParallel changes how many downloads run at once.
func (q *queue) SetParallel(n int) {
	q.mu.Lock()
	q.parallel = max(1, min(n, maxParallel))
	q.mu.Unlock()
	q.Schedule()
}

// Hold stops new starts (running ones go on) and says whether any job is
// still running; Release lets the queue go on.
func (q *queue) Hold() (running bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.hold = true
	return len(q.cancel) > 0
}

func (q *queue) Release() {
	q.mu.Lock()
	q.hold = false
	q.mu.Unlock()
	q.Schedule()
}

// Active is the number of downloads that run or wait to run. Paused jobs
// and links that wait for the user's OK do not count: they would not end
// by themselves.
func (q *queue) Active() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := 0
	for _, j := range q.jobs {
		if j.Status == jobRunning || j.Status == jobWaiting {
			n++
		}
	}
	return n
}

// Running is the number of downloads in progress.
func (q *queue) Running() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.cancel)
}

// Schedule starts waiting jobs while there is room: first the ones the user
// put in front ("next"), then the oldest. A job that waits for a new try
// by itself is left out until its time has come.
func (q *queue) Schedule() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.hold || q.closed || !q.have("yt-dlp") {
		return
	}
	now := time.Now()
	var soonest time.Duration
	for _, wantNext := range []bool{true, false} {
		for _, j := range q.jobs {
			if len(q.cancel) >= q.parallel {
				return
			}
			if j.Status != jobWaiting || j.Next != wantNext {
				continue
			}
			if wait := j.RetryAt.Sub(now); wait > 0 {
				if soonest == 0 || wait < soonest {
					soonest = wait
				}
				continue
			}
			q.startLocked(j)
		}
	}
	if soonest > 0 {
		time.AfterFunc(soonest, q.Schedule) // one timer too many only looks at the list once more
	}
}

// startLocked lets a waiting job run; q.mu is held.
func (q *queue) startLocked(j *Job) {
	ctx, cancel := context.WithCancel(context.Background())
	q.cancel[j.ID] = cancel
	j.Status, j.Stage, j.Started, j.Error = jobRunning, "starting yt-dlp", time.Now(), ""
	if j.Began.IsZero() {
		j.Began = j.Started
	}
	if j.follow != "" {
		// A try of the job's own: what yt-dlp said before stays readable.
		j.Details = append(j.Details, "Next try: "+j.follow)
		j.follow = ""
	} else {
		j.Details, j.before = []string{}, nil
		j.LoginSite = ""
	}
	j.Speed, j.ETA, j.Files, j.Next, j.RetryAt = 0, -1, []string{}, false, time.Time{}
	j.Size, j.Skipped, j.Missing = 0, 0, 0
	if j.Options.FileName != "" && j.Options.Playlist != "all" && j.RunName == "" {
		// What the folder has already is not for a number: foundThere asks.
		j.RunName = freeName("", j.Options.FileName, q.namesInUseLocked(j))
	}
	if j.Resumable {
		j.Stage = "continuing" // the numbers stay until yt-dlp reports its own
	} else {
		j.Percent, j.Done, j.Total = 0, 0, 0
	}
	q.saveLocked()
	c := copyJob(j)
	q.wg.Add(1)
	go q.run(ctx, j.ID, c)
}

// run is one yt-dlp process for one job.
func (q *queue) run(ctx context.Context, id string, j Job) {
	defer q.wg.Done()
	q.notify(j)
	temp := filepath.Join(q.tempRoot, id)
	if j.Recording != "" {
		q.runRecording(ctx, id, temp, j)
		return
	}
	var errLines []string
	jp := jobPaths{Temp: temp, Place: true}
	var list string
	jp.Cookies, jp.Headers, list = q.loginFilesOf(id)
	closeLogins := q.openLogins(id, &jp)
	if q.proxy != nil {
		jp.Proxy = q.proxy()
	}
	link, referer, userAgent, jp := j.plan(jp, list)
	login, userAgent := j.openLogin(&jp, userAgent, q.logins, q.plain, q.logger)
	defer login.close()
	if j.RunName != "" {
		j.Options.FileName = j.RunName
	}
	args := buildArgs(j.Options, link, q.ts, q.have, jp, referer, userAgent)
	q.logger.Info("download started", "id", id, "host", hostOf(j.URL))

	var res runResult
	if j.Live && j.Resumable {
		// VideoCatcher-v2 ended in the middle of a live stream: what it had
		// becomes a file of its own before the stream goes on.
		res.kept = q.keep(id, temp, j.Options)
		os.RemoveAll(temp) // ignore: yt-dlp writes over what is left
	}
	dropFragments(temp)
	parts := partsWatch{skipping: j.SkipGaps}
	placed, several := map[string]bool{}, j.Options.Playlist == "all" // place.go
	videoID, film := "", filmFacts{}                                  // what the site says of the video that comes now
	there := false                                                    // yt-dlp found the file finished and loaded nothing
	runCtx, stopRun := context.WithCancel(ctx)                        // stopRun ends this run, not the job
	defer stopRun()
	err := os.MkdirAll(temp, 0o700)
	if err == nil {
		go q.watchLive(runCtx, id, temp)
		hide := secretOf(jp.Proxy)
		err = q.r.Run(runCtx, q.ts.YtDlp, args, func(_ bool, line string) {
			if hide != "" {
				// yt-dlp may name its proxy in an error; the password stays here.
				line = strings.ReplaceAll(line, hide, "***")
			}
			if list != "" {
				// Nor the folder of this user, which the files of a list are in.
				line = strings.ReplaceAll(strings.ReplaceAll(line, fileURL(q.cookieDir), "list"), q.cookieDir, "list")
			}
			l := parseLine(line)
			switch l.Kind {
			case lineReady:
				// yt-dlp waits for the answer, so nothing else is held up.
				to, perr := q.place(runCtx, id, temp, l.Text, several)
				if perr != nil && runCtx.Err() == nil {
					q.logger.Warn("film not put into place, yt-dlp moves it", "id", id, "err", perr)
				}
				if to != "" {
					placed[to] = true
				}
				return
			case lineItem:
				videoID = l.VideoID
			case lineFilm:
				film = l.Film
				return
			case lineName:
				several = several || l.Count > 1
				if !l.Unreadable && (q.foundThere(id, l.Path, l.Count > 1) || q.foundOther(runCtx, id, l.Path, videoID, l.Count > 1, film)) {
					res.there = true
					stopRun()
					return
				}
				if !l.Unreadable && q.nameTaken(id, l.Path, l.Count > 1) {
					res.clash = true
					stopRun()
				}
				return
			case lineError:
				errLines = append(errLines, l.Text)
			case lineOther:
				there = there || fileThere.MatchString(line)
				if line != "" {
					q.logger.Debug("yt-dlp", "id", id, "line", linkQuery.ReplaceAllString(line, "$1?..."))
				}
				if parts.line(line) {
					stopRun()
				}
				return
			}
			q.update(id, l)
		})
	} else {
		err = fileError(err, "create the folder for unfinished parts", temp)
	}
	closeLogins()

	if ctx.Err() == nil {
		q.takeFromTemp(id, temp)
	}
	if (res.clash || res.there) && q.fileCount(id) > 0 {
		// It came to its end before it could be stopped.
		if there {
			q.forgetFiles(id) // the file of the other download
		} else {
			res.clash, res.there, err = false, false, nil
		}
	}
	if res.there {
		if rerr := os.RemoveAll(temp); rerr != nil {
			q.logger.Warn("cannot remove unfinished parts", "dir", temp, "err", rerr)
		}
		q.finish(id, ctx, res)
		return
	}

	res.missing = parts.all()
	if ctx.Err() == nil && !res.clash {
		switch {
		case parts.tooMany:
			errLines = append(errLines, tooManyMissing(&parts))
		case err != nil && !j.SkipGaps:
			said := strings.Join(errLines, "\n")
			res.gap = parts.gone || partGone.MatchString(said) && !linkRefused(errLines)
		case err == nil:
			if errLines = q.dropPages(id, errLines); len(errLines) > 0 && q.fileCount(id) == 0 {
				err = errors.New("no video in what was downloaded")
			}
		}
	}
	res.err, res.errLines, res.logins = err, errLines, login.ways
	if err != nil && !res.clash && q.wantsKept(id) {
		res.kept = append(res.kept, q.keep(id, temp, j.Options)...)
	}

	// The parts stay for a later run when the job was paused, VideoCatcher-v2
	// ends, or the job tries again by itself; otherwise they go, however
	// the job ended.
	res.again = err != nil && ctx.Err() == nil && len(res.kept) == 0 && !res.gap && !res.clash && q.triesAgain(id, errLines)
	goesOn := res.again || res.gap && !j.SkipGaps
	// Also after an error: a playlist of which one entry failed still has
	// its other files, and they get their names like the rest. Not before
	// another try: yt-dlp skips what is there by its own names.
	if ctx.Err() == nil && !goesOn {
		q.mendFiles(ctx, id, temp, placed)
	}
	if ctx.Err() == nil && !goesOn && j.Options.CleanNames {
		q.tidyFiles(id)
	}
	if !goesOn && (len(res.kept) > 0 || !q.keepsParts(id, ctx)) {
		if rerr := os.RemoveAll(temp); rerr != nil {
			q.logger.Warn("cannot remove unfinished parts", "dir", temp, "err", rerr)
		}
	}
	q.finish(id, ctx, res)
	q.sweep() // parts that could not be removed, or of a job that did not go on after all
}

// sweep deletes the part folders no job in the list goes on with, and
// recordings that are too old. What cannot be deleted now (Windows: a virus
// scanner or a program that is just ending still has a file open) is tried
// again soon, and once an hour in any case: the program runs for weeks, so
// waiting for its next start is not enough.
func (q *queue) sweep() {
	q.sweeping.Lock()
	defer q.sweeping.Unlock()
	entries, err := os.ReadDir(q.tempRoot)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		q.logger.Warn("cannot look for unfinished parts", "err", err)
	}
	var gone []string
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return
	}
	left := false
	for _, e := range entries {
		dir := filepath.Join(q.tempRoot, e.Name())
		if !e.IsDir() {
			// The preview's file (page.go) is gone within seconds.
			if info, ierr := e.Info(); ierr == nil && time.Since(info.ModTime()) > time.Hour {
				gone = append(gone, dir)
			}
			continue
		}
		if strings.HasPrefix(e.Name(), goneStart) {
			gone = append(gone, dir)
			continue
		}
		if j := q.findLocked(e.Name()); j != nil && !isFinished(j.Status) {
			continue
		}
		// Out of the way first, under the lock: "Try again" may use the
		// folder a moment later.
		if to := filepath.Join(q.tempRoot, goneStart+e.Name()); os.Rename(dir, to) == nil {
			gone = append(gone, to)
		} else {
			left = true
		}
	}
	q.mu.Unlock()
	for _, p := range gone {
		if err := os.RemoveAll(p); err != nil {
			left = true
		}
	}
	q.removeOldRecordings()
	q.mu.Lock()
	defer q.mu.Unlock()
	if left {
		q.sweepWait = min(max(2*q.sweepWait, sweepSoon), sweepEvery)
		q.logger.Warn("unfinished parts are still in use, trying again", "in", q.sweepWait.String())
	} else {
		q.sweepWait = 0
	}
	if q.sweepTimer != nil {
		q.sweepTimer.Stop()
	}
	if !q.closed {
		q.sweepTimer = time.AfterFunc(cmp.Or(q.sweepWait, sweepEvery), q.sweep)
	}
}

// runRecording makes the film of a recording. The recording itself stays
// until that worked, so "Try again" can.
func (q *queue) runRecording(ctx context.Context, id, temp string, j Job) {
	dir := filepath.Join(q.recRoot, j.Recording)
	q.setStage(id, "putting the recording together")
	name := j.RunName
	if name == "" {
		name = safeFileName(j.Title)
	}
	if name == "" {
		name = "recording " + j.Added.Format("2006-01-02 15.04")
	}
	a := &assembler{r: q.r, ffmpeg: q.ts.FFmpeg, work: temp, logger: q.logger}
	a.step = func(done, total int64) {
		q.mu.Lock()
		if j := q.findLocked(id); j != nil && total > 0 {
			j.Done, j.Total, j.Percent = done, total, float64(done)*90/float64(total)
		}
		q.mu.Unlock()
	}
	var files []string
	var gaps int
	var err error
	if !q.have("ffmpeg") {
		err = userError(errors.New("ffmpeg is missing"), "The recording needs FFmpeg", "Install it in the settings, then try again. The recording is kept until then.")
	} else if err = os.MkdirAll(temp, 0o700); err != nil {
		err = fileError(err, "create the folder for unfinished parts", temp)
	} else {
		files, gaps, err = a.assemble(ctx, dir, j.Options.OutputDir, name)
	}
	if rerr := os.RemoveAll(temp); rerr != nil {
		q.logger.Warn("cannot remove unfinished parts", "dir", temp, "err", rerr)
	}
	if err == nil {
		if j.Options.CleanNames {
			for i, f := range files {
				if n, terr := tidyFile(f); terr == nil { // ignore: the file keeps the name it has
					files[i] = n
				}
			}
		}
		if j.Continues != "" && len(files) == 1 {
			files[0] = q.takePlace(files[0], j.Continues)
		}
		kept := ""
		if j.Partial {
			if werr := os.WriteFile(filepath.Join(dir, recordReady), nil, 0o600); werr == nil { // ignore: then it cannot be gone on with
				kept = j.Recording
			}
		}
		if kept == "" {
			if rerr := os.RemoveAll(dir); rerr != nil {
				q.logger.Warn("cannot remove the recording", "err", rerr)
			}
		}
		q.mu.Lock()
		if j := q.findLocked(id); j != nil {
			j.Files = files
			j.Recording, j.Kept = "", kept
		}
		q.mu.Unlock()
		q.removeOldRecordings()
	} else if ctx.Err() == nil {
		var ue *UserError
		switch {
		case errors.Is(err, errEmptyRecording) || errors.Is(err, fs.ErrNotExist):
			err = userError(err, "There is no video in the recording", "Record it again: start the video after the page has loaded, and let it play to the end.")
		case !errors.As(err, &ue):
			err = userError(err, "The recording could not be made into a video", "Try again. If it stays, record it once more, or open an issue with the log.")
		}
	}
	q.finish(id, ctx, runResult{err: err, missing: gaps, recorded: true})
	q.sweep()
}

// takePlace puts the film of a recording that was gone on with in the place
// of the shorter one made before, and takes that job out of the list. What
// the user has moved or renamed meanwhile stays; then both are there.
func (q *queue) takePlace(file, continues string) string {
	q.mu.Lock()
	old := ""
	for _, j := range q.jobs {
		if j.Kept == continues && j.Status == jobDone && len(j.Files) == 1 {
			old = j.Files[0]
		}
	}
	q.mu.Unlock()
	if old == "" || !fileExists(old) || !strings.EqualFold(filepath.Ext(old), filepath.Ext(file)) {
		return file
	}
	if err := os.Rename(file, old); err != nil {
		q.logger.Warn("the shorter film stays, too", "err", err) // it is open in a player, or on another disk
		return file
	}
	q.mu.Lock()
	q.jobs = slices.DeleteFunc(q.jobs, func(j *Job) bool { return j.Kept == continues })
	q.saveLocked()
	q.mu.Unlock()
	return old
}

// nameTaken is asked before every video, with the file yt-dlp will write.
// Two running downloads can come to the same name: the same title on two
// sites, or the same video by two links. yt-dlp would then mix up their
// files. It says true when another one was first; this job then has a name
// with a number (RunName) for its next run. A list of videos (several)
// cannot have one name for all and goes on.
func (q *queue) nameTaken(id, file string, several bool) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	me := q.findLocked(id)
	if me == nil {
		return false
	}
	whole := func(p string) string { dir, base, _ := splitName(p); return strings.ToLower(dir + base) }
	taken := false
	for _, j := range q.jobs {
		if j != me && j.writes != "" && whole(j.writes) == whole(file) {
			taken = true
		}
	}
	dir, base, _ := splitName(file)
	if at, _ := sameNamed(dir, base, me.Options.Quality == "audio"); at != "" && me.Live {
		taken = true // it is recorded in any case, beside the file that is there
	}
	if !taken || several || me.Options.Playlist == "all" {
		me.writes = file
		return false
	}
	me.RunName = q.numberedLocked(me, dir, base)
	return true
}

// fileThere is what yt-dlp says when it takes a file that is there already.
var fileThere = regexp.MustCompile(`^\[download\] .+ has already been downloaded`)

func (q *queue) forgetFiles(id string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if j := q.findLocked(id); j != nil {
		j.Files = []string{}
	}
}

// takeFromTemp looks after films yt-dlp left among the unfinished parts:
// another file had their name by the time they were done, and yt-dlp then
// names that one as the result. They get a name with a number.
func (q *queue) takeFromTemp(id, temp string) {
	q.mu.Lock()
	j := q.findLocked(id)
	if j == nil {
		q.mu.Unlock()
		return
	}
	files, outDir := append([]string{}, j.Files...), j.Options.OutputDir
	q.mu.Unlock()
	for i, f := range files {
		below, err := filepath.Rel(outDir, f)
		if err != nil || !filepath.IsLocal(below) {
			continue
		}
		left := filepath.Join(temp, below)
		if info, err := os.Stat(left); err != nil || !info.Mode().IsRegular() {
			continue // the usual case: it was moved
		}
		dir, base, ext := splitName(f)
		q.mu.Lock()
		to := dir + freeName(dir, base, q.namesInUseLocked(j)) + ext
		j.writes = to // nobody else takes it while it is moved
		q.mu.Unlock()
		if err := moveFile(left, to); err != nil {
			q.logger.Error("cannot move a finished file", "id", id, "err", err)
			continue
		}
		moveCompanions(filepath.Dir(left), base, to)
		q.logger.Info("name was taken, file has a number", "id", id)
		q.mu.Lock()
		if i < len(j.Files) {
			j.Files[i] = to
		}
		q.mu.Unlock()
	}
}

// namesInUseLocked are the file names other unfinished jobs use for the
// same folder; q.mu is held.
func (q *queue) namesInUseLocked(me *Job) map[string]bool {
	used := map[string]bool{}
	for _, j := range q.jobs {
		if j != me && j.RunName != "" && !isFinished(j.Status) && j.Options.OutputDir == me.Options.OutputDir {
			used[strings.ToLower(filepath.Base(j.RunName))] = true
		}
		if j != me && j.writes != "" {
			_, base, _ := splitName(j.writes)
			used[strings.ToLower(base)] = true
		}
	}
	return used
}

func (q *queue) fileCount(id string) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	if j := q.findLocked(id); j != nil {
		return len(j.Files)
	}
	return 0
}

// dropPages deletes files that turned out to be a page or a list instead
// of a video (a site can answer with one) and adds a line about it.
func (q *queue) dropPages(id string, errLines []string) []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	j := q.findLocked(id)
	if j == nil {
		return errLines
	}
	good := []string{}
	for _, f := range j.Files {
		if !notMedia(f) {
			good = append(good, f)
			continue
		}
		if err := os.Remove(f); err != nil {
			q.logger.Warn("cannot remove a file that is no video", "id", id, "err", err)
		}
		errLines = append(errLines, notVideoLine)
		j.Details = append(j.Details, "Error: "+notVideoLine)
	}
	j.Files = good
	return errLines
}

// wantsKept says whether what a job has so far is worth a file: a live
// stream that was stopped, broke off, or ends because VideoCatcher-v2 does.
func (q *queue) wantsKept(id string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	j := q.findLocked(id)
	return j != nil && j.Live && q.have("ffmpeg")
}

// keep makes files of the recorded parts of a live stream. The way of the
// job's own context is not used: that one is over when the user stops it.
func (q *queue) keep(id, temp string, o DownloadOptions) []string {
	outDir, tidy := o.OutputDir, o.CleanNames
	q.setStage(id, "finishing the recording")
	files, err := keepParts(context.Background(), q.r, q.ts.FFmpeg, temp, outDir)
	if err != nil {
		q.logger.Error("recording not saved", "id", id, "err", err)
	} else if len(files) == 0 {
		q.logger.Warn("nothing recorded to save", "id", id, "bytes", dirSize(temp))
	}
	if tidy {
		for i, f := range files {
			if n, err := tidyFile(f); err == nil { // ignore: the file keeps the name it has
				files[i] = n
			}
		}
	}
	return files
}

func (q *queue) setStage(id, stage string) {
	q.mu.Lock()
	j := q.findLocked(id)
	if j == nil {
		q.mu.Unlock()
		return
	}
	j.Stage = stage
	c := copyJob(j)
	q.mu.Unlock()
	q.notify(c)
}

// watchLive shows how much of a live stream is recorded: yt-dlp leaves it
// to FFmpeg and says nothing while it runs.
func (q *queue) watchLive(ctx context.Context, id, temp string) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		q.mu.Lock()
		j := q.findLocked(id)
		if j == nil || !j.Live || j.Status != jobRunning {
			q.mu.Unlock()
			continue
		}
		n := dirSize(temp)
		if n > j.Done {
			j.Speed = float64(n - j.Done)
		}
		j.Done, j.Total, j.Percent, j.ETA = n, 0, 0, -1
		c := copyJob(j)
		q.mu.Unlock()
		q.notify(c)
	}
}

// dirSize adds up the files in dir. The file itself is asked, not its folder
// (DirEntry.Info): the folder knows the size of a file on Windows only once
// whoever writes it has closed it, until then it says 0 or an old number.
func dirSize(dir string) int64 {
	var n int64
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error { // ignore: only a number to show
		if err == nil && d.Type().IsRegular() {
			if info, err := os.Stat(p); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

// linkQuery: what comes after the "?" of a link is often a token; the log
// does without it.
var linkQuery = regexp.MustCompile(`(https?://[^\s?"']+)\?[^\s"']+`)

// secretOf is the password in a proxy URL, or "".
func secretOf(proxy string) string {
	u, err := url.Parse(proxy)
	if err != nil || u.User == nil {
		return ""
	}
	pw, _ := u.User.Password() // ignore: no password, nothing to hide
	return pw
}

func (q *queue) keepsParts(id string, ctx context.Context) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return ctx.Err() != nil && (q.closing || q.pausing[id])
}

// triesAgain says whether a failed run gets another try by itself: the
// trouble was on the way to the site, and the tries are not used up.
func (q *queue) triesAgain(id string, errLines []string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	j := q.findLocked(id)
	return j != nil && !q.closing && j.Tries < len(q.delays) && worthAnotherTry(errLines)
}

// tidyFiles gives the downloaded files of a job their tidy names (names.go).
// A file that cannot be renamed keeps yt-dlp's name; the download counts.
func (q *queue) tidyFiles(id string) {
	q.mu.Lock()
	j := q.findLocked(id)
	if j == nil {
		q.mu.Unlock()
		return
	}
	files := append([]string{}, j.Files...)
	q.mu.Unlock()
	for i, f := range files {
		n, err := tidyFile(f)
		if err != nil {
			q.logger.Warn("file keeps its name", "id", id, "err", err)
		}
		files[i] = n
	}
	q.mu.Lock()
	if j := q.findLocked(id); j != nil {
		j.Files = files
	}
	q.mu.Unlock()
}

func (q *queue) loginFilesOf(id string) (cookies, headers, list string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if j := q.findLocked(id); j != nil {
		headers, files := j.headerFile, j.listFiles
		if j.OtherAt > 0 {
			o := j.Others[j.OtherAt-1]
			headers, files = o.headerFile, o.listFiles
		}
		if len(files) > 0 {
			list = files[0]
		}
		return j.cookieFile, headers, list
	}
	return "", "", ""
}

// openLogins puts plain copies of the job's own logins into jp; the function
// it gives removes them after the run.
func (q *queue) openLogins(id string, jp *jobPaths) (closeAll func()) {
	var open []plainCopy
	for _, file := range []*string{&jp.Cookies, &jp.Headers} {
		o, err := openSealed(q.seal, *file, q.plain, q.logger)
		if err != nil {
			q.logger.Error("the download goes on without its login", "id", id, "err", err)
			o = plainCopy{}
		}
		*file, open = o.plain, append(open, o)
	}
	return func() {
		q.mu.Lock() // the job may be removed now, and its files with it
		defer q.mu.Unlock()
		for _, o := range open {
			if err := o.close(q.seal); err != nil {
				q.logger.Warn("a login was not put away", "id", id, "err", err)
			}
		}
	}
}

func (q *queue) findLocked(id string) *Job {
	for _, j := range q.jobs {
		if j.ID == id {
			return j
		}
	}
	return nil
}

// update applies one line of yt-dlp's output to the job and tells the
// window, at most every updateInterval unless something important changed.
func (q *queue) update(id string, l ytdlpLine) {
	q.mu.Lock()
	j := q.findLocked(id)
	if j == nil {
		q.mu.Unlock()
		return
	}
	important := false
	switch l.Kind {
	case lineProgress:
		if l.Unreadable {
			break
		}
		j.Done, j.Total, j.Estimated, j.Speed, j.ETA = l.Done, l.Total, l.Estimated, l.Speed, l.ETA
		switch {
		case l.Total > 0:
			j.Percent = min(100, float64(l.Done)*100/float64(l.Total))
		case l.Fragments > 0:
			j.Percent = min(100, float64(l.Fragment)*100/float64(l.Fragments))
		}
		j.Stage = "downloading"
		if j.Live {
			j.Stage = "recording the live stream"
		}
		if l.Status == "finished" {
			j.Percent, important = 100, true
		}
	case linePost:
		j.Stage, important = postStepLabel(l.PostStep), true
	case lineItem:
		j.Item, j.Items, j.ItemTitle, important = l.Index, l.Count, l.Title, true
		if j.Live = l.Live; j.Live {
			j.Stage = "recording the live stream"
		}
		// A single video: its real title, unless the job has a name of its
		// own. A stream from the extension has, and yt-dlp only knows the
		// name of the stream file ("index-f3-v1-a1"); the page title is better.
		if l.Count == 0 && l.Title != "" && j.Options.FileName == "" {
			j.Title = l.Title
		}
		j.Percent, j.Done, j.Total = 0, 0, 0
	case lineFile:
		j.Files, important = append(j.Files, l.Path), true
	case lineError, lineWarning:
		prefix := "Error: "
		if l.Kind == lineWarning {
			prefix = "Warning: "
		}
		j.Details = append(j.Details, prefix+l.Text)
		if len(j.Details) > maxDetails {
			j.Details = j.Details[len(j.Details)-maxDetails:]
		}
		important = true
	}
	now := time.Now()
	if !important && now.Sub(q.lastSent[id]) < updateInterval {
		q.mu.Unlock()
		return
	}
	q.lastSent[id] = now
	c := copyJob(j)
	q.mu.Unlock()
	q.notify(c)
}

func (q *queue) finish(id string, ctx context.Context, r runResult) {
	err, errLines := r.err, r.errLines
	q.mu.Lock()
	delete(q.cancel, id)
	delete(q.lastSent, id)
	j := q.findLocked(id)
	if j == nil {
		q.mu.Unlock()
		q.Schedule()
		return
	}
	paused := q.pausing[id]
	delete(q.pausing, id)
	j.Ended, j.Speed, j.ETA, j.writes = time.Now(), 0, -1, ""
	if !j.Started.IsZero() {
		j.Elapsed += j.Ended.Sub(j.Started).Seconds()
	}
	if ctx.Err() != nil && (q.closing || paused) && len(r.kept) == 0 {
		// Parts and cookies stay for the next run.
		j.Resumable = true
		if q.closing {
			j.Status, j.Stage = jobWaiting, "interrupted, continues"
		} else {
			j.Status, j.Stage = jobPaused, "paused"
			q.logger.Info("download paused", "id", id)
		}
		q.saveLocked()
		c := copyJob(j)
		q.mu.Unlock()
		q.notify(c)
		q.Schedule()
		return
	}
	if r.there && ctx.Err() == nil {
		// Its login stays, as with every job that waits.
		j.Status, j.Stage, j.Resumable, j.Details = jobConfirm, "waiting for your OK", false, []string{}
		q.logger.Info("the video is there already, asking", "id", id, "otherVersion", j.Own != "")
		q.saveLocked()
		c := copyJob(j)
		q.mu.Unlock()
		q.notify(c)
		q.Schedule()
		return
	}
	if r.again && j.Tries < len(q.delays) {
		// Parts and cookies stay here too: the next try continues them.
		wait := q.delays[j.Tries]
		j.Tries++
		j.Status, j.Stage, j.Resumable, j.RetryAt = jobWaiting, "site not reached, trying again soon", true, time.Now().Add(wait)
		j.follow, j.before = "the same again", append(j.before, errLines...)
		q.logger.Warn("download tries again", "id", id, "host", hostOf(j.URL), "try", j.Tries, "in", wait.String(), "ytdlp", forLog(errLines))
		q.saveLocked()
		c := copyJob(j)
		q.mu.Unlock()
		q.notify(c)
		q.Schedule()
		return
	}
	if err != nil && ctx.Err() == nil && len(j.Files) == 0 && len(r.kept) == 0 && j.Recording == "" {
		w, ok := nextWay(j, &r)
		errLines = r.errLines
		if ok {
			// The parts of a stream with gaps stay; every other way
			// starts anew.
			j.Tries, j.Resumable = 0, r.gap
			j.Status, j.Stage, j.follow, j.before = jobWaiting, w.stage, w.follow, append(j.before, errLines...)
			q.logger.Warn("download tries another way", "id", id, "host", hostOf(j.URL), "way", w.follow, "ytdlp", forLog(errLines))
			q.saveLocked()
			c := copyJob(j)
			q.mu.Unlock()
			q.notify(c)
			q.Schedule()
			return
		}
	}
	q.dropCookiesLocked(j)
	j.Resumable = false
	j.Files = append(j.Files, r.kept...)
	switch {
	case err != nil && len(r.kept) > 0:
		// A live stream: what was recorded until the user stopped it, the
		// stream broke off or VideoCatcher-v2 ended is a download that is done.
		j.Status, j.Stage, j.Percent, j.Tries = jobDone, "done, recorded until it was stopped", 100, 0
		if ctx.Err() == nil {
			j.Stage = "done, recorded until the stream broke off"
		}
		j.Size = sizeOf(j.Files)
		q.logger.Info("live stream recorded", "id", id, "files", len(j.Files))
	case ctx.Err() != nil:
		j.Status, j.Stage = jobCancelled, "stopped"
		q.logger.Info("download stopped", "id", id)
	case err != nil && j.Options.Playlist == "all" && len(j.Files) > 0:
		// A playlist of which some entries could not be loaded (private,
		// deleted, blocked): yt-dlp goes on with the rest and ends with an
		// error. What was downloaded counts; the entries that failed are
		// named in the details.
		j.Status, j.Stage, j.Percent = jobDone, "done, but not every video", 100
		j.Skipped, j.Tries = max(1, len(errLines)), 0
		j.Error = errorText(explainYtDlp(errLines, err))
		j.Size = sizeOf(j.Files)
		q.logger.Warn("playlist done with errors", "id", id, "host", hostOf(j.URL), "files", len(j.Files), "errors", len(errLines))
	case err != nil:
		uerr := explainYtDlp(errLines, err)
		var ue *UserError
		if errors.As(err, &ue) && len(errLines) == 0 {
			uerr = err // our own error (folder, start of yt-dlp), already explained
		} else {
			uerr = explainEnd(j.before, errLines, err, j.ViaPage, j.NoBrowser)
		}
		if j.CookieName == "" || j.LoginAt > 0 { // else it had only a login of its own, not the browser's
			uerr = withBrowserLogin(uerr, j.Options.Cookies)
		}
		if loginMissing(uerr) {
			j.LoginSite = loginSite(cmp.Or(j.PageURL, j.URL))
		}
		if said := strings.Join(errLines, "\n"); len(j.ListNames) > 0 && strings.Contains(strings.ToLower(said), "invalid data found") {
			// All parts came, but they are not video: locked by the player.
			uerr = userError(errors.New(said), lockedMsg, lockedHint)
		}
		j.Status, j.Stage, j.Error = jobFailed, "failed", errorText(uerr)
		q.logger.Error("download failed", "id", id, "host", hostOf(j.URL), "err", err, "ytdlp", forLog(errLines))
	default:
		j.Status, j.Stage, j.Percent, j.Tries = jobDone, "done", 100, 0
		if len(j.Files) == 0 {
			j.Stage = "done (the file was already there)"
		}
		if j.Missing = r.missing; j.Missing > 0 {
			j.Stage = "done, with gaps"
			j.Error = errorText(userError(errors.New("parts missing"), gapsMsg, gapsHint))
			if r.recorded {
				j.Error = errorText(userError(errors.New("parts missing"), recGapsMsg, recGapsHint))
			}
			q.logger.Warn("download done with gaps", "id", id, "missing", j.Missing)
		}
		j.Size = sizeOf(j.Files)
		q.logger.Info("download done", "id", id, "files", len(j.Files))
	}
	q.saveLocked()
	c := copyJob(j)
	q.mu.Unlock()
	q.notify(c)
	q.Schedule()
}

// sizeOf adds up the sizes of the files a job downloaded. A file that is
// gone already (moved by the user) counts nothing.
func sizeOf(files []string) int64 {
	var n int64
	for _, f := range files {
		if info, err := os.Stat(f); err == nil && info.Mode().IsRegular() {
			n += info.Size()
		}
	}
	return n
}

// dropCookiesLocked deletes the logins of a job, its cookie file and its
// file with request headers; q.mu is held.
func (q *queue) dropCookiesLocked(j *Job) {
	for _, f := range j.secrets() {
		if f == "" {
			continue
		}
		if rerr := os.Remove(f); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
			q.logger.Warn("cannot remove a cookie file", "err", rerr)
		}
	}
	j.cookieFile, j.headerFile, j.CookieName, j.HeaderName = "", "", "", ""
	j.listFiles, j.ListNames = nil, nil
	for i := range j.Others { // the links stay, for "Try again"
		o := &j.Others[i]
		o.headerFile, o.HeaderName, o.listFiles, o.ListNames = "", "", nil, nil
	}
}

// dropPartsLocked deletes the kept parts of a job that will not continue;
// q.mu is held, the job does not run.
func (q *queue) dropPartsLocked(j *Job) {
	if err := os.RemoveAll(filepath.Join(q.tempRoot, j.ID)); err != nil {
		q.logger.Warn("cannot remove unfinished parts", "id", j.ID, "err", err)
	}
	j.Resumable = false
}

// dropRecordingLocked deletes the recording of a job that leaves the list;
// q.mu is held.
func (q *queue) dropRecordingLocked(j *Job) {
	for _, name := range []string{j.Recording, j.Kept} {
		if name == "" {
			continue
		}
		if err := os.RemoveAll(filepath.Join(q.recRoot, name)); err != nil {
			q.logger.Warn("cannot remove a recording", "id", j.ID, "err", err)
		}
	}
	j.Recording, j.Kept = "", ""
}

// Pause stops a running job and keeps its parts, or holds a waiting one.
// "Continue" (Resume) goes on where it stopped.
func (q *queue) Pause(id string) error {
	q.mu.Lock()
	j := q.findLocked(id)
	if j == nil {
		q.mu.Unlock()
		return userError(errors.New("unknown job "+id), "This download is no longer in the list", "")
	}
	if cancel, ok := q.cancel[id]; ok {
		q.pausing[id] = true
		q.mu.Unlock()
		cancel() // run() ends and calls finish, which sees pausing
		return nil
	}
	changed := j.Status == jobWaiting
	if changed {
		j.Status, j.Stage = jobPaused, "paused"
		q.saveLocked()
	}
	c := copyJob(j)
	q.mu.Unlock()
	if changed {
		q.notify(c)
	}
	return nil
}

// Resume lets a paused job wait for its turn again.
func (q *queue) Resume(id string) error {
	return q.setStatus(id, func(j *Job) bool {
		if j.Status != jobPaused {
			return false
		}
		j.Status, j.Stage, j.RetryAt = jobWaiting, "waiting", time.Time{}
		return true
	})
}

// PauseAll pauses every running and waiting job; ResumeAll lets every
// paused one go on.
func (q *queue) PauseAll() {
	for _, id := range q.idsWith(jobRunning, jobWaiting) {
		q.Pause(id) // ignore: a job that ended in between needs no pause
	}
}

func (q *queue) ResumeAll() {
	for _, id := range q.idsWith(jobPaused) {
		q.Resume(id) // ignore: a job removed in between needs nothing
	}
}

func (q *queue) idsWith(states ...string) []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	var ids []string
	for _, j := range q.jobs {
		for _, s := range states {
			if j.Status == s {
				ids = append(ids, j.ID)
			}
		}
	}
	return ids
}

// Cancel stops a running job or takes a waiting one out of the line.
func (q *queue) Cancel(id string) error {
	q.mu.Lock()
	j := q.findLocked(id)
	if j == nil {
		q.mu.Unlock()
		return userError(errors.New("unknown job "+id), "This download is no longer in the list", "")
	}
	if cancel, ok := q.cancel[id]; ok {
		q.mu.Unlock()
		cancel() // run() ends and calls finish
		return nil
	}
	if j.Status == jobWaiting || j.Status == jobConfirm || j.Status == jobPaused {
		j.Status, j.Stage = jobCancelled, "stopped"
		q.dropPartsLocked(j)
		q.dropCookiesLocked(j)
		q.saveLocked()
	}
	c := copyJob(j)
	q.mu.Unlock()
	q.notify(c)
	return nil
}

// Retry puts a failed or stopped job back into the line.
func (q *queue) Retry(id string) error {
	return q.setStatus(id, func(j *Job) bool {
		if !isFinished(j.Status) {
			return false
		}
		q.againLocked(j)
		return true
	})
}

// againLocked puts a finished job back into the line; q.mu is held.
func (q *queue) againLocked(j *Job) {
	j.Status, j.Stage, j.Error, j.Percent, j.Done, j.Total = jobWaiting, "waiting", "", 0, 0, 0
	j.Tries, j.RetryAt, j.Elapsed, j.Size, j.Skipped = 0, time.Time{}, 0, 0, 0
	j.Began = time.Time{}
	j.follow, j.before, j.RunName, j.Live, j.Missing = "", nil, "", false, 0
	j.UseList, j.SkipGaps, j.CheckFormats, j.OtherBrowser, j.OtherAt, j.LoginAt = false, false, false, false, 0, 0
	j.There, j.ThereSize, j.Over = "", 0, "" // asked anew
	j.Own, j.OwnLines, j.ThereLines = "", 0, 0
	q.dropPartsLocked(j) // a new try starts clean
}

// RetryFailed puts every failed job back into the line and says how many.
func (q *queue) RetryFailed() int {
	q.mu.Lock()
	var again []Job
	for _, j := range q.jobs {
		if j.Status == jobFailed {
			q.againLocked(j)
			again = append(again, copyJob(j))
		}
	}
	if len(again) > 0 {
		q.saveLocked()
	}
	q.mu.Unlock()
	for _, c := range again {
		q.notify(c)
	}
	q.Schedule()
	return len(again)
}

// StartNext puts a waiting job in front of the other waiting ones: it gets
// the next free place. A job that waits for a new try by itself tries now.
func (q *queue) StartNext(id string) error {
	return q.setStatus(id, func(j *Job) bool {
		if j.Status != jobWaiting {
			return false
		}
		j.Next, j.RetryAt, j.Stage = true, time.Time{}, "next"
		return true
	})
}

// Known finds the newest job with this link that is not failed or stopped:
// one that still waits or runs, or one that is done. The window asks
// before it adds a link a second time.
func (q *queue) Known(link string) (Job, bool) {
	u, err := checkURL(link)
	if err != nil {
		return Job{}, false
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	for i := len(q.jobs) - 1; i >= 0; i-- {
		if j := q.jobs[i]; j.URL == u && j.Status != jobFailed && j.Status != jobCancelled {
			return copyJob(j), true
		}
	}
	return Job{}, false
}

// Pending finds the job that already loads, or will load, what a request
// asks for: the same link in the same quality, and with a list from memory
// the same list, because its link is only the page of the player.
func (q *queue) Pending(req intakeRequest, quality string) (Job, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.jobs {
		if j.URL == req.URL && j.ListMark == req.listMark && j.Options.Quality == quality && !isFinished(j.Status) {
			return copyJob(j), true
		}
	}
	return Job{}, false
}

// Progress is what the window title shows: how many downloads run, and how
// far they are on average.
func (q *queue) Progress() (running int, percent float64) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.jobs {
		if j.Status == jobRunning {
			running++
			percent += j.Percent
		}
	}
	if running > 0 {
		percent /= float64(running)
	}
	return running, percent
}

// Confirm lets a job from outside start.
func (q *queue) Confirm(id string) error {
	return q.setStatus(id, func(j *Job) bool {
		if j.Status != jobConfirm || j.There != "" {
			return false
		}
		j.Status, j.Stage = jobWaiting, "waiting"
		return true
	})
}

func (q *queue) setStatus(id string, change func(j *Job) bool) error {
	q.mu.Lock()
	j := q.findLocked(id)
	if j == nil {
		q.mu.Unlock()
		return userError(errors.New("unknown job "+id), "This download is no longer in the list", "")
	}
	changed := change(j)
	if changed {
		q.saveLocked()
	}
	c := copyJob(j)
	q.mu.Unlock()
	if changed {
		q.notify(c)
		q.Schedule()
	}
	return nil
}

// Remove takes jobs out of the list; running ones are stopped first by the
// caller. Only the entry goes, never a downloaded file.
func (q *queue) Remove(ids ...string) {
	q.mu.Lock()
	drop := map[string]bool{}
	for _, id := range ids {
		if _, running := q.cancel[id]; !running {
			drop[id] = true
		}
	}
	keep := q.jobs[:0]
	for _, j := range q.jobs {
		if drop[j.ID] {
			q.dropCookiesLocked(j)
			q.dropRecordingLocked(j)
			if !isFinished(j.Status) {
				q.dropPartsLocked(j)
			}
			continue
		}
		keep = append(keep, j)
	}
	q.jobs = keep
	q.saveLocked()
	q.mu.Unlock()
}

// FinishedIDs lists the jobs that are done, failed or stopped.
func (q *queue) FinishedIDs() []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	var ids []string
	for _, j := range q.jobs {
		if isFinished(j.Status) {
			ids = append(ids, j.ID)
		}
	}
	return ids
}

// Close stops every running download and waits for them to end. They are
// kept as waiting with their parts and continue with the next start of
// VideoCatcher-v2.
func (q *queue) Close() {
	q.mu.Lock()
	q.closing, q.hold = true, true
	for _, c := range q.cancel {
		c()
	}
	q.mu.Unlock()
	q.wg.Wait()
	q.mu.Lock()
	q.saveLocked()
	q.closed = true
	if q.sweepTimer != nil {
		q.sweepTimer.Stop()
	}
	q.mu.Unlock()
}
