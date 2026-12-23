// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

// Recordings: the last way to a video whose player cannot be asked from
// outside. While the user plays it, the extension copies what the player
// hands to the browser (extension/src/recorder.js) and sends it to the
// helper (nativehost.go). Here is what happens with it:
//
//	recorder    (helper)  writes the pieces into a folder of their own below
//	                      <data>/recordings/: one file per track, and
//	                      index.jsonl with what each piece was
//	assemble    (window)  makes one film of them when the recording ends
//
// Several players in one page (an advert, then the film) are several
// sources; each becomes a file, except the short ones beside a long one.
// Films with copy protection never get here: the extension refuses them.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	recordIndex  = "index.jsonl"
	maxRecSource = 200
	maxRecTrack  = 20
	keepRecords  = 24 * time.Hour // a recording no job in the list has
)

var recordingID = regexp.MustCompile(`^[0-9a-f]{32}$`)

func recordingsDir(dataDir string) string { return filepath.Join(dataDir, "recordings") }

// recordLine is one line of index.jsonl.
type recordLine struct {
	What   string  `json:"w"` // track, data
	Source int     `json:"s"`
	Track  int     `json:"t"`
	Mime   string  `json:"m,omitempty"`
	File   bool    `json:"f,omitempty"` // a whole file, not what a player feeds piece by piece
	Size   int64   `json:"n,omitempty"`
	Offset float64 `json:"o,omitempty"`
	Cut    bool    `json:"c,omitempty"`
}

func trackFile(dir string, source, track int) string {
	return filepath.Join(dir, fmt.Sprintf("s%03dt%02d.bin", source, track))
}

// recorder writes one recording; it lives in the helper.
type recorder struct {
	dir   string
	id    string
	index *os.File
	bytes int64
}

func newRecorder(dataDir, id string) (*recorder, error) {
	dir := filepath.Join(recordingsDir(dataDir), id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create the folder for the recording: %w", err)
	}
	f, err := os.OpenFile(filepath.Join(dir, recordIndex), os.O_CREATE|os.O_EXCL|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, fmt.Errorf("start the recording: %w", err)
	}
	return &recorder{dir: dir, id: id, index: f}, nil
}

func (r *recorder) add(l recordLine, data []byte) error {
	if l.Source < 1 || l.Source > maxRecSource || l.Track < 1 || l.Track > maxRecTrack {
		return fmt.Errorf("no such track: %d/%d", l.Source, l.Track)
	}
	l.Mime = clip(l.Mime, 200)
	if math.IsNaN(l.Offset) || math.IsInf(l.Offset, 0) {
		l.Offset = 0
	}
	if l.What == "data" {
		if len(data) == 0 {
			return nil
		}
		f, err := os.OpenFile(trackFile(r.dir, l.Source, l.Track), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return fmt.Errorf("write the recording: %w", err)
		}
		n, err := f.Write(data)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		r.bytes += int64(n)
		if err != nil {
			return fmt.Errorf("write the recording: %w", err)
		}
		l.Size = int64(n)
	}
	line, err := json.Marshal(l)
	if err != nil {
		return err
	}
	if _, err := r.index.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("write the recording: %w", err)
	}
	return nil
}

func (r *recorder) close() error { return r.index.Close() }

// drop throws a recording away.
func (r *recorder) drop() error {
	r.index.Close() // ignore: it is deleted next
	return os.RemoveAll(r.dir)
}

// --- making a film of it ---

type recTrack struct {
	source, track int
	mime          string
	file          bool
	pieces        []recPiece
	path          string
	size          int64
}

// readIndex reads what a recording holds. Lines that cannot be read (the
// PC was switched off in the middle) are left out.
func readIndex(dir string) ([]*recTrack, error) {
	f, err := os.Open(filepath.Join(dir, recordIndex))
	if err != nil {
		return nil, fmt.Errorf("open the recording: %w", err)
	}
	defer f.Close() // read only: a close error changes nothing
	tracks := map[[2]int]*recTrack{}
	in := bufio.NewScanner(f)
	in.Buffer(nil, 1<<20)
	for in.Scan() {
		var l recordLine
		if json.Unmarshal(in.Bytes(), &l) != nil || l.Source < 1 || l.Source > maxRecSource || l.Track < 1 || l.Track > maxRecTrack {
			continue
		}
		key := [2]int{l.Source, l.Track}
		t := tracks[key]
		if t == nil {
			t = &recTrack{source: l.Source, track: l.Track, path: trackFile(dir, l.Source, l.Track)}
			tracks[key] = t
		}
		switch l.What {
		case "track":
			t.mime, t.file = l.Mime, l.File
		case "data":
			t.pieces = append(t.pieces, recPiece{Size: l.Size, Offset: l.Offset, Cut: l.Cut})
		}
	}
	if err := in.Err(); err != nil {
		return nil, fmt.Errorf("read the recording: %w", err)
	}
	var out []*recTrack
	for _, t := range tracks {
		if info, err := os.Stat(t.path); err == nil && info.Size() > 0 {
			t.size = info.Size()
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, k int) bool {
		if out[i].source != out[k].source {
			return out[i].source < out[k].source
		}
		return out[i].track < out[k].track
	})
	return out, nil
}

// filmPart is one track of a film, ready for FFmpeg.
type filmPart struct {
	path   string
	length float64 // seconds, 0: not known
	size   int64
}

// assembler turns a recording into files.
type assembler struct {
	r      runner
	ffmpeg string
	work   string // for files in between; the caller deletes it
	logger *slog.Logger
	step   func(done, total int64) // how far it is; may be nil
	gaps   int
	done   int64
	total  int64
}

// assemble makes the films of the recording in dir and puts them into
// outDir under name. gaps is how many holes they have.
func (a *assembler) assemble(ctx context.Context, dir, outDir, name string) (files []string, gaps int, err error) {
	tracks, err := readIndex(dir)
	if err != nil {
		return nil, 0, err
	}
	for _, t := range tracks {
		a.total += t.size
	}
	type film struct {
		parts  []filmPart
		length float64
		size   int64
		gaps   int
	}
	films := map[int]*film{}
	var order []int
	for _, t := range tracks {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		a.gaps = 0
		p, err := a.track(ctx, t)
		if err != nil {
			return nil, 0, err
		}
		a.done += t.size
		if a.step != nil {
			a.step(a.done, a.total)
		}
		if p.path == "" {
			continue
		}
		f := films[t.source]
		if f == nil {
			f = &film{}
			films[t.source] = f
			order = append(order, t.source)
		}
		f.parts = append(f.parts, p)
		f.length, f.size, f.gaps = max(f.length, p.length), f.size+p.size, f.gaps+a.gaps
	}
	var longest float64
	var biggest int64
	for _, f := range films {
		longest, biggest = max(longest, f.length), max(biggest, f.size)
	}
	for _, s := range order {
		f := films[s]
		// An advert or a preview beside the film.
		if len(films) > 1 && (f.length > 0 && f.length < longest/5 || f.length == 0 && f.size < biggest/10) {
			a.logger.Info("short part of the recording left out", "source", s, "seconds", f.length)
			continue
		}
		sort.SliceStable(f.parts, func(i, k int) bool { return f.parts[i].size > f.parts[k].size }) // the picture first
		var in []string
		for _, p := range f.parts[:min(len(f.parts), maxKeepParts)] {
			in = append(in, p.path)
		}
		out, err := joinParts(ctx, a.r, a.ffmpeg, in, a.work, outDir, name)
		if err != nil {
			return files, gaps, err
		}
		files, gaps = append(files, out), gaps+f.gaps
	}
	if len(files) == 0 {
		return nil, 0, errEmptyRecording
	}
	return files, gaps, nil
}

var errEmptyRecording = errors.New("nothing in the recording")

// track brings one track into the order of the film.
func (a *assembler) track(ctx context.Context, t *recTrack) (filmPart, error) {
	if t.file {
		return filmPart{path: t.path, size: t.size}, nil
	}
	f, err := os.Open(t.path)
	if err != nil {
		return filmPart{}, fmt.Errorf("open the recording: %w", err)
	}
	defer f.Close() // read only: a close error changes nothing
	m, err := readTrack(f, t.size, t.pieces)
	if err != nil {
		return filmPart{}, fmt.Errorf("read the recorded track %d: %w", t.track, err)
	}
	if m == nil {
		return filmPart{path: t.path, size: t.size}, nil // raw sound: as it is
	}
	pieces, gaps := m.inOrder()
	if len(pieces) == 0 {
		return filmPart{}, nil
	}
	a.gaps = gaps
	last := pieces[len(pieces)-1]
	length := last.time + last.length - pieces[0].time
	if math.IsNaN(length) || length < 0 {
		length = 0
	}
	// Runs of pieces with the same start: one, or more when the player
	// changed the quality.
	var runs []string
	for i := 0; i < len(pieces); {
		k := i
		for k < len(pieces) && pieces[k].start == pieces[i].start {
			k++
		}
		p := filepath.Join(a.work, fmt.Sprintf("s%dt%dr%d.%s", t.source, t.track, len(runs), m.kind))
		if err := m.writeRun(f, p, pieces[i:k]); err != nil {
			return filmPart{}, err
		}
		runs = append(runs, p)
		i = k
	}
	out := runs[0]
	if len(runs) > 1 {
		a.logger.Info("the player changed the quality while recording", "track", t.track, "times", len(runs)-1)
		if out, err = a.joinRuns(ctx, m, runs, filepath.Join(a.work, fmt.Sprintf("s%dt%d", t.source, t.track))); err != nil {
			return filmPart{}, err
		}
	}
	return filmPart{path: out, length: length, size: t.size}, nil
}

// writeRun writes a start and its pieces.
func (t *mediaTrack) writeRun(r io.ReaderAt, to string, pieces []mediaPiece) error {
	f, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("sort the recording: %w", err)
	}
	w := bufio.NewWriterSize(f, 1<<20)
	_, err = w.Write(t.starts[pieces[0].start])
	for _, p := range pieces {
		if err != nil {
			break
		}
		switch {
		case p.shift == 0:
			_, err = io.Copy(w, io.NewSectionReader(r, p.from, p.to-p.from))
		case t.kind == "webm":
			var data []byte
			if data, err = readRange(r, p.from, p.to); err == nil {
				_, err = w.Write(shiftCluster(data, t.tick, p.shift))
			}
		default:
			var head []byte
			b, ok := nextBox(r, p.from, p.to)
			if !ok {
				continue
			}
			if head, err = readRange(r, b.from, b.to); err == nil {
				shiftMoof(head, t.scales[p.start], p.shift)
				if _, err = w.Write(head); err == nil {
					_, err = io.Copy(w, io.NewSectionReader(r, b.to, p.to-b.to))
				}
			}
		}
	}
	if err == nil {
		err = w.Flush()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("sort the recording: %w", err)
	}
	return nil
}

// joinRuns puts parts with different starts behind each other. H.264,
// H.265 and AAC go through MPEG-TS, which keeps the times and carries the
// start of a picture inside the stream; the others are put together by
// FFmpeg's list of files.
func (a *assembler) joinRuns(ctx context.Context, m *mediaTrack, runs []string, base string) (string, error) {
	asTS := m.kind == "mp4"
	for _, s := range m.starts {
		if !regexp.MustCompile(`avc1|avc3|hvc1|hev1|mp4a`).Match(s) || regexp.MustCompile(`vp09|av01|Opus|fLaC`).Match(s) {
			asTS = false
		}
	}
	var said []string
	run := func(args ...string) error {
		said = said[:0]
		if err := a.r.Run(ctx, a.ffmpeg, append([]string{"-hide_banner", "-nostdin", "-loglevel", "error", "-y"}, args...),
			func(_ bool, line string) { said = append(said, line) }); err != nil {
			return fmt.Errorf("join the parts of the recording: %w: %s", err, strings.Join(said, "; "))
		}
		return nil
	}
	if !asTS {
		list, out := base+".txt", base+".mkv"
		var b strings.Builder
		for _, p := range runs {
			fmt.Fprintf(&b, "file '%s'\n", strings.ReplaceAll(filepath.ToSlash(filepath.Base(p)), "'", `'\''`))
		}
		if err := os.WriteFile(list, []byte(b.String()), 0o600); err != nil {
			return "", err
		}
		return out, run("-f", "concat", "-safe", "0", "-i", list, "-map", "0", "-c", "copy", out)
	}
	out := base + ".ts"
	f, err := os.OpenFile(out, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	for i, p := range runs {
		part := fmt.Sprintf("%s.%d.ts", base, i)
		if err = run("-copyts", "-i", p, "-map", "0", "-c", "copy", "-muxdelay", "0", "-muxpreload", "0", "-f", "mpegts", part); err != nil {
			break
		}
		if err = appendFile(f, part); err != nil {
			break
		}
		os.Remove(part) // ignore: it goes with the folder of the job
		os.Remove(p)    // ignore: the same
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return out, err
}

func appendFile(to io.Writer, from string) error {
	f, err := os.Open(from)
	if err != nil {
		return err
	}
	defer f.Close() // read only: a close error changes nothing
	_, err = io.Copy(to, f)
	return err
}
