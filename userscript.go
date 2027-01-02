// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// The button "To my server" for Safari on an iPhone (extension/safari/button.js)
// as one file for the app Userscripts. It is made for the server it is
// fetched from. The app fetches it without the sign-in, also to look for a
// newer one, so everybody may read it: it holds no key and nothing about the
// user, only the address it was fetched from.

import (
	_ "embed"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

const userScriptPath = "/videocatcher.user.js"

// oldScriptPath: the address of before 1.0.0, where the script of an iPhone
// looks for a newer one.
const oldScriptPath = "/" + oldID + ".user.js"

var (
	//go:embed extension/src/page.js
	pageScript string
	//go:embed extension/safari/button.js
	buttonScript string

	previewVersion = regexp.MustCompile(`^\d+\.\d+\.\d+-[a-z]+\.(\d+)$`)
)

// userScriptVersion is the version in numbers only, as the app compares it:
// like that of the extension, 1.0.0-beta.10 is 0.100.10.
func userScriptVersion(version string) string {
	if m := previewVersion.FindStringSubmatch(version); m != nil {
		return "0.100." + m[1]
	}
	if strings.Trim(version, "0123456789.") == "" && strings.Count(version, ".") == 2 {
		return version
	}
	return "0.0.0"
}

// userScript puts the file together. The button listens before page.js looks.
func userScript(host, version string) string {
	home := "https://" + host + "/"
	return fmt.Sprintf(`// ==UserScript==
// @name         VideoCatcher
// @description  A button for your own server on pages with a video. Ein Knopf für den eigenen Server auf Seiten mit einem Video.
// @version      %[1]s
// @match        *://*/*
// @run-at       document-start
// @inject-into  auto
// @grant        none
// @updateURL    %[2]s
// @downloadURL  %[2]s
// ==/UserScript==

(() => {
const vcHome = %[3]s;
%[4]s
%[5]s
})();
`, userScriptVersion(version), strings.TrimSuffix(home, "/")+userScriptPath, strconv.Quote(home), buttonScript, pageScript)
}

func serveUserScript(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8") // shown, not saved: the app offers to install what is shown
	w.Header().Set("Cache-Control", "no-cache")
	if _, err := fmt.Fprint(w, userScript(r.Host, version)); err != nil {
		return // the reader has gone
	}
}
