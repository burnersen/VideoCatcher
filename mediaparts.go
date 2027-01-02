// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// Reads what a player fed to the browser (record.go): one stream of bytes
// per track, in the order the player sent it. That is not always the order
// of the film: a player may start with a small picture and change to a
// better one, load a piece twice, or jump when the user does. The pieces
// say themselves where they belong, so this file finds them, with their
// time and the start (init segment) they need:
//
//	MP4 in fragments  "ftyp"+"moov" is the start, each "moof"+"mdat" a piece
//	WebM              everything up to the first cluster is the start, each
//	                  cluster a piece
//
// Nothing here trusts the bytes: sizes are checked against the file, and
// what cannot be read is skipped.

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
)

// recPiece is one appendBuffer call of the player.
type recPiece struct {
	Size   int64
	Offset float64 // seconds the player adds to the times in the bytes
	Cut    bool    // the browser dropped what was not complete before this
	Again  int     // which time the player fed the film, from 0 (record.go, sameVideo)
}

// mediaPiece is one part of a film that can stand behind its start.
type mediaPiece struct {
	start    int     // index in mediaTrack.starts
	from, to int64   // where it is in the recorded file
	time     float64 // seconds; NaN: not known
	length   float64 // seconds; 0: not known
	shift    float64 // seconds to add to the times written in it
	again    int     // recPiece.Again
}

// mediaTrack is a recorded track, taken apart.
type mediaTrack struct {
	kind    string // mp4, webm
	starts  [][]byte
	heights []int // for each start, the lines of its picture; 0: none, or not known
	pieces  []mediaPiece
	scales  []map[uint32]uint32 // mp4: for each start, the time scale of its tracks
	tick    float64             // webm: nanoseconds a tick
}

const (
	maxStartBytes = 8 << 20 // an init segment is a few kilobytes
	maxMoofBytes  = 8 << 20
)

// readTrack takes a recorded track apart. A track in a form it does not
// know (raw AAC or MP3) gives nil and no error: it is used as it is.
func readTrack(r io.ReaderAt, size int64, pieces []recPiece) (*mediaTrack, error) {
	head := make([]byte, 16)
	if n, err := r.ReadAt(head, 0); n < 8 {
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		return nil, nil
	}
	t := &mediaTrack{}
	switch {
	case isBoxName(head[4:8]) && bytes.Contains([]byte("ftyp styp moov moof sidx emsg prft free skip"), head[4:8]):
		t.kind = "mp4"
	case binary.BigEndian.Uint32(head) == ebmlHead || binary.BigEndian.Uint32(head) == ebmlCluster:
		t.kind = "webm"
	default:
		return nil, nil
	}
	// A cut starts the reading anew, as it does in the browser.
	var at int64
	begin := int64(0)
	for i, p := range pieces {
		if p.Cut && at > begin {
			if err := t.read(r, begin, at, pieces); err != nil {
				return nil, err
			}
			begin = at
		}
		at += p.Size
		if i == len(pieces)-1 {
			at = size
		}
	}
	return t, t.read(r, begin, size, pieces)
}

func (t *mediaTrack) read(r io.ReaderAt, from, to int64, pieces []recPiece) error {
	if t.kind == "mp4" {
		return t.readMP4(r, from, to, pieces)
	}
	return t.readWebM(r, from, to, pieces)
}

// pieceAt is the piece the byte at pos came with: its time offset counted then.
func pieceAt(pieces []recPiece, pos int64) recPiece {
	var at int64
	for _, p := range pieces {
		if at += p.Size; pos < at {
			return p
		}
	}
	return recPiece{}
}

// addStart notes a start and returns its index; one that is there already
// (sent again after a jump) keeps the index it has.
func (t *mediaTrack) addStart(b []byte) int {
	for i, s := range t.starts {
		if bytes.Equal(s, b) {
			return i
		}
	}
	t.starts = append(t.starts, b)
	if t.kind == "mp4" {
		t.scales = append(t.scales, timeScales(b))
		t.heights = append(t.heights, mp4Height(b))
	} else {
		t.heights = append(t.heights, webmHeight(b, 0))
	}
	return len(t.starts) - 1
}

// --- MP4 ---

func isBoxName(b []byte) bool {
	for _, c := range b {
		if c < 0x20 || c > 0x7e {
			return false
		}
	}
	return true
}

type box struct {
	name     string
	from, to int64 // with its head
	body     int64
}

// nextBox reads the head of the box at pos; ok is false at the end or when
// there is no box.
func nextBox(r io.ReaderAt, pos, end int64) (b box, ok bool) {
	head := make([]byte, 16)
	n, _ := r.ReadAt(head, pos) // ignore: a short read shows in n
	if n < 8 || pos+8 > end || !isBoxName(head[4:8]) {
		return box{}, false
	}
	size, body := int64(binary.BigEndian.Uint32(head)), int64(8)
	switch size {
	case 0:
		size = end - pos
	case 1:
		if n < 16 {
			return box{}, false
		}
		size, body = int64(binary.BigEndian.Uint64(head[8:])&math.MaxInt64), 16
	}
	if size < body || size > end-pos {
		return box{}, false
	}
	return box{string(head[4:8]), pos, pos + size, pos + body}, true
}

func (t *mediaTrack) readMP4(r io.ReaderAt, from, to int64, pieces []recPiece) error {
	start := len(t.starts) - 1 // the start before counts until there is a new one
	var ftyp []byte
	var moof *box
	var times moofTimes
	for pos := from; pos < to; {
		b, ok := nextBox(r, pos, to)
		if !ok {
			return nil // cut off here, the usual end of a stopped recording
		}
		pos = b.to
		switch b.name {
		case "ftyp", "moov":
			if b.to-b.from > maxStartBytes {
				return fmt.Errorf("a %s of %d bytes", b.name, b.to-b.from)
			}
			data, err := readRange(r, b.from, b.to)
			if err != nil {
				return err
			}
			if b.name == "ftyp" {
				ftyp = data
				continue
			}
			start = t.addStart(append(append([]byte{}, ftyp...), data...))
		case "moof":
			if b.to-b.from > maxMoofBytes {
				return fmt.Errorf("a moof of %d bytes", b.to-b.from)
			}
			data, err := readRange(r, b.from, b.to)
			if err != nil {
				return err
			}
			m := b
			moof = &m
			if start >= 0 {
				times = readMoof(data, t.scales[start])
			}
		case "mdat":
			if moof != nil && start >= 0 {
				p := pieceAt(pieces, moof.from)
				t.pieces = append(t.pieces, mediaPiece{start: start, from: moof.from, to: b.to, time: times.at + p.Offset, length: times.length, shift: p.Offset, again: p.Again})
			}
			moof = nil
		}
	}
	return nil
}

func readRange(r io.ReaderAt, from, to int64) ([]byte, error) {
	b := make([]byte, to-from)
	if _, err := r.ReadAt(b, from); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("read the recording: %w", err)
	}
	return b, nil
}

// eachBox calls fn for every box in b.
func eachBox(b []byte, fn func(name string, at int, body []byte)) {
	for pos := 0; pos+8 <= len(b); {
		size := int(binary.BigEndian.Uint32(b[pos:]))
		if size < 8 || size > len(b)-pos {
			return
		}
		fn(string(b[pos+4:pos+8]), pos, b[pos+8:pos+size])
		pos += size
	}
}

// findBox returns the body of the first box on the way names, below b.
func findBox(b []byte, names ...string) []byte {
	for _, want := range names {
		var got []byte
		eachBox(b, func(name string, _ int, body []byte) {
			if name == want && got == nil {
				got = body
			}
		})
		if got == nil {
			return nil
		}
		b = got
	}
	return b
}

// timeScales reads, from a start, how many ticks a second has, by track.
func timeScales(start []byte) map[uint32]uint32 {
	out := map[uint32]uint32{}
	eachBox(findBox(start, "moov"), func(name string, _ int, trak []byte) {
		if name != "trak" {
			return
		}
		tkhd, mdhd := findBox(trak, "tkhd"), findBox(trak, "mdia", "mdhd")
		id, scale := 12, 12 // after version, flags and two times
		if len(tkhd) > 0 && tkhd[0] == 1 {
			id = 20
		}
		if len(mdhd) > 0 && mdhd[0] == 1 {
			scale = 20
		}
		if len(tkhd) >= id+4 && len(mdhd) >= scale+4 {
			out[binary.BigEndian.Uint32(tkhd[id:])] = binary.BigEndian.Uint32(mdhd[scale:])
		}
	})
	return out
}

// mp4Height reads, from a start, how many lines its picture has.
func mp4Height(start []byte) int {
	lines := 0
	eachBox(findBox(start, "moov"), func(name string, _ int, trak []byte) {
		// The height is the last field of the box, in 65536ths.
		if tkhd := findBox(trak, "tkhd"); name == "trak" && len(tkhd) >= 84 {
			lines = max(lines, int(binary.BigEndian.Uint32(tkhd[len(tkhd)-4:])>>16))
		}
	})
	return lines
}

type moofTimes struct{ at, length float64 }

// readMoof reads when the first track of a fragment starts and, if it is
// written there, how long it is.
func readMoof(moof []byte, scales map[uint32]uint32) moofTimes {
	out := moofTimes{at: math.NaN()}
	traf := findBox(moof, "moof", "traf")
	tfhd, tfdt := findBox(traf, "tfhd"), findBox(traf, "tfdt")
	if len(tfhd) < 8 || len(tfdt) < 8 {
		return out
	}
	scale := float64(scales[binary.BigEndian.Uint32(tfhd[4:])])
	if scale == 0 {
		return out
	}
	if tfdt[0] == 1 && len(tfdt) >= 12 {
		out.at = float64(binary.BigEndian.Uint64(tfdt[4:])) / scale
	} else {
		out.at = float64(binary.BigEndian.Uint32(tfdt[4:])) / scale
	}
	flags := binary.BigEndian.Uint32(tfhd) & 0xffffff
	pos, usual := 8, uint32(0)
	for _, f := range []struct {
		flag uint32
		size int
	}{{0x1, 8}, {0x2, 4}, {0x8, 4}} {
		if flags&f.flag != 0 {
			if f.flag == 0x8 && len(tfhd) >= pos+4 {
				usual = binary.BigEndian.Uint32(tfhd[pos:])
			}
			pos += f.size
		}
	}
	var ticks uint64
	eachBox(traf, func(name string, _ int, trun []byte) {
		if name != "trun" || len(trun) < 8 {
			return
		}
		flags, n := binary.BigEndian.Uint32(trun)&0xffffff, int(binary.BigEndian.Uint32(trun[4:]))
		if flags&0x100 == 0 {
			ticks += uint64(n) * uint64(usual)
			return
		}
		pos, step := 8, 0
		for _, f := range []uint32{0x1, 0x4} {
			if flags&f != 0 {
				pos += 4
			}
		}
		for _, f := range []uint32{0x100, 0x200, 0x400, 0x800} {
			if flags&f != 0 {
				step += 4
			}
		}
		for i := 0; i < n && pos+4 <= len(trun); i, pos = i+1, pos+step {
			ticks += uint64(binary.BigEndian.Uint32(trun[pos:]))
		}
	})
	out.length = float64(ticks) / scale
	return out
}

// shiftMoof adds seconds to the times written in a fragment.
func shiftMoof(moof []byte, scales map[uint32]uint32, seconds float64) {
	eachBox(findBox(moof, "moof"), func(name string, _ int, traf []byte) {
		if name != "traf" {
			return
		}
		tfhd, tfdt := findBox(traf, "tfhd"), findBox(traf, "tfdt")
		if len(tfhd) < 8 || len(tfdt) < 8 {
			return
		}
		add := int64(math.Round(seconds * float64(scales[binary.BigEndian.Uint32(tfhd[4:])])))
		if tfdt[0] == 1 && len(tfdt) >= 12 {
			binary.BigEndian.PutUint64(tfdt[4:], uint64(max(0, int64(binary.BigEndian.Uint64(tfdt[4:]))+add)))
		} else {
			binary.BigEndian.PutUint32(tfdt[4:], uint32(max(0, int64(binary.BigEndian.Uint32(tfdt[4:]))+add)))
		}
	})
}

// --- WebM ---

const (
	ebmlHead     = 0x1A45DFA3
	ebmlSegment  = 0x18538067
	ebmlCluster  = 0x1F43B675
	ebmlTimecode = 0xE7
	ebmlInfo     = 0x1549A966
	ebmlScale    = 0x2AD7B1
	ebmlTracks   = 0x1654AE6B
	ebmlTrack    = 0xAE
	ebmlVideo    = 0xE0
	ebmlHeight   = 0xBA
	ebmlUnknown  = -1
)

// webmTop are the elements that stand next to a cluster, so they end one
// whose size is not written down.
var webmTop = map[uint32]bool{ebmlHead: true, ebmlSegment: true, ebmlCluster: true, ebmlInfo: true, ebmlTracks: true,
	0x1C53BB6B: true, 0x114D9B74: true, 0x1254C367: true, 0x1043A770: true} // cues, seek head, tags, chapters

// webmHeight reads, from a start, how many lines its picture has.
func webmHeight(b []byte, depth int) int {
	r := bytes.NewReader(b)
	for pos := int64(0); pos < int64(len(b)); {
		id, body, size, ok := nextElement(r, pos, int64(len(b)))
		if !ok {
			return 0
		}
		end := int64(len(b))
		if size != ebmlUnknown {
			end = min(end, body+size)
		}
		switch id {
		case ebmlSegment, ebmlTracks, ebmlTrack, ebmlVideo:
			if depth < 5 {
				if h := webmHeight(b[body:end], depth+1); h > 0 {
					return h
				}
			}
		case ebmlHeight:
			return int(min(uintElement(b[pos:end], ebmlHeight), 1<<16))
		}
		pos = end
	}
	return 0
}

// nextElement reads the head of the element at pos.
func nextElement(r io.ReaderAt, pos, end int64) (id uint32, body, size int64, ok bool) {
	head := make([]byte, 12)
	n, _ := r.ReadAt(head, pos) // ignore: a short read shows in n
	if int64(n) > end-pos {
		n = int(max(0, end-pos))
	}
	if n < 2 || head[0] == 0 {
		return 0, 0, 0, false
	}
	idLen := 1
	for m := byte(0x80); head[0]&m == 0; m >>= 1 {
		idLen++
	}
	if idLen > 4 || idLen >= n || head[idLen] == 0 {
		return 0, 0, 0, false
	}
	for _, c := range head[:idLen] {
		id = id<<8 | uint32(c)
	}
	sizeLen, mask := 1, byte(0x80)
	for ; head[idLen]&mask == 0; mask >>= 1 {
		sizeLen++
	}
	if idLen+sizeLen > n {
		return 0, 0, 0, false
	}
	size = int64(head[idLen] & (mask - 1))
	unknown := head[idLen]&(mask-1) == mask-1
	for _, c := range head[idLen+1 : idLen+sizeLen] {
		size = size<<8 | int64(c)
		unknown = unknown && c == 0xff
	}
	if unknown {
		size = ebmlUnknown
	}
	return id, pos + int64(idLen+sizeLen), size, true
}

func (t *mediaTrack) readWebM(r io.ReaderAt, from, to int64, pieces []recPiece) error {
	start := len(t.starts) - 1
	startFrom := int64(-1) // where a start began that is still being read
	if t.tick == 0 {
		t.tick = 1e6 // unless it says otherwise
	}
	for pos := from; pos < to; {
		id, body, size, ok := nextElement(r, pos, to)
		if !ok {
			return nil
		}
		switch id {
		case ebmlHead:
			startFrom = pos
		case ebmlSegment:
			pos = body // its children are what counts
			continue
		case ebmlInfo:
			if data, err := readRange(r, body, min(body+max(size, 0), to, body+4096)); err == nil {
				if v := uintElement(data, ebmlScale); v > 0 {
					t.tick = float64(v)
				}
			}
		case ebmlCluster:
			if startFrom >= 0 {
				if pos-startFrom > maxStartBytes {
					return fmt.Errorf("a start of %d bytes", pos-startFrom)
				}
				data, err := readRange(r, startFrom, pos)
				if err != nil {
					return err
				}
				start, startFrom = t.addStart(data), -1
			}
			end, whole := body+size, true
			if size == ebmlUnknown {
				end, whole = clusterEnd(r, body, to)
			}
			if end > to || !whole {
				return nil // cut off here
			}
			data, err := readRange(r, body, min(body+64, end))
			if err != nil {
				return err
			}
			if start >= 0 {
				p := pieceAt(pieces, pos)
				t.pieces = append(t.pieces, mediaPiece{start: start, from: pos, to: end, time: float64(uintElement(data, ebmlTimecode))*t.tick/1e9 + p.Offset, shift: p.Offset, again: p.Again})
			}
			pos = end
			continue
		}
		if size == ebmlUnknown {
			return nil
		}
		pos = body + size
	}
	return nil
}

// clusterEnd finds the end of a cluster without a size: the next element
// that does not belong into one, or the end of the bytes.
func clusterEnd(r io.ReaderAt, pos, to int64) (int64, bool) {
	for pos < to {
		id, body, size, ok := nextElement(r, pos, to)
		if !ok || webmTop[id] {
			return pos, true
		}
		if size == ebmlUnknown || body+size > to {
			return pos, true // the last block is cut off
		}
		pos = body + size
	}
	return pos, true
}

// uintElement reads a number out of the elements in b.
func uintElement(b []byte, want uint32) uint64 {
	r := bytes.NewReader(b)
	for pos := int64(0); pos < int64(len(b)); {
		id, body, size, ok := nextElement(r, pos, int64(len(b)))
		if !ok || size < 0 || body+size > int64(len(b)) {
			return 0
		}
		if id == want && size <= 8 {
			var v uint64
			for _, c := range b[body : body+size] {
				v = v<<8 | uint64(c)
			}
			return v
		}
		pos = body + size
	}
	return 0
}

// shiftCluster adds seconds to the time of a cluster. Its time is written
// anew in eight bytes, so its size changes too.
func shiftCluster(cluster []byte, scale, seconds float64) []byte {
	r := bytes.NewReader(cluster)
	_, body, _, ok := nextElement(r, 0, int64(len(cluster)))
	if !ok {
		return cluster
	}
	id, value, size, ok := nextElement(r, body, int64(len(cluster)))
	if !ok || id != ebmlTimecode || size < 0 || size > 8 || value+size > int64(len(cluster)) {
		return cluster // the time does not come first: left as it is
	}
	at := float64(uintElement(cluster[body:], ebmlTimecode)) + math.Round(seconds*1e9/scale)
	rest := cluster[value+size:]
	out := binary.BigEndian.AppendUint32(nil, ebmlCluster)
	out = binary.BigEndian.AppendUint64(out, 1<<56|uint64(10+len(rest)))
	out = append(out, ebmlTimecode, 0x88)
	out = binary.BigEndian.AppendUint64(out, uint64(max(0, at)))
	return append(out, rest...)
}

// --- the order of the film ---

const maxHole = 1.0 // seconds without picture or sound that are no gap yet

// inOrder puts the pieces in the order of the film. What came later counts
// where two pieces are for the same time, as in the browser. Only when the
// page was loaded anew in between, the better picture counts: a player
// begins with a small one, and the start is there already. gaps says how
// many holes there are in between.
func (t *mediaTrack) inOrder() (pieces []mediaPiece, gaps int) {
	known := true
	for _, p := range t.pieces {
		known = known && !math.IsNaN(p.time)
	}
	if !known {
		return t.pieces, 0 // no times: the order they came in is the best there is
	}
	type at struct {
		mediaPiece
		seq int
	}
	over := func(a, b at) bool { // a counts, not b
		if ha, hb := t.heights[a.start], t.heights[b.start]; a.again != b.again && ha > 0 && hb > 0 && ha != hb {
			return ha > hb
		}
		return a.seq > b.seq
	}
	all := make([]at, len(t.pieces))
	for i, p := range t.pieces {
		all[i] = at{p, i}
	}
	sort.SliceStable(all, func(i, k int) bool { return all[i].time < all[k].time })
	var kept []at
	for _, p := range all {
		if n := len(kept); n > 0 {
			last := &kept[n-1]
			// The same time again: one of them goes.
			near := max(0.02, min(0.5, 0.25*max(last.length, p.length)))
			if p.time-last.time < near {
				if over(p, *last) {
					*last = p
				}
				continue
			}
			if last.length > 0 && p.time < last.time+last.length-near && over(*last, p) {
				continue // covered by the one before it, which counts
			}
		}
		kept = append(kept, p)
	}
	for _, p := range kept {
		pieces = append(pieces, p.mediaPiece)
	}
	for i := 1; i < len(pieces); i++ {
		if l := pieces[i-1].length; l > 0 && pieces[i].time-(pieces[i-1].time+l) > maxHole {
			gaps++
		}
	}
	return pieces, gaps
}
