// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// A film the user has already in another version (the user's wish of
// 31.12.2026: room in a cloud is limited): "Film.720p.h264.mp4" when
// "Film.1080p" is about to load. The job then stops and asks as with a file
// of the same name (there.go). The names decide, by the rules of ShrinkForge
// (package namen, by version, as in CryptCentral; never copied here), and
// the length tells the same film from two that only share a name ("Folge 1"
// of two seasons).
//
// Looked through are the folder of the download and all below it. yt-dlp
// goes on loading meanwhile, so the look costs no time, and it ends after
// versionTime: the folder can be a drive in a cloud.

import (
	"context"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/burnersen/ShrinkForge/shrinkforge/namen"
)

const (
	versionTime = 8 * time.Second
	versionMax  = 6 // films of one title that are measured
)

// titleFacts are given to every name, so its end is known and can be cut
// off: what is left is the title.
var titleFacts = namen.Inhalt{Codec: "h264", Breite: 1920, Hoehe: 1080, HDRBekannt: true}

const titleEnd = ".1080p.h264"

// videoIDEnd is the ID of the site behind a title, as the usual pattern
// "%(title)s [%(id)s]" writes it, and idWord the same after tidying: the last
// word, with a digit in it.
var (
	videoIDEnd = regexp.MustCompile(`\s\[[^\[\]\s]{4,}\]$`)
	idWord     = regexp.MustCompile(`\.[\pL\pN]*\d[\pL\pN]*$`)
)

// filmTitle is the title in the name of a video (without its ending), to
// compare: resolution, codec, HDR and the like do not count.
func filmTitle(base string) string { return plainName(titleOf(base)) }

func titleOf(base string) string {
	full := strings.TrimSuffix(namen.Videoname(base+".mp4", titleFacts), ".mp4")
	title, ok := strings.CutSuffix("."+namen.OhnePruefzeichen(full), titleEnd)
	if !ok {
		return ""
	}
	return title
}

// withoutID is the title when the name ends with what looks like the ID of
// a site; "" when it does not.
func withoutID(base string) string {
	if bare := videoIDEnd.ReplaceAllString(base, ""); bare != base {
		return filmTitle(bare)
	}
	title := titleOf(base)
	if at := idWord.FindStringIndex(title); at != nil && at[1]-at[0] > 5 {
		return plainName(title[:at[0]])
	}
	return ""
}

// filmFacts is what is known of a film; 0: not known.
type filmFacts struct {
	Seconds float64
	Lines   int
}

// sameLength: two seconds or half a percent come from cutting and other
// frame rates, as in "Find duplicates" of CryptCentral.
func sameLength(a, b float64) bool { return math.Abs(a-b) <= max(2, max(a, b)*0.005) }

// otherVersion finds a film with the title of file, whose name may end with
// the ID of the site, in its folder or below root. It counts when both are
// known to be equally long, never when they are known not to be; when one is
// not known, only the same title in the same folder counts.
func otherVersion(ctx context.Context, root, file, videoID string, seconds float64, measure func(context.Context, string) filmFacts) (string, filmFacts) {
	home, base, _ := splitName(file)
	home = filepath.Clean(home)
	want := filmTitle(strings.TrimSuffix(base, " ["+videoID+"]"))
	if want == "" {
		return "", filmFacts{}
	}
	ctx, cancel := context.WithTimeout(ctx, versionTime)
	defer cancel()
	near, far := []string{}, []string{} // near: the same title in the same folder
	look := func(dir string, e fs.DirEntry) {
		_, name, ext := splitName(e.Name())
		if ext = strings.ToLower(ext); !mediaExts[ext] || soundExts[ext] || !e.Type().IsRegular() {
			return
		}
		p := filepath.Join(dir, e.Name())
		switch same := filmTitle(name) == want; {
		case same && dir == home:
			near = append(near, p)
		case same || withoutID(name) == want:
			far = append(far, p)
		}
	}
	entries, _ := os.ReadDir(home) // ignore the error: no folder yet, nothing is there
	for _, e := range entries {
		look(home, e)
	}
	if seconds > 0 {
		// ignore the error: what could be read by then counts
		_ = filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
			switch {
			case ctx.Err() != nil || len(far) >= versionMax:
				return fs.SkipAll
			case err != nil: // a folder nobody may read
				return nil
			case e.IsDir():
				if p != root && strings.HasPrefix(e.Name(), ".") {
					return fs.SkipDir // a trash, or what a program keeps for itself
				}
				return nil
			}
			if d := filepath.Dir(p); d != home {
				look(d, e)
			}
			return nil
		})
	}
	for i, p := range append(near, far...) {
		if i >= versionMax || ctx.Err() != nil {
			break
		}
		f := measure(ctx, p)
		known := seconds > 0 && f.Seconds > 0
		if known && sameLength(seconds, f.Seconds) || !known && i < len(near) {
			return p, f
		}
	}
	return "", filmFacts{}
}

// foundOther is asked before a video when the folder has none of its name.
// It says true when the user has to be asked first.
func (q *queue) foundOther(ctx context.Context, id, file, videoID string, several bool, film filmFacts) bool {
	q.mu.Lock()
	j := q.findLocked(id)
	if j == nil || !j.askable(several) || j.Options.Quality == "audio" {
		q.mu.Unlock()
		return false
	}
	root := j.Options.OutputDir
	q.mu.Unlock()
	at, have := otherVersion(ctx, root, file, videoID, film.Seconds, func(ctx context.Context, p string) filmFacts {
		if !q.have("ffmpeg") {
			return filmFacts{}
		}
		picture, seconds := measureFilm(ctx, q.r, q.ts, []string{"-i", p})
		return filmFacts{Seconds: seconds, Lines: min(picture.Width, picture.Height)}
	})
	if at == "" || ctx.Err() != nil {
		return false
	}
	info, err := os.Stat(at)
	if err != nil {
		return false
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if j = q.findLocked(id); j == nil || !j.askable(several) {
		return false
	}
	j.There, j.ThereSize, j.ThereLines = at, info.Size(), have.Lines
	j.Own, j.OwnLines = file, film.Lines
	return true
}

// dropOther deletes the version that the finished film replaces, when it
// still is the one the user was asked about.
func (q *queue) dropOther(j Job) {
	if j.Own == "" || j.Over != overReplace {
		return
	}
	info, err := os.Lstat(j.There)
	if err == nil && info.Mode().IsRegular() && info.Size() == j.ThereSize {
		err = os.Remove(j.There)
	}
	if err != nil {
		q.logger.Warn("the other version stays", "id", j.ID, "err", err)
	}
}
