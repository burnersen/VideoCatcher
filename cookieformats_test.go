// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"strings"
	"testing"
)

// The forms cookies are copied in, and what a cookies.txt has for each.
func TestToNetscape(t *testing.T) {
	line := func(f ...string) string { return strings.Join(f, "\t") }
	sid := line(".example.org", "TRUE", "/", "TRUE", "1900000000", "sid", "a=b%20c")
	for _, c := range []struct{ name, text, site, want string }{
		{"Netscape", "# Netscape HTTP Cookie File\n" + sid, "", sid},
		{"Netscape with spaces", ".example.org TRUE / TRUE 1900000000 sid a=b%20c", "", ".example.org TRUE / TRUE 1900000000 sid a=b%20c"},
		{"Cookie-Editor, EditThisCookie", `[{"domain":".example.org","expirationDate":1900000000.5,"hostOnly":false,"httpOnly":true,"name":"sid","path":"/","sameSite":"no_restriction","secure":true,"session":false,"storeId":null,"value":"a=b%20c"},
			{"domain":"www.example.org","hostOnly":true,"name":"lang","path":"/de","secure":false,"session":true,"value":""}]`, "",
			sid + "\n" + line("www.example.org", "FALSE", "/de", "FALSE", "0", "lang", "")},
		{"J2Team", `{"url":"https://www.example.org","cookies":[{"domain":".example.org","expirationDate":1900000000,"name":"sid","path":"/","secure":true,"value":"a=b%20c"}]}`, "", sid},
		{"Cookie Quick Manager", `[{"Host raw":"https://.example.org/","Name raw":"sid","Path raw":"/","Content raw":"a=b%20c","Expires":"18-03-2030 17:46:40","Expires raw":"1900000000","Send for":"Encrypted connections only","Send for raw":"true","HTTP only raw":"true","This domain only":"Valid for subdomains","This domain only raw":"false","Store raw":"firefox-default"}]`, "", sid},
		{"Playwright", `{"cookies":[{"name":"sid","value":"a=b%20c","domain":".example.org","path":"/","expires":1900000000,"httpOnly":true,"secure":true,"sameSite":"Lax"},{"name":"s","value":"1","domain":".example.org","path":"/","expires":-1,"secure":false}],
			"origins":[{"origin":"https://example.org","localStorage":[{"name":"no","value":"cookie"}]}]}`, "",
			sid + "\n" + line(".example.org", "TRUE", "/", "FALSE", "0", "s", "1")},
		{"times in milliseconds and as text", `[{"domain":".example.org","name":"a","value":"1","expires":1900000000000},{"domain":".example.org","name":"b","value":"1","expires":"2030-03-17T17:46:40.000Z"},{"domain":".example.org","name":"c","value":"1","expires_utc":13544473600000000}]`, "",
			line(".example.org", "TRUE", "/", "FALSE", "1900000000", "a", "1") + "\n" + line(".example.org", "TRUE", "/", "FALSE", "1900000000", "b", "1") + "\n" + line(".example.org", "TRUE", "/", "FALSE", "1900000000", "c", "1")},
		{"header", "Cookie: sid=a=b; lang=de", "https://www.example.org/watch?v=1", line(".example.org", "TRUE", "/", "TRUE", "0", "sid", "a=b") + "\n" + line(".example.org", "TRUE", "/", "TRUE", "0", "lang", "de")},
		{"header without a site", "sid=a=b; lang=de", "", "?"},
		{"names and values", `{"sid":"1"}`, "example.org", line(".example.org", "TRUE", "/", "TRUE", "0", "sid", "1")},
		{"names and values without a site", `{"sid":"1"}`, "", "?"},
		{"cURL (bash)", "curl 'https://www.example.org/api?x=1' \\\n  -H 'accept: */*' \\\n  -b 'sid=it'\\''s; lang=de' \\\n  -H 'user-agent: Mozilla/5.0 (X11) Firefox/153.0'", "",
			"# User-Agent: Mozilla/5.0 (X11) Firefox/153.0\n" + line(".example.org", "TRUE", "/", "TRUE", "0", "sid", "it's") + "\n" + line(".example.org", "TRUE", "/", "TRUE", "0", "lang", "de")},
		{"cURL (cmd)", "curl ^\"https://www.example.org/api^\" ^\n  -H ^\"Cookie: sid=1; p=^%^7B^\"", "", line(".example.org", "TRUE", "/", "TRUE", "0", "sid", "1") + "\n" + line(".example.org", "TRUE", "/", "TRUE", "0", "p", "%7B")},
		{"table of Chrome", "sid\ta=b%20c\t.example.org\t/\t2030-03-17T17:46:40.000Z\t11\t✓\t✓\tLax", "", sid},
		{"no cookies", "nothing here", "example.org", "nothing here"},
		{"a page", "<html><a href=\"x\">a=b; c</a>", "example.org", "<html><a href=\"x\">a=b; c</a>"},
		{"other JSON", `{"videos":[{"title":"x"}],"n":1}`, "example.org", `{"videos":[{"title":"x"}],"n":1}`},
		{"broken JSON", `[{"name":"sid",`, "example.org", `[{"name":"sid",`},
		{"a line break in a value", `[{"domain":".example.org","name":"a","value":"1\n.evil.org\tTRUE"}]`, "", `[{"domain":".example.org","name":"a","value":"1\n.evil.org\tTRUE"}]`},
	} {
		got, need := toNetscape(c.text, c.site)
		if c.want == "?" {
			if !need {
				t.Errorf("%s: no question for the site, got %q", c.name, got)
			}
			continue
		}
		if need || strings.TrimSpace(strings.TrimPrefix(got, "# Netscape HTTP Cookie File\n")) != strings.TrimSpace(c.want) {
			t.Errorf("%s: %v\n got %q\nwant %q", c.name, need, got, c.want)
		}
	}
	if got := parseCookies(".example.org TRUE / TRUE 1900000000 sid a=b%20c")["example.org"]; len(got) != 1 || got[0] != sid {
		t.Errorf("spaces: %q", got)
	}
}
