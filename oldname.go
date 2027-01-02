// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2027 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// The first start after the program got its name of today (1.0.0): what it
// kept as VideoCatcher-v2 moves along (rename.go), with the start with the
// computer, the links and the helper of the browsers, the start menu of a
// Linux desktop and the name of the program file. On a server linux/setup.sh
// does all of it as root, and the program leaves it alone.
//
// On Windows the VideoCatcher up to 0.13 used the same folders. What it left
// there goes aside first (VideoCatcher-v1), nothing of it is deleted.

import (
	"bytes"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

const (
	beforeMove = "before-1.0.0" // in the data folder: the small files as they were
	firstAside = "-v1"          // behind the names of the first VideoCatcher's folders
)

// The answers of the server setup before 1.0.0. A variable only for tests.
var oldSetupSettings = "/etc/" + oldID + "/settings"

var oldWait = 5 * time.Second

// spokenName is what the program calls itself for -version. An update of
// before 1.0.0 starts the new file once, as NAME.new, and takes only the name
// it knows; the setup of a server looks at its old place in the same way.
// Updates since 1.0.0 take both.
func spokenName(self func() (string, error)) string {
	exe, err := self()
	if err != nil {
		return displayName
	}
	base := strings.ToLower(filepath.Base(exe))
	if strings.HasPrefix(base, oldID) || strings.HasSuffix(base, ".new") || strings.HasSuffix(base, ".new.exe") {
		return oldName
	}
	return displayName
}

// keptData: this data folder is in use by a VideoCatcher since 1.0.0-beta.1
// (the first one had no page and no sign-in).
func keptData(p appPaths) bool {
	return fileExists(filepath.Join(p.DataDir, "page.key")) || fileExists(filepath.Join(p.DataDir, "signin.json"))
}

// oldPlaces are the places of before, when there is something in them that
// has not moved yet.
func oldPlaces(now appPaths) (appPaths, bool) {
	old, err := pathsNamed(oldName, oldID)
	if err != nil {
		return now, false
	}
	if old.DataDir == now.DataDir { // one folder for all: only the names of files differ
		return old, fileExists(old.ConfigFile) && !fileExists(now.ConfigFile)
	}
	return old, !keptData(now) && (isDir(old.DataDir) || fileExists(old.ConfigFile))
}

// commandPaths are the places for a command or the helper of a browser, which
// move nothing: the old ones as long as the move has not been.
func commandPaths(now appPaths) appPaths {
	if old, ok := oldPlaces(now); ok {
		return old
	}
	return now
}

// takeOverOldName runs before anything of the program is opened. It returns
// the places to go on with: those of today, or the old ones when the move has
// to wait. notes go into the log once there is one. again is the program file
// under its new name, when it was renamed: the start goes on from there.
func takeOverOldName(now appPaths, args []string, service bool) (_ appPaths, notes []string, again string, err error) {
	old, found := oldPlaces(now)
	exe := ownFile(slog.New(slog.DiscardHandler))
	if found && oldServerOf(oldSetupSettings) {
		return old, []string{"the setup of this server has not been moved yet (sudo " + oldID + " setup update): the old folders are used"}, "", nil
	}
	if found {
		waits, err := waitForOld(old.DataDir, args)
		if err != nil {
			return now, nil, "", err
		}
		if waits {
			return old, nil, "", nil
		}
	}
	first, err := setFirstAside(now)
	if err != nil {
		return now, nil, "", userError(err, "The folders of the first VideoCatcher are in the way",
			"End that program (its icon next to the clock) and start "+displayName+" again. Nothing of it is deleted, its folders only get another name.")
	}
	if len(first) > 0 {
		notes = append(notes, "what the first VideoCatcher kept is now in "+first[0].to)
	}
	if !found {
		return now, append(notes, endFirst(first, exe)...), "", nil
	}
	ram := RamFolder(oldID, old.DataDir)
	o, err := moveToNewName(rnPlan{Old: placesOf(old), Now: placesOf(now), Must: "page.key", Keep: beforeMove})
	notes = append(notes, o.Notes...)
	if err != nil {
		// Nothing is lost: everything is where it was, and works there.
		for _, s := range first {
			if back := rnRename(s.to, s.from); back != nil {
				notes = append(notes, back.Error())
			}
		}
		return old, append(notes, "the folders of before 1.0.0 could not be moved, they are used as they are: "+err.Error()), "", nil
	}
	if !o.Moved {
		return now, notes, "", nil
	}
	notes = append(notes, "settings and data moved from "+oldName+" to "+displayName)
	if ram != "" {
		os.RemoveAll(ram) // ignore: in memory, gone with the session at the latest
	}
	notes = append(notes, tidyMoved(old, now)...)
	if exe == "" || service {
		return now, notes, "", nil
	}
	// The version before would not know where its data is now.
	if err := os.Remove(exe + ".bak"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		notes = append(notes, "the version before is removed in a moment: "+err.Error()) // dropOldBackup
	}
	if again = renameOwnFile(exe); again != "" {
		if err := moveShortcuts(exe, again); err != nil {
			notes = append(notes, "a shortcut still points to "+exe+": make a new one. "+err.Error())
		}
		exe = again
	}
	return now, append(append(notes, moveEntries(exe)...), endFirst(first, exe)...), again, nil
}

func placesOf(p appPaths) rnPlaces {
	return rnPlaces{Config: p.ConfigFile, Log: p.LogFile, Data: p.DataDir}
}

// waitForOld waits until the version before has ended, when this start is its
// update. waits: this version runs already, in the old places, because its
// move had to wait; the start goes on there and only opens its page.
func waitForOld(dataDir string, args []string) (waits bool, err error) {
	if !isDir(dataDir) {
		return false, nil
	}
	wait, updated := oldWait, slices.Contains(args, afterUpdateFlag)
	if updated {
		wait = 2 * time.Minute
	}
	for until := time.Now().Add(wait); ; time.Sleep(200 * time.Millisecond) {
		release, err := lockFile(filepath.Join(dataDir, "run.lock"))
		if err == nil {
			release()
			return false, nil
		}
		if !errors.Is(err, errLocked) {
			return false, nil //nolint:nilerr // the move says what is wrong with the folder
		}
		if in, err := loadInstance(dataDir); err == nil && in.Version != "" && !updated {
			return true, nil
		}
		if time.Now().After(until) {
			return false, userError(nil, "The version before still runs: "+oldName,
				"End it (the icon next to the clock, or Settings > Quit on its page), then start "+displayName+" again. It takes over settings, list and logins by itself.")
		}
	}
}

// oldServerOf: the setup of before 1.0.0 runs the program as this user.
func oldServerOf(settings string) bool {
	raw, err := readLimited(settings, 64<<10)
	if err != nil {
		return false
	}
	u, err := user.Current()
	if err != nil {
		return false
	}
	for line := range strings.Lines(string(raw)) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "VC2_USER="); ok {
			return strings.Trim(v, `'"`) == u.Username
		}
	}
	return false
}

// setFirstAside renames the folders of the first VideoCatcher, which had the
// name of today. It ran on Windows only.
func setFirstAside(now appPaths) (done []rnStep, err error) {
	if runtime.GOOS != "windows" || os.Getenv(homeEnv) != "" || os.Getenv(oldHomeEnv) != "" || filepath.Dir(now.ConfigFile) == filepath.Dir(now.DataDir) {
		return nil, nil
	}
	return asideFolders(now)
}

func asideFolders(now appPaths) (done []rnStep, err error) {
	if keptData(now) {
		return nil, nil
	}
	for _, dir := range []string{now.DataDir, filepath.Dir(now.ConfigFile)} {
		if !isDir(dir) {
			continue
		}
		to := dir + firstAside
		if rnExists(to) {
			to += "-" + time.Now().Format("20060102-150405")
		}
		if err := rnRename(dir, to); err != nil {
			for _, s := range done {
				err = errors.Join(err, rnRename(s.to, s.from))
			}
			return nil, err
		}
		done = append(done, rnStep{from: dir, to: to, dir: true})
	}
	return done, nil
}

// endFirst: the first VideoCatcher no longer starts with the computer, or it
// would write into the folders that are ours now. (The links and the helper
// of the browsers it had turned on lead here, app.go.)
func endFirst(first []rnStep, exe string) (notes []string) {
	if len(first) == 0 || exe == "" {
		return nil
	}
	if on, here := autostartState(exe); on && !here {
		if err := setAutostart(exe, false); err != nil {
			return []string{"the first VideoCatcher still starts with the computer: " + err.Error()}
		}
		notes = append(notes, "the first VideoCatcher no longer starts with the computer")
	}
	if schemeKnown(protocolScheme) {
		if err := registerScheme(protocolScheme, exe); err != nil {
			notes = append(notes, "links of the browser still open the first VideoCatcher: "+err.Error())
		}
	}
	return notes
}

// tidyMoved puts right what names a folder of before inside a file.
func tidyMoved(old, now appPaths) (notes []string) {
	if err := keepVideoFolder(now.ConfigFile); err != nil {
		notes = append(notes, "settings: "+err.Error())
	}
	// Lists a player built in memory name their parts by the whole path.
	from, to := []byte(fileURL(old.DataDir)+"/"), []byte(fileURL(now.DataDir)+"/")
	if bytes.Equal(from, to) {
		return notes
	}
	lists, err := filepath.Glob(filepath.Join(globQuote(now.DataDir), "cookies", "l-*.m3u8"))
	if err != nil {
		return append(notes, "lists of waiting downloads: "+err.Error())
	}
	for _, f := range lists {
		raw, err := os.ReadFile(f)
		if err == nil && bytes.Contains(raw, from) {
			err = writeFileAtomic(f, bytes.ReplaceAll(raw, from, to), 0o600)
		}
		if err != nil {
			notes = append(notes, "a list of a waiting download: "+err.Error())
		}
	}
	return notes
}

var globQuote = strings.NewReplacer("[", "[[]", "*", "[*]", "?", "[?]").Replace

// keepVideoFolder: who never chose a folder has the videos in one named
// after the program. They stay where they are, and the next ones go there too.
func keepVideoFolder(config string) error {
	dir := systemDownloads()
	if dir == "" || !fileExists(config) {
		return nil
	}
	dir = filepath.Join(dir, oldName)
	res, err := loadConfig(config)
	if err != nil || res.Config.DownloadDir != "" || !isDir(dir) {
		return err
	}
	res.Config.DownloadDir = dir
	return saveConfig(config, res.Config)
}

// renameOwnFile gives a program file that carries the old name the one of
// today and returns it, "" when it stays.
func renameOwnFile(exe string) string {
	name := renamedProgram(filepath.Base(exe), oldID, appID)
	if name == "" {
		return ""
	}
	to := filepath.Join(filepath.Dir(exe), name)
	if rnExists(to) || os.Rename(exe, to) != nil {
		return "" // it works under any name
	}
	return to
}

// oldBackup is what the update to this version left of the one before, when it
// is still there beside exe, "" otherwise.
func oldBackup(exe string) string {
	name := renamedProgram(filepath.Base(exe), appID, oldID)
	if name == "" {
		return ""
	}
	before := filepath.Join(filepath.Dir(exe), name)
	if rnExists(before) || !fileExists(before+".bak") {
		return "" // a program of the old name there needs its own backup
	}
	return before + ".bak"
}

// dropOldBackup removes it in the background. Right after the update Windows
// may still hold the file (its process is just ending, or a virus scanner
// looks at it), so it is tried for a while, and again at every start.
func dropOldBackup(exe string, logger *slog.Logger) {
	bak := oldBackup(exe)
	if bak == "" {
		return
	}
	go func() {
		var err error
		for range oldBackupTries {
			if err = os.Remove(bak); err == nil || errors.Is(err, fs.ErrNotExist) {
				return
			}
			time.Sleep(time.Second)
		}
		logger.Warn("the version before could not be removed, tried again at the next start", "err", err)
	}()
}

const oldBackupTries = 90

// moveEntries points what starts the program at the name of today. (The
// helper of the browsers follows by itself: refreshNativeHost.)
func moveEntries(exe string) (notes []string) {
	if on, _ := autostartNamed(oldName, oldID, exe); on {
		err := setAutostart(exe, true)
		if err == nil {
			err = setAutostartNamed(oldName, oldID, exe, false)
		}
		if err != nil {
			notes = append(notes, "the start with the computer could not be moved: "+err.Error())
		}
	}
	if schemeKnown(oldScheme) {
		// Bookmarklets made before go on, so the old kind of link stays.
		if err := errors.Join(registerScheme(protocolScheme, exe), registerScheme(oldScheme, exe)); err != nil {
			notes = append(notes, "links of the browser could not be moved: "+err.Error())
		}
	}
	if err := moveStartMenu(exe); err != nil {
		notes = append(notes, "the start menu entry could not be moved: "+err.Error())
	}
	return notes
}

// oldCookies gives a browser the cookies of today for those of before, so
// nobody has to sign in again. The old ones stay until they run out: they say
// the same and are checked in the same way.
func oldCookies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, c := range r.Cookies() {
			rest, ok := strings.CutPrefix(c.Name, "vc2_")
			if !ok {
				continue
			}
			name := "vc_" + rest
			if _, err := r.Cookie(name); err != nil {
				r.AddCookie(&http.Cookie{Name: name, Value: c.Value})
			}
		}
		next.ServeHTTP(w, r)
	})
}
