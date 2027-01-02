// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// What the user chose in the window, and how that becomes the argument list
// for yt-dlp. Everything the window offers is checked here first: a value
// that is not on the list never reaches yt-dlp. The arguments are a list,
// never one string for a shell (08 S7).

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// DownloadOptions is one download's settings, as the window sends them.
type DownloadOptions struct {
	Quality        string `json:"quality"`        // best, 2160, 1440, 1080, 720, 480, 360, audio; from the extension any number of lines
	FormatID       string `json:"formatId"`       // a format picked from the list; wins over Quality
	Container      string `json:"container"`      // auto, mp4, phone (MP4 every phone plays), mkv, webm
	AudioFormat    string `json:"audioFormat"`    // for audio only: best, mp3, m4a, opus, flac, wav
	AudioQuality   string `json:"audioQuality"`   // best, 320, 256, 192, 128 (kbit/s)
	SubLangs       string `json:"subLangs"`       // e.g. "de,en" or "all"; empty means none
	SubMode        string `json:"subMode"`        // none, embed, file, both
	AutoSubs       bool   `json:"autoSubs"`       // also automatic subtitles
	OutputDir      string `json:"outputDir"`      // absolute folder
	Template       string `json:"template"`       // yt-dlp output template, relative to OutputDir
	Playlist       string `json:"playlist"`       // single, all
	PlaylistItems  string `json:"playlistItems"`  // e.g. "1-5,8"; empty means all
	EmbedThumbnail bool   `json:"embedThumbnail"` // cover picture in the file
	EmbedMetadata  bool   `json:"embedMetadata"`  // title, artist, date in the file
	EmbedChapters  bool   `json:"embedChapters"`  // chapter marks in the file
	SponsorBlock   string `json:"sponsorBlock"`   // off, mark, remove (YouTube only)
	RateLimit      string `json:"rateLimit"`      // empty, or e.g. "5M" (bytes per second)
	Fragments      int    `json:"fragments"`      // parallel fragments for HLS/DASH, 1 to 16
	Cookies        string `json:"cookies"`        // none, or the browser to take cookies from
	FileName       string `json:"fileName"`       // a name for this one download, without extension; empty means Template
	CleanNames     bool   `json:"cleanNames"`     // rename the files afterwards: letters and digits, dots between (names.go)
}

// Lists of what the window may send. The window builds its menus from the
// same lists (Choices), so they cannot drift apart.
var (
	qualityChoices      = []string{"best", "2160", "1440", "1080", "720", "480", "360", "audio"}
	containerChoices    = []string{"auto", "mp4", "phone", "mkv", "webm"}
	audioFormatChoices  = []string{"best", "mp3", "m4a", "opus", "flac", "wav"}
	audioQualityChoices = []string{"best", "320", "256", "192", "128"}
	subModeChoices      = []string{"none", "embed", "file", "both"}
	playlistChoices     = []string{"single", "all"}
	sponsorChoices      = []string{"off", "mark", "remove"}
	// The browsers yt-dlp can read cookies from (yt-dlp README,
	// --cookies-from-browser, checked 2026-11-07). Safari and Whale left out.
	cookieChoices = []string{"none", "firefox", "chrome", "edge", "brave", "opera", "vivaldi", "chromium"}
)

// Limits with their reason (05 K9).
const (
	maxFragments   = 16   // more brings nothing on a home line and annoys servers
	maxTemplateLen = 300  // a Windows path has 260 characters by default
	maxURLLen      = 4096 // longer is no link someone pasted
	maxFileNameLen = 200  // leaves room for the folder within Windows' 260 characters
)

var (
	// The extension names the quality of one video by its lines, whatever
	// there is ("534"); the window's menu has the usual ones.
	linesPattern     = regexp.MustCompile(`^[1-9][0-9]{2,3}$`)
	formatIDPattern  = regexp.MustCompile(`^[A-Za-z0-9_.\-+/\[\]<=>*]{1,80}$`)
	subLangsPattern  = regexp.MustCompile(`^(all|[A-Za-z]{2,3}([_-][A-Za-z0-9]{2,8})*(\.\*)?)(,-?(all|live_chat|[A-Za-z]{2,3}([_-][A-Za-z0-9]{2,8})*(\.\*)?))*$`)
	itemsPattern     = regexp.MustCompile(`^[0-9]{1,5}(-[0-9]{0,5})?(,[0-9]{1,5}(-[0-9]{0,5})?)*$`)
	rateLimitPattern = regexp.MustCompile(`^[1-9][0-9]{0,4}(\.[0-9]{1,2})?[KMG]$`)
)

func defaultOptions() DownloadOptions {
	return DownloadOptions{
		Quality: "best", Container: "auto", AudioFormat: "best", AudioQuality: "best",
		SubMode: "none", SubLangs: "de,en", Template: "%(title)s [%(id)s].%(ext)s", Playlist: "single",
		EmbedMetadata: true, EmbedChapters: true, SponsorBlock: "off", Fragments: 4, Cookies: "none",
		CleanNames: true,
	}
}

func oneOf(field, v string, list []string) error {
	for _, x := range list {
		if v == x {
			return nil
		}
	}
	return fmt.Errorf("%s %q is not one of %s", field, v, strings.Join(list, ", "))
}

// validate checks every field. The error is a UserError naming the field.
func (o DownloadOptions) validate() error {
	bad := func(err error, what string) error {
		return userError(err, "The setting "+what+" is not valid", "Choose a value from the list.")
	}
	for _, c := range []struct {
		name, v string
		list    []string
	}{
		{"container", o.Container, containerChoices},
		{"audio format", o.AudioFormat, audioFormatChoices}, {"audio quality", o.AudioQuality, audioQualityChoices},
		{"subtitles", o.SubMode, subModeChoices}, {"playlist", o.Playlist, playlistChoices},
		{"SponsorBlock", o.SponsorBlock, sponsorChoices}, {"cookies", o.Cookies, cookieChoices},
	} {
		if err := oneOf(c.name, c.v, c.list); err != nil {
			return bad(err, c.name)
		}
	}
	if err := oneOf("quality", o.Quality, qualityChoices); err != nil && !linesPattern.MatchString(o.Quality) {
		return bad(err, "quality")
	}
	if o.FormatID != "" && !formatIDPattern.MatchString(o.FormatID) {
		return bad(fmt.Errorf("format %q", o.FormatID), "format")
	}
	if o.SubMode != "none" && !subLangsPattern.MatchString(o.SubLangs) {
		return userError(fmt.Errorf("subtitle languages %q", o.SubLangs),
			"The subtitle languages are not valid", `Use language codes separated by commas, for example "de,en", or "all".`)
	}
	if o.PlaylistItems != "" && !itemsPattern.MatchString(o.PlaylistItems) {
		return userError(fmt.Errorf("playlist items %q", o.PlaylistItems),
			"The playlist items are not valid", `Use numbers and ranges, for example "1-5,8".`)
	}
	if o.RateLimit != "" && !rateLimitPattern.MatchString(o.RateLimit) {
		return userError(fmt.Errorf("rate limit %q", o.RateLimit),
			"The speed limit is not valid", `Use a number with K, M or G, for example "5M" for 5 MB per second.`)
	}
	if o.Fragments < 1 || o.Fragments > maxFragments {
		return userError(fmt.Errorf("fragments %d", o.Fragments),
			"The number of parallel parts is not valid", fmt.Sprintf("Use 1 to %d.", maxFragments))
	}
	if !filepath.IsAbs(o.OutputDir) {
		return userError(fmt.Errorf("output dir %q", o.OutputDir),
			"No download folder is chosen", "Choose a folder for the downloads.")
	}
	if err := checkTemplate(o.Template); err != nil {
		return err
	}
	return o.checkFileName()
}

// containerExt is the ending of the chosen file format.
func (o DownloadOptions) containerExt() string {
	if o.Container == "phone" {
		return "mp4"
	}
	return o.Container
}

// checkFileName checks a name the user typed for one download. It is a
// plain file name: no folder, no characters Windows refuses, no device
// name. The extension comes from yt-dlp.
func (o DownloadOptions) checkFileName() error {
	n := o.FileName
	if n == "" {
		return nil
	}
	hint := `Type a name without a folder, for example "Holiday 2026".`
	bad := func(err error, msg string) error { return userError(err, msg, hint) }
	switch {
	case o.Playlist == "all":
		return userError(errors.New("file name for a playlist"), "A name of your own works only for a single video",
			`For a playlist, choose a file name pattern, or set "Playlist" to "Only this video".`)
	case strings.TrimSpace(n) == "":
		return bad(errors.New("blank file name"), "The file name is empty")
	case len(n) > maxFileNameLen:
		return bad(fmt.Errorf("file name has %d bytes", len(n)), "The file name is too long")
	case strings.ContainsAny(n, `<>:"/\|?*`):
		return bad(fmt.Errorf("file name %q has a reserved character", n), `The file name must not contain \ / : * ? " < > |`)
	case strings.HasSuffix(n, ".") || strings.HasSuffix(n, " ") || strings.HasPrefix(n, " "):
		return bad(fmt.Errorf("file name %q starts or ends with a space or dot", n), "The file name must not start or end with a space or end with a dot")
	}
	for _, r := range n {
		if r < 32 || r == 127 {
			return bad(fmt.Errorf("file name %q has a control character", n), "The file name contains an invisible character")
		}
	}
	if isWindowsDeviceName(n) {
		return bad(fmt.Errorf("file name %q is a device name", n), "Windows does not allow this file name")
	}
	return nil
}

// qualityFor is the quality setting for a picture with this many lines.
func qualityFor(height int) string {
	if q := strconv.Itoa(height); linesPattern.MatchString(q) {
		return q
	}
	return "best"
}

// safeFileName turns a title into a file name that checkFileName accepts:
// reserved and invisible characters become spaces, runs of spaces one, no
// space or dot at the ends, at most maxFileNameLen bytes. A name that is
// still not valid (a device name, nothing left) gives "".
func safeFileName(title string) string {
	var b strings.Builder
	space := false
	for _, r := range title {
		if r < 32 || r == 127 || strings.ContainsRune(`<>:"/\|?*`, r) || r == ' ' || r == '\u00a0' {
			space = b.Len() > 0
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteRune(r)
	}
	n := strings.Trim(b.String(), " .")
	if len(n) > maxFileNameLen {
		n = strings.Trim(clip(n, maxFileNameLen-3), " .") // clip adds "..."; the dots are trimmed, the name stays short enough
	}
	o := DownloadOptions{FileName: n, Playlist: "single"}
	if n == "" || o.checkFileName() != nil {
		return ""
	}
	return n
}

// isWindowsDeviceName reports names Windows keeps for devices (CON, NUL,
// COM1 ...), also with an extension after them ("nul.txt").
func isWindowsDeviceName(n string) bool {
	base := strings.ToUpper(strings.TrimSpace(n))
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = strings.TrimSpace(base[:i])
	}
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '0' && base[3] <= '9' {
		return true
	}
	return false
}

// outputTemplate is the -o value for yt-dlp: the user's own name with the
// extension yt-dlp picks, or the pattern. A "%" in the user's name is
// doubled, so yt-dlp writes it as it is instead of reading a field.
func (o DownloadOptions) outputTemplate() string {
	if o.FileName == "" || o.Playlist == "all" {
		return o.Template
	}
	return strings.ReplaceAll(o.FileName, "%", "%%") + ".%(ext)s"
}

// checkTemplate makes sure a file name template stays inside the download
// folder: no absolute path, no "..", no drive letter (README promise: files
// go only into the folder you choose).
func checkTemplate(t string) error {
	hint := `For example "%(title)s.%(ext)s" or "%(uploader)s/%(title)s.%(ext)s".`
	switch {
	case strings.TrimSpace(t) == "":
		return userError(errors.New("empty template"), "The file name is empty", hint)
	case len(t) > maxTemplateLen:
		return userError(fmt.Errorf("template has %d characters", len(t)), "The file name is too long", hint)
	case !strings.Contains(t, "%(ext)s"):
		return userError(fmt.Errorf("template %q has no %%(ext)s", t), `The file name must end with ".%(ext)s"`, hint)
	}
	norm := strings.ReplaceAll(t, `\`, "/")
	if strings.HasPrefix(norm, "/") || (len(norm) > 1 && norm[1] == ':') {
		return userError(fmt.Errorf("absolute template %q", t), "The file name must not be a full path",
			"The folder is chosen separately. "+hint)
	}
	for _, part := range strings.Split(norm, "/") {
		if strings.TrimSpace(part) == ".." {
			return userError(fmt.Errorf("template %q leaves the folder", t),
				`The file name must not contain ".."`, "Downloads stay inside the chosen folder. "+hint)
		}
	}
	return nil
}

// checkURL accepts what someone could paste or a browser could send: http
// and https links only. Everything else (file://, javascript:, a yt-dlp
// option disguised as a link) is refused.
func checkURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	hint := "Paste a link that starts with http:// or https://."
	if s == "" {
		return "", userError(errors.New("empty link"), "There is no link", hint)
	}
	if len(s) > maxURLLen {
		return "", userError(fmt.Errorf("link has %d characters", len(s)), "The link is too long", hint)
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", userError(fmt.Errorf("not a web link: %q", s), "This is not a web link", hint)
	}
	return u.String(), nil
}

// jobPaths are the places of one download and the way out to the net.
type jobPaths struct {
	Temp    string // unfinished parts; removed when the job ends, kept while it is paused
	Cookies string // a cookie file for this job, or empty
	Browser string // the logins of a browser, made ready (browserlogin.go); empty: as the options say
	Headers string // a file with request headers from the browser (headers.go), or empty
	Proxy   string // VideoCatcher's own relay for the speed limit (speed.go), or empty
	// Impersonate is the browser yt-dlp answers like ("chrome", "firefox"),
	// for sites that turn away everything else; empty for yt-dlp as itself.
	Impersonate string
	// FileURLs lets yt-dlp read file links: the link is then a list this
	// program wrote itself (memlist.go), never one from outside.
	FileURLs bool
	// SkipGaps leaves out parts of a stream the server does not have;
	// CheckFormats asks for a quality that really loads (ways.go).
	SkipGaps     bool
	CheckFormats bool
	Place        bool   // finished films are handed over before they are moved (place.go)
	Language     string // Accept-Language of the browser the link comes from
}

// cookieArgs hands over a cookie file, the logins of a browser, or both.
func cookieArgs(file, browser string) (a []string) {
	if file != "" {
		a = append(a, "--cookies", file)
	}
	if browser != "" && browser != "none" {
		a = append(a, "--cookies-from-browser", browser)
	}
	return a
}

// buildArgs turns the options into yt-dlp's argument list. The link comes
// last, after "--", so it can never be read as an option.
func buildArgs(o DownloadOptions, link string, ts toolSet, have func(tool string) bool, jp jobPaths, referer, userAgent string) []string {
	a := []string{
		"--ignore-config",     // a yt-dlp.conf somewhere on the PC must not change what the window shows
		"--encoding", "utf-8", // yt-dlp.exe does not listen to PYTHONUTF8 (proc.go); other letters than the PC's code page would be lost
		"--color", "never",
		"--newline", "--progress", "--no-simulate",
		"--no-quiet", // --print alone would hide what the queue listens to (partsWatch)
		"--progress-template", "download:" + progressTemplate,
		"--progress-template", "postprocess:" + postTemplate,
		"--print", "before_dl:" + itemTemplate,
		"--print", "before_dl:" + filmTemplate,
		"--print", "before_dl:" + nameTemplate, // it can end the run (nameTaken, foundThere, foundOther); by then a live stream is known
		"--print", "after_move:" + fileTemplate,
		"--no-overwrites", // README promise: an existing file is never overwritten
		"-P", o.OutputDir,
		"-P", "temp:" + jp.Temp,
		"-o", o.outputTemplate(),
		"-N", strconv.Itoa(o.Fragments),
		// A stream is hundreds of pieces. Wait a little longer before each
		// new try, and never leave one out in silence: a run stops at a
		// missing piece, and only then goes on without it (ways.go).
		"--retry-sleep", "fragment:exp=1:20",
	}
	if jp.SkipGaps {
		a = append(a, "--skip-unavailable-fragments", "--fragment-retries", "3")
	} else {
		a = append(a, "--abort-on-unavailable-fragments")
	}
	if jp.CheckFormats {
		a = append(a, "--check-formats")
	}
	if ts.Plugins != "" {
		a = append(a, "--plugin-dirs", ts.Plugins)
		if jp.Place {
			a = append(a, "--use-postprocessor", "VideoCatcherPlace:when=before_dl")
		}
	}
	if runtime.GOOS == "windows" {
		a = append(a, "--windows-filenames")
	}
	if have("ffmpeg") {
		a = append(a, "--ffmpeg-location", ts.Dir)
	}
	if have("deno") {
		a = append(a, "--js-runtimes", "deno:"+ts.Deno)
	}

	audioOnly := o.Quality == "audio" && o.FormatID == ""
	switch {
	case o.FormatID != "":
		a = append(a, "-f", o.FormatID)
	case audioOnly:
		a = append(a, "-f", "ba/b", "-x")
		if o.AudioFormat != "best" {
			a = append(a, "--audio-format", o.AudioFormat)
		}
		if o.AudioQuality != "best" {
			a = append(a, "--audio-quality", o.AudioQuality+"K")
		} else {
			a = append(a, "--audio-quality", "0")
		}
	default:
		a = append(a, "-f", "bv*+ba/b")
		sort := []string{}
		if o.Container == "phone" {
			// H.264 counts more than the number of lines: an iPhone shows
			// nothing of a VP9, and only the newest play AV1.
			sort = append(sort, "vcodec:h264")
		}
		if o.Quality != "best" {
			// Prefer this height or lower, but still take a larger one
			// rather than fail when nothing smaller exists.
			sort = append(sort, "res:"+o.Quality)
		}
		if o.Container == "mp4" {
			sort = append(sort, "ext:mp4:m4a") // H.264 and AAC: plays everywhere, no conversion
		}
		if o.Container == "phone" {
			sort = append(sort, "acodec:aac", "ext:mp4:m4a")
		}
		if len(sort) > 0 {
			a = append(a, "-S", strings.Join(sort, ","))
		}
	}
	if !audioOnly && o.Container != "auto" {
		a = append(a, "--merge-output-format", o.containerExt(), "--remux-video", o.containerExt())
	}

	if o.SubMode != "none" {
		a = append(a, "--sub-langs", o.SubLangs)
		if o.AutoSubs {
			a = append(a, "--write-auto-subs")
		}
		switch o.SubMode {
		case "embed":
			a = append(a, "--embed-subs")
		case "file":
			a = append(a, "--write-subs", "--convert-subs", "srt")
		case "both":
			a = append(a, "--embed-subs", "--write-subs")
		}
	}
	if o.EmbedThumbnail {
		a = append(a, "--embed-thumbnail")
	}
	if o.EmbedMetadata {
		a = append(a, "--embed-metadata")
	}
	if o.EmbedChapters {
		a = append(a, "--embed-chapters")
	}
	switch o.SponsorBlock {
	case "mark":
		a = append(a, "--sponsorblock-mark", "all")
	case "remove":
		a = append(a, "--sponsorblock-remove", "sponsor,selfpromo,interaction")
	}
	if o.RateLimit != "" {
		a = append(a, "-r", o.RateLimit)
	}
	if o.Playlist == "all" {
		a = append(a, "--yes-playlist")
		if o.PlaylistItems != "" {
			a = append(a, "-I", o.PlaylistItems)
		}
	} else {
		a = append(a, "--no-playlist")
	}
	browser := jp.Browser
	if browser == "" && jp.Cookies == "" && o.Cookies != "none" {
		browser = o.Cookies
	}
	a = append(a, cookieArgs(jp.Cookies, browser)...)
	if referer != "" {
		a = append(a, "--add-headers", "Referer:"+referer)
	}
	if userAgent != "" {
		// The browser the link comes from: a login or a token is often
		// only good for the browser it was made in.
		a = append(a, "--add-headers", "User-Agent:"+userAgent)
	}
	if jp.Language != "" {
		a = append(a, "--add-headers", "Accept-Language:"+jp.Language)
	}
	if jp.Headers != "" {
		// Logins in headers stay off the command line. --ignore-config
		// does not stop a file that is named here.
		a = append(a, "--config-locations", jp.Headers)
	}
	if jp.Proxy != "" {
		a = append(a, "--proxy", jp.Proxy)
	}
	if jp.FileURLs {
		a = append(a, "--enable-file-urls")
	}
	if jp.Impersonate != "" {
		a = append(a, "--impersonate", jp.Impersonate)
	}
	return append(a, "--", link)
}

// browserTarget names the browser yt-dlp answers like, by the browser the
// link comes from: what a site handed that browser (a cookie that says "this
// visitor passed the check") is only good for one that looks the same.
// Chrome, Edge and the others built on Chromium look alike here; a link
// without a browser (typed into the window) goes as Chrome.
func browserTarget(userAgent string) string {
	if strings.Contains(userAgent, "Firefox/") {
		return "firefox"
	}
	return "chrome"
}

// otherTarget is the browser for one more try: some sites know the one
// yt-dlp plays, but not the other.
func otherTarget(userAgent string) string {
	if browserTarget(userAgent) == "firefox" {
		return "chrome"
	}
	return "firefox"
}
