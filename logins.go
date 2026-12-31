// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// Logins of video sites for a computer without a browser of its own (a
// server): the user hands over cookies on the page, in whatever form they
// were copied (cookieformats.go). The cookies are
// kept by site in the data folder, sealed (seal.go), never shown
// again and never logged. A download gets them in a file that goes with it,
// unless it brings cookies of its own (the browser extension) or takes them
// from a browser of this computer. yt-dlp sends each cookie only to the
// site it belongs to.
//
// The rules for reading cookies are those of CryptBridge-v2
// (internal/ytdlp/cookies.go).

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxCookiesText = 2 << 20
	loginsFormat   = 2 // 1: before beta 23, in plain text
	loginsWhat     = "the kept logins"
	cookiesHead    = "# Netscape HTTP Cookie File\n# Written by " + displayName + " for one download. Like a password: keep it secret.\n"
)

// login are the kept cookies of one site.
type login struct {
	Cookies string `json:"cookies"` // lines of a cookies.txt
	Saved   int64  `json:"saved"`
	Agent   string `json:"agent"` // User-Agent of the browser they come from, or ""
}

// LoginView is what the page shows of them.
type LoginView struct {
	Site    string `json:"site"`
	Cookies int    `json:"cookies"`
	Saved   int64  `json:"saved"`
	Expired bool   `json:"expired"`
}

type loginStore struct {
	mu   sync.Mutex
	path string
	seal sealer
	dir  string // where the files for yt-dlp go
}

func newLoginStore(dataDir string) *loginStore {
	return &loginStore{path: filepath.Join(dataDir, "logins.json"), seal: newSealer(dataDir), dir: filepath.Join(dataDir, "cookies")}
}

type loginsFile struct {
	Format int              `json:"format"`
	Sites  map[string]login `json:"sites,omitempty"`  // format 1
	Sealed string           `json:"sealed,omitempty"` // format 2: the same map
}

func (s *loginStore) readLocked() (map[string]login, error) {
	f, err := s.fileLocked()
	if err != nil || f.Sealed == "" {
		return f.Sites, err
	}
	raw, err := s.seal.open(f.Sealed, loginsWhat)
	if err != nil {
		return nil, err
	}
	sites := map[string]login{}
	if err := json.Unmarshal(raw, &sites); err != nil {
		return nil, fmt.Errorf("read %s: %w", s.path, err)
	}
	return sites, nil
}

func (s *loginStore) fileLocked() (f loginsFile, err error) {
	none := loginsFile{Sites: map[string]login{}}
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return none, nil
	}
	if err != nil {
		return none, err
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return none, fmt.Errorf("read %s: %w", s.path, err)
	}
	if f.Format != 1 && f.Format != loginsFormat {
		return none, fmt.Errorf("%s has format %d", s.path, f.Format)
	}
	if f.Sites == nil {
		f.Sites = map[string]login{}
	}
	return f, nil
}

// sealOld seals the logins of before beta 23, or those another holder of
// the key sealed.
func (s *loginStore) sealOld() (done bool, err error) {
	s.mu.Lock()
	f, err := s.fileLocked()
	s.mu.Unlock()
	if err != nil || len(f.Sites) == 0 && f.Sealed == "" {
		return false, err
	}
	if _, err := s.seal.open(f.Sealed, loginsWhat); err != nil || s.seal.upToDate(f.Sealed) {
		return false, err
	}
	return true, s.change(func(map[string]login) {})
}

func (s *loginStore) change(what func(map[string]login)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sites, err := s.readLocked()
	lost := errors.Is(err, errSealed)
	if lost {
		sites, err = map[string]login{}, nil
	}
	if err != nil {
		return err
	}
	what(sites)
	plain, err := json.Marshal(sites)
	if err != nil {
		return fmt.Errorf("encode logins: %w", err)
	}
	sealed, err := s.seal.seal(plain, loginsWhat)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(loginsFile{Format: loginsFormat, Sealed: sealed})
	if err != nil {
		return fmt.Errorf("encode logins: %w", err)
	}
	if lost {
		// Nobody can read the old ones here. They stay beside, for the case
		// that their key comes back.
		if err := os.Rename(s.path, s.path+".bak"); err != nil {
			return err
		}
	}
	return writeFileAtomic(s.path, raw, 0o600)
}

// save keeps the cookies of a cookies.txt and says for how many sites.
func (s *loginStore) save(text string) (int, error) {
	sites := parseCookies(text)
	if len(sites) == 0 {
		return 0, errors.New("no cookies")
	}
	agent, now := cookieAgent(text), time.Now().Unix()
	return len(sites), s.change(func(all map[string]login) {
		for site, lines := range sites {
			all[site] = login{Cookies: strings.Join(lines, "\n"), Saved: now, Agent: agent}
		}
	})
}

// fileFor writes the kept cookies into a file for one download and gives the
// User-Agent they were made with; "" when there are none for the site of any
// of links (the video, and the page it was found on). All of them go in: many sites sign in through another address.
func (s *loginStore) fileFor(links ...string) (file, agent string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sites, err := s.readLocked()
	if err != nil {
		return "", "", err
	}
	var own login
	for _, link := range links {
		if own = sites[loginSite(link)]; own.Cookies != "" {
			break
		}
	}
	if own.Cookies == "" {
		return "", "", nil
	}
	var b strings.Builder
	b.WriteString(cookiesHead)
	for _, l := range sites {
		b.WriteString(l.Cookies + "\n")
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return "", "", err
	}
	f, err := os.CreateTemp(s.dir, "l-*.txt") // 0600
	if err != nil {
		return "", "", err
	}
	_, err = f.WriteString(b.String())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Name()) // ignore: cleanup after the error that is returned
		return "", "", err
	}
	return f.Name(), own.Agent, nil
}

// Logins lists the sites with kept cookies.
func (a *App) Logins() ([]LoginView, error) {
	a.logins.mu.Lock()
	sites, err := a.logins.readLocked()
	a.logins.mu.Unlock()
	if errors.Is(err, errSealed) { // of another computer or user: as if there were none
		a.logger.Warn("the kept logins cannot be opened here", "err", err)
		err = nil
	}
	if err != nil {
		return nil, a.uiError(userError(err, "The logins could not be read", "The log file has the details."))
	}
	out := []LoginView{}
	for site, l := range sites {
		n, end := cookieStats(l.Cookies)
		out = append(out, LoginView{Site: site, Cookies: n, Saved: l.Saved, Expired: end > 0 && end < time.Now().Unix()})
	}
	sort.Slice(out, func(i, k int) bool { return out[i].Site < out[k].Site })
	return out, nil
}

// LoginsSaved is the answer to SaveLogins: the kept logins, or that the
// cookies do not say which site they are from (NeedSite), and nothing was kept.
type LoginsSaved struct {
	Logins   []LoginView `json:"logins"`
	NeedSite bool        `json:"needSite"`
}

// SaveLogins keeps the cookies in text; those of a site replace the ones
// kept for it. site is the site the user named for them, or "".
func (a *App) SaveLogins(text, site string) (LoginsSaved, error) {
	none := LoginsSaved{}
	if len(text) > maxCookiesText {
		return none, a.uiError(userError(errors.New("cookies.txt too large"), "That is too much for a cookies.txt", "Export only the cookies of the video site."))
	}
	text, needSite := toNetscape(text, site)
	if needSite {
		return LoginsSaved{NeedSite: true}, nil
	}
	sites := parseCookies(text)
	if len(sites) == 0 {
		return none, a.uiError(userError(errors.New("no cookies"), "There are no cookies in it", "Copy them again with an extension of your browser, for example Cookie-Editor (JSON, Netscape or header string)."))
	}
	if _, err := a.logins.save(text); err != nil {
		return none, a.uiError(userError(err, "The logins could not be saved", "The log file has the details."))
	}
	a.logger.Info("logins saved", "sites", len(sites))
	list, err := a.Logins()
	return LoginsSaved{Logins: list}, err
}

// DeleteLogin forgets the cookies of a site.
func (a *App) DeleteLogin(site string) ([]LoginView, error) {
	if err := a.logins.change(func(all map[string]login) { delete(all, site) }); err != nil {
		return nil, a.uiError(userError(err, "The logins could not be saved", "The log file has the details."))
	}
	return a.Logins()
}

// --- reading a cookies.txt ---

var cookieDomain = regexp.MustCompile(`^\.?[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)
var number = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

// secondLevel are the words countries put before their own ending ("co.uk",
// "com.br"). A list, not a length: "zdf" in "www.zdf.de" is short too, and
// is the site.
var secondLevel = map[string]bool{
	"ac": true, "co": true, "com": true, "edu": true, "gob": true, "gouv": true, "gov": true, "gub": true, "gv": true,
	"ltd": true, "mil": true, "ne": true, "net": true, "nom": true, "or": true, "org": true, "plc": true, "sch": true,
}

// siteOf is the site a cookie belongs to: "www.example.org" and
// ".example.org" are "example.org", "news.bbc.co.uk" is "bbc.co.uk",
// "www.zdf.de" is "zdf.de".
func siteOf(domain string) string {
	labels := strings.FieldsFunc(strings.ToLower(domain), func(r rune) bool { return r == '.' })
	if n := len(labels); n >= 3 && len(labels[n-1]) == 2 && secondLevel[labels[n-2]] {
		return strings.Join(labels[n-3:], ".")
	}
	if len(labels) > 2 {
		labels = labels[len(labels)-2:]
	}
	return strings.Join(labels, ".")
}

// cookieFields are the seven fields of a line, or nil when it is no cookie.
func cookieFields(line string) []string {
	line = strings.TrimPrefix(line, "#HttpOnly_")
	if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") || strings.ContainsAny(line, "\x00\r") {
		return nil
	}
	f := strings.Split(line, "\t")
	if len(f) != 7 || !cookieDomain.MatchString(strings.ToLower(f[0])) || (f[1] != "TRUE" && f[1] != "FALSE") ||
		(f[3] != "TRUE" && f[3] != "FALSE") || !number.MatchString(f[4]) || f[5] == "" {
		return nil
	}
	return f
}

// cookieLine puts a line right that was copied as text: on the way through a
// clipboard tabs can become spaces, and the tab before an empty value at the
// end can get lost. yt-dlp reads only the exact form.
func cookieLine(line string) string {
	f := strings.Split(line, "\t")
	if len(f) == 1 {
		f = spacedFields(line)
	}
	if len(f) == 6 {
		f = append(f, "")
	}
	if len(f) != 7 {
		return line
	}
	f[0] = strings.TrimSpace(f[0])
	f[1], f[3] = strings.ToUpper(f[1]), strings.ToUpper(f[3])
	return strings.Join(f, "\t")
}

// spacedFields takes a line with spaces apart; a value may hold some itself.
func spacedFields(line string) []string {
	var f []string
	rest := strings.TrimSpace(line)
	for len(f) < 6 && rest != "" {
		field, after, _ := strings.Cut(rest, " ")
		f, rest = append(f, field), strings.TrimLeft(after, " ")
	}
	if rest != "" {
		f = append(f, rest)
	}
	return f
}

// parseCookies reads the text of a cookies.txt and gives its cookie lines
// by site; lines that are no cookies are left out.
func parseCookies(text string) map[string][]string {
	sites := map[string][]string{}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line = cookieLine(line)
		if f := cookieFields(line); f != nil {
			site := siteOf(f[0])
			sites[site] = append(sites[site], line)
		}
	}
	return sites
}

// agentLine is what the browser extension writes about the browser the
// cookies come from: some are only good for a browser that names itself so.
const agentLine = "# User-Agent: "

var agentText = regexp.MustCompile(`^Mozilla/[ -~]{4,400}$`)

// cookieAgent is the User-Agent a cookies.txt names, or "".
func cookieAgent(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if agent, ok := strings.CutPrefix(line, agentLine); ok {
			if agent = strings.TrimSpace(agent); agentText.MatchString(agent) {
				return agent
			}
		}
	}
	return ""
}

// cookieStats counts the cookies in lines and gives the latest end of
// one (Unix seconds; 0: all are for the session).
func cookieStats(lines string) (count int, expires int64) {
	for _, line := range strings.Split(lines, "\n") {
		f := cookieFields(line)
		if f == nil {
			continue
		}
		count++
		if v, err := strconv.ParseFloat(f[4], 64); err == nil && int64(v) > expires {
			expires = int64(v)
		}
	}
	return count, expires
}
