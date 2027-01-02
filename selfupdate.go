// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// The update of the program itself (the user's wish; kit 08 S5 and S13): on
// a click on the page, or by itself when the user ticked that. Modelled on
// CryptCentral.
//
// On a computer the program loads the file of the release next to its own,
// checks it against the list of the release (SHA256SUMS.txt), starts it once
// with -version, and only then swaps: the running file becomes NAME.bak
// (Windows allows renaming a running program, not overwriting it). The new
// one starts with --after-update and waits until this one has ended.
//
// On a server the file belongs to root. There the program puts an empty file
// into the one folder it may write to, systemd sees it and runs the setup as
// root (linux/setup.sh, helper), which loads, checks and swaps by itself.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	afterUpdateFlag = "--after-update"
	maxProgramSize  = 400 << 20
	lookEvery       = 6 * time.Hour // for a newer version, while the program runs
	autoEvery       = 5 * time.Minute
)

// updateHelperDir is kept by the setup of a server. A variable only for tests.
var updateHelperDir = "/var/lib/" + appID

// UpdateState is what the page shows of a newer version.
type UpdateState struct {
	Version string `json:"version"` // "1.2.3", or "": this is the newest
	Can     bool   `json:"can"`     // it can be installed from the page
	Busy    bool   `json:"busy"`
	Percent int    `json:"percent"` // of the download

	tried string // automatic: this version was tried, not again and again
}

// ownFile is the file of this program, links followed; "" when it cannot be
// found. Asked at the start: after a swap Linux names the backup.
func ownFile(logger *slog.Logger) string {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		logger.Warn("own file not found: no update from the page", "err", err)
		return ""
	}
	return exe
}

// assetName is the file of a release for this kind of computer (build.sh).
func assetName(goos, goarch string) string {
	switch goos + "/" + goarch {
	case "windows/amd64":
		return appID + ".exe"
	case "windows/arm64":
		return appID + "-arm64.exe"
	case "linux/amd64":
		return appID + "-linux-x86_64"
	case "linux/arm64":
		return appID + "-linux-aarch64"
	}
	return ""
}

// canUpdate: the setup of the server does it, or this program may replace
// its own file.
func (a *App) canUpdate() bool {
	if a.service {
		st, err := os.Stat(filepath.Join(updateHelperDir, "requests"))
		return err == nil && st.IsDir()
	}
	if a.exe == "" || assetName(runtime.GOOS, runtime.GOARCH) == "" {
		return false
	}
	f, err := os.CreateTemp(filepath.Dir(a.exe), ".probe-*")
	if err != nil {
		return false
	}
	f.Close()           // ignore: made only to see that it can be made
	os.Remove(f.Name()) // ignore: an empty file at worst
	return true
}

// tellUpdate tells the pages what is new about the update.
func (a *App) tellUpdate() {
	can := a.canUpdate()
	a.mu.Lock()
	a.update.Can = can
	st := a.update
	a.mu.Unlock()
	a.emit("update", st)
}

func (a *App) updateBusy(busy bool, percent int) {
	a.mu.Lock()
	same := a.update.Busy == busy && a.update.Percent == percent
	a.update.Busy, a.update.Percent = busy, percent
	st := a.update
	a.mu.Unlock()
	if !same {
		a.emit("update", st)
	}
}

func (a *App) restarting() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.restart
}

// keepCurrent looks for a newer version while the program runs, and installs
// it when the user wants that and nobody is busy with the program.
func (a *App) keepCurrent(ctx context.Context) {
	<-a.ready
	dropOldPrograms(a.exe)
	looked := time.Now() // the start has just looked (prepareTools)
	t := time.NewTicker(autoEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		a.mu.Lock()
		look, auto := a.cfg.CheckUpdates || a.cfg.AutoUpdate, a.cfg.AutoUpdate
		a.mu.Unlock()
		if look && time.Since(looked) >= lookEvery {
			looked = time.Now()
			a.lookForNewVersion()
		}
		if auto {
			a.updateByItself()
		}
	}
}

// updateByItself installs a newer version now, unless something loads or a
// page is in front. Every version is tried once per start.
func (a *App) updateByItself() {
	a.mu.Lock()
	v := a.update.Version
	skip := v == "" || v == a.update.tried || a.update.Busy
	a.mu.Unlock()
	if skip || a.working() > 0 || a.pages.Seen() || !a.canUpdate() {
		return
	}
	a.mu.Lock()
	a.update.tried = v
	a.mu.Unlock()
	a.logger.Info("installing a newer version by itself", "version", v)
	if err := a.InstallUpdate(); err != nil {
		a.uiLog("error", strings.ReplaceAll(err.Error(), "\n", " "))
	}
}

// InstallUpdate installs the newer version. It answers when the work has
// begun; how it goes comes as events, and in the end the page finds the new
// version (bridge.js).
func (a *App) InstallUpdate() error {
	a.mu.Lock()
	v, busy := a.update.Version, a.update.Busy
	a.mu.Unlock()
	switch {
	case v == "":
		return a.uiError(userError(nil, "There is no newer version", "Nothing was changed."))
	case busy:
		return nil // it runs already
	case !a.canUpdate():
		return a.uiError(userError(nil, "This copy of the program cannot replace itself", "On a server: "+appID+" setup update. Else download the new version."))
	}
	// Nothing new starts from here on, and what runs is not cut off.
	if a.queue.Hold() || a.films.Left() > 0 {
		a.queue.Release()
		return a.uiError(userError(nil, "Downloads are running right now", "The program starts again for the update. Try it when they are done."))
	}
	a.updateBusy(true, 0)
	go func() {
		var err error
		if a.service {
			err = a.askHelper(a.ctx)
		} else {
			err = a.replaceSelf(a.ctx, v)
		}
		if err != nil {
			a.queue.Release()
			a.updateBusy(false, 0)
			a.logError(err)
			a.emit("updatefailed", errorText(err))
		}
	}()
	return nil
}

// replaceSelf loads, checks and swaps the program, starts the new one and
// ends this one.
func (a *App) replaceSelf(ctx context.Context, v string) error {
	fresh, err := fetchProgram(ctx, a.client, v, a.exe, func(done, total int64) {
		if total > 0 {
			a.updateBusy(true, int(done*100/total))
		}
	})
	if err != nil {
		return err
	}
	if err := swapProgram(a.exe, fresh); err != nil {
		os.Remove(fresh) // ignore: written over the next time
		return userError(err, "The new version could not be put in place", "The old one runs on.")
	}
	a.logger.Info("update installed", "from", version, "to", v)
	if err := a.startAgain(); err != nil {
		if back := swapBack(a.exe); back != nil {
			err = fmt.Errorf("%w; and putting the old one back failed too: %w", err, back)
		}
		return userError(err, "The new version does not start", "The old one is back in its place.")
	}
	a.quit()
	return nil
}

// startAgain starts this program's file beside this one, which still has to
// end: the new one waits for that (takeOver in single.go).
func (a *App) startAgain() error {
	cmd := exec.Command(a.exe, afterUpdateFlag)
	if err := cmd.Start(); err != nil {
		return err
	}
	cmd.Process.Release() // ignore: it lives on its own
	a.mu.Lock()
	a.restart = true
	a.mu.Unlock()
	return nil
}

// fetchProgram loads the program of a release to exe.new and checks it.
func fetchProgram(ctx context.Context, client *http.Client, v, exe string, show func(done, total int64)) (string, error) {
	base, name := appRepo+"/releases/download/v"+v+"/", assetName(runtime.GOOS, runtime.GOARCH)
	resp, err := httpGet(ctx, client, base+"SHA256SUMS.txt", "the checksums of "+displayName+" "+v)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close() // ignore: read-only body
	list, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", netError(err, "the checksums of "+displayName+" "+v)
	}
	sum, err := parseSums(list, name)
	if err != nil {
		return "", userError(err, "The release has no program for this computer", "Nothing was changed.")
	}
	fresh := exe + ".new"
	if runtime.GOOS == "windows" {
		fresh = exe + ".new.exe" // Windows starts only what ends like this
	}
	if err := downloadVerified(ctx, client, pinnedFile{Name: displayName + " " + v, URL: base + name, MaxSize: maxProgramSize, SHA256: sum}, fresh, show); err != nil {
		return "", err
	}
	if err := startsAs(ctx, fresh, v); err != nil {
		os.Remove(fresh) // ignore: written over the next time
		return "", userError(err, "The new version does not start on this computer", "Nothing was changed.")
	}
	return fresh, nil
}

// startsAs runs a program once with -version: it must start and name the
// version it claims to be.
func startsAs(ctx context.Context, path, v string) error {
	if err := os.Chmod(path, 0o755); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-version")
	prepareCmd(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("start %s: %w: %s", path, err, clip(strings.TrimSpace(string(out)), 300))
	}
	if got := strings.TrimSpace(string(out)); got != displayName+" "+v && got != oldName+" "+v {
		return fmt.Errorf("it says %q, expected version %s", clip(got, 100), v)
	}
	return nil
}

// swapProgram puts fresh in the place of exe and keeps exe as exe.bak. When
// the second step fails the old one goes back at once.
func swapProgram(exe, fresh string) error {
	bak := exe + ".bak"
	if err := os.Remove(bak); err != nil && !errors.Is(err, os.ErrNotExist) {
		// On Windows a helper of the browser may still run from it: out of the
		// way with it, the next start deletes it (dropOldPrograms).
		if err := os.Rename(bak, exe+".old-"+strconv.FormatInt(time.Now().UnixNano(), 36)); err != nil {
			return fmt.Errorf("remove the backup of before: %w", err)
		}
	}
	if err := os.Rename(exe, bak); err != nil {
		return fmt.Errorf("keep the program as a backup: %w", err)
	}
	if err := os.Rename(fresh, exe); err != nil {
		if back := os.Rename(bak, exe); back != nil {
			return fmt.Errorf("put the new file in place: %w; and putting the old one back failed too (it is %s now): %w", err, bak, back)
		}
		return fmt.Errorf("put the new file in place: %w", err)
	}
	return nil
}

func swapBack(exe string) error {
	if err := os.Remove(exe); err != nil {
		return err
	}
	return os.Rename(exe+".bak", exe)
}

func dropOldPrograms(exe string) {
	if exe == "" {
		return
	}
	entries, err := os.ReadDir(filepath.Dir(exe))
	if err != nil {
		return // nothing can be said about it
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), filepath.Base(exe)+".old-") {
			os.Remove(filepath.Join(filepath.Dir(exe), e.Name())) // ignore: still in use, then the next start does it
		}
	}
}

// askHelper asks the setup of the server, and waits: when it works, the
// service (this program) is started again; when not, the setup says why.
func (a *App) askHelper(ctx context.Context) error {
	const hint = "In a terminal of the server: " + appID + " setup update"
	asked := time.Now().Unix()
	if err := os.WriteFile(filepath.Join(updateHelperDir, "requests", "update"), nil, 0o600); err != nil {
		return userError(err, "The setup of this server could not be asked", hint)
	}
	a.logger.Info("asked the setup of the server for the update")
	end := time.NewTimer(10 * time.Minute)
	defer end.Stop()
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil // the service ends for the update
		case <-end.C:
			return userError(errors.New("no answer from the setup"), "The setup of this server does not answer", hint)
		case <-t.C:
		}
		if done, err := helperResult(asked); err != nil {
			return userError(err, "The update did not work", err.Error()+" "+hint)
		} else if done {
			return userError(nil, "This is the newest version already", "Nothing was changed.")
		}
	}
}

// helperResult reads the outcome: "TIME ok" or "TIME failed REASON".
func helperResult(asked int64) (done bool, err error) {
	raw, rerr := readLimited(filepath.Join(updateHelperDir, "result"), 4<<10)
	if rerr != nil {
		return false, nil // not there yet
	}
	f := strings.SplitN(strings.TrimSpace(string(raw)), " ", 3)
	at, perr := strconv.ParseInt(f[0], 10, 64)
	if perr != nil || at < asked || len(f) < 2 {
		return false, nil // the outcome of an update before
	}
	if f[1] == "ok" {
		return true, nil
	}
	reason := "Details: /var/log/" + appID + "-setup.log."
	if len(f) == 3 && f[2] != "" {
		reason = f[2]
	}
	return true, errors.New(reason)
}
