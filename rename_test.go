// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2027 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func rnTestPlan(t *testing.T) (plan rnPlan, dir string) {
	t.Helper()
	dir = t.TempDir()
	at := func(name, id string) rnPlaces {
		return rnPlaces{Config: filepath.Join(dir, "config", name, name+".ini"), Data: filepath.Join(dir, "state", name),
			Log: filepath.Join(dir, "state", name, "logs", id+".log")}
	}
	plan = rnPlan{Old: at("OldName", "oldname"), Now: at("NewName", "newname"), Must: "data.json", Keep: "before-2.0.0"}
	rnWrite(t, plan.Old.Config, plan.Old.Config+".bak", plan.Old.Log, plan.Old.Log+".1",
		filepath.Join(plan.Old.Data, "data.json"), filepath.Join(plan.Old.Data, "cache", "big"))
	return plan, dir
}

func rnWrite(t *testing.T, files ...string) {
	t.Helper()
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(f), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// rnTree lists the files below dir, without the kept copies.
func rnTree(t *testing.T, dir string) string {
	t.Helper()
	var list []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && !strings.Contains(p, "before-2.0.0") {
			rel, _ := filepath.Rel(dir, p) // ignore: p is below dir
			list = append(list, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(list, "\n")
}

func TestMoveToNewName(t *testing.T) {
	plan, dir := rnTestPlan(t)
	if o, err := moveToNewName(plan); err != nil || !o.Moved || len(o.Notes) != 0 {
		t.Fatalf("%+v %v", o, err)
	}
	want := `config/NewName/NewName.ini
config/NewName/NewName.ini.bak
state/NewName/cache/big
state/NewName/data.json
state/NewName/logs/newname.log
state/NewName/logs/newname.log.1`
	if got := rnTree(t, dir); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	for _, f := range []string{"data.json", "OldName.ini"} {
		if !rnExists(filepath.Join(plan.Now.Data, plan.Keep, f)) {
			t.Errorf("%s is not kept as it was", f)
		}
	}
	if o, err := moveToNewName(plan); err != nil || o.Found {
		t.Fatalf("a second time: %+v %v", o, err)
	}
}

// Whatever step fails, everything is back where it was.
func TestMoveToNewNameTakenBack(t *testing.T) {
	works := rnRename
	t.Cleanup(func() { rnRename = works })
	for fail := 1; ; fail++ {
		plan, dir := rnTestPlan(t)
		rnWrite(t, plan.Now.Log) // of a start that came to nothing
		before, n := rnTree(t, dir), 0
		rnRename = func(from, to string) error {
			if n++; n == fail {
				return errors.New("in use")
			}
			return works(from, to)
		}
		o, err := moveToNewName(plan)
		if err == nil {
			if fail < 6 || !o.Moved {
				t.Fatalf("only %d steps: %+v", fail-1, o)
			}
			return
		}
		if o.Moved || rnTree(t, dir) != before {
			t.Fatalf("step %d: %+v %v\n%s", fail, o, err, rnTree(t, dir))
		}
	}
}

func TestMoveToNewNameLeavesTwoAlone(t *testing.T) {
	plan, dir := rnTestPlan(t)
	rnWrite(t, filepath.Join(plan.Now.Data, "data.json"))
	before := rnTree(t, dir)
	if o, err := moveToNewName(plan); err != nil || o.Moved || len(o.Notes) != 1 || rnTree(t, dir) != before {
		t.Fatalf("%+v %v", o, err)
	}
}

func TestRenamedProgram(t *testing.T) {
	for file, want := range map[string]string{"oldname.exe": "newname.exe", "OldName (1).exe": "newname (1).exe", "my vaults.exe": "", "old": ""} {
		if got := renamedProgram(file, "oldname", "newname"); got != want {
			t.Errorf("%s: %q, want %q", file, got, want)
		}
	}
}
