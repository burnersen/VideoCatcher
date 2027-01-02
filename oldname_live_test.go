// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2027 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The real thing: 1.0.0-beta.29, the last version under the old name (the
// file in VIDEOCATCHER_TEST_OLD), gets settings, a login and a download, then
// this one is put into its place as the update does it. CI runs it on Linux
// and Windows. On Windows it writes into the registry of the user, so never
// run it on a computer that uses the program.
func TestLiveMoveFromBeta(t *testing.T) {
	oldExe := os.Getenv("VIDEOCATCHER_TEST_OLD")
	if oldExe == "" {
		t.Skip("VIDEOCATCHER_TEST_OLD is not set")
	}
	windows := runtime.GOOS == "windows"
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	copyFile := func(from, to string) error {
		raw, err := os.ReadFile(from)
		if err != nil {
			return err
		}
		return os.WriteFile(to, raw, 0o755)
	}
	// Built first: below the home folder of the test Go has no cache.
	built := filepath.Join(t.TempDir(), exeName("built"))
	flags := "-X main.version=1.0.0"
	if windows {
		flags += " -H windowsgui"
	}
	if out, err := exec.Command("go", "build", "-ldflags", flags, "-o", built, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	home := t.TempDir()
	for k, v := range map[string]string{"HOME": home, "USERPROFILE": home, "APPDATA": filepath.Join(home, "Roaming"), "LOCALAPPDATA": filepath.Join(home, "Local"),
		// yt-dlp and the rest stay out of it: everything outside is a closed door.
		"HTTPS_PROXY": "http://127.0.0.1:9", "HTTP_PROXY": "", "NO_PROXY": "127.0.0.1"} {
		t.Setenv(k, v)
	}
	for _, k := range []string{"XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_DATA_HOME", "XDG_RUNTIME_DIR", homeEnv, oldHomeEnv} {
		t.Setenv(k, "") // so that it comes back after the test
		must(os.Unsetenv(k))
	}
	old, err := pathsNamed(oldName, oldID)
	must(err)
	now, err := defaultPaths()
	must(err)
	write := func(file, text string) {
		t.Helper()
		must(os.MkdirAll(filepath.Dir(file), 0o755))
		must(os.WriteFile(file, []byte(text), 0o600))
	}
	dir := filepath.Join(home, "Programs Übung")
	exe := filepath.Join(dir, exeName(oldID))
	must(os.MkdirAll(dir, 0o755))
	must(copyFile(oldExe, exe))
	const port = "47998"
	write(old.ConfigFile, "port = "+port+"\n")
	if windows { // the first VideoCatcher was here, too
		write(now.ConfigFile, "parallelDownloads = 7\n")
		write(filepath.Join(now.DataDir, "jobs.json"), "[]")
	}
	t.Cleanup(func() {
		for _, n := range [][2]string{{oldName, oldID}, {appName, appID}} {
			_ = setAutostartNamed(n[0], n[1], exe, false) // ignore: of this test only
		}
		if t.Failed() {
			log, _ := os.ReadFile(now.LogFile)
			t.Logf("log:\n%s", log)
			_ = filepath.WalkDir(home, func(p string, _ os.DirEntry, _ error) error { t.Log(p); return nil }) // ignore: only shown
		}
	})

	jar, err := cookiejar.New(nil)
	must(err)
	browser := &http.Client{Jar: jar, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, Timeout: 20 * time.Second}
	origin := "http://127.0.0.1:" + port
	call := func(into any, method string, args ...any) error {
		if args == nil {
			args = []any{}
		}
		raw, err := json.Marshal(args)
		must(err)
		req, err := http.NewRequest(http.MethodPost, origin+"/api/call/"+method, bytes.NewReader(raw))
		must(err)
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		resp, err := browser.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close() // ignore: read-only body
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return err
		}
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("%s: %s: %s", method, resp.Status, body)
		}
		return json.Unmarshal(body, &struct {
			Value any `json:"value"`
		}{into})
	}
	start := func(exe string, args ...string) (ended chan error) {
		t.Helper()
		cmd := exec.Command(exe, args...)
		cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
		must(cmd.Start())
		ended = make(chan error, 1)
		go func() { ended <- cmd.Wait() }()
		return ended
	}
	page := func(want string) (i Initial) {
		t.Helper()
		for end := time.Now().Add(60 * time.Second); ; time.Sleep(200 * time.Millisecond) {
			resp, err := browser.Get(origin + "/")
			if err == nil {
				resp.Body.Close() // ignore: only the status counts
				if err = call(&i, "Initial"); err == nil && i.Version == want {
					return i
				}
			}
			if time.Now().After(end) {
				t.Fatalf("no page of %s: %v", want, err)
			}
		}
	}
	quit := func(ended chan error) {
		t.Helper()
		must(call(nil, "Quit"))
		select {
		case <-ended:
		case <-time.After(30 * time.Second):
			t.Fatal("the program does not end")
		}
	}

	t.Cleanup(func() { _ = call(nil, "Quit") }) // ignore: only after a failure is there still one

	// ---------- the version before ----------
	ended := start(exe, autostartFlag)
	s := page("1.0.0-beta.29").Settings
	videos := filepath.Join(home, "Meine Filme")
	must(os.MkdirAll(videos, 0o755))
	s.DownloadDir, s.Parallel, s.Language, s.Browser = videos, 5, "de", "none"
	must(call(nil, "SaveSettings", s))
	must(call(nil, "SaveLogins", "sid=very-private-value", "example.org"))
	var job Job
	must(call(&job, "Add", "http://127.0.0.1:9/film.mp4", s.Defaults, "Mein Film"))
	must(call(nil, "SetAutostart", true))
	on := []string{"Autostart", "BrowserExtension"}
	if _, err := exec.LookPath("xdg-mime"); err == nil || windows {
		must(call(nil, "SetBrowserLinks", true))
		on = append(on, "BrowserLinks")
	}
	must(call(nil, "SetBrowserExtension", true))
	quit(ended)

	// ---------- the update: tried once as NAME.new, then in the place of the old one ----------
	try := strings.TrimSuffix(exe, ".exe") + ".new"
	if windows {
		try += ".exe"
	}
	must(copyFile(built, try))
	if out, err := exec.Command(try, "-version").CombinedOutput(); !windows && (err != nil || strings.TrimSpace(string(out)) != oldName+" 1.0.0") {
		t.Errorf("as the old one tries it: %q %v", out, err)
	}
	must(os.Rename(exe, exe+".bak"))
	must(os.Rename(try, exe))
	ended = start(exe, afterUpdateFlag)
	i := page("1.0.0")
	newExe := filepath.Join(dir, exeName(appID))
	if i.Settings.Parallel != 5 || i.Settings.DownloadDir != videos || i.Settings.Language != "de" || i.ConfigFile != now.ConfigFile {
		t.Errorf("settings: %+v in %s", i.Settings, i.ConfigFile)
	}
	if len(i.Jobs) != 1 || i.Jobs[0].ID != job.ID {
		t.Errorf("the list: %+v", i.Jobs)
	}
	var logins []LoginView
	must(call(&logins, "Logins"))
	if len(logins) != 1 || logins[0].Site != "example.org" || logins[0].Cookies != 1 {
		t.Errorf("logins: %+v", logins)
	}
	for _, method := range on {
		on := false
		must(call(&on, method))
		if !on {
			t.Errorf("%s is off now", method)
		}
	}
	if on, _ := autostartNamed(oldName, oldID, exe); on {
		t.Error("the old start with the computer is still on")
	}
	// Windows may hold the version before for a while (a virus scanner).
	for end := time.Now().Add(80 * time.Second); rnExists(exe+".bak") && time.Now().Before(end); {
		time.Sleep(200 * time.Millisecond)
	}
	for _, gone := range []string{old.ConfigFile, old.LogFile, filepath.Dir(old.ConfigFile), old.DataDir, exe, exe + ".bak"} {
		if rnExists(gone) {
			t.Errorf("still there: %s", gone)
		}
	}
	for _, there := range []string{newExe, filepath.Join(now.DataDir, beforeMove, "logins.json")} {
		if !fileExists(there) {
			t.Errorf("missing: %s", there)
		}
	}
	if windows {
		raw, err := os.ReadFile(filepath.Join(filepath.Dir(now.ConfigFile)+firstAside, filepath.Base(now.ConfigFile)))
		if err != nil || !strings.Contains(string(raw), "= 7") {
			t.Errorf("the settings of the first VideoCatcher: %q %v", raw, err)
		}
	}
	// Closed and started again by its new name: all of it is still there. The
	// move may have handed over to a second process, so the page says it ended.
	must(call(nil, "Quit"))
	<-ended
	for end := time.Now().Add(30 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		release, err := lockFile(filepath.Join(now.DataDir, "run.lock"))
		if err == nil {
			release()
			break
		}
		if time.Now().After(end) {
			t.Fatal("the program does not end")
		}
	}
	ended = start(newExe, autostartFlag)
	if i := page("1.0.0"); i.Settings.Parallel != 5 || len(i.Jobs) != 1 {
		t.Errorf("after a start: %+v", i.Settings)
	}
	log, err := os.ReadFile(now.LogFile)
	must(err)
	if !strings.Contains(string(log), "settings and data moved") || strings.Contains(string(log), "level=ERROR") {
		t.Errorf("the log:\n%s", log)
	}
	quit(ended)
}
