// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// A finished film comes into the download folder once, whole and with its
// name. The folder can be a drive whose files go on into a cloud (a vault
// of CryptCentral, OneDrive ...): there every later change stops the
// upload that has just begun, starts it anew and can leave a half file
// behind. So the film is looked at, repaired and named in the folder for
// unfinished parts, and only then put into place.
//
// yt-dlp moves its files itself; a small postprocessor of our own
// (place/, handed over with --plugin-dirs) stops just before that, says
// VCREADY and waits for the answer. If anything here does not work, the
// answer is empty and yt-dlp goes on by itself.

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

//go:embed place/videocatcher_place
var placeFiles embed.FS

// installPlace writes the postprocessor below dir, the folder for
// --plugin-dirs.
func installPlace(dir string) error {
	return fs.WalkDir(placeFiles, "place", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		want, err := placeFiles.ReadFile(p)
		if err != nil {
			return err
		}
		to := filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(p, "place/")))
		if have, err := os.ReadFile(to); err == nil && string(have) == string(want) {
			return nil
		}
		return writeFileAtomic(to, want, 0o600)
	})
}

// readyFilm is what the postprocessor says about a finished film.
type readyFilm struct {
	N    int    `json:"n"`
	File string `json:"file"` // in the folder for unfinished parts
	Dir  string `json:"dir"`  // where it belongs
}

// place puts one finished film into the download folder and tells yt-dlp
// where it is. several: one of many videos of a run; those keep yt-dlp's
// names until the end, because a next try knows them by these.
func (q *queue) place(ctx context.Context, id, temp, line string, several bool) (string, error) {
	var f readyFilm
	if err := json.Unmarshal([]byte(line), &f); err != nil || f.N < 1 {
		return "", fmt.Errorf("unreadable: %q", line) // yt-dlp waits, but nobody else writes this line
	}
	to, err := q.placeFilm(ctx, id, temp, f, several)
	if err != nil {
		to = "" // yt-dlp moves it
	}
	answer, merr := json.Marshal(map[string]string{"file": to})
	if merr != nil {
		return to, errors.Join(err, merr)
	}
	return to, errors.Join(err, writeFileAtomic(filepath.Join(temp, fmt.Sprintf("placed-%d.json", f.N)), answer, 0o600))
}

func (q *queue) placeFilm(ctx context.Context, id, temp string, f readyFilm, several bool) (string, error) {
	q.mu.Lock()
	j := q.findLocked(id)
	if j == nil {
		q.mu.Unlock()
		return "", nil
	}
	tidy, outDir := j.Options.CleanNames && !several, j.Options.OutputDir
	q.mu.Unlock()
	if !below(temp, f.File) || !below(outDir, f.Dir) {
		return "", fmt.Errorf("not a file of this download: %s", f.File)
	}
	if notMedia(f.File) {
		return "", nil // a page instead of a video: dropPages
	}
	q.mendFilm(ctx, id, f.File, temp)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}

	_, base, ext := splitName(filepath.Base(f.File))
	if tidy {
		if n := tidyName(base); n != "" {
			base = n
		}
	}
	if err := os.MkdirAll(f.Dir, 0o755); err != nil {
		return "", err
	}
	q.mu.Lock()
	old := ""
	to := j.overwrites(f.Dir, ext)
	if to != "" && !several {
		old = j.There
	} else {
		to = q.freeForLocked(j, f.Dir, base, ext, tidy)
	}
	if to != "" {
		j.writes = to // nobody else takes it meanwhile
	}
	c := copyJob(j)
	q.mu.Unlock()
	if to == "" {
		return "", nil // the name is taken; takeFromTemp finds another
	}
	q.setStage(id, postStepLabel("MoveFiles"))
	if old != "" {
		return to, placeOver(ctx, f.File, to, old)
	}
	if err := placeFile(ctx, f.File, to); err != nil {
		return to, err
	}
	if !several {
		q.dropOther(c)
	}
	return to, nil
}

// freeForLocked is the path for a film nobody has yet, or "". A tidy name
// gets a number as in tidyFile. q.mu is held.
func (q *queue) freeForLocked(me *Job, dir, base, ext string, numbered bool) string {
	for i := 1; i <= maxNameTries; i++ {
		to := filepath.Join(dir, base+ext)
		if i > 1 {
			to = filepath.Join(dir, fmt.Sprintf("%s.%d%s", base, i, ext))
		}
		_, err := os.Lstat(to)
		free := errors.Is(err, fs.ErrNotExist)
		for _, j := range q.jobs {
			free = free && (j == me || !strings.EqualFold(j.writes, to))
		}
		if free {
			return to
		}
		if !numbered {
			return ""
		}
	}
	return ""
}

// below says whether p is in dir or below it.
func below(dir, p string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && filepath.IsLocal(rel)
}
