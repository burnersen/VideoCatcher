// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testGate() (*Gate, *time.Time) {
	now := time.Unix(1_800_000_000, 0)
	g := NewGate(func() time.Time { return now })
	return g, &now
}

// The promise: after any number of wrong tries the right one is checked after
// at most gateMost, and then everything is forgotten.
func TestGateNeverShutsOut(t *testing.T) {
	g, now := testGate()
	line := LineOf("203.0.113.9")
	for i := range 100 {
		p, wait := g.Enter(line, "a")
		if i < gateFree && wait > 0 {
			t.Fatalf("try %d waits %s", i+1, wait)
		}
		if wait > gateMost {
			t.Fatalf("a wait of %s", wait)
		}
		if wait > 0 {
			*now = now.Add(wait)
			if p, wait = g.Enter(line, "a"); wait > 0 {
				t.Fatalf("waited, and again %s", wait)
			}
		}
		p.Wrong()
	}
	if _, wait := g.Enter(LineOf("198.51.100.1"), "a"); wait > 0 {
		t.Errorf("another connection waits %s", wait)
	}
	_, wait := g.Enter(line, "a")
	*now = now.Add(wait)
	p, wait := g.Enter(line, "a")
	if wait > 0 {
		t.Fatalf("the right one waits %s", wait)
	}
	p.Right()
	for range gateFree {
		if p, wait = g.Enter(line, "a"); wait > 0 {
			t.Fatal("not forgotten after the right one")
		}
		p.Wrong()
	}
}

// Many at the same moment get no further than one after the other.
func TestGateAtOnce(t *testing.T) {
	g, _ := testGate()
	var in atomic.Int32
	var all sync.WaitGroup
	for range 60 {
		all.Go(func() {
			if _, wait := g.Enter(LineOf("203.0.113.9"), "a"); wait == 0 {
				in.Add(1)
			}
		})
	}
	all.Wait()
	if in.Load() != gateFree+1 {
		t.Errorf("%d checked", in.Load())
	}
}

// A login of one's own does not clear the tries at the login of another, and
// what proves nothing changes nothing.
func TestGateCountsByName(t *testing.T) {
	g, now := testGate()
	line := LineOf("203.0.113.9")
	for range gateFree + 2 {
		p, wait := g.Enter(line, "victim")
		if wait > 0 {
			*now = now.Add(wait)
			p, _ = g.Enter(line, "victim")
		}
		p.Wrong()
		*now = now.Add(gateMost)
		mine, wait := g.Enter(line, "me")
		if wait > 0 {
			t.Fatal(wait)
		}
		mine.Right()
	}
	if p, _ := g.Enter(line, "victim"); p == nil {
		t.Fatal("waits although the time is over")
	}
	if _, wait := g.Enter(line, "victim"); wait == 0 {
		t.Error("one's own login cleared the tries at another")
	}
	for range 20 {
		p, wait := g.Enter(LineOf("198.51.100.1"), "a")
		if wait > 0 {
			t.Fatal("an undone try counts")
		}
		p.Undo()
	}
}

func TestLineOf(t *testing.T) {
	same := func(a, b string, want bool) {
		t.Helper()
		if got := LineOf(a) == LineOf(b); got != want {
			t.Errorf("%s and %s in one line: %v", a, b, got)
		}
	}
	same("203.0.113.9", "::ffff:203.0.113.9", true)
	same("203.0.113.9", "203.0.113.10", false)
	same("2001:db8:1:200::1", "2001:db8:1:2ff:5::9", true)
	same("2001:db8:1:200::1", "2001:db8:1:300::1", false)
	same("fe80::1%eth0", "fe80::1", true)
	same("fe80::1", "fe80::2", false)
	same("unknown", "unknown", true)
}

// The lines never grow without end, and somebody who waits cannot be pushed
// out of their line by a few thousand others.
func TestGateLanesAreBounded(t *testing.T) {
	g, _ := testGate()
	line := LineOf("203.0.113.9")
	for range gateFree + 1 {
		g.Enter(line, "a")
	}
	for i := range gateLanes {
		g.Enter(LineOf(fmt.Sprintf("10.%d.%d.%d", i>>16, i>>8&255, i&255)), "a")
	}
	if _, wait := g.Enter(line, "a"); wait == 0 {
		t.Error("the line was forgotten too early")
	}
	for i := range 3 * gateLanes {
		g.Enter(LineOf(fmt.Sprintf("11.%d.%d.%d", i>>16, i>>8&255, i&255)), "a")
	}
	if n := len(g.lanes) + len(g.older); n > 2*gateLanes {
		t.Errorf("%d lines", n)
	}
	for i := range 3 * gateNames {
		g.now = func() time.Time { return time.Unix(1_900_000_000+int64(i)*60, 0) }
		g.Enter(line, fmt.Sprint(i))
	}
	if n := len(g.lanes[line.key].wrong); n > gateNames+1 {
		t.Errorf("%d names", n)
	}
}

func testMac(key string) func(...string) string {
	return func(parts ...string) string { return fmt.Sprintf("%s-%s", key, strings.Join(parts, "|")) }
}

func TestKnownLine(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	c, err := NewKnown("anna", now, testMac("k"))
	if err != nil {
		t.Fatal(err)
	}
	other, _ := NewKnown("anna", now, testMac("k"))
	a, ok := KnownLine(c, "anna", now, testMac("k"))
	b, ok2 := KnownLine(other, "anna", now, testMac("k"))
	if !ok || !ok2 || a == b || !a.known {
		t.Fatalf("%v %v %v %v", a, ok, b, ok2)
	}
	for what, good := range map[string]bool{
		"another account": second2(KnownLine(c, "bert", now, testMac("k"))),
		"another key":     second2(KnownLine(c, "anna", now, testMac("x"))),
		"too old":         second2(KnownLine(c, "anna", now.Add(KnownTime), testMac("k"))),
		"made up":         second2(KnownLine("a.99999999999.b", "anna", now, testMac("k"))),
		"empty":           second2(KnownLine("", "anna", now, testMac("k"))),
	} {
		if good {
			t.Errorf("%s is known", what)
		}
	}
}

func second2[A any](_ A, ok bool) bool { return ok }

// An attack from everywhere: strangers are checked one a second, a known
// device beside them at once.
func TestGateCrowd(t *testing.T) {
	g, now := testGate()
	check := func(line GateLine) time.Duration {
		t.Helper()
		began := time.Now()
		p, _ := g.Enter(line, "a")
		if err := p.Check(context.Background(), func() {}); err != nil {
			t.Fatal(err)
		}
		p.Wrong()
		return time.Since(began)
	}
	for i := range gateCrowd + 1 {
		if took := check(LineOf(fmt.Sprintf("10.0.0.%d", i))); took > gatePace/2 {
			t.Fatalf("try %d took %s", i, took)
		}
	}
	check(LineOf("10.0.1.1"))
	if took := check(LineOf("10.0.1.2")); took < gatePace/2 {
		t.Errorf("the next stranger after %s", took)
	}
	if took := check(GateLine{key: "known:1", known: true}); took > gatePace/2 {
		t.Errorf("a known device after %s", took)
	}
	// Given up while waiting: it does not count.
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	p, _ := g.Enter(LineOf("10.0.1.3"), "a")
	if err := p.Check(gone, func() { t.Error("checked") }); !errors.Is(err, ErrBusy) {
		t.Errorf("%v", err)
	}
	*now = now.Add(2 * time.Hour)
	if g.crowded() {
		t.Error("the attack is not over after two hours")
	}
}

// Somebody has the password and guesses the code: that gets slow, but not for
// a spare code or a known device.
func TestGateCodes(t *testing.T) {
	g, now := testGate()
	try := func(i int, line GateLine, spare, right bool) (looked bool) {
		t.Helper()
		*now = now.Add(time.Second)
		p, wait := g.Enter(line, "a")
		if wait > 0 {
			t.Fatalf("try %d waits at the door", i)
		}
		return p.Code(spare, func() bool { looked = true; return right }) == 0 && looked
	}
	stranger := func(i int) GateLine { return LineOf(fmt.Sprintf("10.0.%d.%d", i>>8, i&255)) }
	n := 0
	for i := range 200 {
		if try(i, stranger(i), false, false) {
			n++
		}
	}
	if n <= codesFree || n > codesFree+8 {
		t.Errorf("%d of 200 codes looked at", n)
	}
	if !try(0, stranger(300), true, true) {
		t.Error("a spare code waits")
	}
	if !try(0, GateLine{key: "known:1", known: true}, false, true) {
		t.Error("a known device waits")
	}
	p, _ := g.Enter(stranger(301), "a")
	if p.Code(false, func() bool { return true }) == 0 {
		t.Error("looked at while it should wait")
	}
	p.Right() // signed in, for example with the spare code
	if !try(0, stranger(302), false, true) {
		t.Error("still slow after a right sign-in")
	}
}

func TestChallenges(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	c := NewChallenges(func() time.Time { return now })
	a, err := c.Give("in")
	if err != nil {
		t.Fatal(err)
	}
	for range 5000 { // nobody can push it out
		if _, err := c.Give("in"); err != nil {
			t.Fatal(err)
		}
	}
	if !c.Good(a, "in") || c.Good(a, "new") || c.Good(a[:len(a)-2]+"AA", "in") || c.Good("", "in") || NewChallenges(c.now).Good(a, "in") {
		t.Error("what counts as given out")
	}
	if !c.Use(a) || c.Use(a) || c.Good(a, "in") {
		t.Error("counts once")
	}
	b, _ := c.Give("in")
	now = now.Add(PasskeyTime)
	if c.Good(b, "in") {
		t.Error("too late")
	}
	now = now.Add(time.Second)
	if c.Use(b); len(c.used) != 1 {
		t.Errorf("%d kept", len(c.used))
	}
}
