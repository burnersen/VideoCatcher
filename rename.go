// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2027 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// The program got a new name: the first start under it takes everything of
// the old one along (14-new-name.md of the kit). Built into CryptCentral
// 1.0.0, which was called CryptBridge-v2 before.
//
// Files and folders are renamed, never copied, so nothing is there twice or
// half. When one step fails, the steps before it are taken back, and the
// program goes on with the old places and tries again at its next start.

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// rnPlaces are the files and folders of the program under one name.
type rnPlaces struct {
	Config string // the settings file
	Log    string
	Data   string // the folder of everything else
}

// rnPlan is what the move has to know.
type rnPlan struct {
	Old, Now rnPlaces
	Must     string // the file in Data that is the data of the user; where it is, counts
	Keep     string // folder in Data for the small files as they were, "before-2.0.0"
}

const rnKeepMax = 32 << 20 // larger files can be made again

// rnOutcome is what moveToNewName did.
type rnOutcome struct {
	Found bool     // there was something under the old name
	Moved bool     // and it is under the new one now
	Notes []string // for the log
}

// moveToNewName runs before anything of the program is opened, and never
// while the version before still runs: ask for that first.
func moveToNewName(p rnPlan) (rnOutcome, error) {
	var o rnOutcome
	switch {
	case p.Old.Data == "", p.Old == p.Now:
		return o, nil
	case p.Old.Data == p.Now.Data: // one folder for all (a stick): the settings file carries the name
		if !rnExists(p.Old.Config) || rnExists(p.Now.Config) {
			return o, nil
		}
	case !rnExists(p.Old.Config) && !rnExists(p.Old.Data):
		return o, nil
	}
	o.Found = true
	hasOld := rnExists(filepath.Join(p.Old.Data, p.Must))
	if p.Old.Data != p.Now.Data && rnExists(filepath.Join(p.Now.Data, p.Must)) {
		o.Notes = append(o.Notes, "there is data under the old name and under the new one: both are left as they are")
		return o, nil
	}
	if err := rnKeepSmallFiles(p); err != nil {
		return o, fmt.Errorf("copy the small files first: %w", err)
	}

	var done []rnStep
	back := func(err error) error {
		for i := len(done) - 1; i >= 0; i-- {
			if e := rnRename(done[i].to, done[i].from); e != nil {
				err = errors.Join(err, fmt.Errorf("take a step back: %w", e))
			}
		}
		return err
	}
	for _, s := range rnSteps(p.Old, p.Now) {
		if !rnExists(s.from) {
			continue
		}
		if rnExists(s.to) {
			if !s.dir || !hasOld {
				continue // the new one counts
			}
			// A folder of the new name without the data, from a start that
			// came to nothing: out of the way, not away.
			aside := rnStep{from: s.to, to: s.to + ".aside-" + time.Now().Format("20060102-150405")}
			if err := rnRename(aside.from, aside.to); err != nil {
				return o, back(err)
			}
			done = append(done, aside)
			o.Notes = append(o.Notes, "an empty folder stood in the way, now: "+filepath.Base(aside.to))
		}
		if err := os.MkdirAll(filepath.Dir(s.to), 0o755); err != nil {
			return o, back(err)
		}
		if err := rnRename(s.from, s.to); err != nil {
			return o, back(err)
		}
		done = append(done, s)
	}
	o.Moved = true
	return o, nil
}

type rnStep struct {
	from, to string
	dir      bool
}

// rnSteps are the folders, then the files in them that carry the name.
func rnSteps(old, now rnPlaces) []rnStep {
	var list []rnStep
	add := func(s rnStep) {
		if s.from == s.to {
			return
		}
		for _, l := range list {
			if l.from == s.from {
				return // settings and data in one folder
			}
		}
		list = append(list, s)
	}
	in := func(newFile, oldFile string) string {
		return filepath.Join(filepath.Dir(newFile), filepath.Base(oldFile))
	}
	add(rnStep{from: old.Data, to: now.Data, dir: true})
	add(rnStep{from: filepath.Dir(old.Config), to: filepath.Dir(now.Config), dir: true})
	for _, end := range []string{"", ".bak"} {
		add(rnStep{from: in(now.Config, old.Config) + end, to: now.Config + end})
	}
	for _, end := range []string{"", ".1", ".2", ".3"} {
		add(rnStep{from: in(now.Log, old.Log) + end, to: now.Log + end})
	}
	return list
}

// rnKeepSmallFiles copies settings and small files of the data folder as they
// were: an older version may not read what the new one writes.
func rnKeepSmallFiles(p rnPlan) error {
	to := filepath.Join(p.Old.Data, p.Keep)
	if rnExists(filepath.Join(to, p.Must)) || !rnExists(p.Old.Data) {
		return nil // kept by a try before
	}
	if err := os.MkdirAll(to, 0o700); err != nil {
		return err
	}
	list, err := os.ReadDir(p.Old.Data)
	if err != nil {
		return err
	}
	files := []string{p.Old.Config}
	for _, e := range list {
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() && info.Size() <= rnKeepMax {
			files = append(files, filepath.Join(p.Old.Data, e.Name()))
		}
	}
	for _, f := range files {
		if err := rnCopy(f, filepath.Join(to, filepath.Base(f))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func rnCopy(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close() // read only
	out, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

// rnRename waits a little on Windows, where a virus scanner or the Explorer
// may hold a folder for a moment. A variable, so the test lets it fail.
var rnRename = func(from, to string) error {
	err := os.Rename(from, to)
	for i := 0; err != nil && runtime.GOOS == "windows" && i < 20; i++ {
		time.Sleep(250 * time.Millisecond)
		err = os.Rename(from, to)
	}
	return err
}

func rnExists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// renamedProgram is the name of today for a program file named after the old
// one, such as old.exe or "old (1).exe"; "" for any other, which stays. A
// running file can be renamed, on Windows too.
func renamedProgram(file, oldID, newID string) string {
	if len(file) < len(oldID) || !strings.EqualFold(file[:len(oldID)], oldID) {
		return ""
	}
	return newID + file[len(oldID):]
}
