// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"encoding/json"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Cookies come in many forms: every extension has its own (the user's wish
// of 31.12.2026: paste whatever it copied). toNetscape turns them into the
// lines of a cookies.txt, the one form everything behind it reads. The same
// rules are in CryptCentral (internal/ytdlp/cookieformats.go).
//
//	Netscape      as it is (cookies.txt)
//	JSON          Cookie-Editor, EditThisCookie, J2Team, Cookie Quick
//	              Manager, Playwright, Puppeteer, Selenium; {"name": "value"}
//	header        Cookie: a=1; b=2
//	cURL          "Copy as cURL" of a browser, with address and User-Agent
//	table         the lines of the cookie table in a browser's tools

// toNetscape gives the text of a cookies.txt for text. site is the site the
// user named, or "". needSite: these are cookies, but they do not say which
// site they are for. What is no cookies in any form comes back as it is.
func toNetscape(text, site string) (cookies string, needSite bool) {
	if len(parseCookies(text)) > 0 {
		return text, false
	}
	c := &cookieReader{site: cookieHost(site)}
	switch t := strings.TrimSpace(strings.TrimPrefix(text, "\ufeff")); {
	case strings.HasPrefix(t, "[") || strings.HasPrefix(t, "{"):
		dec := json.NewDecoder(strings.NewReader(t))
		dec.UseNumber()
		var v any
		if dec.Decode(&v) == nil {
			c.json(v, "", 0)
		}
	case curlStart.MatchString(t):
		c.curl(t)
	case strings.Contains(t, "\t"):
		c.table(t)
	default:
		c.header(t, "")
	}
	if len(c.lines) == 0 {
		return text, c.homeless
	}
	head := ""
	if agentText.MatchString(c.agent) {
		head = agentLine + c.agent + "\n"
	}
	return head + strings.Join(c.lines, "\n") + "\n", false
}

type cookieReader struct {
	site     string // the host the user named, or ""
	lines    []string
	agent    string
	homeless bool // a cookie without a site was left out
}

// cookieHost is the host of an address or of what a user types for a site.
func cookieHost(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	if h := u.Hostname(); cookieDomain.MatchString(h) {
		return h
	}
	return ""
}

// one is a cookie as it was found; host may be "".
type oneCookie struct {
	host, path, name, value string
	hostOnly, secure        bool
	expires                 int64
}

func (c *cookieReader) add(o oneCookie) {
	if o.name == "" || strings.ContainsAny(o.host+o.path+o.name+o.value, "\t\r\n\x00") {
		return
	}
	if o.host == "" { // only names and values: good for the whole site
		if c.site == "" {
			c.homeless = true
			return
		}
		o.host, o.secure = "."+siteOf(c.site), true
	}
	all := strings.HasPrefix(o.host, ".")
	if !all && !o.hostOnly {
		o.host, all = "."+o.host, true
	}
	if !strings.HasPrefix(o.path, "/") {
		o.path = "/"
	}
	yes := map[bool]string{true: "TRUE", false: "FALSE"}
	line := strings.Join([]string{o.host, yes[all], o.path, yes[o.secure], strconv.FormatInt(o.expires, 10), o.name, o.value}, "\t")
	if cookieFields(line) != nil {
		c.lines = append(c.lines, line)
	}
}

// The names the extensions give the parts of a cookie, in small letters and
// without spaces and signs.
var (
	keyName     = []string{"nameraw", "name"}
	keyValue    = []string{"contentraw", "value", "content"}
	keyHost     = []string{"hostraw", "domain", "host", "hostkey"}
	keyPath     = []string{"pathraw", "path"}
	keyExpires  = []string{"expiresraw", "expirationdate", "expires", "expiry", "expiresutc"}
	keySecure   = []string{"sendforraw", "secure", "issecure"}
	keyHostOnly = []string{"thisdomainonlyraw", "hostonly"}
)

func plainKey(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			return r
		}
		return -1
	}, strings.ToLower(s))
}

// json looks for cookies in v, however deep they lie. home is the host an
// address beside or above them names.
func (c *cookieReader) json(v any, home string, depth int) {
	if depth > 8 {
		return
	}
	switch v := v.(type) {
	case []any:
		for _, x := range v {
			c.json(x, home, depth+1)
		}
	case map[string]any:
		keys := map[string]any{}
		for k, x := range v {
			keys[plainKey(k)] = x
		}
		get := func(names []string) string {
			for _, n := range names {
				if x, ok := keys[n]; ok && x != nil {
					return textOf(x)
				}
			}
			return ""
		}
		has := func(names []string) bool {
			return slices.ContainsFunc(names, func(n string) bool { _, is := keys[n].(string); return is })
		}
		if has(keyName) && has(keyValue) {
			host := get(keyHost)
			if strings.Contains(host, "/") { // Cookie Quick Manager: "https://.example.org/"
				_, host, _ = strings.Cut(host, "://")
				host, _, _ = strings.Cut(host, "/")
			}
			o := oneCookie{host: strings.ToLower(host), path: get(keyPath), name: get(keyName), value: get(keyValue), expires: timeOf(get(keyExpires))}
			o.secure, o.hostOnly = get(keySecure) == "true", get(keyHostOnly) == "true"
			if o.host == "" && home != "" {
				o.host = home
			}
			c.add(o)
			return
		}
		for _, k := range []string{"url", "origin"} {
			if s, ok := keys[k].(string); ok && cookieHost(s) != "" {
				home = cookieHost(s)
			}
		}
		if s, ok := keys["useragent"].(string); ok {
			c.agent = s
		}
		names, plain := make([]string, 0, len(v)), depth == 0
		for k, x := range v {
			_, is := x.(string)
			plain = plain && is && cookieToken.MatchString(k)
			names = append(names, k)
		}
		slices.Sort(names)
		for _, k := range names {
			if plain { // {"sid": "1", "lang": "de"}
				c.add(oneCookie{name: k, value: v[k].(string)})
				continue
			}
			// Playwright's "origins" hold what is no cookie.
			if plainKey(k) != "origins" && plainKey(k) != "localstorage" {
				c.json(v[k], home, depth+1)
			}
		}
	}
}

func textOf(x any) string {
	switch x := x.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case bool:
		return strconv.FormatBool(x)
	}
	return ""
}

// timeOf is the end of a cookie in Unix seconds; 0: it is for the session,
// or the end cannot be read.
func timeOf(s string) int64 {
	s = strings.TrimSpace(s)
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		switch {
		case math.IsNaN(f) || f <= 0:
			return 0
		case f > 1e16: // Chrome's own: microseconds since 1601
			return int64(f/1e6) - 11644473600
		case f > 1e11: // milliseconds
			return int64(f / 1e3)
		}
		return int64(f)
	}
	for _, form := range []string{time.RFC3339Nano, time.RFC1123, "Mon, 02-Jan-2006 15:04:05 MST", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(form, s); err == nil {
			return max(t.Unix(), 0)
		}
	}
	return 0
}

var cookieToken = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")

// header reads "a=1; b=2", with or without "Cookie:" before it. home is the
// host it was sent to, or "".
func (c *cookieReader) header(text, home string) {
	text = strings.TrimSpace(text)
	if len(text) > 7 && strings.EqualFold(text[:7], "cookie:") {
		text = text[7:]
	}
	var found []oneCookie
	for _, pair := range strings.FieldsFunc(text, func(r rune) bool { return r == ';' || r == '\n' || r == '\r' }) {
		if pair = strings.TrimSpace(pair); pair == "" {
			continue
		}
		name, value, ok := strings.Cut(pair, "=")
		if name = strings.TrimSpace(name); !ok || !cookieToken.MatchString(name) {
			return // some other text
		}
		found = append(found, oneCookie{name: name, value: strings.TrimSpace(value)})
	}
	if home != "" {
		c.site = home
	}
	for _, o := range found {
		c.add(o)
	}
}

var (
	curlStart = regexp.MustCompile(`^curl(\.exe)?\s`)
	// The words of a command: in single quotes, $'...', double quotes or bare.
	curlWord = regexp.MustCompile(`\$?'((?:[^'\\]|\\.|'\\'')*)'|"((?:[^"\\]|\\.)*)"|([^\s'"\\]+)`)
	unquote  = regexp.MustCompile(`'\\''|\\(.)`)
	// The command for Windows' cmd has a ^ before every sign.
	cmdSign = regexp.MustCompile(`\^(\r?\n|.)`)
)

// curl reads what browsers give as "Copy as cURL".
func (c *cookieReader) curl(text string) {
	if strings.Contains(text, `^"`) {
		text = cmdSign.ReplaceAllString(text, "$1")
	}
	var words []string
	for _, m := range curlWord.FindAllStringSubmatch(text, -1) {
		w := m[3]
		if w == "" {
			w = unquote.ReplaceAllStringFunc(m[1]+m[2], func(s string) string {
				if s == `'\''` {
					return "'"
				}
				return s[1:]
			})
		}
		words = append(words, w)
	}
	home, cookies := "", ""
	for i, w := range words {
		if i > 0 && (words[i-1] == "-b" || words[i-1] == "--cookie") {
			cookies = w
			continue
		}
		if i > 0 && (words[i-1] == "-H" || words[i-1] == "--header") {
			name, value, _ := strings.Cut(w, ":")
			switch strings.ToLower(name) {
			case "cookie":
				cookies = value
			case "user-agent":
				c.agent = strings.TrimSpace(value)
			}
			continue
		}
		if home == "" && (strings.HasPrefix(w, "https://") || strings.HasPrefix(w, "http://")) {
			home = cookieHost(w)
		}
	}
	c.header(cookies, home)
}

// table reads lines copied from the cookie table in the tools of Chrome and
// Edge: name, value, domain, path, end, size and marks.
func (c *cookieReader) table(text string) {
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		f := strings.Split(line, "\t")
		if len(f) < 5 || !strings.HasPrefix(f[3], "/") || !cookieDomain.MatchString(strings.ToLower(f[2])) {
			continue
		}
		o := oneCookie{name: f[0], value: f[1], host: strings.ToLower(f[2]), path: f[3], expires: timeOf(f[4]), hostOnly: !strings.HasPrefix(f[2], ".")}
		o.secure = len(f) > 7 && f[7] == "✓"
		c.add(o)
	}
}
