// Package repair of VideoCatcher, CryptBridge-v2 and ShrinkForge
// Copyright (C) 2026 burnersen (https://github.com/burnersen)
// SPDX-License-Identifier: GPL-3.0-only

package repair

import (
	"context"
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"testing"
)

// TestStops: the first row is measured on a real film whose maker dropped
// pictures (how much each differs from the one before).
func TestStops(t *testing.T) {
	repeat := func(n int, v ...float64) []float64 {
		var out []float64
		for range n {
			out = append(out, v...)
		}
		return out
	}
	real := []float64{0.6, 0, 0, 0, 0, 2.6, .5, .7, .5, .3, .5, .1, .1, 0, 0, 1.9, .4, .6, .5, .6, .4, .1, 0, .1, .1, 2.4, .4, 1, .7, .7, .7, .1, .1, 0, 0,
		2.9, .5, .7, .5, .5, .5, .1, .1, 0, 0, 2, .4, .8, .6, .6, .7, .1, .1, 0, 0, 2.5, .5, .9, .6, .7, .9, .1, .1, 0, 0, 2.1, .6, .7, .4, .3, .4, .1, .1, .1, .1,
		1.3, .4, .6, .3, .5, .7, 0, .1, 0, 0, 5.3, 2.8, 3.7, 2.8, 3, 4.5, .2, .1, .1, 0, 11.1, 2.4, 4.9, 3.9, 3.8, 5, .2, .1, 0, 0, 11, 4, 5.2, 4.1, 4.3, 4.5, .2, .1, 0, 0,
		14.3, 5.2, 7.2, 5.3, 5.9, 6.5, 2.7, .1, .1, 0, 18.6, 7.9, 10.8, 7.7, 4.3, 12.3, 4.4, 4.5, .1, 0, 22.1, 9.3, 11.7, 8.6}
	for name, c := range map[string]struct {
		change []float64
		want   bool
	}{
		"dropped pictures":        {real, true},
		"moves evenly":            {repeat(30, 3, 3.2, 2.9, 3.4, 3.1), false},
		"drawn, four pictures":    {repeat(36, 0, 0, 0, 4), false},
		"drawn, two pictures":     {repeat(72, 0, 4), false},
		"every fifth twice":       {repeat(30, 3, 3, 3, 3, 0.05), false},
		"a still picture":         {repeat(150, 0.05), false},
		"stops once in between":   {append(repeat(14, 3, 3, 3, 3, 3), repeat(40, 0.02)...), false},
		"cuts, dark, little text": {repeat(15, 0.1, 0.1, 0.1, 0.1, 0.1, 0.1, 0.1, 0.1, 9, 0.1), false},
		"too short to say":        {repeat(5, 3, 3, 3, 0, 0, 0), false},
	} {
		if got := stops(c.change, 25); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestRepeats(t *testing.T) {
	row := func(n, cycle, phase int) []float64 {
		v := make([]float64, n)
		for i := range v {
			v[i] = 3 + float64(i%7)/5
			if cycle > 0 && i%cycle == phase {
				v[i] = 0.04
			}
		}
		return v
	}
	for _, c := range []struct {
		change []float64
		cycle  int
		moves  bool
	}{
		{row(180, 5, 0), 5, true}, {row(180, 5, 3), 5, true}, {row(180, 6, 5), 6, true}, {row(150, 25, 11), 25, true},
		{row(180, 0, 0), 0, true}, {row(180, 2, 0), 0, true}, {row(180, 7, 0), 0, true}, {row(30, 5, 0), 0, false}, {make([]float64, 180), 0, false},
	} {
		if cycle, moves := repeats(c.change); cycle != c.cycle || moves != c.moves {
			t.Errorf("%v...: %d %v, want %d %v", c.change[:8], cycle, moves, c.cycle, c.moves)
		}
	}
}

func TestIndexLast(t *testing.T) {
	box := func(kind string, n int) string {
		return string(binary.BigEndian.AppendUint32(nil, uint32(n+8))) + kind + strings.Repeat("x", n)
	}
	large := string(binary.BigEndian.AppendUint32(nil, 1)) + "mdat" + string(binary.BigEndian.AppendUint64(nil, 116)) + strings.Repeat("x", 100)
	for film, want := range map[string]bool{
		box("ftyp", 20) + box("moov", 50) + box("mdat", 90): false,
		box("ftyp", 20) + box("mdat", 90) + box("moov", 50): true,
		box("ftyp", 20) + large + box("moov", 50):           true,
		box("ftyp", 20) + box("moof", 9) + box("mdat", 90):  false,
		box("ftyp", 20) + box("mdat", 90):                   false,
		"no film at all":                                    false,
		"":                                                  false,
	} {
		if got := indexLast(strings.NewReader(film), int64(len(film))); got != want {
			t.Errorf("%q: %v", film[:min(12, len(film))], got)
		}
	}
}

// TestLookUnreadable: a file FFmpeg cannot read is no error of the look, a
// look that was ended is.
func TestLookUnreadable(t *testing.T) {
	fails := func(context.Context, []string, func(bool, string)) error { return errors.New("moov atom not found") }
	r, err := Look(context.Background(), Tools{fails, fails}, Film{Src: "a.mp4", Name: "a.mp4"})
	if err != nil || !r.Unreadable {
		t.Errorf("%+v %v", r, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Look(ctx, Tools{fails, fails}, Film{Src: "a.mp4", Name: "a.mp4"}); !errors.Is(err, context.Canceled) {
		t.Errorf("ended: %v", err)
	}
}

func TestArgs(t *testing.T) {
	r := Report{Findings: []Finding{{Fault: Order, Sure: true}, {Fault: Tag, Sure: true}, {Fault: Sounds, Sure: true}, {Fault: Index, Sure: true, Slight: true},
		{Fault: Doubled, Sure: true, Convert: true}, {Fault: Missing, Hopeless: true}},
		about: about{video: videoTrack{nth: 1}, sounds: []soundTrack{{on: false}, {on: true}, {on: true}}}}
	if got := r.Proved(); !slices.Equal(got, []Fault{Order, Tag, Sounds}) {
		t.Errorf("proved: %v", got)
	}
	if got := r.Repairable(); !slices.Equal(got, []Fault{Order, Tag, Sounds, Index}) {
		t.Errorf("repairable: %v", got)
	}
	all := strings.Join(arguments(r, r.Repairable(), "in.mp4", "out.mp4", true), " ")
	for _, want := range []string{"-bsf:v:1 dts2pts", "-tag:v:1 hvc1", "-disposition:a:0 0 -disposition:a:1 default -disposition:a:2 0", "-movflags +faststart out.mp4"} {
		if !strings.Contains(all, want) {
			t.Errorf("%q is missing in %s", want, all)
		}
	}
	if one := strings.Join(arguments(r, []Fault{Sounds}, "in.mp4", "out.mp4", true), " "); strings.Contains(one, "dts2pts") || strings.Contains(one, "hvc1") {
		t.Errorf("too much: %s", one)
	}
}

func TestName(t *testing.T) {
	if got := Name("My film.x.mp4", "repaired"); got != "My film.x (repaired).mp4" {
		t.Error(got)
	}
}
