// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2027 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// oldHome makes the folders of a user who has the version before, and gives
// the places of before and of today.
func oldHome(t *testing.T) (old, now appPaths) {
	t.Helper()
	home := t.TempDir()
	for _, v := range []string{"HOME", "USERPROFILE"} {
		t.Setenv(v, home)
	}
	t.Setenv("APPDATA", filepath.Join(home, "roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "local"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".share"))
	t.Setenv("XDG_RUNTIME_DIR", "")
	t.Setenv(homeEnv, "")
	t.Setenv(oldHomeEnv, "")
	setup := oldSetupSettings
	oldSetupSettings = filepath.Join(home, "no-setup")
	t.Cleanup(func() { oldSetupSettings = setup })
	old, err := pathsNamed(oldName, oldID)
	if err != nil {
		t.Fatal(err)
	}
	if now, err = defaultPaths(); err != nil {
		t.Fatal(err)
	}
	return old, now
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func text(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Error(err)
	}
	return string(raw)
}

func fillOld(t *testing.T, old appPaths) {
	t.Helper()
	put(t, old.ConfigFile, "# VideoCatcher-v2 settings\nparallelDownloads=3\n")
	put(t, old.LogFile, "log")
	put(t, filepath.Join(old.DataDir, "page.key"), "key")
	put(t, filepath.Join(old.DataDir, "queue.json"), "[]")
	put(t, filepath.Join(old.DataDir, "partial", "7", "film.part"), "half")
	put(t, filepath.Join(old.DataDir, "cookies", "l-1.m3u8"), "#EXTM3U\n"+fileURL(filepath.Join(old.DataDir, "cookies", "l-2.m3u8"))+"\nhttps://example.org/a.ts\n")
}

func TestTakeOverOldName(t *testing.T) {
	old, now := oldHome(t)
	if p, notes, again, err := takeOverOldName(now, nil, true); p != now || len(notes) > 0 || again != "" || err != nil {
		t.Fatalf("nothing there: %v %v %q %v", p, notes, again, err)
	}
	fillOld(t, old)
	if commandPaths(now) != old {
		t.Error("a command before the move must use the old places")
	}
	p, notes, _, err := takeOverOldName(now, nil, true)
	if err != nil || p != now {
		t.Fatalf("%v %v %v", p, notes, err)
	}
	if commandPaths(now) != now {
		t.Error("a command after the move must use the new places")
	}
	if text(t, filepath.Join(now.DataDir, "page.key")) != "key" || text(t, filepath.Join(now.DataDir, "partial", "7", "film.part")) != "half" ||
		!strings.Contains(text(t, now.ConfigFile), "parallelDownloads=3") || text(t, now.LogFile) != "log" {
		t.Error("not everything came along")
	}
	list := text(t, filepath.Join(now.DataDir, "cookies", "l-1.m3u8"))
	if !strings.Contains(list, fileURL(filepath.Join(now.DataDir, "cookies", "l-2.m3u8"))+"\n") || !strings.Contains(list, "https://example.org/a.ts") {
		t.Errorf("list of a player: %s", list)
	}
	if !fileExists(filepath.Join(now.DataDir, beforeMove, "page.key")) || fileExists(old.DataDir) || fileExists(filepath.Dir(old.ConfigFile)) {
		t.Error("the old folders are still there, or nothing was kept")
	}
	// The next start finds nothing to do.
	if p, notes, _, err := takeOverOldName(now, nil, true); p != now || len(notes) > 0 || err != nil {
		t.Errorf("second start: %v %v %v", p, notes, err)
	}
}

// Who never chose a folder goes on finding the videos in one place.
func TestVideosStayInTheirFolder(t *testing.T) {
	old, now := oldHome(t)
	dir := systemDownloads()
	if runtime.GOOS == "windows" {
		t.Skip("the folder for downloads of Windows is the real one")
	}
	fillOld(t, old)
	put(t, filepath.Join(dir, oldName, "film.mp4"), "film")
	if _, _, _, err := takeOverOldName(now, nil, true); err != nil {
		t.Fatal(err)
	}
	res, err := loadConfig(now.ConfigFile)
	if err != nil || res.Config.DownloadDir != filepath.Join(dir, oldName) || res.Config.Parallel != 3 {
		t.Errorf("%+v %v", res.Config, err)
	}
}

func TestMoveThatFailsGoesOnAsBefore(t *testing.T) {
	old, now := oldHome(t)
	fillOld(t, old)
	real := rnRename
	t.Cleanup(func() { rnRename = real })
	rnRename = func(from, to string) error {
		if from == filepath.Dir(old.ConfigFile) || to == now.ConfigFile {
			return errors.New("busy")
		}
		return real(from, to)
	}
	p, notes, again, err := takeOverOldName(now, nil, true)
	if err != nil || p != old || again != "" || len(notes) == 0 {
		t.Fatalf("%v %v %q %v", p, notes, again, err)
	}
	if text(t, filepath.Join(old.DataDir, "page.key")) != "key" || fileExists(now.DataDir) {
		t.Error("the data must be where it was")
	}
	rnRename = real
	if p, _, _, err := takeOverOldName(now, nil, true); err != nil || p != now {
		t.Errorf("the next start: %v %v", p, err)
	}
}

func TestMoveWaitsForTheVersionBefore(t *testing.T) {
	old, now := oldHome(t)
	fillOld(t, old)
	release, err := lockFile(filepath.Join(old.DataDir, "run.lock"))
	if err != nil {
		t.Fatal(err)
	}
	was := oldWait
	oldWait = 0
	t.Cleanup(func() { oldWait = was })
	// Beta 29 still runs: say so, touch nothing.
	if err := saveInstance(old.DataDir, instance{Port: 1, Key: "k"}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := takeOverOldName(now, nil, false); err == nil || !strings.Contains(err.Error(), "still runs") {
		t.Errorf("%v", err)
	}
	// This version runs in the old places: the second start goes to it.
	if err := saveInstance(old.DataDir, instance{Port: 1, Key: "k", Version: "1.0.0"}); err != nil {
		t.Fatal(err)
	}
	if p, _, _, err := takeOverOldName(now, nil, false); err != nil || p != old {
		t.Errorf("%v %v", p, err)
	}
	release()
	if p, _, _, err := takeOverOldName(now, nil, true); err != nil || p != now {
		t.Errorf("after its end: %v %v", p, err)
	}
}

// On a server the setup moves everything, as root.
func TestServerIsLeftToTheSetup(t *testing.T) {
	old, now := oldHome(t)
	fillOld(t, old)
	u, err := user.Current()
	if err != nil {
		t.Skip(err)
	}
	put(t, oldSetupSettings, "VC2_HOST='videos.example.org'\nVC2_USER='"+u.Username+"'\n")
	if p, notes, _, err := takeOverOldName(now, nil, true); err != nil || p != old || len(notes) != 1 {
		t.Errorf("%v %v %v", p, notes, err)
	}
}

func TestFirstVideoCatcherGoesAside(t *testing.T) {
	_, now := oldHome(t)
	if runtime.GOOS != "windows" {
		now = appPaths{ConfigFile: filepath.Join(t.TempDir(), "VideoCatcher", "VideoCatcher.ini"), DataDir: filepath.Join(t.TempDir(), "VideoCatcher")}
	}
	put(t, now.ConfigFile, "parallel=2\n")
	put(t, filepath.Join(now.DataDir, "queue.json"), "[]")
	done, err := asideFolders(now)
	if err != nil || len(done) != 2 || fileExists(now.DataDir) || fileExists(now.ConfigFile) {
		t.Fatalf("%v %v", done, err)
	}
	if text(t, filepath.Join(now.DataDir+firstAside, "queue.json")) != "[]" || text(t, filepath.Join(filepath.Dir(now.ConfigFile)+firstAside, "VideoCatcher.ini")) == "" {
		t.Error("something of the first VideoCatcher is missing")
	}
	// Our own folders never go aside.
	for _, mark := range []string{"page.key", "signin.json"} {
		os.RemoveAll(now.DataDir)
		put(t, filepath.Join(now.DataDir, mark), "x")
		if done, err := asideFolders(now); err != nil || len(done) != 0 {
			t.Errorf("%s: %v %v", mark, done, err)
		}
	}
}

// The backup of the version before goes, also when Windows held it during the
// move, but never the one of a program that still has the old name.
func TestOldBackupGoes(t *testing.T) {
	dir := t.TempDir()
	exe, before := filepath.Join(dir, exeName(appID)), filepath.Join(dir, exeName(oldID))
	put(t, exe, "new")
	put(t, exe+".bak", "its own")
	put(t, before+".bak", "old")
	put(t, before, "still in use")
	if got := oldBackup(exe); got != "" {
		t.Errorf("the backup of another program: %s", got)
	}
	if err := os.Remove(before); err != nil {
		t.Fatal(err)
	}
	dropOldBackup(exe, slog.New(slog.DiscardHandler))
	for end := time.Now().Add(10 * time.Second); fileExists(before + ".bak"); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("still there")
		}
	}
	if !fileExists(exe+".bak") || !fileExists(exe) {
		t.Error("too much is gone")
	}
}

func TestSpokenName(t *testing.T) {
	for file, want := range map[string]string{
		"videocatcher.exe": displayName, "VideoCatcher": displayName, "my tool.exe": displayName,
		"videocatcher-v2.exe": oldName, "VideoCatcher-v2 (1).exe": oldName, "videocatcher-v2.exe.new": oldName,
		"videocatcher-v2.exe.new.exe": oldName, "tool.exe.new": oldName,
	} {
		if got := spokenName(func() (string, error) { return filepath.Join(t.TempDir(), file), nil }); got != want {
			t.Errorf("%s: %s", file, got)
		}
	}
}

func TestOldCookies(t *testing.T) {
	var got string
	h := oldCookies(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("vc_session"); err == nil {
			got = c.Value
		}
	}))
	for header, want := range map[string]string{"vc2_session=a": "a", "vc2_session=a; vc_session=b": "b", "other=a": ""} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Cookie", header)
		got = ""
		h.ServeHTTP(httptest.NewRecorder(), r)
		if got != want {
			t.Errorf("%s: %q", header, got)
		}
	}
}

func TestOldLinksStillOpen(t *testing.T) {
	for _, l := range []string{"videocatcher", "videocatcher-v2", "VideoCatcher-V2"} {
		if !hasScheme(l + "://add?url=x") {
			t.Error(l)
		}
	}
	if hasScheme("videocatcher-v3://add") || hasScheme("videocatcher") {
		t.Error("too much")
	}
}
