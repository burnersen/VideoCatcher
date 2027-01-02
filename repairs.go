// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// The window "Repair videos": videos that are on the disk already are
// looked at one after the other, and those the user ticked are repaired
// (package repair). A video is never changed: the repaired one is a new
// file beside it, and only when it is whole and checked.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/burnersen/VideoCatcher/repair"
)

// maxRepairs: the most videos one list holds.
const maxRepairs = 5000

// The states of a video in the list; the page has a text for each
// ("rp.st.*" in i18n.js).
const (
	repairWaiting    = "waiting"    // will be looked at
	repairSkipped    = "skipped"    // the user stopped before it was looked at
	repairLooking    = "looking"    // is looked at
	repairSound      = "sound"      // nothing found
	repairFaulty     = "faulty"     // Findings says what
	repairUnreadable = "unreadable" // FFmpeg cannot read it
	repairUnknown    = "unknown"    // the look failed (the disk, for example)
	repairQueued     = "queued"     // will be repaired
	repairRunning    = "repairing"
	repairDone       = "done"   // Result is the new file
	repairFailed     = "failed" // Error says why; the video is as it was
)

// RepairItem is one video of the list.
type RepairItem struct {
	ID       string           `json:"id"`
	Path     string           `json:"path"`
	Name     string           `json:"name"`
	Size     int64            `json:"size"`
	State    string           `json:"state"`
	Findings []repair.Finding `json:"findings"`
	Percent  int              `json:"percent"`
	Result   string           `json:"result"` // the name of the repaired file
	Error    string           `json:"error"`
	// Rev grows with every change: the page keeps the newest it heard, an
	// event can be there before the answer to the call that began the work.
	Rev int `json:"rev"`

	report repair.Report
	result string // its path
}

type repairs struct {
	t       repair.Tools
	logger  *slog.Logger
	changed func(RepairItem)

	mu      sync.Mutex
	items   []*RepairItem
	next    int
	rev     int
	word    string
	running bool
	stop    context.CancelFunc
	done    chan struct{} // closed when the worker has ended
}

func newRepairs(t repair.Tools, logger *slog.Logger, changed func(RepairItem)) *repairs {
	return &repairs{t: t, logger: logger, changed: changed, word: "repaired"}
}

// List is a copy for the page.
func (r *repairs) List() []RepairItem {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]RepairItem, len(r.items))
	for i, x := range r.items {
		out[i] = *x
	}
	return out
}

// Add puts videos into the list, folders with everything below them, and
// begins to look at them. What is in the list already is looked at anew.
func (r *repairs) Add(paths []string) error {
	var found []string
	for _, p := range paths {
		err := filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			switch {
			case err != nil && path == p:
				return err
			case err != nil:
				r.logger.Warn("folder not read", "err", err)
				return nil
			case d.IsDir() && path != p && strings.HasPrefix(d.Name(), "."):
				return filepath.SkipDir
			case d.Type().IsRegular() && repair.Known(d.Name()) && !strings.HasPrefix(d.Name(), "."):
				found = append(found, path)
			}
			return nil
		})
		if err != nil {
			return fileError(err, "read", p)
		}
	}
	if len(found) == 0 {
		return userError(errors.New("no videos"), "There are no videos in there", "Choose another folder, or the videos themselves.")
	}
	r.mu.Lock()
	for _, p := range found {
		var item *RepairItem
		for _, x := range r.items {
			if x.Path == p {
				item = x
			}
		}
		if item == nil {
			if len(r.items) >= maxRepairs {
				break
			}
			r.next++
			item = &RepairItem{ID: strconv.Itoa(r.next), Path: p, Name: filepath.Base(p)}
			r.items = append(r.items, item)
		} else if item.State == repairLooking || item.State == repairRunning || item.State == repairQueued {
			continue
		}
		r.touchLocked(item)
		item.State, item.Findings, item.Error, item.Result, item.result, item.Percent = repairWaiting, nil, "", "", "", 0
		if fi, err := os.Stat(p); err == nil {
			item.Size = fi.Size()
		}
	}
	r.beginLocked()
	r.mu.Unlock()
	return nil
}

var notInWord = regexp.MustCompile(`[^\p{L}\p{N} ]`)

// Start repairs these videos of the list.
func (r *repairs) Start(ids []string, word string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if w := notInWord.ReplaceAllString(word, ""); strings.TrimSpace(w) != "" && len(w) < 40 {
		r.word = strings.TrimSpace(w)
	}
	for _, id := range ids {
		for _, x := range r.items {
			if x.ID == id && (x.State == repairFaulty || x.State == repairFailed) && len(x.report.Repairable()) > 0 {
				r.touchLocked(x)
				x.State, x.Error, x.Percent = repairQueued, "", 0
			}
		}
	}
	r.beginLocked()
}

// Stop ends what runs and waits for it: nothing half done stays behind.
func (r *repairs) Stop() {
	r.mu.Lock()
	stop, done := r.stop, r.done
	r.mu.Unlock()
	if stop != nil {
		stop()
		<-done
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.running {
		return // begun anew meanwhile
	}
	for _, x := range r.items {
		switch x.State {
		case repairQueued:
			r.touchLocked(x)
			x.State = repairFaulty
		case repairWaiting:
			r.touchLocked(x)
			x.State = repairSkipped
		}
	}
}

// Left is how many videos are still to be repaired.
func (r *repairs) Left() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, x := range r.items {
		if x.State == repairQueued || x.State == repairRunning {
			n++
		}
	}
	return n
}

func (r *repairs) touchLocked(x *RepairItem) {
	r.rev++
	x.Rev = r.rev
}

// Clear empties the list. Call Stop first.
func (r *repairs) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.running {
		r.items = nil
	}
}

// File is the path of a video of the list, of the repaired one if there is
// one (08: paths only from a known list).
func (r *repairs) File(id string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, x := range r.items {
		if x.ID == id {
			if x.result != "" {
				return x.result, nil
			}
			return x.Path, nil
		}
	}
	return "", userError(errors.New("repair item "+id), "This file is not in the list", "")
}

func (r *repairs) beginLocked() {
	if r.running {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.running, r.stop, r.done = true, cancel, make(chan struct{})
	go r.work(ctx, cancel, r.done)
}

// work does one video after the other: repairs first, the user waits for
// them, then looks at the rest.
func (r *repairs) work(ctx context.Context, cancel context.CancelFunc, done chan struct{}) {
	defer close(done)
	defer cancel()
	for {
		r.mu.Lock()
		var x *RepairItem
		for _, want := range []string{repairQueued, repairWaiting} {
			for _, i := range r.items {
				if x == nil && i.State == want {
					x = i
				}
			}
		}
		if x == nil || ctx.Err() != nil {
			r.running, r.stop = false, nil
			r.mu.Unlock()
			return
		}
		was := x.State
		r.touchLocked(x)
		x.State = map[string]string{repairQueued: repairRunning, repairWaiting: repairLooking}[was]
		item := *x
		word := r.word
		r.mu.Unlock()
		r.changed(item)
		if was == repairQueued {
			r.repair(ctx, x, item, word)
		} else {
			r.look(ctx, x, item)
		}
	}
}

// set changes an item and tells the page.
func (r *repairs) set(x *RepairItem, change func(*RepairItem)) {
	r.mu.Lock()
	r.touchLocked(x)
	change(x)
	item := *x
	r.mu.Unlock()
	r.changed(item)
}

func (r *repairs) look(ctx context.Context, x *RepairItem, item RepairItem) {
	report, err := lookAtFilm(ctx, r.t, item.Path, true)
	r.set(x, func(x *RepairItem) {
		x.report, x.Findings = report, report.Findings
		switch {
		case ctx.Err() != nil:
			x.State = repairSkipped
		case err != nil:
			x.State, x.Error = repairUnknown, err.Error()
			r.logger.Warn("video not looked at", "err", err)
		case report.Unreadable:
			x.State = repairUnreadable
		case len(report.Findings) == 0:
			x.State = repairSound
		default:
			x.State = repairFaulty
		}
	})
}

func (r *repairs) repair(ctx context.Context, x *RepairItem, item RepairItem, word string) {
	result, err := repairBeside(ctx, r.t, item.report, item.Path, word, func(share float64) {
		if p := int(share * 100); p != item.Percent {
			item.Percent = p
			r.set(x, func(x *RepairItem) { x.Percent = p })
		}
	})
	r.set(x, func(x *RepairItem) {
		switch {
		case ctx.Err() != nil:
			x.State, x.Percent = repairFaulty, 0
		case err != nil:
			x.State, x.Error = repairFailed, err.Error()
			r.logger.Error("video not repaired", "faults", item.report.Repairable(), "err", err)
		default:
			x.State, x.Percent, x.result, x.Result = repairDone, 100, result, filepath.Base(result)
			r.logger.Info("video repaired", "faults", item.report.Repairable())
		}
	})
}

// repairBeside writes the repaired video beside the film and gives its path.
// While it is written it has a hidden name of its own.
func repairBeside(ctx context.Context, t repair.Tools, report repair.Report, file, word string, progress func(float64)) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, mendTime)
	defer cancel()
	before, err := os.Stat(file)
	if err != nil {
		return "", err
	}
	dir, ext := filepath.Dir(file), filepath.Ext(file)
	half, err := os.CreateTemp(dir, ".repair-*"+ext)
	if err != nil {
		return "", fileError(err, "write into", dir)
	}
	work := half.Name()
	if err := half.Close(); err != nil {
		return "", err
	}
	defer os.Remove(work) // ignore: it has its name by now, or must go
	if err := repair.Repair(ctx, t, report, report.Repairable(), file, work, progress); err != nil {
		return "", err
	}
	_ = os.Chmod(work, before.Mode().Perm())            // ignore: then it has the rights of a new file
	_ = os.Chtimes(work, time.Time{}, before.ModTime()) // ignore: then it has today's date
	name := strings.TrimSuffix(repair.Name(filepath.Base(file), word), ext)
	to := filepath.Join(dir, freeName(dir, name, nil)+ext)
	if err := os.Rename(work, to); err != nil {
		return "", fmt.Errorf("give the repaired video its name: %w", err)
	}
	return to, nil
}
