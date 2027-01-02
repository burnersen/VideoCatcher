// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// A video sent from a phone. An iPhone has no browser extension that could
// do it, but Safari runs a bookmark that is a small script (frontend/dist/send.js):
// it looks at the page with the video and goes to the page of this program
// with what it found behind the "#" of the address, which no server sees.
//
// The bookmark holds no key: it runs inside the page of the site, and that
// page could read one. The page of this program is signed in or asks for
// the password, shows what came and downloads only on a tap, so an address
// made by somebody else can start nothing.

import (
	"errors"
	"regexp"
	"strings"
)

// SentPage is what the bookmark, or the button in Safari, saw.
type SentPage struct {
	Page     string   `json:"page"`
	Title    string   `json:"title"`
	Links    []string `json:"links"`  // of videos, the likeliest first
	Refs     []string `json:"refs"`   // for each link the frame it was found in, "" for the page
	Frames   []string `json:"frames"` // pages of players inside the page
	Agent    string   `json:"agent"`  // of the browser: some links work only for it
	Language string   `json:"language"`
}

const maxSentLinks = 20

var languageText = regexp.MustCompile(`^[A-Za-z0-9,;=.* -]{2,200}$`)

// request makes the download out of it: the link of the video first, then
// the players in the page, then the page itself (ways.go goes through
// them). Without a link the page is asked: yt-dlp knows many sites.
func (s SentPage) request() (intakeRequest, error) {
	page, err := checkURL(s.Page)
	if err != nil {
		return intakeRequest{}, err
	}
	good := func(list, refs []string) (out []otherLink) {
		for i, l := range list[:min(len(list), maxSentLinks)] {
			if u, err := checkURL(l); err == nil && u != page {
				from := page
				if i < len(refs) {
					if f, err := checkURL(refs[i]); err == nil {
						from = f
					}
				}
				out = append(out, otherLink{URL: u, Referer: from})
			}
		}
		return out
	}
	req := intakeRequest{V: requestVersion, Source: "bookmark", Title: clip(strings.TrimSpace(s.Title), maxTitleLen)}
	if agentText.MatchString(s.Agent) {
		req.UserAgent = s.Agent
	}
	if languageText.MatchString(s.Language) {
		req.Language = s.Language
	}
	links, frames := good(s.Links, s.Refs), good(s.Frames, nil)
	if len(links) == 0 {
		req.URL, req.OtherLinks = page, frames
	} else {
		req.URL, req.Referer, req.PageURL = links[0].URL, links[0].Referer, page
		req.FileName = req.Title // a list or a file has no title of its own
		req.OtherLinks = append(links[1:], frames...)
	}
	req.OtherLinks = req.OtherLinks[:min(len(req.OtherLinks), maxOthers)]
	for i := range req.OtherLinks {
		req.OtherLinks[i].UserAgent, req.OtherLinks[i].Language = req.UserAgent, req.Language
	}
	return req, nil
}

// Send downloads what the bookmark sent, after the user's tap.
func (a *App) Send(s SentPage, quality string) (Job, error) {
	req, err := s.request()
	if err != nil {
		return Job{}, a.uiError(err)
	}
	if oneOf("quality", quality, qualityChoices) != nil {
		return Job{}, a.uiError(userError(errors.New("quality "+clip(quality, 40)), "A setting is not valid", "Choose a value from the list."))
	}
	a.mu.Lock()
	o := a.cfg.Defaults
	o.OutputDir = a.downloadDirLocked()
	a.mu.Unlock()
	o.Quality, o.FormatID = quality, ""
	o.FileName = safeFileName(req.FileName)
	j, err := a.queue.AddWith(req.URL, o, req.Source, req.Referer, req.Title, "",
		jobExtras{PageURL: req.PageURL, UserAgent: req.UserAgent, Language: req.Language, Others: req.OtherLinks})
	if err != nil {
		return Job{}, a.uiError(err)
	}
	a.logger.Info("sent by the bookmark", "host", hostOf(req.URL), "links", len(s.Links), "frames", len(s.Frames))
	return j, nil
}
