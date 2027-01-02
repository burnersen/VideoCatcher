// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// A video whose name the download folder has already (the user's wish of
// 31.12.2026: no "Name (2)" that nobody asked for). As soon as yt-dlp says
// the name, before it loads, the job stops and waits for an answer: leave
// what is there, replace it once the new one is whole, or keep both. Its
// login stays with it meanwhile. Not asked: a live stream, which would go by
// unrecorded, a recording, which exists only once, and a playlist.

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// Answers to "there already" (Job.Over).
const (
	overKeep    = "keep"
	overReplace = "replace"
	overLeave   = "leave" // only from the page: the job goes
)

// plainName is a name without its signs, to compare: tidied or not, it is
// the same film.
func plainName(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

var soundExts = map[string]bool{".m4a": true, ".mp3": true, ".opus": true, ".ogg": true, ".aac": true, ".flac": true, ".wav": true, ".weba": true}

// sameNamed is the video in dir that is called base, whatever its ending is,
// or "". sound: the same for a sound file; the sound of a film that is there
// is no second film.
func sameNamed(dir, base string, sound bool) (string, int64) {
	want := plainName(base)
	entries, err := os.ReadDir(dir)
	if err != nil || want == "" {
		return "", 0 // no folder yet: nothing is there
	}
	for _, e := range entries {
		_, name, ext := splitName(e.Name())
		ext = strings.ToLower(ext)
		if !mediaExts[ext] || soundExts[ext] != sound || plainName(name) != want {
			continue
		}
		p := filepath.Join(dir, e.Name())
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
			return p, info.Size()
		}
	}
	return "", 0
}

// askable: not a live stream, not one of many, and not answered yet.
func (j *Job) askable(several bool) bool {
	return !several && !j.Live && j.Over == "" && j.Options.Playlist != "all"
}

// foundThere is asked before every video, with the file yt-dlp will write.
// It says true when the user has to be asked first.
func (q *queue) foundThere(id, file string, several bool) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	j := q.findLocked(id)
	if j == nil || !j.askable(several) {
		return false
	}
	dir, base, _ := splitName(file)
	at, size := sameNamed(dir, base, j.Options.Quality == "audio")
	if at == "" {
		return false
	}
	j.There, j.ThereSize, j.ThereLines, j.Own, j.OwnLines = at, size, 0, "", 0
	return true
}

// numberedLocked is the name for me beside a file called base in dir, as
// yt-dlp gets it; q.mu is held.
func (q *queue) numberedLocked(me *Job, dir, base string) string {
	below, err := filepath.Rel(me.Options.OutputDir, filepath.Clean(dir))
	if err != nil || !filepath.IsLocal(below) {
		below = "." // the template may name folders below the output folder; they stay
	}
	return filepath.Join(below, freeName(dir, base, q.namesInUseLocked(me)))
}

// AnswerThere is the user's answer.
func (q *queue) AnswerThere(id, answer string) error {
	if answer == overLeave {
		q.Remove(id)
		return nil
	}
	return q.setStatus(id, func(j *Job) bool {
		if j.Status != jobConfirm || j.There == "" || answer != overKeep && answer != overReplace {
			return false
		}
		// Until it is whole it has a name of its own in both cases, so
		// yt-dlp never touches the file that is there.
		at := j.There
		if j.Own != "" { // another version: the new film has a name of its own
			at = j.Own
		}
		dir, base, _ := splitName(at)
		j.Over, j.RunName = answer, q.numberedLocked(j, dir, base)
		j.Status, j.Stage = jobWaiting, "waiting"
		return true
	})
}

// overwrites is where a film that replaces another one goes: its name with
// the film's own ending. "" when it replaces none.
func (j *Job) overwrites(dir, ext string) string {
	if j.Over != overReplace || j.There == "" || j.Own != "" || filepath.Clean(filepath.Dir(j.There)) != filepath.Clean(dir) {
		return ""
	}
	_, base, _ := splitName(j.There)
	if j.Options.CleanNames { // or it would be renamed in the folder afterwards
		if n := tidyName(base); n != "" {
			base = n
		}
	}
	to := filepath.Join(filepath.Dir(j.There), base+ext)
	if !strings.EqualFold(to, j.There) {
		if _, err := os.Lstat(to); !errors.Is(err, fs.ErrNotExist) {
			return "" // a third file has that name: it is not the one to replace
		}
	}
	return to
}

// placeOver puts the film from into the place of old, as to (the same name,
// or one with another ending). old goes only when the new one is whole in
// the same folder; until then a failure leaves both, from included.
func placeOver(ctx context.Context, from, to, old string) error {
	if !strings.EqualFold(to, old) {
		if err := placeFile(ctx, from, to); err != nil {
			return err
		}
		return os.Remove(old)
	}
	whole := to + ".new"
	if err := os.Remove(whole); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err // left by a power cut
	}
	if err := copyWhole(ctx, from, whole); err != nil {
		return err
	}
	if err := os.Remove(old); err != nil && !errors.Is(err, fs.ErrNotExist) {
		os.Remove(whole) // ignore: the error before is the one that counts (a player has the old one open)
		return err
	}
	if err := os.Rename(whole, to); err != nil {
		return err // from is still there, yt-dlp moves it
	}
	os.Remove(from) // ignore: it goes with the folder of the job
	return nil
}
