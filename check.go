// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// A look at a video before it is sent: the browser extension asks whether
// VideoCatcher can really load what it found, and in which quality
// ("check" in nativehost.go). The browser cannot answer that: it nearly
// always gets through where a downloader does not.
//
// So the check is a download like any other, by the same ways and in the
// same order (Job.plan and nextWay in ways.go), only that it ends as soon as
// the first parts of the picture are there, and that everything it wrote is
// deleted. It runs in the helper, without the window and its list.
//
// The answer is one of three: yes, no with the reason, or maybe, when
// something stood in the way that says nothing about the video (no
// connection, too slow).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	checkTime    = 45 * time.Second // a site that needs longer for the first parts is "maybe"
	checkMeasure = 10 * time.Second // to read the size of the picture
	checkEnough  = 1 << 20          // this much of a file, or enoughParts of a stream, is a yes
	checkBigPart = 512 << 10        // one part of a stream counts alone when it is this big: no mere header
	enoughParts  = 2
	checkSniff   = 256 << 10 // for a live stream, which FFmpeg loads without a word
	maxQualities = 20
	checkMarker  = "VCINFO "
)

// infoTemplate is what yt-dlp says about a video before it loads it.
const infoTemplate = checkMarker + "%(.{duration,is_live,filesize,filesize_approx,width,height})j\t%(formats.:.{width,height,tbr,filesize,filesize_approx,vcodec,acodec})j"

// checkResult is the answer to the extension.
type checkResult struct {
	State string `json:"state"`           // yes, no, maybe
	By    string `json:"by,omitempty"`    // yes: "link", "list" (the player's copy of the list) or "page"
	Why   string `json:"why,omitempty"`   // no, maybe: one word (errorRule.why; expired, locked, slow, other)
	Error string `json:"error,omitempty"` // the same as a sentence, in English
	// Qualities, the best first, as far as yt-dlp or the video itself says.
	Qualities []checkQuality `json:"qualities,omitempty"`
	Duration  float64        `json:"duration,omitempty"` // seconds
	Live      bool           `json:"live,omitempty"`
}

type checkQuality struct {
	Width  int     `json:"width,omitempty"`
	Height int     `json:"height"`
	Rate   float64 `json:"rate,omitempty"` // kbit/s
	Size   int64   `json:"size,omitempty"` // bytes, when the server says it
}

type checker struct {
	r      runner
	ts     toolSet
	have   func(tool string) bool
	root   string // folder for what the checks write, each in one of its own
	ram    string // the same in memory, for logins; "" when there is none
	logger *slog.Logger
	limit  time.Duration
	logins keptLogin // the kept logins (logins.go); may be nil
}

func newChecker(r runner, ts toolSet, have func(string) bool, dataDir string, logger *slog.Logger) *checker {
	return &checker{r: r, ts: ts, have: have, root: filepath.Join(dataDir, "check"), logger: logger, limit: checkTime}
}

// check answers for one request of the extension; o are the settings of the
// window (its login from a browser counts for the check too).
func (c *checker) check(ctx context.Context, req intakeRequest, o DownloadOptions) checkResult {
	c.removeOld()
	if !c.have("yt-dlp") {
		return checkResult{State: "maybe", Why: "tools", Error: "yt-dlp is not installed yet"}
	}
	fail := func(err error) checkResult {
		c.logger.Warn("check", "err", err)
		return checkResult{State: "maybe", Why: "other", Error: err.Error()}
	}
	if err := os.MkdirAll(c.root, 0o700); err != nil {
		return fail(err)
	}
	dir, err := os.MkdirTemp(c.root, "c-*")
	if err != nil {
		return fail(err)
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			c.logger.Warn("cannot remove what a check wrote", "err", err) // removeOld tries again
		}
	}()
	logins := plainDirs{filepath.Join(dir, "login")}
	if c.ram != "" {
		ram := filepath.Join(c.ram, filepath.Base(dir))
		if err := os.MkdirAll(ram, 0o700); err == nil {
			defer os.RemoveAll(ram) // ignore: removeOld tries again
			logins = append(plainDirs{ram}, logins...)
		}
	}
	in := &intake{cookies: logins[0], logger: c.logger, peek: peekPart}
	in.unpack(&req)
	if req.Problem != nil {
		return c.no(req.Problem)
	}
	j := &Job{URL: req.URL, Referer: req.Referer, UserAgent: req.UserAgent, Language: req.Language, PageURL: req.PageURL, SoundURL: req.SoundURL,
		cookieFile: req.CookieFile, headerFile: req.HeaderFile, listFiles: req.ListFiles, ListLater: req.ListLater, Options: checkOptions(o, dir, req.Height)}
	for _, f := range req.ListFiles {
		j.ListNames = append(j.ListNames, filepath.Base(f))
	}
	if j.PageURL == j.URL {
		j.PageURL = ""
	}

	ctx, cancel := context.WithTimeout(ctx, c.limit)
	defer cancel()
	var res checkResult
	for {
		run := c.once(ctx, j, dir, logins, &res)
		if run.err == nil {
			res.State, res.By = "yes", "link"
			switch {
			case j.ViaPage:
				res.By = "page"
			case len(j.listFiles) > 0 && (!j.ListLater || j.UseList):
				res.By = "list"
			}
			return res
		}
		if ctx.Err() != nil {
			res.State, res.Why, res.Error = "maybe", "slow", "no answer in time"
			return res
		}
		if _, ok := nextWay(j, &run); !ok {
			end := c.no(explainEnd(j.before, run.errLines, run.err, j.ViaPage, j.NoBrowser))
			res.State, res.Why, res.Error = end.State, end.Why, end.Error
			return res
		}
		j.before = append(j.before, run.errLines...)
	}
}

// checkOptions are the settings of a check: those that decide whether the
// site gives the video away stay as they are, everything that only works on
// the finished file is off.
func checkOptions(o DownloadOptions, dir string, height int) DownloadOptions {
	c := defaultOptions()
	c.Cookies, c.Quality, c.OutputDir, c.FileName = o.Cookies, "best", filepath.Join(dir, "out"), "check"
	c.EmbedMetadata, c.EmbedChapters, c.CleanNames, c.Fragments = false, false, false, 1
	if height > 0 {
		c.Quality = qualityFor(height)
	} else if o.Quality != "audio" {
		c.Quality = o.Quality
	}
	return c
}

// once is one run of yt-dlp, until enough of the video is there or it fails.
// What it learns about the video goes into res.
func (c *checker) once(ctx context.Context, j *Job, dir string, logins plainDirs, res *checkResult) runResult {
	out, temp := j.Options.OutputDir, filepath.Join(dir, "temp")
	for _, d := range []string{out, temp} {
		if err := os.RemoveAll(d); err != nil {
			return runResult{err: err}
		}
		if err := os.MkdirAll(d, 0o700); err != nil {
			return runResult{err: err}
		}
	}
	list := ""
	if len(j.listFiles) > 0 {
		list = j.listFiles[0]
	}
	link, referer, userAgent, jp := j.plan(jobPaths{Temp: temp, Cookies: j.cookieFile, Headers: j.headerFile}, list)
	login, userAgent := j.openLogin(&jp, userAgent, c.logins, logins, c.logger)
	defer login.close()
	args := buildArgs(j.Options, link, c.ts, c.have, jp, referer, userAgent)
	// The picture alone: joining it with its sound would need both whole.
	args = append(args[:len(args)-2], "-f", "bv*/b/ba", "--fixup", "never", "--print", "before_dl:"+infoTemplate, "--", link)

	runCtx, stop := context.WithCancel(ctx)
	defer stop()
	enough, pieces := false, false // written by the lines, read after the run
	var errLines []string
	parts := partsWatch{skipping: j.SkipGaps}
	live := make(chan struct{}, 1)
	go func() {
		// FFmpeg loads a live stream and says nothing: its file grows.
		select {
		case <-runCtx.Done():
			return
		case <-live:
		}
		for {
			select {
			case <-runCtx.Done():
				return
			case <-time.After(300 * time.Millisecond):
			}
			if dirSize(temp) >= checkSniff {
				stop()
				return
			}
		}
	}()
	err := c.r.Run(runCtx, c.ts.YtDlp, args, func(_ bool, line string) {
		if s, ok := strings.CutPrefix(line, checkMarker); ok {
			res.learn(s)
			if res.Live {
				select {
				case live <- struct{}{}:
				default:
				}
			}
			return
		}
		switch l := parseLine(line); l.Kind {
		case lineProgress:
			if l.Unreadable {
				return
			}
			pieces = pieces || l.Fragments > 0
			if l.Fragments == 0 && l.Done >= checkEnough || l.Fragment >= enoughParts || l.Fragment >= 1 && l.Done >= checkBigPart {
				enough = true
				stop()
			}
		case lineError:
			errLines = append(errLines, l.Text)
		case lineOther:
			if parts.line(line) {
				stop()
			}
		}
	})
	if ctx.Err() != nil {
		return runResult{err: ctx.Err()}
	}
	if res.Live && err != nil && dirSize(temp) >= checkSniff {
		enough = true
	}
	if enough {
		err = nil
	}
	if err == nil {
		// What came must be a video, not a page that says why there is none.
		f := biggestFile(out, temp)
		switch {
		case f == "" || startsLikePage(f):
			errLines, err = []string{notVideoLine}, errors.New("no video in what was downloaded")
		case list != "" && link == fileURL(list) && firstOpenPart(j.listFiles) != "" && looksLocked(headOf(f)):
			errLines, err = []string{"Invalid data found: " + errListLocked.Error()}, errListLocked
		default:
			c.measure(ctx, j, link, f, !pieces, res)
			return runResult{}
		}
	}
	r := runResult{err: err, errLines: errLines, logins: login.ways}
	said := strings.Join(errLines, "\n")
	switch {
	case parts.tooMany:
		r.errLines = append(errLines, tooManyMissing(&parts))
	case !j.SkipGaps:
		r.gap = parts.gone || partGone.MatchString(said) && !linkRefused(errLines)
	}
	return r
}

// learn reads yt-dlp's own words about the video.
func (res *checkResult) learn(s string) {
	type format struct {
		Width, Height, TBR, Filesize float64
		Approx                       float64 `json:"filesize_approx"`
		VCodec, ACodec               string
	}
	var info struct {
		Duration float64
		Live     bool `json:"is_live"`
		format
	}
	head, rest, _ := strings.Cut(s, "\t")
	if json.Unmarshal([]byte(head), &info) != nil {
		return // "NA" or a new format: the check itself still counts
	}
	res.Duration, res.Live = info.Duration, info.Live
	var formats []format
	if json.Unmarshal([]byte(rest), &formats) != nil || len(formats) == 0 {
		formats = []format{info.format}
	}
	best := map[int]checkQuality{}
	for _, f := range formats {
		if f.VCodec == "none" || f.Height <= 0 {
			continue
		}
		q := checkQuality{Width: int(f.Width), Height: int(f.Height), Rate: f.TBR, Size: int64(max(f.Filesize, f.Approx))}
		if old, ok := best[q.Height]; !ok || q.Rate > old.Rate {
			best[q.Height] = q
		}
	}
	res.Qualities = nil
	for _, q := range best {
		res.Qualities = append(res.Qualities, q)
	}
	sort.Slice(res.Qualities, func(a, b int) bool { return res.Qualities[a].Height > res.Qualities[b].Height })
	if len(res.Qualities) > maxQualities {
		res.Qualities = res.Qualities[:maxQualities]
	}
}

// measure reads the size of the picture out of the video, where nobody said
// it: from the parts that came, or, for a file whose index is at its end,
// from the file on the server.
func (c *checker) measure(ctx context.Context, j *Job, link, file string, oneFile bool, res *checkResult) {
	if len(res.Qualities) > 0 || !c.have("ffmpeg") {
		return
	}
	if q, seconds := measureFilm(ctx, c.r, c.ts, []string{"-i", file}); q.Height > 0 {
		res.Qualities = []checkQuality{q}
		if res.Duration == 0 && oneFile { // its start says how long all of it is
			res.Duration = seconds
		}
		return
	}
	// A login never goes onto a command line, so a video behind one stays
	// "unknown" here; the same for a site that must see yt-dlp as a browser.
	if !strings.HasPrefix(link, "http") || j.cookieFile != "" || j.headerFile != "" || j.AsBrowser || j.ViaPage {
		return
	}
	args := []string{"-rw_timeout", "5000000"}
	at := j.link()
	if at.UserAgent != "" {
		args = append(args, "-user_agent", at.UserAgent)
	}
	if at.Referer != "" {
		args = append(args, "-referer", at.Referer)
	}
	if q, seconds := measureFilm(ctx, c.r, c.ts, append(args, "-i", link)); q.Height > 0 {
		res.Qualities = []checkQuality{q}
		res.Duration = max(res.Duration, seconds)
	}
}

// measureFilm says how large the picture is and how long the film.
func measureFilm(ctx context.Context, r runner, ts toolSet, input []string) (checkQuality, float64) {
	ctx, cancel := context.WithTimeout(ctx, checkMeasure)
	defer cancel()
	var text strings.Builder
	err := r.Run(ctx, ts.FFprobe, append([]string{"-v", "quiet", "-select_streams", "v:0", "-show_entries", "stream=width,height:format=duration", "-of", "json"}, input...),
		func(isErr bool, line string) {
			if !isErr {
				text.WriteString(line)
			}
		})
	var got struct {
		Streams []struct{ Width, Height int }
		Format  struct{ Duration string }
	}
	if err != nil || json.Unmarshal([]byte(text.String()), &got) != nil || len(got.Streams) == 0 {
		return checkQuality{}, 0 // unknown: the extension says so
	}
	seconds, _ := strconv.ParseFloat(got.Format.Duration, 64) // ignore: "" is unknown
	return checkQuality{Width: got.Streams[0].Width, Height: got.Streams[0].Height}, seconds
}

// no makes the answer of an error the window would show.
func (c *checker) no(err error) checkResult {
	res := checkResult{State: "no", Why: "other", Error: err.Error()}
	var ue *UserError
	if errors.As(err, &ue) {
		res.Error, res.Why = ue.Msg, whyOf(ue.Msg)
		if res.Why == "other" {
			res.Error = clip(ue.Hint, 300) // "yt-dlp says: ..."
		}
	}
	switch res.Why {
	case "connection", "busy", "disk", "tools":
		res.State = "maybe" // says nothing about the video
	}
	return res
}

// whyOf is the word for a message of the window.
func whyOf(msg string) string {
	switch msg {
	case expiredMsg:
		return "expired"
	case lockedMsg, "The site keeps the key of this video in its player":
		return "locked"
	}
	for _, r := range errorRules {
		if r.msg == msg {
			return r.why
		}
	}
	return "other"
}

// removeOld deletes what a check left that was ended from outside.
func (c *checker) removeOld() {
	for _, root := range []string{c.root, c.ram} {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue // no folder yet, or none in memory
		}
		for _, e := range entries {
			if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > time.Hour {
				os.RemoveAll(filepath.Join(root, e.Name())) // ignore: tried again with the next check
			}
		}
	}
}

// biggestFile is the largest file below the folders, or "".
func biggestFile(dirs ...string) string {
	best, size := "", int64(0)
	for _, dir := range dirs {
		filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error { // ignore: a file that is gone is not the one
			if err == nil && d.Type().IsRegular() && filepath.Ext(p) != ".ytdl" {
				if info, err := os.Stat(p); err == nil && info.Size() > size { // see dirSize
					best, size = p, info.Size()
				}
			}
			return nil
		})
	}
	return best
}

func headOf(p string) []byte {
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close() // read only: a close error changes nothing
	b := make([]byte, peekBytes)
	n, _ := f.Read(b) // ignore: nothing read is nothing to judge by
	return b[:n]
}

// checkReply runs a check for the helper and makes its reply.
func (h *nativeHost) checkReply(ctx context.Context, m nativeMessage) nativeReply {
	link, err := checkURL(m.URL)
	if err != nil {
		return nativeReply{Error: err.Error(), Code: "bad-link"}
	}
	if h.checks == nil {
		return nativeReply{Error: "this start cannot check", Code: "bad-message"}
	}
	began := time.Now()
	res := h.checks.check(ctx, m.asRequest(link), h.options())
	h.logger.Info("check", "host", hostOf(link), "state", res.State, "by", res.By, "why", res.Why, "took", fmt.Sprintf("%.1fs", time.Since(began).Seconds()))
	return nativeReply{OK: true, Version: version, Check: &res}
}
