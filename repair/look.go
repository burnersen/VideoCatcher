// Package repair of VideoCatcher, CryptBridge-v2 and ShrinkForge
// Copyright (C) 2026 burnersen (https://github.com/burnersen)
// SPDX-License-Identifier: GPL-3.0-only

package repair

// What the film says about itself, and what its pictures say: the
// description (ffprobe), the times of the pictures at three places, and the
// place of the index of an MP4.

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

// about is the description of a film.
type about struct {
	length    float64 // seconds, 0: the film does not say it
	size      int64
	format    string // FFmpeg's name of the container
	video     videoTrack
	sounds    []soundTrack
	subtitles int
}

type videoTrack struct {
	nth           int // the first real picture track among the picture tracks (a cover is one too)
	Codec, Tag    string
	Width, Height int
	rate          float64 // pictures a second over the whole film
	length        float64 // 0: not said
	interlaced    bool
}

type soundTrack struct {
	on     bool // switched on by itself ("default")
	length float64
}

func (a about) soundsOn() int {
	n := 0
	for _, s := range a.sounds {
		if s.on {
			n++
		}
	}
	return n
}

// mainSound is the sound track that stays switched on: the first one that
// is.
func (a about) mainSound() int {
	return max(0, slices.IndexFunc(a.sounds, func(s soundTrack) bool { return s.on }))
}

// noLength: containers in which a missing length is a fault. A TS never
// says one.
func (a about) noLength() bool {
	return strings.Contains(a.format, "matroska") || strings.Contains(a.format, "webm") || a.format == "flv"
}

// sound is the length of the longest sound track, 0 if none says it.
func (a about) sound() float64 {
	l := 0.0
	for _, s := range a.sounds {
		l = max(l, s.length)
	}
	return l
}

// whole is the length the repaired copy should have, 0: not known.
func (a about) whole(r Report, faults []Fault) float64 {
	if x, ok := r.Get(Speed); ok && slices.Contains(faults, Speed) {
		return max(a.sound(), a.video.length*x.From/x.To)
	}
	return a.length
}

func describe(ctx context.Context, t Tools, src string) (about, error) {
	var out strings.Builder
	err := t.FFprobe(ctx, []string{"-v", "error", "-show_entries",
		"format=format_name,duration,size:stream=codec_type,codec_name,codec_tag_string,width,height,avg_frame_rate,duration,field_order" +
			":stream_tags=DURATION:stream_disposition=default,attached_pic", "-of", "json", src},
		func(stderr bool, l string) {
			if !stderr {
				out.WriteString(l)
			}
		})
	if err != nil {
		return about{}, err
	}
	return readDescription(out.String())
}

func readDescription(text string) (about, error) {
	var p struct {
		Streams []struct {
			Type   string `json:"codec_type"`
			Codec  string `json:"codec_name"`
			Tag    string `json:"codec_tag_string"`
			Width  int    `json:"width"`
			Height int    `json:"height"`
			Rate   string `json:"avg_frame_rate"`
			Length string `json:"duration"`
			Field  string `json:"field_order"`
			Tags   struct {
				Length string `json:"DURATION"`
			} `json:"tags"`
			Disposition struct {
				Default int `json:"default"`
				Cover   int `json:"attached_pic"`
			} `json:"disposition"`
		} `json:"streams"`
		Format struct {
			Name   string `json:"format_name"`
			Length string `json:"duration"`
			Size   string `json:"size"`
		} `json:"format"`
	}
	if err := json.Unmarshal([]byte(text), &p); err != nil {
		return about{}, err
	}
	a := about{length: number(p.Format.Length), format: p.Format.Name}
	a.size, _ = strconv.ParseInt(p.Format.Size, 10, 64) // 0: not known (an address)
	videos, found := 0, false
	for _, s := range p.Streams {
		length := number(s.Length)
		if length == 0 {
			length = clock(s.Tags.Length)
		}
		switch s.Type {
		case "video":
			if s.Disposition.Cover == 0 && !found {
				found = true
				a.video = videoTrack{nth: videos, Codec: s.Codec, Tag: s.Tag, Width: s.Width, Height: s.Height,
					rate: fraction(s.Rate), length: length,
					interlaced: s.Field != "" && s.Field != "progressive" && s.Field != "unknown"}
			}
			videos++
		case "audio":
			a.sounds = append(a.sounds, soundTrack{on: s.Disposition.Default == 1, length: length})
		case "subtitle":
			a.subtitles++
		}
	}
	if !found {
		return about{}, errors.New("no picture")
	}
	return a, nil
}

func number(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	return v
}

func fraction(s string) float64 {
	n, d, ok := strings.Cut(s, "/")
	if !ok || number(d) == 0 {
		return 0
	}
	return number(n) / number(d)
}

// clock reads "01:02:03.450000000" (Matroska).
func clock(s string) float64 {
	p := strings.Split(s, ":")
	if len(p) != 3 {
		return 0
	}
	return number(p[0])*3600 + number(p[1])*60 + number(p[2])
}

// ---------- rates ----------

// rate is a number of pictures a second as a fraction.
type rate struct{ num, den int }

func (r rate) value() float64 { return float64(r.num) / float64(r.den) }

// rates a film can have.
var rates = []rate{{24000, 1001}, {24, 1}, {25, 1}, {30000, 1001}, {30, 1}, {48, 1}, {50, 1}, {60000, 1001}, {60, 1}}

// rateOf is the rate closest to v.
func rateOf(v float64) rate {
	return slices.MinFunc(rates, func(a, b rate) int {
		switch x, y := math.Abs(a.value()-v), math.Abs(b.value()-v); {
		case x < y:
			return -1
		case x > y:
			return 1
		}
		return 0
	})
}

// isRate says whether v is one of the rates, as closely as share.
func isRate(v, share float64) (rate, bool) {
	r := rateOf(v)
	return r, v > 0 && math.Abs(r.value()-v) <= r.value()*share
}

// ---------- the times of the pictures ----------

// window is what one place of the film says: when the pictures are shown,
// in order, and when they are stored (seconds).
type window struct{ shown, stored []float64 }

const (
	windowTime = 10.0 // seconds read at one place
	edge       = 20   // pictures at both ends that may miss a neighbour
)

// places are the seconds to look at: the beginning, the middle and near the
// end; a short film is read once.
func places(length, each float64) []float64 {
	if length < 6*each {
		return []float64{0}
	}
	return []float64{0, length / 2, min(length*0.9, length-each-1)}
}

func look3(ctx context.Context, t Tools, src string, a about) []window {
	var out []window
	for _, at := range places(a.length, windowTime) {
		var w window
		// The error is left out on purpose: what cannot be read proves
		// nothing, and what came before it counts.
		_ = t.FFprobe(ctx, []string{"-v", "error", "-select_streams", "v:" + strconv.Itoa(a.video.nth),
			"-show_entries", "packet=pts_time,dts_time", "-of", "csv=p=0",
			"-read_intervals", seconds(at) + "%+" + seconds(windowTime), src}, func(stderr bool, l string) {
			f := strings.Split(l, ",")
			if stderr || len(f) < 2 {
				return
			}
			p, err1 := strconv.ParseFloat(strings.TrimSpace(f[0]), 64)
			d, err2 := strconv.ParseFloat(strings.TrimSpace(f[1]), 64)
			if err1 == nil && err2 == nil {
				w.shown, w.stored = append(w.shown, p), append(w.stored, d)
			}
		})
		slices.Sort(w.shown)
		if len(w.shown) > 4*edge {
			// At the ends pictures miss a neighbour that is stored outside.
			w.shown = w.shown[edge : len(w.shown)-edge]
			out = append(out, w)
		}
	}
	return out
}

// off is the largest distance of the times from an even grid of rate r, in
// pictures, and where the grid lies (phase, -0.5 to 0.5).
func off(times []float64, r float64) (largest, phase float64) {
	// The middle of the places on the circle of one picture.
	var x, y float64
	for _, t := range times {
		s, c := math.Sincos(2 * math.Pi * t * r)
		x, y = x+c, y+s
	}
	phase = math.Atan2(y, x) / (2 * math.Pi)
	for _, t := range times {
		d := t*r - phase
		largest = max(largest, math.Abs(d-math.Round(d)))
	}
	return largest, phase
}

// jumps is the share of the steps that are clearly longer or shorter than
// one picture, and whether every step moves on by a whole one on the grid.
func jumps(times []float64, r, phase float64) (share float64, whole bool) {
	tolerance := max(0.003*r, 0.1) // Matroska rounds to a thousandth of a second
	n := 0
	whole = true
	for i := 1; i < len(times); i++ {
		if math.Abs((times[i]-times[i-1])*r-1) > tolerance {
			n++
		}
		whole = whole && math.Round(times[i]*r-phase) > math.Round(times[i-1]*r-phase)
	}
	return float64(n) / float64(max(1, len(times)-1)), whole
}

// uneven: the film has exactly one of the usual rates over its whole
// length, every picture is less than half a step away from its even place
// at all places looked at, and yet many steps are too long or too short. So
// the times are blurred, not a changing rate as phones record it: such a
// film stays as it is.
func uneven(a about, ws []window) (Finding, bool) {
	r, ok := isRate(a.video.rate, 0.0003)
	if !ok || len(ws) == 0 {
		return Finding{}, false
	}
	var all, stored []float64
	for _, w := range ws {
		all, stored = append(all, w.shown...), append(stored, w.stored...)
	}
	largest, phase := off(all, r.value())
	if largest > 0.45 {
		return Finding{}, false
	}
	if d, _ := off(stored, r.value()); d > 0.45 {
		return Finding{}, false
	}
	bad := 0
	for _, w := range ws {
		share, whole := jumps(w.shown, r.value(), phase)
		_, storedWhole := jumps(w.stored, r.value(), phase)
		if !whole || !storedWhole {
			return Finding{}, false // two pictures would come to one place
		}
		if share >= 0.2 {
			bad++
		}
	}
	if bad*2 <= len(ws) {
		return Finding{}, false
	}
	return Finding{Fault: Uneven, Sure: true, From: r.value(), To: r.value(), phase: phase}, true
}

// steady is the rate at which the pictures come at every place, read from
// their times: what the film says about its rate can be left over from
// before (Matroska).
func steady(ws []window) (best rate, ok bool) {
	if len(ws) == 0 {
		return rate{}, false
	}
	w := ws[0].shown
	about := float64(len(w)-1) / (w[len(w)-1] - w[0])
	least := 0.1
	for _, r := range rates {
		if math.Abs(r.value()-about) > r.value()*0.005 {
			continue
		}
		most := 0.0
		for _, w := range ws {
			d, _ := off(w.shown, r.value())
			most = max(most, d)
		}
		if most < least {
			best, least, ok = r, most, true
		}
	}
	return best, ok
}

const (
	speedOff   = 0.03 // a picture that runs less than 3% wrong is not looked at
	unsureTime = 60.0 // shorter films say too little without the codec's word
)

// speed: the pictures come evenly at one of the usual rates, but by the
// sound the film must have another usual one. Sure when the pictures
// themselves name that other rate.
func speed(ctx context.Context, t Tools, src string, a about, ws []window) (Finding, bool) {
	now, ok := steady(ws)
	sound := a.sound()
	if !ok || a.video.length < 10 || sound < 10 || math.Abs(a.video.length/sound-1) < speedOff {
		return Finding{}, false
	}
	for _, w := range ws {
		if share, _ := jumps(w.shown, now.value(), 0); share > 0.02 {
			return Finding{}, false
		}
	}
	// How long the pictures would last at another rate, against the sound.
	fits := func(r rate, tolerance float64) bool {
		return math.Abs(a.video.length*now.value()/r.value()-sound) <= tolerance
	}
	if said := codecRate(ctx, t, src, a); said > 0 {
		r, ok := isRate(said, 0.001)
		if !ok || !fits(r, max(1, sound/100)) || r == now {
			return Finding{}, false
		}
		return Finding{Fault: Speed, Sure: true, From: now.value(), To: r.value()}, true
	}
	if sound < unsureTime {
		return Finding{}, false
	}
	r := rateOf(a.video.length * now.value() / sound)
	if r == now || !fits(r, max(0.5, sound/2000)) {
		return Finding{}, false
	}
	return Finding{Fault: Speed, From: now.value(), To: r.value()}, true
}

// codecRate is the rate the pictures themselves name (H.264 and H.265 write
// it into their parameters), 0 if they do not.
func codecRate(ctx context.Context, t Tools, src string, a about) float64 {
	double := 1.0
	switch a.video.Codec {
	case "h264":
		double = 2 // counts half pictures
	case "hevc":
	default:
		return 0
	}
	var ticks, scale float64
	// The error is left out on purpose: without an answer nothing is proved.
	_ = t.FFmpeg(ctx, []string{"-hide_banner", "-nostdin", "-i", src, "-map", "0:v:" + strconv.Itoa(a.video.nth), "-c", "copy",
		"-frames:v", "1", "-bsf:v", "trace_headers", "-f", "null", "-"}, func(stderr bool, l string) {
		// "[trace_headers @ …] 96  num_units_in_tick  0…1 = 1"
		if !stderr || !strings.Contains(l, "trace_headers") {
			return
		}
		i := strings.LastIndex(l, "=")
		if i < 0 {
			return
		}
		v := number(strings.TrimSpace(l[i+1:]))
		switch {
		case strings.Contains(l, "num_units_in_tick"):
			ticks = v
		case strings.Contains(l, "time_scale"):
			scale = v
		}
	})
	if ticks == 0 {
		return 0
	}
	return scale / ticks / double
}

// ---------- the pictures themselves ----------

const picturesTime = 6.0 // seconds decoded at one place

// pictures decodes the film at three places and compares each picture with
// the one before: some are there twice in a steady cycle (Doubled), or the
// picture stops and jumps again and again (Missing).
func pictures(ctx context.Context, t Tools, src string, a about) (Finding, bool) {
	now, ok := isRate(a.video.rate, 0.003)
	if !ok || a.video.interlaced {
		return Finding{}, false
	}
	twice := map[int]int{}
	moving, stopping := 0, 0
	for _, at := range places(a.length, picturesTime) {
		var change []float64
		// The error is left out on purpose, as in look3.
		_ = t.FFmpeg(ctx, []string{"-hide_banner", "-nostdin", "-loglevel", "error", "-ss", seconds(at), "-t", seconds(picturesTime), "-i", src,
			"-map", "0:v:" + strconv.Itoa(a.video.nth), "-vf",
			"scale=320:-2,format=gray,tblend=all_mode=difference,signalstats,metadata=print:key=lavfi.signalstats.YAVG:file=-",
			"-fps_mode", "passthrough", "-f", "null", "-"}, func(stderr bool, l string) {
			if v, ok := strings.CutPrefix(l, "lavfi.signalstats.YAVG="); ok && !stderr {
				change = append(change, number(strings.TrimSpace(v)))
			}
		})
		if stops(change, now.value()) {
			moving++
			stopping++
			continue
		}
		c, moves := repeats(change)
		if moves {
			moving++
		}
		if c > 0 {
			twice[c]++
		}
	}
	if stopping > 0 && stopping*2 >= moving {
		// Not sure: a scene can be cut like that on purpose.
		return Finding{Fault: Missing, Hopeless: true}, true
	}
	for _, c := range cycles {
		then, ok := isRate(now.value()*float64(c-1)/float64(c), 0.002)
		// At every place where the picture moves, and never another cycle.
		if ok && twice[c] > 0 && twice[c] == moving && then.value() < now.value() {
			return Finding{Fault: Doubled, Sure: true, Convert: true, From: now.value(), To: then.value(), Cycle: c}, true
		}
	}
	return Finding{}, false
}

// cycles: of so many pictures one is a repetition: 24 blown up to 30
// pictures a second, 25 to 30 (or 50 to 60), 24 to 25. A film drawn at half
// the rate (every picture twice) runs evenly and is no fault.
var cycles = []int{5, 6, 25}

// repeats reads how much each picture differs from the one before and finds
// a steady cycle in which exactly one does not differ. moves: enough of the
// pictures move to say anything at all.
func repeats(change []float64) (cycle int, moves bool) {
	if len(change) < 60 {
		return 0, false
	}
	middle := median(change)
	if middle < 0.4 {
		return 0, false // a still picture
	}
	for _, c := range cycles {
		for p := 0; p < c; p++ {
			still, wrong, total := 0, 0, 0
			for i := p; i < len(change); i += c {
				// Compared with its neighbours: a dark scene moves less than
				// a bright one.
				near := 0.0
				for j := max(0, i-2); j <= min(len(change)-1, i+2); j++ {
					if j != i {
						near = max(near, change[j])
					}
				}
				if near < 0.3 {
					continue
				}
				total++
				if change[i] < near*0.25 {
					still++
				}
			}
			for i, v := range change {
				if (i-p)%c != 0 && v < middle*0.1 {
					wrong++ // still at another place of the cycle
				}
			}
			if total >= 5 && still*10 >= total*9 && wrong*20 <= len(change) {
				return c, true
			}
		}
	}
	return 0, true
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := slices.Clone(v)
	slices.Sort(s)
	return s[len(s)/2]
}

// stops says whether the picture moves for some pictures, stands still for
// some and moves on again, more than once a second and all the time.
// Drawings that hold each picture for a while move one picture at a time
// and do not count.
func stops(change []float64, rate float64) bool {
	const run = 3 // so many pictures at least, moving and still
	if len(change) < 60 {
		return false
	}
	times, together, last, moved := 0, 0, false, 0
	still := func(i int) bool {
		near := slices.Clone(change[max(0, i-8):min(len(change), i+9)])
		slices.Sort(near)
		busy := near[len(near)*3/4] // what moves around here, without the jump
		return busy >= 0.3 && change[i] < busy*0.3
	}
	for i := range change {
		s := still(i)
		if s != last {
			together, last = 0, s
		}
		together++
		switch {
		case !s:
			moved = together
		case together == run && moved >= run:
			times, moved = times+1, 0
		}
	}
	return float64(times) >= 1.3*float64(len(change))/rate
}

// ---------- the index of an MP4 ----------

// indexLast says whether the index ("moov") of an MP4 comes after its
// pictures ("mdat").
func indexLast(r io.ReaderAt, size int64) bool {
	var head [16]byte
	pictures := false
	for at, n := int64(0), 0; at+8 <= size && n < 64; n++ {
		if _, err := r.ReadAt(head[:8], at); err != nil && !errors.Is(err, io.EOF) {
			return false
		}
		length := int64(binary.BigEndian.Uint32(head[:4]))
		switch length {
		case 0: // to the end
			length = size - at
		case 1:
			if _, err := r.ReadAt(head[8:], at+8); err != nil {
				return false
			}
			length = int64(binary.BigEndian.Uint64(head[8:])) //nolint:gosec // a wrong length ends the loop below
		}
		switch string(head[4:8]) {
		case "moov":
			return pictures
		case "moof":
			return false // in pieces, made for the network
		case "mdat":
			pictures = true
		}
		if length < 8 {
			return false
		}
		at += length
	}
	return false
}
