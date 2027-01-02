// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// Repairs films that arrive with a fault of their own (package repair): the
// order of their pictures is lost, they run too fast, stutter because their
// times are blurred, show no picture on an iPhone and so on. Only a fault
// that is proved is put right, without encoding, and the download counts
// also when the repair does not work. Films that are on the disk already:
// repairs.go.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/burnersen/VideoCatcher/repair"
)

const mendTime = 2 * time.Hour // a large film on a slow disk

// mendNotes: what the details of a job say about a repaired fault.
var mendNotes = map[repair.Fault]string{
	repair.Order:  "The pictures of this film were in the wrong order (it would stutter everywhere)",
	repair.Speed:  "The picture of this film ran at the wrong speed, away from the sound",
	repair.Uneven: "The pictures of this film came at uneven times (it would stutter)",
	repair.Tag:    "This film would show no picture on an iPhone, iPad or Mac",
	repair.Sounds: "This film had several sound tracks switched on at once (silent on Apple devices)",
	repair.Length: "This film did not say how long it is (players could not jump in it)",
}

// filmTools are FFmpeg and ffprobe for the package repair.
func filmTools(r runner, ts toolSet) repair.Tools {
	run := func(exe string) repair.Runner {
		return func(ctx context.Context, args []string, line func(bool, string)) error {
			return r.Run(ctx, exe, args, line)
		}
	}
	return repair.Tools{FFmpeg: run(ts.FFmpeg), FFprobe: run(ts.FFprobe)}
}

// lookAtFilm reads a film on the disk. pictures: also decode a little of it
// (repair.Film.Pictures).
func lookAtFilm(ctx context.Context, t repair.Tools, file string, pictures bool) (repair.Report, error) {
	f, err := os.Open(file)
	if err != nil {
		return repair.Report{}, err
	}
	defer f.Close() // read only
	fi, err := f.Stat()
	if err != nil {
		return repair.Report{}, err
	}
	return repair.Look(ctx, t, repair.Film{Src: file, Name: filepath.Base(file), Data: f, Size: fi.Size(), Pictures: pictures})
}

// mendFiles looks at the films a job has downloaded and repairs those that
// need it. temp is the job's folder for unfinished parts, placed are those
// place.go has looked at.
func (q *queue) mendFiles(ctx context.Context, id, temp string, placed map[string]bool) {
	if !q.have("ffmpeg") {
		return
	}
	q.mu.Lock()
	var files []string
	if j := q.findLocked(id); j != nil {
		files = append(files, j.Files...)
	}
	q.mu.Unlock()
	for _, f := range files {
		if ctx.Err() != nil {
			return
		}
		if !placed[f] { // else it was looked at before it came into the folder
			q.mendFilm(ctx, id, f, temp)
		}
	}
}

// mendFilm looks at one film and repairs it if it needs it.
func (q *queue) mendFilm(ctx context.Context, id, f, temp string) {
	if !q.have("ffmpeg") || !repair.Known(f) {
		return
	}
	t := filmTools(q.r, q.ts)
	report, err := lookAtFilm(ctx, t, f, false)
	if err != nil {
		q.logger.Warn("film not looked at", "id", id, "err", err)
		return
	}
	faults := report.Proved()
	if len(faults) == 0 {
		return
	}
	q.setStage(id, "repairing the video")
	if err := mend(ctx, t, report, faults, f, temp); err != nil {
		if ctx.Err() != nil {
			return
		}
		// The film stays as the site gave it.
		q.logger.Error("film not repaired", "id", id, "faults", faults, "err", err)
		q.addDetail(id, fmt.Sprintf("Warning: %s, and it could not be repaired: %v", mendNotes[faults[0]], err))
		return
	}
	q.logger.Info("film repaired", "id", id, "faults", faults)
	for _, x := range faults {
		q.addDetail(id, mendNotes[x]+"; repaired without converting it")
	}
}

// mend repairs one film. The repaired copy takes its place only when it is
// whole; until then the film stays as it is.
func mend(ctx context.Context, t repair.Tools, report repair.Report, faults []repair.Fault, file, temp string) error {
	ctx, cancel := context.WithTimeout(ctx, mendTime)
	defer cancel()
	before, err := os.Stat(file)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(temp, 0o700); err != nil {
		return err
	}
	work := filepath.Join(temp, "mended"+strings.ToLower(filepath.Ext(file)))
	defer os.Remove(work) // ignore: it was moved, or goes with the folder of the job
	if err := repair.Repair(ctx, t, report, faults, file, work, nil); err != nil {
		return err
	}
	// First next to the film, then in its place in one step: there is no
	// moment without a whole film.
	beside := file + ".mended"
	os.Remove(beside) // ignore: left behind by a power cut, or not there
	if err := moveFile(work, beside); err != nil {
		return err
	}
	_ = os.Chtimes(beside, time.Time{}, before.ModTime()) // ignore: then the film has today's date
	if err := os.Rename(beside, file); err != nil {
		os.Remove(beside) // ignore: cleanup after the error that is returned
		return err
	}
	return nil
}

func (q *queue) addDetail(id, line string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if j := q.findLocked(id); j != nil {
		j.Details = append(j.Details, line)
	}
}
