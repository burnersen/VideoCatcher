// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"os"
	"strings"
	"testing"
)

// The page puts the download that began first at the top. A pause must not
// change its place, a try from the beginning may.
func TestBeganStaysOverAPause(t *testing.T) {
	q, _ := newTestQueue(t, &fakeRunner{wait: true})
	j, err := q.Add("https://example.org/v", testOptions(t), "window", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "running", func() bool { return q.Running() == 1 })
	began := jobByID(q, j.ID).Began
	if began.IsZero() {
		t.Fatal("a running job does not say when it began")
	}
	if err := q.Pause(j.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "paused", func() bool { return jobByID(q, j.ID).Status == jobPaused })
	if err := q.Resume(j.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "running again", func() bool { return q.Running() == 1 })
	if got := jobByID(q, j.ID).Began; !got.Equal(began) {
		t.Fatalf("began %v, after the pause %v", began, got)
	}
	if err := q.Cancel(j.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "stopped", func() bool { return jobByID(q, j.ID).Status == jobCancelled })
	q.Hold()
	if err := q.Retry(j.ID); err != nil {
		t.Fatal(err)
	}
	if got := jobByID(q, j.ID).Began; !got.IsZero() {
		t.Fatalf("a job that starts anew kept %v", got)
	}
}

// "Clear history" empties the log everywhere: in memory, the file and the
// older files beside it. The program goes on writing into the same file.
func TestClearLog(t *testing.T) {
	a := pageApp(t)
	logger, closeLog, err := openLog(a.paths.LogFile, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = closeLog() }() // ignore: the test is over
	a.logger = logger
	logger.Info("downloaded something private")
	a.uiLog("ok", "Done: something private")
	old := a.paths.LogFile + ".1"
	if err := os.WriteFile(old, []byte("something private"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.ClearLog(); err != nil {
		t.Fatal(err)
	}
	if len(a.logBuf) != 0 {
		t.Fatalf("%d lines left in memory", len(a.logBuf))
	}
	if fileExists(old) {
		t.Fatal("the older log is still there")
	}
	logger.Info("the next line")
	b, err := os.ReadFile(a.paths.LogFile)
	if err != nil {
		t.Fatal(err)
	}
	if s := string(b); strings.Contains(s, "private") || !strings.Contains(s, "the next line") || strings.Contains(s, "\x00") {
		t.Fatalf("the log file holds %q", s)
	}
}
