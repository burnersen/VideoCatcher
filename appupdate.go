// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// Is there a newer VideoCatcher? Asked together with the look for a new
// yt-dlp, and every few hours while the program runs (selfupdate.go, which
// also installs it when the user wants that).
//
// A pre-release looks among all releases, everything else only for the
// newest finished one.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// appRepo is where the releases are, appReleases the list of them for a
// pre-release. Variables only so tests can point them at a local server
// (also with -ldflags -X, selfupdate_test.go and linux/tests/server.sh).
var (
	appRepo     = "https://github.com/burnersen/" + appName
	appReleases = "https://api.github.com/repos/burnersen/" + appName + "/releases?per_page=20"
)

// A release tag is "v1.2.3" or "v1.2.3-beta.4"; a version is the same
// without the "v". Anything else (a tag of another kind, a local build that
// says "dev") is not compared.
var appVersionPattern = regexp.MustCompile(`^v?([0-9]{1,5})\.([0-9]{1,5})\.([0-9]{1,5})(?:-([0-9a-z]{1,10})(?:\.([0-9]{1,5}))?)?$`)

type appVersion struct {
	nums   [3]int
	pre    string // "beta"; "" for a finished version, which comes after its betas
	preNum int
}

func parseAppVersion(v string) (a appVersion, ok bool) {
	m := appVersionPattern.FindStringSubmatch(v)
	if m == nil {
		return a, false
	}
	for i := range a.nums {
		a.nums[i], _ = strconv.Atoi(m[i+1]) // ignore: the pattern allows only digits
	}
	a.pre = m[4]
	a.preNum, _ = strconv.Atoi(m[5]) // ignore: digits, or nothing at all, which is 0
	return a, true
}

func (a appVersion) before(b appVersion) bool {
	for i := range a.nums {
		if a.nums[i] != b.nums[i] {
			return a.nums[i] < b.nums[i]
		}
	}
	if a.pre != b.pre {
		return b.pre == "" || a.pre != "" && a.pre < b.pre
	}
	return a.preNum < b.preNum
}

// newerVersion says whether latest is a newer version than current. A
// finished version never goes to a pre-release.
func newerVersion(current, latest string) bool {
	c, ok1 := parseAppVersion(current)
	l, ok2 := parseAppVersion(latest)
	return ok1 && ok2 && (c.pre != "" || l.pre == "") && c.before(l)
}

// newerApp returns the version of a newer release ("1.2.3"), or "" when
// this one is the newest or cannot be compared.
func newerApp(ctx context.Context, client *http.Client, current string) (string, error) {
	c, ok := parseAppVersion(current)
	if !ok {
		return "", nil // a local build
	}
	if c.pre != "" {
		return newestOf(ctx, client, current)
	}
	tag, err := latestReleaseTag(ctx, client, appRepo, "the "+displayName+" releases")
	if err != nil || !newerVersion(current, tag) {
		return "", err
	}
	return strings.TrimPrefix(tag, "v"), nil
}

// newestOf looks through all releases, pre-releases too.
func newestOf(ctx context.Context, client *http.Client, current string) (string, error) {
	resp, err := httpGet(ctx, client, appReleases, "the list of the "+displayName+" releases")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close() // ignore: read-only body
	var list []struct {
		Tag   string `json:"tag_name"`
		Draft bool   `json:"draft"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&list); err != nil {
		return "", fmt.Errorf("read the list of releases: %w", err)
	}
	best := ""
	var top appVersion
	for _, r := range list {
		if r.Draft || !newerVersion(current, r.Tag) {
			continue
		}
		v, _ := parseAppVersion(r.Tag) // ignore: newerVersion has checked the form
		// A finished version wins over every pre-release.
		if best == "" || (v.pre == "") != (top.pre == "") && v.pre == "" || (v.pre == "") == (top.pre == "") && top.before(v) {
			best, top = r.Tag, v
		}
	}
	return strings.TrimPrefix(best, "v"), nil
}

// releasePage is the page of one release. The version comes from
// newerApp, so it has the form of the pattern above and nothing else.
func releasePage(version string) string { return appRepo + "/releases/tag/v" + version }
