// Package repair of VideoCatcher, CryptBridge-v2 and ShrinkForge
// Copyright (C) 2026 burnersen (https://github.com/burnersen)
// SPDX-License-Identifier: GPL-3.0-only

// Package repair finds faults of a film that can be put right without
// encoding it anew, and writes a copy without them. Picture, sound and
// subtitles are copied as they are; only what the container says about them
// (times, marks, index) changes.
//
// The rules follow one principle: a fault counts only when it is proved, so
// a sound film is never touched. What is only likely is said, but marked as
// not sure (Finding.Sure), and the user decides. The film itself is only
// read; what happens to the original is up to the program.
//
// Three programs carry this folder, each a whole copy of its own, so that
// none needs another one to be built or to exist: VideoCatcher (repair),
// CryptBridge-v2 (internal/repair) and ShrinkForge (shrinkforge/repair), all
// on https://github.com/burnersen. Whoever changes something here, in
// whichever of them:
//
//	bash compare.sh          first: is another copy newer?
//	bash compare.sh --take   then take that one over
//	... change and test ...
//	bash compare.sh --seal   raise VERSION, write SHA256SUMS
//
// and then takes the new version over in the other programs, with their
// tests. TestCopyIsSealed notices a change without that, and the checks on
// GitHub say when a copy is behind. So the package uses nothing but the
// standard library, and Go 1.22.
package repair

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Fault is one thing that is wrong with a film.
type Fault string

const (
	// Order: the pictures lost their order, the film stutters everywhere
	// (order.go).
	Order Fault = "order"
	// Speed: the film says a wrong number of pictures a second, so the
	// picture runs too fast or too slow and away from the sound.
	Speed Fault = "speed"
	// Uneven: the pictures are not shown at even distances although the film
	// has a steady rate; it stutters.
	Uneven Fault = "uneven"
	// Tag: H.265 in an MP4 marked hev1: Apple's players show no picture.
	Tag Fault = "tag"
	// Sounds: several sound tracks of an MP4 are switched on at once:
	// Apple's players stay silent.
	Sounds Fault = "sounds"
	// Length: the film does not say how long it is, so players cannot jump
	// in it (a recording that was broken off, often a WebM or MKV).
	Length Fault = "length"
	// Index: the index of an MP4 is at its end, so it starts late over a
	// network. A flaw, not a fault: the film plays well.
	Index Fault = "index"
	// Doubled: every fifth, sixth or 25th picture is there twice, because
	// the film was blown up to another rate badly. It stutters, and only
	// converting it helps: there is no repair by copying.
	Doubled Fault = "doubled"
	// Missing: the picture stands still for a moment and then jumps on,
	// again and again: whatever made the film dropped pictures. They are
	// gone, nothing brings them back.
	Missing Fault = "missing"
)

// Finding is one fault of one film.
type Finding struct {
	Fault Fault `json:"fault"`
	// Sure: proved. Not sure: likely, the user should look at the result.
	Sure bool `json:"sure"`
	// Slight: the film plays well also with it.
	Slight bool `json:"slight,omitempty"`
	// Convert: only converting helps, Repair cannot.
	Convert bool `json:"convert,omitempty"`
	// Hopeless: nothing helps but another copy of the film.
	Hopeless bool `json:"hopeless,omitempty"`
	// From, To: the pictures a second now and after (Speed, Doubled).
	From float64 `json:"from,omitempty"`
	To   float64 `json:"to,omitempty"`
	// Cycle: of so many pictures one is there twice (Doubled).
	Cycle int `json:"cycle,omitempty"`

	phase float64 // Uneven: where the even grid begins, in pictures
}

// Report is what Look found.
type Report struct {
	Findings []Finding `json:"findings"`
	// Unreadable: FFmpeg cannot read the film at all, or there is no
	// picture in it. Nothing here can help.
	Unreadable bool `json:"unreadable,omitempty"`

	film  Film
	about about
}

// Has says whether the fault was found.
func (r Report) Has(f Fault) bool { _, ok := r.Get(f); return ok }

// Get gives the finding of a fault.
func (r Report) Get(f Fault) (Finding, bool) {
	for _, x := range r.Findings {
		if x.Fault == f {
			return x, true
		}
	}
	return Finding{}, false
}

// Proved are the faults to put right without asking: sure, more than a
// flaw, and possible by copying.
func (r Report) Proved() []Fault {
	var out []Fault
	for _, x := range r.Findings {
		if x.Sure && !x.Slight && !x.Convert && !x.Hopeless {
			out = append(out, x.Fault)
		}
	}
	return out
}

// Repairable are all faults Repair can put right.
func (r Report) Repairable() []Fault {
	var out []Fault
	for _, x := range r.Findings {
		if !x.Convert && !x.Hopeless {
			out = append(out, x.Fault)
		}
	}
	return out
}

// Runner runs a program with these arguments and passes on what it writes,
// line by line.
type Runner func(ctx context.Context, args []string, line func(stderr bool, l string)) error

// Tools are the two programs the package needs.
type Tools struct {
	FFmpeg, FFprobe Runner
}

// Film is the film to look at.
type Film struct {
	Src  string // a file or an address FFmpeg can read
	Name string // its file name: the ending says the container
	// Data and Size read the film itself, for the place of the index of an
	// MP4. Data may be nil: then that is not looked at.
	Data io.ReaderAt
	Size int64
	// Pictures: also look at the pictures themselves (Doubled, Missing).
	// That decodes a few seconds, everything else only reads.
	Pictures bool
}

// Known says whether a file with this name is a film Look can judge.
func Known(name string) bool {
	switch ext(name) {
	case ".mp4", ".m4v", ".mov", ".mkv", ".webm", ".ts", ".m2ts", ".flv", ".avi", ".wmv", ".mpg", ".mpeg":
		return true
	}
	return false
}

func ext(name string) string { return strings.ToLower(path.Ext(name)) }

func isMP4(name string) bool {
	switch ext(name) {
	case ".mp4", ".m4v", ".mov":
		return true
	}
	return false
}

// writable: containers a repaired copy can be written into.
func writable(name string) bool {
	switch ext(name) {
	case ".mp4", ".m4v", ".mov", ".mkv", ".webm", ".ts", ".m2ts", ".flv":
		return true
	}
	return false
}

// lookTime: a film in a slow cloud takes its time, one that never answers
// does not hold up a whole folder.
const lookTime = 4 * time.Minute

// Look reads the film's description and a few seconds of it at three
// places, and says what is wrong. An error means that the look itself was
// ended (ctx) or that a program is missing; a film that cannot be read is
// Report.Unreadable.
func Look(ctx context.Context, t Tools, f Film) (Report, error) {
	outer := ctx
	ctx, cancel := context.WithTimeout(ctx, lookTime)
	defer cancel()
	r := Report{film: f, Findings: []Finding{}}
	a, err := describe(ctx, t, f.Src)
	if outer.Err() != nil {
		return r, outer.Err()
	}
	if err != nil {
		if ctx.Err() != nil {
			return r, fmt.Errorf("the film did not answer in time: %w", ctx.Err())
		}
		r.Unreadable = true
		return r, nil
	}
	r.about = a
	add := func(x Finding) { r.Findings = append(r.Findings, x) }

	if writable(f.Name) {
		lost := MayLoseOrder(f.Name) && (a.video.Codec == "h264" || a.video.Codec == "hevc") && OrderLost(ctx, t.FFmpeg, f.Src)
		if lost {
			add(Finding{Fault: Order, Sure: true})
		}
		// Without the order of the pictures their times say nothing.
		if !lost && a.length > 0 {
			w := look3(ctx, t, f.Src, a)
			if x, ok := speed(ctx, t, f.Src, a, w); ok {
				add(x)
			} else if x, ok := uneven(a, w); ok {
				add(x)
			}
		}
		if isMP4(f.Name) {
			if a.video.Codec == "hevc" && a.video.Tag == "hev1" {
				add(Finding{Fault: Tag, Sure: true})
			}
			if a.soundsOn() > 1 {
				add(Finding{Fault: Sounds, Sure: true})
			}
			if f.Data != nil && indexLast(f.Data, f.Size) {
				add(Finding{Fault: Index, Sure: true, Slight: true})
			}
		}
		if a.length <= 0 && a.noLength() {
			add(Finding{Fault: Length, Sure: true})
		}
	}
	if f.Pictures && a.length > 0 && !r.Has(Order) {
		if x, ok := pictures(ctx, t, f.Src, a); ok {
			add(x)
		}
	}
	if outer.Err() != nil {
		return r, outer.Err()
	}
	if ctx.Err() != nil {
		// What was not proved in time is not known: no all-clear.
		return r, fmt.Errorf("the film did not answer in time: %w", ctx.Err())
	}
	return r, nil
}

// ---------- the repair ----------

// arguments are FFmpeg's for a copy of the film of r at dst without these
// faults. rescales: see there. FFmpeg writes its progress to the standard
// output (-progress).
func arguments(r Report, faults []Fault, src, dst string, rescales bool) []string {
	a := r.about
	args := []string{"-hide_banner", "-nostdin", "-loglevel", "error", "-nostats", "-progress", "pipe:1", "-y", "-i", src}
	if ext(dst) == ".mkv" {
		// Everything, with the fonts of the subtitles.
		args = append(args, "-map", "0")
	} else {
		args = append(args, "-map", "0:v", "-map", "0:a?", "-map", "0:s?")
	}
	args = append(args, "-c", "copy")
	var filters []string
	if slices.Contains(faults, Order) {
		filters = append(filters, OrderFilter)
	}
	for _, x := range r.Findings {
		if !slices.Contains(faults, x.Fault) {
			continue
		}
		switch x.Fault {
		case Speed:
			filters = append(filters, grid(rateOf(x.From), rateOf(x.To), 0, rescales))
		case Uneven:
			rate := rateOf(x.To)
			filters = append(filters, grid(rate, rate, x.phase, rescales))
		case Tag:
			args = append(args, "-tag:v:"+strconv.Itoa(a.video.nth), "hvc1")
		case Sounds:
			on := a.mainSound()
			for i := range a.sounds {
				v := "0"
				if i == on {
					v = "default"
				}
				args = append(args, "-disposition:a:"+strconv.Itoa(i), v)
			}
		}
	}
	if len(filters) > 0 {
		args = append(args, "-bsf:v:"+strconv.Itoa(a.video.nth), strings.Join(filters, ","))
	}
	if isMP4(dst) {
		// unofficial: the mark of Dolby Vision is kept.
		args = append(args, "-strict", "unofficial", "-movflags", "+faststart")
	}
	return append(args, dst)
}

// grid puts every picture on an even grid: the picture number by the rate
// the film has now, shown at the rate it should have. The filter counts in
// the clock of the film (TB) and turns the result into time_base afterwards;
// before FFmpeg 7.1 (not rescales) it takes the result as it is.
func grid(now, then rate, phase float64, rescales bool) string {
	turn := ""
	if rescales {
		turn = fmt.Sprintf("*%d/%d/TB", then.den, then.num)
	}
	number := func(ts string) string {
		return fmt.Sprintf("round(%s*TB*%d/%d-(%s))%s", ts, now.num, now.den, strconv.FormatFloat(phase, 'f', 4, 64), turn)
	}
	return fmt.Sprintf("setts=time_base=%d/%d:pts=%s:dts=%s:duration=1%s", then.den, then.num, number("PTS"), number("DTS"), turn)
}

// rescales asks FFmpeg whether its filter setts turns times into another
// clock by itself: since the version that knows prescale.
func rescales(ctx context.Context, t Tools) bool {
	yes := false
	_ = t.FFmpeg(ctx, []string{"-hide_banner", "-h", "bsf=setts"}, func(_ bool, l string) { // ignore: Check sees a wrong guess
		yes = yes || strings.Contains(l, "prescale")
	})
	return yes
}

// Repair writes a copy of the film of r at dst without these faults. When
// it gives an error, the copy is no good: Check found something wrong with
// it, or it is not whole. src may be another way to the same film than Look
// read (a copy fetched meanwhile), dst needs the ending of the film.
// progress gets the share done, 0 to 1 (nil is allowed).
func Repair(ctx context.Context, t Tools, r Report, faults []Fault, src, dst string, progress func(float64)) error {
	length := r.about.length
	var said []string
	times := slices.Contains(faults, Speed) || slices.Contains(faults, Uneven)
	err := t.FFmpeg(ctx, arguments(r, faults, src, dst, times && rescales(ctx, t)), func(stderr bool, l string) {
		if stderr {
			if said = append(said, l); len(said) > 8 {
				said = said[1:]
			}
			return
		}
		if v, ok := strings.CutPrefix(l, "out_time_us="); ok && progress != nil && length > 0 {
			if us, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && us > 0 {
				progress(math.Min(1, float64(us)/1e6/length))
			}
		}
	})
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("ffmpeg: %w: %s", err, strings.Join(said, " | "))
	}
	return Check(ctx, t, r, faults, dst)
}

// Check looks at a repaired copy: the faults are gone, no new one came, and
// everything of the film is still there.
func Check(ctx context.Context, t Tools, before Report, faults []Fault, dst string) error {
	after, err := Look(ctx, t, Film{Src: dst, Name: dst})
	switch {
	case err != nil:
		return err
	case after.Unreadable:
		return errors.New("the repaired copy cannot be read")
	}
	for _, x := range after.Findings {
		if slices.Contains(faults, x.Fault) {
			return fmt.Errorf("the repaired copy still has the fault %q", x.Fault)
		}
		if x.Sure && !before.Has(x.Fault) {
			return fmt.Errorf("the repaired copy has a new fault %q", x.Fault)
		}
	}
	a, b := before.about, after.about
	if a.video.Codec != b.video.Codec || a.video.Width != b.video.Width || a.video.Height != b.video.Height {
		return errors.New("the picture of the repaired copy is another one")
	}
	if len(a.sounds) != len(b.sounds) || a.subtitles != b.subtitles {
		return fmt.Errorf("the repaired copy has %d sound tracks and %d subtitles instead of %d and %d", len(b.sounds), b.subtitles, len(a.sounds), a.subtitles)
	}
	// The picture may become longer or shorter (Speed), the sound never.
	if want := a.whole(before, faults); want > 0 && math.Abs(b.length-want) > math.Max(2, want/100) {
		return fmt.Errorf("the repaired copy lasts %.0f seconds instead of %.0f", b.length, want)
	}
	if a.size > 0 && b.size < a.size/10*9 {
		return fmt.Errorf("the repaired copy has only %d of %d bytes", b.size, a.size)
	}
	if slices.Contains(faults, Speed) || slices.Contains(faults, Uneven) {
		if err := apart(ctx, t, dst, b); err != nil {
			return err
		}
	}
	return decodes(ctx, t, dst, b)
}

// apart reads the times of all pictures of the copy: Look saw only three
// places, and elsewhere two pictures could have come to one time.
func apart(ctx context.Context, t Tools, src string, a about) error {
	var times []int64
	err := t.FFprobe(ctx, []string{"-v", "error", "-select_streams", "v:" + strconv.Itoa(a.video.nth), "-show_entries", "packet=pts",
		"-of", "csv=p=0", src}, func(stderr bool, l string) {
		if v, err := strconv.ParseInt(strings.Trim(l, " ,"), 10, 64); err == nil && !stderr {
			times = append(times, v)
		}
	})
	if err != nil {
		return fmt.Errorf("read the times of the repaired copy: %w", err)
	}
	slices.Sort(times)
	for i := 1; i < len(times); i++ {
		if times[i] == times[i-1] {
			return errors.New("the repaired copy shows two pictures at one time")
		}
	}
	return nil
}

// decodes shows a second of the copy at three places.
func decodes(ctx context.Context, t Tools, src string, a about) error {
	for _, at := range []float64{0, a.length / 2, a.length - 3} {
		if at < 0 {
			continue
		}
		pictures := 0
		// The error is left out on purpose: the last place may be behind the
		// last picture; what counts is that pictures come.
		_ = t.FFmpeg(ctx, []string{"-hide_banner", "-nostdin", "-loglevel", "error", "-ss", seconds(at), "-i", src,
			"-map", "0:v:" + strconv.Itoa(a.video.nth), "-t", "1", "-f", "framecrc", "-"}, func(stderr bool, l string) {
			if !stderr && !strings.HasPrefix(l, "#") && strings.Contains(l, ",") {
				pictures++
			}
		})
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if pictures == 0 && at < a.length-3 {
			return fmt.Errorf("the repaired copy shows no picture at %.0f seconds", at)
		}
	}
	return nil
}

func seconds(s float64) string { return strconv.FormatFloat(s, 'f', 3, 64) }

// Name is the name of a repaired copy beside the film: "Film.mp4" becomes
// "Film (repaired).mp4". word is the word of the program's language.
func Name(name, word string) string {
	e := path.Ext(name)
	return strings.TrimSuffix(name, e) + " (" + word + ")" + e
}
