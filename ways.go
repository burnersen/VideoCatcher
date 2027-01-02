// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// The ways a download can go. A link that does not work as it is often works
// another way: with yt-dlp answering like a browser, with the list the
// player already had, with another quality, or from the page the video was
// found on. After a failed run the queue asks nextWay what to try next. Each
// way is tried once; what yt-dlp said before stays with the job, and the
// message at the end takes all of it into account (explainEnd).
//
//	why the run failed                     what is tried next
//	a part of the stream is gone (404)     the same, leaving that part out
//	the site lets only browsers in (403)   the same, answering like a browser
//	the link is used up or too old         the list the player had, as text
//	the link is no good                    the next link of the same video, then
//	                                       the page it was found on
//	this quality cannot be loaded          the next quality that can
//	the site still says no (403)           the same, answering like another browser
//	the site wants a login                 the next login there is (joblogin.go)
//
// Trouble on the way to the site (no connection) is another matter: the
// same run is repeated after a pause (retryDelays in queue.go).

import (
	"fmt"
	"regexp"
	"strconv"
)

// runResult is how one run of yt-dlp ended.
type runResult struct {
	err      error
	errLines []string // yt-dlp's error lines
	again    bool     // trouble on the way to the site: the same once more, later
	gap      bool     // a part is missing on the server for good
	clash    bool     // another download writes a file of the same name right now
	there    bool     // the folder has a file of this name: ask (there.go)
	missing  int      // parts that were left out
	logins   int      // how many logins there are for the video (joblogin.go)
	kept     []string // files made from what a stopped or broken live stream had so far
	recorded bool     // a recording from the browser, no run of yt-dlp
}

// way is one more try: the words for the window and for the details.
type way struct{ stage, follow string }

// plan says what yt-dlp gets for the next run of a job: the link, the page
// it comes from, the browser, and in jp how it asks. list is the job's file
// of a list, or "". A check of a video (check.go) goes the same way.
func (j *Job) plan(jp jobPaths, list string) (link, referer, userAgent string, _ jobPaths) {
	at := j.link()
	jp.SkipGaps, jp.CheckFormats, jp.Language = j.SkipGaps, j.CheckFormats, at.Language
	link, referer, userAgent = at.URL, at.Referer, at.UserAgent
	switch {
	case j.ViaPage:
		// The page instead of the link found on it: the login (cookies,
		// browser) still counts, what belonged to the request of the link
		// does not.
		link, referer, jp.Headers = j.PageURL, "", ""
	case list != "" && (!at.ListLater || j.UseList):
		// A list the player built in memory, or its copy of the list
		// behind the link: yt-dlp reads the file made of it. The link of
		// the job stays what it is, for the window.
		link, jp.FileURLs = fileURL(list), true
	case at.SoundURL != "":
		link = pairLink(at.URL, at.SoundURL)
	}
	if j.AsBrowser && !j.NoBrowser {
		jp.Impersonate = browserTarget(userAgent)
		if j.OtherBrowser {
			jp.Impersonate, userAgent = otherTarget(userAgent), ""
		}
	}
	return link, referer, userAgent, jp
}

// link is the link a job tries now: its own, or one of the others.
func (j *Job) link() otherLink {
	if j.OtherAt > 0 && j.OtherAt <= len(j.Others) {
		return j.Others[j.OtherAt-1]
	}
	return otherLink{URL: j.URL, Referer: j.Referer, UserAgent: j.UserAgent, Language: j.Language, SoundURL: j.SoundURL,
		ListNames: j.ListNames, ListLater: j.ListLater}
}

// nextLink goes on to the next link of the same video, if there is one. What
// was tried with the last link starts anew; a site that wants a browser
// wants one for this link too.
func (j *Job) nextLink() bool {
	if j.ViaPage || j.OtherAt >= len(j.Others) {
		return false
	}
	j.OtherAt++
	j.UseList, j.SkipGaps, j.CheckFormats, j.OtherBrowser = false, false, false, false
	return true
}

// nextWay picks what a failed job tries next and notes it in the job, or
// says there is nothing left. It may shorten r.errLines: a try that never
// reached the site has nothing to say about it.
func nextWay(j *Job, r *runResult) (way, bool) {
	if r.clash {
		return way{"another download has this name, taking one with a number", "a name of its own"}, true // nameTaken chose it
	}
	if r.gap && !j.SkipGaps {
		j.SkipGaps = true
		return way{"parts are missing on the server, going on without them", "without the missing parts"}, true
	}
	if j.AsBrowser && !j.NoBrowser && cannotImpersonate(r.errLines) {
		// This yt-dlp has nothing to answer like a browser with. The try
		// did not reach the site, so what the site said before counts.
		j.NoBrowser = true
		r.errLines = append([]string{}, j.before...)
	}
	otherLogin := way{"the site wants another login, trying the next one", "another login"}
	if wantsLogin(r.errLines) && !linkRefused(r.errLines) && j.nextLogin(r) {
		return otherLogin, true
	}
	if !j.AsBrowser && wantsBrowser(r.errLines) {
		// The site lets browsers in and turned yt-dlp away: once more,
		// answering like the browser the link comes from.
		j.AsBrowser = true
		return way{"site wants a browser, trying as one", "as a browser"}, true
	}
	dead := linkDead(r.errLines)
	if at := j.link(); dead && at.ListLater && !j.UseList && !j.ViaPage && len(at.ListNames) > 0 {
		// A link that opens once, or not for long: the player's own copy
		// of the list still names all parts.
		j.UseList = true
		return way{"link refused, trying the player's list", "the list the player had"}, true
	}
	nextLink := way{"this link does not work, trying the next one of the same video", "the next link of the same video"}
	if dead && (linkRefused(r.errLines) || !dataRefused(r.errLines)) && j.nextLink() {
		return nextLink, true
	}
	hasPage := dead && !j.ViaPage && j.PageURL != ""
	if hasPage && (linkRefused(r.errLines) || !dataRefused(r.errLines)) {
		// A link with a token that is no longer good, or one that is no
		// video at all: the page it was found on, with the same login.
		j.ViaPage = true
		return way{"link refused, trying the page instead", "the page the video was found on"}, true
	}
	if !j.CheckFormats && dataRefused(r.errLines) && !worthAnotherTry(r.errLines) {
		j.CheckFormats = true
		return way{"this quality does not load, looking for one that does", "another quality"}, true
	}
	if !sameEverywhere(r.errLines) && j.nextLink() {
		return nextLink, true
	}
	if hasPage {
		j.ViaPage = true
		return way{"link refused, trying the page instead", "the page the video was found on"}, true
	}
	if j.AsBrowser && !j.NoBrowser && !j.OtherBrowser && wantsBrowser(r.errLines) {
		j.OtherBrowser = true
		return way{"still refused, trying as another browser", "as another browser"}, true
	}
	if (wantsLogin(r.errLines) || wantsBrowser(r.errLines)) && j.nextLogin(r) {
		return otherLogin, true
	}
	return way{}, false
}

// --- parts of a stream that are missing on the server ---

const (
	goneTries      = 3 // asked this often, a part that is "not found" stays that way
	minMissing     = 2 // a short video may miss this many parts
	maxMissingPart = 20
)

// maxMissing: more missing parts than this (one in maxMissingPart) are no
// gaps any more, but a stream that is not there.
func maxMissing(total int) int { return max(minMissing, total/maxMissingPart) }

var (
	partRetry = regexp.MustCompile(`Got error: HTTP Error (\d{3})\b.*Retrying fragment (\d+) \((\d+)/`)
	partSkip  = regexp.MustCompile(`Skipping fragment (\d+)`)
	partTotal = regexp.MustCompile(`^\[\w+\] Total fragments: (\d+)`)
	partGone  = regexp.MustCompile(`fragment \d+ not found, unable to continue`)
)

// partsWatch reads what yt-dlp says about the parts of a stream while it
// loads them. A run stops early when a part is gone for good: yt-dlp alone
// would ask for it ten times, with longer and longer pauses.
type partsWatch struct {
	skipping bool // this run leaves missing parts out
	total    int  // parts of the file being loaded
	missing  int  // left out in this file
	before   int  // left out in the files before (sound, other videos)
	gone     bool // stop: a part is not there
	tooMany  bool // stop: too many are not there
}

// line looks at one line and says whether the run should stop.
func (w *partsWatch) line(s string) (stop bool) {
	if m := partTotal.FindStringSubmatch(s); m != nil {
		w.before, w.missing = w.before+w.missing, 0
		w.total, _ = strconv.Atoi(m[1]) // ignore: the pattern allows only digits
		return false
	}
	if w.skipping {
		if partSkip.MatchString(s) {
			w.missing++
			w.tooMany = w.missing > maxMissing(w.total)
		}
		return w.tooMany
	}
	if m := partRetry.FindStringSubmatch(s); m != nil && (m[1] == "404" || m[1] == "410") {
		if n, _ := strconv.Atoi(m[3]); n >= goneTries { // ignore: only digits
			w.gone = true
		}
	}
	return w.gone
}

func (w *partsWatch) all() int { return w.before + w.missing }

// tooManyMissing is the error line for a stream that is not really there.
func tooManyMissing(w *partsWatch) string {
	return fmt.Sprintf("too many parts of the stream are missing (%d of %d)", w.missing, w.total)
}
