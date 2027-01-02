// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

// The smallest files that have what the reader looks at.

func mp4Box(name string, body ...[]byte) []byte {
	b := bytes.Join(body, nil)
	return append(append(binary.BigEndian.AppendUint32(nil, uint32(8+len(b))), name...), b...)
}

func be32(v ...uint32) []byte {
	var b []byte
	for _, x := range v {
		b = binary.BigEndian.AppendUint32(b, x)
	}
	return b
}

// testStart is an init segment of one track; mark tells two apart.
func testStart(scale uint32, mark string) []byte {
	return append(mp4Box("ftyp", []byte("isom"), be32(0)), mp4Box("moov", mp4Box("trak",
		mp4Box("tkhd", be32(0, 0, 0, 1)), mp4Box("mdia", mp4Box("mdhd", be32(0, 0, 0, scale)))), mp4Box("udta", []byte(mark)))...)
}

// testPiece is a fragment at ticks, n samples of step ticks.
func testPiece(ticks uint64, n, step uint32, data string) []byte {
	tfdt := append(be32(1<<24), binary.BigEndian.AppendUint64(nil, ticks)...)
	return append(mp4Box("moof", mp4Box("mfhd", be32(0, 1)), mp4Box("traf", mp4Box("tfhd", be32(0x8, 1, step)), mp4Box("tfdt", tfdt), mp4Box("trun", be32(0, n)))),
		mp4Box("mdat", []byte(data))...)
}

func readTestTrack(t *testing.T, chunks ...recChunk) (*mediaTrack, []byte) {
	t.Helper()
	var all []byte
	var pieces []recPiece
	for _, c := range chunks {
		all = append(all, c.data...)
		pieces = append(pieces, recPiece{Size: int64(len(c.data)), Offset: c.offset, Cut: c.cut})
	}
	m, err := readTrack(bytes.NewReader(all), int64(len(all)), pieces)
	if err != nil {
		t.Fatal(err)
	}
	return m, all
}

type recChunk struct {
	data   []byte
	offset float64
	cut    bool
}

func words(all []byte, pieces []mediaPiece) string {
	var out []byte
	for _, p := range pieces {
		out = append(out, all[p.to-1])
	}
	return string(out)
}

func TestReadTrackMP4Order(t *testing.T) {
	low, high := testStart(1000, "low"), testStart(1000, "high")
	at := func(sec uint64, name string) recChunk { return recChunk{data: testPiece(sec*1000, 4, 1000, name)} }
	m, all := readTestTrack(t, recChunk{data: low}, at(0, "a"), at(4, "b"), at(8, "c"),
		// A better picture from 4 s on, a jump ahead, and back again.
		recChunk{data: high}, at(4, "B"), at(8, "C"), at(20, "F"), recChunk{data: high}, at(12, "D"), at(16, "E"))
	if m == nil || m.kind != "mp4" || len(m.starts) != 2 {
		t.Fatalf("track %+v", m)
	}
	pieces, gaps := m.inOrder()
	if got := words(all, pieces); got != "aBCDEF" || gaps != 0 {
		t.Errorf("order %q, %d gaps", got, gaps)
	}
	if pieces[0].start != 0 || pieces[1].start != 1 || pieces[5].time != 20 || pieces[5].length != 4 {
		t.Errorf("pieces %+v", pieces)
	}
}

func TestReadTrackMP4GapsCutsAndOffsets(t *testing.T) {
	start := testStart(90000, "x")
	whole := testPiece(0, 180, 1000, "a") // 2 s
	m, all := readTestTrack(t, recChunk{data: start}, recChunk{data: whole[:len(whole)/2]},
		// abort(): the half piece is gone, and the player begins anew.
		recChunk{data: testPiece(0, 180, 1000, "b"), cut: true},
		recChunk{data: testPiece(0, 180, 1000, "c"), offset: 2},
		recChunk{data: testPiece(0, 180, 1000, "d"), offset: 60},
		recChunk{data: whole[:40]}) // cut off at the end
	pieces, gaps := m.inOrder()
	if got := words(all, pieces); got != "bcd" || gaps != 1 {
		t.Errorf("order %q, %d gaps", got, gaps)
	}
	if pieces[1].time != 2 || pieces[1].shift != 2 {
		t.Errorf("offset not counted: %+v", pieces[1])
	}
	moof := append([]byte{}, all[pieces[1].from:pieces[1].to]...)
	b, _ := nextBox(bytes.NewReader(moof), 0, int64(len(moof)))
	shiftMoof(moof[:b.to], m.scales[0], 2)
	if got := readMoof(moof[:b.to], m.scales[0]); got.at != 2 || got.length != 2 {
		t.Errorf("shifted %+v", got)
	}
}

func webmElement(id uint32, body []byte, unknown bool) []byte {
	var b []byte
	for shift := 24; shift >= 0; shift -= 8 {
		if c := byte(id >> shift); c != 0 || len(b) > 0 {
			b = append(b, c)
		}
	}
	if unknown {
		b = append(b, 0x01, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff)
	} else {
		b = binary.BigEndian.AppendUint64(b, 1<<56|uint64(len(body)))
	}
	return append(b, body...)
}

func TestReadTrackWebM(t *testing.T) {
	head := append(webmElement(ebmlHead, webmElement(0x4282, []byte("webm"), false), false),
		append(webmElement(ebmlSegment, nil, true), webmElement(ebmlInfo, webmElement(ebmlScale, []byte{0x0f, 0x42, 0x40}, false), false)...)...)
	cluster := func(ms uint16, data string, unknown bool) []byte {
		return webmElement(ebmlCluster, append(webmElement(ebmlTimecode, binary.BigEndian.AppendUint16(nil, ms), false), webmElement(0xA3, []byte(data), false)...), unknown)
	}
	all := bytes.Join([][]byte{head, cluster(0, "a", true), cluster(2000, "b", false), cluster(6000, "d", true), cluster(4000, "c", false), cluster(4000, "C", false)}, nil)
	// Fed in pieces that end anywhere.
	var pieces []recPiece
	for left := len(all); left > 0; left -= 7 {
		pieces = append(pieces, recPiece{Size: int64(min(7, left))})
	}
	m, err := readTrack(bytes.NewReader(all), int64(len(all)), pieces)
	if err != nil || m == nil || m.kind != "webm" || len(m.starts) != 1 || !bytes.Equal(m.starts[0], head) {
		t.Fatalf("track %+v, %v", m, err)
	}
	ordered, _ := m.inOrder()
	if got := words(all, ordered); got != "abCd" {
		t.Errorf("order %q", got)
	}
	moved := shiftCluster(all[ordered[1].from:ordered[1].to], m.tick, 3.5)
	again, err := readTrack(bytes.NewReader(append(append([]byte{}, head...), moved...)), int64(len(head)+len(moved)), nil)
	if err != nil || len(again.pieces) != 1 || again.pieces[0].time != 5.5 || moved[len(moved)-1] != 'b' {
		t.Errorf("shifted cluster %+v, %v", again, err)
	}
}

// What comes out of a page can be anything: no panic, no endless loop.
func TestReadTrackRubbish(t *testing.T) {
	good := append(testStart(1000, "x"), testPiece(0, 4, 1000, "a")...)
	for i := 0; i < len(good); i++ {
		for _, v := range []byte{0, 1, 0x7f, 0xff} {
			b := append([]byte{}, good...)
			b[i] = v
			if m, err := readTrack(bytes.NewReader(b), int64(len(b)), []recPiece{{Size: int64(len(b))}}); err == nil && m != nil {
				m.inOrder()
			}
		}
	}
	for _, b := range [][]byte{nil, {1}, []byte("ID3 this is a song and not in parts"), bytes.Repeat([]byte{0xff}, 64), binary.BigEndian.AppendUint32(nil, ebmlCluster)} {
		if m, err := readTrack(bytes.NewReader(b), int64(len(b)), nil); err != nil || m != nil && len(m.pieces) > 0 {
			t.Errorf("%q: %+v, %v", b, m, err)
		}
	}
	m := &mediaTrack{kind: "mp4", pieces: []mediaPiece{{time: math.NaN(), from: 5}, {time: 0, from: 1}}}
	if p, gaps := m.inOrder(); len(p) != 2 || p[0].from != 5 || gaps != 0 {
		t.Errorf("without times: %+v", p)
	}
}

func tallStart(scale, lines uint32) []byte {
	return append(mp4Box("ftyp", []byte("isom"), be32(0)), mp4Box("moov", mp4Box("trak",
		mp4Box("tkhd", be32(0, 0, 0, 1), make([]byte, 60), be32(640<<16, lines<<16)), mp4Box("mdia", mp4Box("mdhd", be32(0, 0, 0, scale)))))...)
}

// After the page was loaded anew a player begins with a small picture: the
// start in the good one stays. Within one player the later piece counts.
func TestBetterPictureCountsAfterANewPage(t *testing.T) {
	high, low := tallStart(1000, 1080), tallStart(1000, 360)
	at := func(sec uint64, name string) []byte { return testPiece(sec*1000, 4, 1000, name) }
	read := func(again int, first, second []byte) string {
		var all []byte
		var pieces []recPiece
		for i, c := range [][]byte{first, at(0, "a"), at(4, "b"), second, at(0, "x"), at(4, "y"), at(8, "z")} {
			n := 0
			if i > 2 {
				n = again
			}
			all = append(all, c...)
			pieces = append(pieces, recPiece{Size: int64(len(c)), Again: n})
		}
		m, err := readTrack(bytes.NewReader(all), int64(len(all)), pieces)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := m.inOrder()
		return words(all, got)
	}
	for _, c := range []struct {
		again         int
		first, second []byte
		want          string
	}{{1, high, low, "abz"}, {1, low, high, "xyz"}, {0, high, low, "xyz"}, {1, high, high, "xyz"}} {
		if got := read(c.again, c.first, c.second); got != c.want {
			t.Errorf("again %d: %q, not %q", c.again, got, c.want)
		}
	}
	size := append(webmElement(0xB0, []byte{7, 128}, false), webmElement(ebmlHeight, []byte{4, 56}, false)...)
	track := webmElement(ebmlTrack, webmElement(ebmlVideo, size, false), false)
	webm := append(webmElement(ebmlHead, []byte{1}, false), webmElement(ebmlSegment, webmElement(ebmlTracks, track, false), true)...)
	if h := webmHeight(webm, 0); h != 1080 {
		t.Errorf("WebM: %d lines", h)
	}
	if h := webmHeight(webmElement(ebmlHead, []byte{1}, false), 0); h != 0 {
		t.Errorf("nothing: %d lines", h)
	}
}
