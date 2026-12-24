// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// Repairs films that arrive with a fault of their own: the order of their
// pictures is lost, so they stutter in every player (package order). Only a
// film that is proved to have the fault is touched, and the download counts
// also when the repair does not work.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/burnersen/VideoCatcher/order"
)

const (
	mendTime = 2 * time.Hour // a large film on a slow disk
	mendNote = "The pictures of this film were in the wrong order (it would stutter everywhere); repaired without converting it"
)

// mendFiles looks at the films a job has downloaded and repairs those that
// need it. temp is the job's folder for unfinished parts.
func (q *queue) mendFiles(ctx context.Context, id, temp string) {
	if !q.have("ffmpeg") {
		return
	}
	q.mu.Lock()
	var files []string
	if j := q.findLocked(id); j != nil {
		files = append(files, j.Files...)
	}
	q.mu.Unlock()
	run := func(ctx context.Context, args []string, line func(string)) error {
		return q.r.Run(ctx, q.ts.FFmpeg, args, func(stderr bool, l string) {
			if !stderr {
				line(l)
			}
		})
	}
	for _, f := range files {
		if ctx.Err() != nil {
			return
		}
		if !order.MayBe(filepath.Base(f)) || !order.Lost(ctx, run, f) {
			continue
		}
		q.setStage(id, "putting the pictures in the right order")
		if err := q.mend(ctx, run, f, temp); err != nil {
			// The film stays as the site gave it.
			q.logger.Error("pictures not put in order", "id", id, "err", err)
			q.addDetail(id, "Warning: the pictures of this film are in the wrong order, and it could not be repaired: "+err.Error())
			continue
		}
		q.logger.Info("pictures put in order", "id", id)
		q.addDetail(id, mendNote)
	}
}

// mend repairs one film. The repaired copy takes its place only when it is
// whole; until then the film stays as it is.
func (q *queue) mend(ctx context.Context, run order.Runner, file, temp string) error {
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
	if err := run(ctx, order.RepairArgs(file, work), func(string) {}); err != nil {
		return fmt.Errorf("ffmpeg: %w", err)
	}
	after, err := os.Stat(work)
	if err != nil {
		return err
	}
	// The same pictures and the same sound: about the same size.
	if after.Size() < before.Size()/10*9 {
		return fmt.Errorf("only %d of %d bytes", after.Size(), before.Size())
	}
	if order.Lost(ctx, run, work) {
		return errors.New("still in the wrong order")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// First next to the film, then in its place in one step: there is no
	// moment without a whole film.
	beside := file + ".mended"
	os.Remove(beside) // ignore: left behind by a power cut, or not there
	if err := moveFile(work, beside); err != nil {
		return err
	}
	if err := os.Chtimes(beside, time.Time{}, before.ModTime()); err != nil {
		q.logger.Warn("repaired film has today's date", "err", err)
	}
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
