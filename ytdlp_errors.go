// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// Turns yt-dlp's error lines into calm sentences a user can act on. yt-dlp
// itself writes for developers ("ERROR: [youtube] abc: Sign in to confirm
// you're not a bot. Use --cookies-from-browser or --cookies ..."). The
// original text stays in the error for the log and the details view.

import (
	"errors"
	"strings"
)

type errorRule struct {
	any  []string // the error matches if its lower case text contains one of these
	msg  string
	hint string
	// again: the trouble is on the way to the site, not with the video.
	// The queue tries such a download again by itself (queue.go).
	again bool
	// why is the same in one word, for the browser extension: it has its own
	// texts for what a check of a video says (check.go).
	why string
}

const loginHint = "Log in to the site in your browser, then choose it at \"Logins from browser\" (More options) and try again. " +
	"Or send the video with the browser extension and tick \"Send the site's login (cookies) along\"; with \"Remember the login\" it counts for later videos too."

// The first matching rule wins, so the specific ones come first. The texts
// are taken from yt-dlp's source and from real error reports.
var errorRules = []errorRule{
	{why: "disk", any: []string{"failed to extract entry:", "decompression resulted in return code", "create temporary directory"}, // yt-dlp unpacks itself at every start (unpack.go)
		msg:  "yt-dlp could not start: there is no room to unpack it",
		hint: "It needs about 100 MB on the disk VideoCatcher keeps its data on. Free some space there and try again."},
	{why: "cookies", any: []string{"could not find firefox cookies"},
		msg: noFirefoxMsg,
		hint: "Open Firefox there (on a server: on its desktop, as the user the program runs as), sign in to the site and try again. " +
			"Or choose \"None\" at \"Logins from browser\" (More options)."},
	{why: "cookies", any: []string{"cookie database", "failed to decrypt", "dpapi", "app-bound", "could not find chrome cookies", "could not copy"},
		msg:  "The cookies of the chosen browser could not be read",
		hint: "Close that browser completely and try again. Chrome and Edge often block this on Windows; Firefox works best."},
	{why: "login", any: []string{"sign in to confirm", "not a bot", "login required", "http error 401", "unauthorized", "requires authentication", "only available for registered users", "you need to log in", "this video is private", "private video", "members-only", "join this channel", "premium", "subscriber", "purchase", "paid"},
		msg:  "The site only shows this video to logged-in users",
		hint: loginHint},
	{why: "age", any: []string{"confirm your age", "age-restricted", "age restricted", "inappropriate for some users"},
		msg:  "The video has an age check",
		hint: loginHint},
	{why: "drm", any: []string{"drm"},
		msg:  "The video is protected against copying (DRM)",
		hint: "yt-dlp cannot download protected videos."},
	{why: "country", any: []string{"not available in your country", "geo restrict", "geo-restrict", "blocked it in your country"},
		msg:  "The video is not available in your country",
		hint: "The site decides this by the location of your internet connection."},
	{why: "early", any: []string{"premieres in", "live event will begin", "this live event", "is upcoming"},
		msg:  "The video has not started yet",
		hint: "Try again when it is live or has been published."},
	{why: "page", any: []string{"unsupported url"},
		msg: "yt-dlp does not know this site and found no video on this page",
		hint: "A page or a player of a site yt-dlp has no reader for cannot be downloaded by its address. " +
			"In the browser extension, send a stream from its list (HLS, DASH) instead of the page or the player. " +
			"If the list shows none, the site keeps its stream out of sight."},
	{why: "quality", any: []string{"requested format is not available", "no video formats found", "requested formats are incompatible"},
		msg:  "The chosen quality or format is not available for this video",
		hint: `Choose "best" or another quality and try again.`},
	{why: "tools", any: []string{"ffmpeg is not installed", "ffmpeg not found", "ffprobe not found", "ffprobe and ffmpeg not found"},
		msg:  "FFmpeg is missing for this download",
		hint: "Click \"Check for updates\" so VideoCatcher can install it, then try again."},
	{why: "tools", any: []string{"impersonate target", "impersonation dependency", "missing dependencies"},
		msg:  "The site wants a real browser, and this yt-dlp cannot answer like one",
		hint: "Click \"Check for updates\" to get the newest yt-dlp, then try again."},
	{why: "wall", any: wallWords,
		msg: wallMsg, hint: wallHint},
	{why: "busy", any: []string{"http error 429", "too many requests", "rate-limit", "rate limit"},
		msg:  "The site is limiting downloads right now",
		hint: "Wait a few minutes and try again, or download fewer videos at the same time."},
	{why: "refused", any: []string{"http error 403", "forbidden"},
		msg:  "The site refused the download",
		hint: "Click \"Check for updates\"; a new yt-dlp often fixes this. Cookies from your browser can help too."},
	{why: "gone", any: []string{"video unavailable", "is unavailable", "is not available", "has been removed", "http error 404", "does not exist", "no longer available", "account associated with this video has been terminated"},
		msg:  "The video is not available",
		hint: "It may have been deleted or made private. Check the link in your browser."},
	{why: "nopicture", any: []string{notVideoLine},
		msg:  "The site sent a page instead of the video",
		hint: "Open the page in your browser, start the video and send it with the browser extension."},
	{why: "parts", any: []string{"parts of the stream are missing"},
		msg:  "Most of this stream is not on the server (any more)",
		hint: "Reload the page, start the video and send it again. If it stops playing there too, the site no longer has it."},
	{why: "parts", any: []string{"not found, unable to continue"},
		msg:  gapsMsg,
		hint: "Try again later. If the video plays in your browser, send it once more with the browser extension."},
	{why: "disk", any: []string{"no space left", "errno 28", "disk full", "disk quota exceeded", "errno 122"},
		msg:  "The disk is full",
		hint: "Free some space or choose another download folder."},
	{why: "disk", any: []string{"permission denied", "errno 13", "access is denied"},
		msg:  "VideoCatcher may not write into the download folder",
		hint: "Choose another folder, or check that no other program has the file open."},
	{why: "connection", any: []string{"unable to download webpage", "getaddrinfo failed", "name or service not known", "timed out", "connection reset", "connection refused", "network is unreachable", "temporary failure in name resolution", "ssl", "tunnel connection failed"},
		msg:  "The site could not be reached",
		hint: "Check the internet connection and try again.", again: true},
}

// explainYtDlp makes one UserError out of the error lines of a run. The
// cause holds all lines, so the log and the details view show yt-dlp's own
// words.
func explainYtDlp(errorLines []string, exitErr error) error {
	cause := strings.Join(errorLines, "\n")
	if cause == "" && exitErr != nil {
		cause = exitErr.Error()
	}
	if r := ruleFor(cause); r != nil {
		return userError(errors.New(cause), r.msg, r.hint)
	}
	short := firstLine(cause)
	if len(short) > 200 {
		short = short[:200] + "..."
	}
	hint := "Click \"Check for updates\" and try again. The details show what yt-dlp said."
	if short != "" {
		hint = "yt-dlp says: " + short
	}
	return userError(errors.New(cause), "yt-dlp could not download this", hint)
}

const (
	noFirefoxMsg = "There is no Firefox with logins on the computer VideoCatcher runs on"

	signInAgainMsg  = "The site asks for a login, although it got the one of your browser"
	signInAgainHint = "Open that browser on the computer VideoCatcher runs on (a server: its desktop), sign in to the site again and look whether the video plays there. Then try again."
)

// withBrowserLogin says it differently when the logins of a browser went
// along already: to choose a browser would be no advice then.
func withBrowserLogin(err error, browser string) error {
	var ue *UserError
	if browser != "none" && browser != "" && errors.As(err, &ue) && ue.Hint == loginHint {
		return userError(ue.Err, signInAgainMsg, signInAgainHint)
	}
	return err
}

// worthAnotherTry says whether a failed run ended for a reason that may be
// gone a moment later (the connection dropped, the name was not found).
// The first matching rule decides, like in explainYtDlp: "HTTP Error 404"
// in an "unable to download webpage" line is no reason to try again.
func worthAnotherTry(errorLines []string) bool {
	r := ruleFor(strings.Join(errorLines, "\n"))
	return r != nil && r.again
}

// ruleFor is the first rule that matches yt-dlp's error text, or nil.
func ruleFor(text string) *errorRule {
	all := strings.ToLower(text)
	if all == "" {
		return nil
	}
	for i, r := range errorRules {
		for _, s := range r.any {
			if strings.Contains(all, s) {
				return &errorRules[i]
			}
		}
	}
	return nil
}

// A bot wall: the site (mostly Cloudflare in front of it) looks at who is
// asking and lets only browsers in.
var wallWords = []string{"cloudflare", "anti-bot", "generic:impersonate"}

const (
	wallMsg  = "The site checks for a real browser and did not let VideoCatcher in"
	wallHint = "Open the page in your browser until it plays, then send the video again with the browser extension right away: " +
		"it passes along the proof that you got in. If that fails too, tick \"Send the site's login (cookies) along\" there."
)

func hasAny(errorLines []string, words []string) bool {
	all := strings.ToLower(strings.Join(errorLines, "\n"))
	for _, s := range words {
		if strings.Contains(all, s) {
			return true
		}
	}
	return false
}

func botWall(errorLines []string) bool { return hasAny(errorLines, wallWords) }

// wantsBrowser says whether a failed run may work when yt-dlp answers like
// a browser: the site named its bot wall, or it said no (403) without a
// reason, which is what such a wall looks like from most sites. A job
// tries that once (queue.go).
func wantsBrowser(errorLines []string) bool {
	return botWall(errorLines) || hasAny(errorLines, []string{"http error 403", "forbidden"})
}

// cannotImpersonate says whether yt-dlp ended because it has nothing to
// answer like a browser with (the part for it is missing in this build).
func cannotImpersonate(errorLines []string) bool {
	return hasAny(errorLines, []string{"impersonate target", "impersonation dependency"})
}

// linkRefused says whether the site turned the link itself down: no
// permission (401, 403) or gone (410). That is what a link with a token in
// it looks like when the token is too old or was made for someone else. A
// job from the browser extension then tries the page the link was found on
// (queue.go).
func linkRefused(errorLines []string) bool {
	all := strings.ToLower(strings.Join(errorLines, "\n"))
	for _, s := range []string{"http error 401", "http error 403", "http error 410", "unauthorized", "forbidden", "expired"} {
		if strings.Contains(all, s) {
			return true
		}
	}
	return false
}

// linkDead says whether another way to the same video is worth a try: the
// site turned the link down, or what is behind it is not a video. Not so
// for a login, a country, copy protection or this PC: they stay the same.
func linkDead(errorLines []string) bool {
	if sameEverywhere(errorLines) {
		return false
	}
	return linkRefused(errorLines) || hasAny(errorLines, []string{"http error 404", "http error 400", "http error 406", "http error 416",
		"unsupported url", "no video formats", "invalid data found", "unable to extract", "no m3u header", notVideoLine,
		"parts of the stream are missing", "not found, unable to continue", "did not get any data blocks", "file is empty"})
}

// sameEverywhere: this stays the same with every other link of the video.
func sameEverywhere(errorLines []string) bool {
	return hasAny(errorLines, []string{"drm", "sign in", "login required", "private video", "geo restrict", "in your country", "no space left", "permission denied", "ffmpeg not found"})
}

// dataRefused says whether yt-dlp found the video, but the chosen quality
// did not load: others may.
func dataRefused(errorLines []string) bool {
	return hasAny(errorLines, []string{"unable to download video data", "parts of the stream are missing", "did not get any data blocks", "file is empty"})
}

// notVideoLine is our own error line for a file that is a page or a list.
const notVideoLine = "the downloaded file is not a video"

const (
	recGapsMsg  = "The recording has gaps"
	recGapsHint = "The video was jumped over or stopped to load in places while it was recorded. For a whole one, record it again without jumping yourself. If it happens again, move the slider for the speed in the extension's window to the left."

	gapsMsg  = "Some parts of this video are missing on the site's server"
	gapsHint = "The rest was downloaded. The picture may jump where a part is missing."
)

// expiredMsg and expiredHint are for a link from the browser that the site
// refused, after the page it was found on did not work either.
const (
	expiredMsg  = "The site no longer accepts the link of this video"
	expiredHint = "Such links are only good for a short time, and often only for the player in the browser. " +
		"Open the page again, start the video and send it once more; tick \"Send the site's login (cookies) along\" if you are logged in there. " +
		"A VPN or proxy that only the browser uses gets in the way too: many links are made for one internet address."
)

// explainEnd explains the end of a job that tried more than one way. A
// clear word of the last try counts (login, DRM, country). Without one,
// the user is told what stood in the way from the start: a bot wall, a
// yt-dlp that cannot answer like a browser, or a link that was too old.
// The cause holds the lines of all tries.
func explainEnd(before, errorLines []string, exitErr error, viaPage, noBrowser bool) error {
	all := append(append([]string{}, before...), errorLines...)
	cause := strings.Join(all, "\n")
	if cause == "" && exitErr != nil {
		cause = exitErr.Error()
	}
	if len(before) == 0 {
		return explainYtDlp(errorLines, exitErr)
	}
	last := strings.ToLower(strings.Join(errorLines, "\n"))
	// The page was only the last way: that it names no video says nothing
	// about why the link did not work.
	nothing := strings.Contains(last, "unsupported url") || viaPage && (strings.Contains(last, "no video formats found") || strings.Contains(last, "requested format is not available"))
	if r := ruleFor(last); r != nil && !wantsBrowser(errorLines) && !linkRefused(errorLines) && !nothing {
		return userError(errors.New(cause), r.msg, r.hint)
	}
	switch {
	case botWall(all) && noBrowser:
		r := ruleFor("impersonate target")
		return userError(errors.New(cause), r.msg, r.hint)
	case botWall(all):
		return userError(errors.New(cause), wallMsg, wallHint)
	case viaPage:
		return userError(errors.New(cause), expiredMsg, expiredHint)
	}
	if r := ruleFor(strings.Join(before, "\n")); r != nil {
		return userError(errors.New(cause), r.msg, r.hint)
	}
	return explainYtDlp(all, exitErr)
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(line)
}

// forLog is the first error line of yt-dlp for the log, without tokens.
func forLog(errLines []string) string {
	return linkQuery.ReplaceAllString(firstLine(strings.Join(errLines, "\n")), "$1?...")
}
