// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// Which login a run of yt-dlp gets. A video can have several: the one the
// browser extension sent with it, the browser of this computer the user chose
// at "Logins from browser", and the one kept for the site (logins.go). They
// are tried in this order, one each run: when the site asks for a login
// although it got one, nextWay goes on to the next (Job.LoginAt).

import (
	"errors"
	"log/slog"
	"net/url"
	"os"
	"slices"
	"strings"
)

// keptLogin gives a file with the kept cookies for the first of links whose
// site has some, and their User-Agent; "" when there are none.
type keptLogin func(links ...string) (file, agent string, err error)

// runLogin is the login of one run.
type runLogin struct {
	ways int      // how many logins there are for this video
	drop []func() // removes the files made for this run
}

func (l *runLogin) close() {
	for _, f := range l.drop {
		f()
	}
}

// openLogin puts the login of the next run into jp, whose Cookies are those
// the job brought itself, or "". It returns the User-Agent to use.
func (j *Job) openLogin(jp *jobPaths, userAgent string, kept keptLogin, dirs plainDirs, logger *slog.Logger) (l runLogin, agent string) {
	var ways []string
	if jp.Cookies != "" {
		ways = append(ways, "own")
	}
	if j.Options.Cookies != "none" && j.Options.Cookies != "" {
		ways = append(ways, "browser")
	}
	keptFile, keptAgent := "", ""
	if kept != nil {
		var err error
		if keptFile, keptAgent, err = kept(j.URL, j.PageURL); err != nil {
			logger.Warn("kept logins not used", "id", j.ID, "err", err) // the video may load without
		}
		if keptFile != "" {
			ways = append(ways, "kept")
			l.drop = append(l.drop, func() { os.Remove(keptFile) }) // ignore: a leftover is removed after a day (removeOldCookies)
		}
	}
	if l.ways = len(ways); l.ways == 0 {
		return l, userAgent
	}
	switch ways[min(max(j.LoginAt, 0), len(ways)-1)] {
	case "browser":
		login := openBrowserLogin(j.Options.Cookies, dirs, logger)
		l.drop = append(l.drop, login.close)
		jp.Cookies, jp.Browser = login.File, login.Spec
	case "kept":
		if jp.Cookies = keptFile; userAgent == "" && jp.Impersonate == "" {
			userAgent = keptAgent
		}
	}
	return l, userAgent
}

// nextLogin goes on to the next login there is for the video.
func (j *Job) nextLogin(r *runResult) bool {
	if j.LoginAt+1 >= r.logins {
		return false
	}
	j.LoginAt++
	return true
}

// wantsLogin says whether the site asked for a login, or the chosen browser
// has none to give.
func wantsLogin(errorLines []string) bool {
	r := ruleFor(strings.Join(errorLines, "\n"))
	return r != nil && slices.Contains([]string{"login", "age", "cookies"}, r.why)
}

// loginMissing says whether an explained error is about a login that is
// missing or no longer good.
func loginMissing(err error) bool {
	var ue *UserError
	return errors.As(err, &ue) && (ue.Hint == loginHint || ue.Hint == signInAgainHint || ue.Msg == noFirefoxMsg)
}

// sameLogin are addresses whose login is that of another site.
var sameLogin = map[string]string{"youtu.be": "youtube.com", "youtube-nocookie.com": "youtube.com"}

// loginSite is the site one signs in at for a link, or "".
func loginSite(link string) string {
	u, err := url.Parse(link)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	site := siteOf(u.Hostname())
	if other, ok := sameLogin[site]; ok {
		return other
	}
	return site
}
