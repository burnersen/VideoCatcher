// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The whole update with two real programs: the old one finds the new one,
// loads, checks and swaps it, ends, and the new one goes on at the same
// address, in the same browser.
func TestUpdateWithRealPrograms(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the program twice")
	}
	const before, after = "1.0.0-beta.1", "1.0.0-beta.2"
	name := assetName(runtime.GOOS, runtime.GOARCH)
	files := map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(body) // ignore: a test server
	}))
	defer srv.Close()
	dir := filepath.Join(t.TempDir(), "Video Catcher Übung")
	if err := os.MkdirAll(filepath.Join(dir, "home"), 0o755); err != nil {
		t.Fatal(err)
	}
	build := func(v, out string) {
		flags := fmt.Sprintf("-X main.version=%s -X main.appRepo=%s -X main.appReleases=%s/list", v, srv.URL, srv.URL)
		if runtime.GOOS == "windows" {
			flags += " -H windowsgui" // as the release
		}
		if msg, err := exec.Command("go", "build", "-ldflags", flags, "-o", out, ".").CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", v, err, msg)
		}
	}
	exe, fresh := filepath.Join(dir, exeName(appID)), filepath.Join(t.TempDir(), exeName("new"))
	build(before, exe)
	build(after, fresh)
	raw, err := os.ReadFile(fresh)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	release := "/releases/download/v" + after + "/"
	files["/list"] = []byte(`[{"tag_name":"v` + after + `"},{"tag_name":"v` + before + `"}]`)
	files[release+name] = append([]byte("broken"), raw...)
	files[release+"SHA256SUMS.txt"] = []byte(hex.EncodeToString(sum[:]) + "  " + name + "\n")

	const port = "47999"
	home := filepath.Join(dir, "home")
	if err := os.WriteFile(filepath.Join(home, appName+".ini"), []byte("port = "+port+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, autostartFlag)
	// yt-dlp and the rest stay out of it: everything outside is a closed door.
	cmd.Env = append(os.Environ(), "VIDEOCATCHER_HOME="+home, "HTTPS_PROXY=http://127.0.0.1:9", "HTTP_PROXY=", "NO_PROXY=127.0.0.1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	browser := &http.Client{Jar: jar, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, Timeout: 20 * time.Second}
	origin := "http://127.0.0.1:" + port
	call := func(method string) (value json.RawMessage, err error) {
		req, err := http.NewRequest(http.MethodPost, origin+"/api/call/"+method, strings.NewReader("[]"))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		resp, err := browser.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close() // ignore: read-only body
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s: %s", resp.Status, body)
		}
		var a struct{ Value json.RawMessage }
		return a.Value, json.Unmarshal(bytes.Replace(body, []byte(`"value"`), []byte(`"Value"`), 1), &a)
	}
	state := func() (st struct {
		Version string
		Update  UpdateState
		Log     []logLine
	}) {
		raw, err := call("Initial")
		if err != nil {
			return st
		}
		var full Initial
		if json.Unmarshal(raw, &full) == nil {
			st.Version, st.Update, st.Log = full.Version, full.Update, full.Log
		}
		return st
	}
	wait := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(60 * time.Second); !ok(); time.Sleep(200 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("not seen: %s; %+v", what, state())
			}
		}
	}
	defer call("Quit") // ignore: the test ends
	wait("the page at its plain address", func() bool {
		resp, err := browser.Get(origin + "/")
		if err != nil {
			return false
		}
		resp.Body.Close() // ignore: only the status counts
		return resp.StatusCode == http.StatusOK
	})
	wait("the newer version", func() bool { s := state(); return s.Version == before && s.Update.Version == after && s.Update.Can })

	// A damaged download changes nothing.
	if _, err := call("InstallUpdate"); err != nil {
		t.Fatal(err)
	}
	wait("the damaged download is refused", func() bool {
		s := state()
		for _, l := range s.Log {
			if strings.Contains(l.Text, "does not match its checksum") {
				return !s.Update.Busy
			}
		}
		return false
	})
	if fileExists(exe + ".bak") {
		t.Fatal("a damaged download was put in place")
	}

	files[release+name] = raw
	if _, err := call("InstallUpdate"); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-ended:
		if err != nil {
			t.Errorf("the old program ended with %v", err)
		}
	case <-time.After(60 * time.Second):
		t.Fatalf("the old program goes on: %+v", state())
	}
	wait("the new version, in the same browser", func() bool { s := state(); return s.Version == after && s.Update.Version == "" })
	if !fileExists(exe+".bak") || startsAs(context.Background(), exe, after) != nil {
		t.Error("the files are not as they should be")
	}

	// Started again from the page: another process, the same page.
	pid := func() int {
		var in instance
		raw, err := os.ReadFile(filepath.Join(home, "data", "instance.json"))
		if err != nil || json.Unmarshal(raw, &in) != nil {
			return 0
		}
		return in.PID
	}
	old := pid()
	for range 2 { // a double click starts one, not two
		if _, err := call("Restart"); err != nil {
			t.Fatal(err)
		}
	}
	wait("started again", func() bool { p := pid(); return p != 0 && p != old && state().Version == after })
	if _, err := call("Quit"); err != nil {
		t.Fatal(err)
	}
	wait("the end", func() bool { return !fileExists(filepath.Join(home, "data", "instance.json")) })
	time.Sleep(time.Second) // Windows: the file is free a moment later
}

func TestSwapProgram(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "p")
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) string {
		raw, _ := os.ReadFile(path) // ignore: a missing file is "", which no check expects
		return string(raw)
	}
	write(exe, "one")
	for _, next := range []string{"two", "three"} { // the second time a backup is there
		before := read(exe)
		write(exe+".new", next)
		if err := swapProgram(exe, exe+".new"); err != nil || read(exe) != next || read(exe+".bak") != before {
			t.Fatalf("%s: %v, %q, backup %q", next, err, read(exe), read(exe+".bak"))
		}
	}
	if err := swapProgram(exe, exe+".missing"); err == nil || read(exe) != "three" {
		t.Errorf("a new file that is not there: %v, %q", err, read(exe))
	}
	write(exe+".bak", "two")
	if err := swapBack(exe); err != nil || read(exe) != "two" {
		t.Errorf("back: %v, %q", err, read(exe))
	}
	write(exe+".old-x", "")
	dropOldPrograms(exe)
	if fileExists(exe+".old-x") || !fileExists(exe) {
		t.Error("the leftover stayed, or the program went")
	}
}

// On a server the setup does it: the program asks and reads the outcome.
// On a server the program only ends, systemd starts it again.
func TestRestartOnAServer(t *testing.T) {
	a := pageApp(t)
	a.service, a.exe = true, filepath.Join(t.TempDir(), "not there")
	a.update.Busy = true
	if err := a.Restart(); err == nil || a.restarting() {
		t.Fatal("started again in the middle of an update")
	}
	a.update.Busy = false
	page := remotePage{a} // also from afar
	if _, err := callMethod(page, true, "Restart", []byte("[]")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-a.ended:
	case <-time.After(5 * time.Second):
		t.Fatal("it goes on")
	}
	if !a.restarting() {
		t.Error("the pages are told that it ended for good")
	}

	b := pageApp(t)
	b.exe = a.exe
	if err := b.Restart(); err == nil || b.restarting() {
		t.Error("a program that cannot start again has to go on and say so")
	}
}

func TestUpdateOnAServer(t *testing.T) {
	old := updateHelperDir
	defer func() { updateHelperDir = old }()
	updateHelperDir = t.TempDir()
	a := pageApp(t)
	a.service = true
	if a.canUpdate() {
		t.Error("no setup, but it can")
	}
	if err := os.Mkdir(filepath.Join(updateHelperDir, "requests"), 0o700); err != nil {
		t.Fatal(err)
	}
	if !a.canUpdate() {
		t.Error("the setup is not seen")
	}
	result := func(s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(updateHelperDir, "result"), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		text string
		done bool
		want string
	}{{"99 failed old one\n", false, ""}, {"100 ok \n", true, ""}, {"101 failed No way.\n", true, "No way."}, {"nonsense", false, ""}} {
		result(c.text)
		done, err := helperResult(100)
		if done != c.done || c.want == "" && err != nil || c.want != "" && (err == nil || err.Error() != c.want) {
			t.Errorf("%q: %v %v", c.text, done, err)
		}
	}
	result("99999999999 failed No way.\n")
	var u *UserError
	if err := a.askHelper(context.Background()); !errors.As(err, &u) || !strings.Contains(errorText(err), "No way.") {
		t.Errorf("%v", err)
	}
	if !fileExists(filepath.Join(updateHelperDir, "requests", "update")) {
		t.Error("nothing was asked")
	}
}

// By itself only when nobody is busy, and a version that failed not again.
func TestUpdateByItself(t *testing.T) {
	old := updateHelperDir
	defer func() { updateHelperDir = old }()
	updateHelperDir = t.TempDir()
	if err := os.Mkdir(filepath.Join(updateHelperDir, "requests"), 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := pageApp(t)
	a.service, a.ctx = true, ctx
	asked := func() bool {
		time.Sleep(100 * time.Millisecond)
		p := filepath.Join(updateHelperDir, "requests", "update")
		there := fileExists(p)
		os.Remove(p) // ignore: mostly not there
		return there
	}
	a.updateByItself()
	if asked() {
		t.Error("asked without a newer version")
	}
	a.update.Version = "9.9.9"
	a.updateByItself()
	if !asked() {
		t.Error("not asked")
	}
	a.updateBusy(false, 0)
	a.updateByItself()
	if asked() {
		t.Error("the same version twice")
	}
}
