// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"fmt"
	"testing"
	"time"
)

// tallyTest is a tally with its clock and what it kept last.
func tallyTest() (t *Tally, now *time.Time, kept *[]byte) {
	at, raw := time.Unix(1_800_000_000, 0), []byte{}
	now, kept = &at, &raw
	return NewTally(func() time.Time { return *now }, nil, func(b []byte) { *kept = b }), now, kept
}

var (
	tallyStranger = LineOf("203.0.113.9")
	tallyMine     = LineOf("198.51.100.7")
)

func TestTallyManyWrongTries(t *testing.T) {
	ta, now, kept := tallyTest()
	for range tallyShow - 1 {
		ta.Wrong(tallyStranger, "")
	}
	if n, show := ta.Notice(TallyOwner, tallyMine); show {
		t.Fatalf("a notice too early: %+v", n)
	}
	ta.Wrong(LineOf("203.0.113.10"), "anna")
	n, show := ta.Notice(TallyOwner, tallyMine)
	if !show || n.Wrong != tallyShow || n.Places != 2 || n.Own || n.Coded != 0 || n.In != 0 {
		t.Fatalf("the owner: %v %+v", show, n)
	}
	if _, show := ta.Notice("anna", tallyMine); show {
		t.Error("anna sees what was tried for others")
	}
	// Asked from the connection it came from, and from the home network.
	ta2, _, _ := tallyTest()
	for range tallyShow {
		ta2.Wrong(tallyMine, TallyOwner)
		ta2.Wrong(LineOf("192.168.1.20"), TallyOwner)
		ta2.Wrong(LineOf("fe80::1"), TallyOwner)
		ta2.Wrong(LineOf("fd00:1:2:3::4"), TallyOwner)
	}
	if n, show := ta2.Notice(TallyOwner, tallyMine); !show || !n.Own {
		t.Errorf("one's own tries: %v %+v", show, n)
	}
	// It is still there after a restart, and gone once it was read.
	again := NewTally(ta.now, *kept, func([]byte) {})
	if n2, show := again.Notice(TallyOwner, tallyMine); !show || n2.Wrong != n.Wrong {
		t.Errorf("after a restart: %v %+v", show, n2)
	}
	ta.Close(TallyOwner, n.Until)
	for range 3 * tallyShow {
		ta.Wrong(tallyStranger, "")
	}
	if _, show := ta.Notice(TallyOwner, tallyMine); show {
		t.Error("again on the same day")
	}
	*now = now.Add(tallyQuiet)
	if n, show := ta.Notice(TallyOwner, tallyMine); !show || n.Wrong != 3*tallyShow {
		t.Errorf("the next day: %v %+v", show, n)
	}
	*now = now.Add(tallyForget + time.Second)
	if _, show := ta.Notice(TallyOwner, tallyMine); show {
		t.Error("still there after a month of quiet")
	}
}

func TestTallyRightPasswordWithoutCode(t *testing.T) {
	ta, now, _ := tallyTest()
	ta.NoCode(tallyStranger, "anna")
	if _, show := ta.Notice("anna", tallyMine); show {
		t.Error("somebody may still look for the code")
	}
	*now = now.Add(tallyRipe)
	for _, reader := range []string{"anna", TallyOwner} {
		n, show := ta.Notice(reader, tallyMine)
		if !show || n.Coded == 0 || fmt.Sprint(n.Who) != "[anna]" {
			t.Errorf("%s: %v %+v", reader, show, n)
		}
	}
	// Everybody closes only their own, and what came after it stays.
	n, _ := ta.Notice("anna", tallyMine)
	*now = now.Add(time.Minute)
	ta.WrongCode(tallyStranger, "anna")
	ta.Close("anna", n.Until)
	if _, show := ta.Notice("anna", tallyMine); !show {
		t.Error("a try after the notice was closed with it")
	}
	n, _ = ta.Notice("anna", tallyMine)
	ta.Close("anna", n.Until)
	if _, show := ta.Notice("anna", tallyMine); show {
		t.Error("closed, and still there")
	}
	if _, show := ta.Notice(TallyOwner, tallyMine); !show {
		t.Error("anna closed the one of the owner")
	}
}

// Who only mistyped sees nothing of it.
func TestTallyForgetsWhoIsIn(t *testing.T) {
	ta, now, _ := tallyTest()
	for range 4 {
		ta.Wrong(tallyStranger, TallyOwner)
	}
	ta.NoCode(tallyStranger, TallyOwner)
	ta.WrongCode(tallyStranger, TallyOwner)
	ta.Right(tallyStranger, TallyOwner, false)
	*now = now.Add(time.Hour)
	if n, show := ta.Notice(TallyOwner, tallyMine); show || n.Wrong != 0 {
		t.Errorf("their own slips: %v %+v", show, n)
	}
	// A try for another account is not theirs.
	ta.NoCode(tallyStranger, "anna")
	ta.Right(tallyStranger, "ben", false)
	*now = now.Add(time.Hour)
	if _, show := ta.Notice(TallyOwner, tallyMine); !show {
		t.Error("ben signed in, and the try for anna was forgotten")
	}
	// Known devices count for nothing.
	tb, now, _ := tallyTest()
	for range 100 {
		tb.WrongCode(SessionLine("x"), TallyOwner)
	}
	*now = now.Add(time.Hour)
	if _, show := tb.Notice(TallyOwner, tallyMine); show {
		t.Error("a known device")
	}
}

func TestTallyInAfterManyTries(t *testing.T) {
	ta, _, _ := tallyTest()
	for range tallySlips + 1 {
		ta.Wrong(tallyStranger, TallyOwner)
	}
	ta.Right(tallyStranger, TallyOwner, true) // a passkey says who it is
	if _, show := ta.Notice(TallyOwner, tallyMine); show {
		t.Error("a passkey")
	}
	ta.Right(tallyStranger, TallyOwner, false)
	n, show := ta.Notice(TallyOwner, tallyMine)
	if !show || n.In == 0 {
		t.Fatalf("somebody came in after %d wrong tries: %v %+v", tallySlips+1, show, n)
	}
	if _, show := ta.Notice(TallyOwner, tallyStranger); show {
		t.Error("from there it was oneself")
	}
	ta.Close(TallyOwner, n.Until)
	if _, show := ta.Notice(TallyOwner, tallyMine); show {
		t.Error("closed, and still there")
	}
}

// Strangers can neither fill the memory nor hide who had the password.
func TestTallyIsBounded(t *testing.T) {
	ta, now, _ := tallyTest()
	for i := range 5 * tallyLines {
		ta.Wrong(LineOf(fmt.Sprintf("203.0.%d.%d", i>>8, i&255)), "")
	}
	ta.NoCode(LineOf("192.0.2.1"), TallyOwner)
	*now = now.Add(tallyRipe)
	n, _ := ta.Notice(TallyOwner, tallyMine)
	if got := len(ta.books[TallyOwner].Tries); got > tallyLines+2 {
		t.Errorf("%d entries", got)
	}
	if n.Wrong != 5*tallyLines || n.Coded == 0 {
		t.Errorf("%+v", n)
	}
	for _, raw := range []string{"", "nonsense", `{"owner":null}`, `{"owner":{"tries":[null]}}`, `[]`} {
		NewTally(ta.now, []byte(raw), func([]byte) {}).Wrong(tallyStranger, TallyOwner)
	}
}
