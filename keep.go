// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// Makes a finished file out of parts that yt-dlp or the browser left behind:
// a live stream the user stopped, one that broke off, or a recording
// (record.go). FFmpeg copies picture and sound into a new container without
// changing them, in the job's own folder; only the finished file goes into
// the download folder, under a name that is free there.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	minKeepBytes = 32 << 10 // less is not a second of video
	maxKeepParts = 4        // picture, sound, and what a site adds
	keepTime     = 30 * time.Minute
	staleMove    = time.Minute // a half moved file nobody has written to for so long is left over
)

// formatSuffix is what yt-dlp puts before the extension when picture and
// sound come apart: "Film [id].f137.mp4.part".
var formatSuffix = regexp.MustCompile(`\.f[\w-]+$`)

// keepParts joins what lies in dir (a job's folder for unfinished parts) and
// moves it to outDir. No usable part gives no file and no error.
func keepParts(ctx context.Context, r runner, ffmpeg, dir, outDir string) ([]string, error) {
	type part struct {
		path string
		size int64
	}
	groups := map[string][]part{} // by the name the finished file gets
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		name := strings.TrimSuffix(d.Name(), ".part")
		if strings.Contains(name, ".part-Frag") || strings.HasSuffix(name, ".ytdl") || !isMediaName(name) {
			return nil
		}
		info, err := os.Stat(p) // not d.Info: see dirSize
		if err != nil || info.Size() < minKeepBytes {
			return nil // ignore: gone in between, or nothing in it
		}
		rel, err := filepath.Rel(dir, filepath.Dir(p))
		if err != nil {
			return err
		}
		base := strings.TrimSuffix(name, filepath.Ext(name))
		key := filepath.Join(rel, formatSuffix.ReplaceAllString(base, ""))
		groups[key] = append(groups[key], part{p, info.Size()})
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("look for recorded parts: %w", err)
	}
	var out []string
	for key, parts := range groups {
		sort.Slice(parts, func(i, k int) bool { return parts[i].size > parts[k].size }) // the picture first
		var in []string
		for _, p := range parts[:min(len(parts), maxKeepParts)] {
			in = append(in, p.path)
		}
		f, err := joinParts(ctx, r, ffmpeg, in, dir, filepath.Join(outDir, filepath.Dir(key)), filepath.Base(key))
		if err != nil {
			return out, err
		}
		out = append(out, f)
	}
	return out, nil
}

// joinParts copies the streams of all parts into one file. MP4 first; what
// MP4 cannot hold goes into MKV.
func joinParts(ctx context.Context, r runner, ffmpeg string, parts []string, workDir, outDir, name string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, keepTime)
	defer cancel()
	var said []string
	for _, ext := range []string{".mp4", ".mkv"} {
		work := filepath.Join(workDir, "joined"+ext)
		// The times stay, shifted together: picture and sound that did not
		// start at the same moment must not move apart.
		args := []string{"-hide_banner", "-nostdin", "-loglevel", "error", "-y", "-copyts"}
		for _, p := range parts {
			args = append(args, "-i", p)
		}
		for i := range parts {
			args = append(args, "-map", fmt.Sprintf("%d:v?", i), "-map", fmt.Sprintf("%d:a?", i))
		}
		args = append(args, "-c", "copy", "-avoid_negative_ts", "make_zero")
		if ext == ".mp4" {
			args = append(args, "-movflags", "+faststart")
		}
		said = said[:0]
		err := r.Run(ctx, ffmpeg, append(args, work), func(_ bool, line string) { said = append(said, line) })
		info, serr := os.Stat(work)
		if serr != nil || info.Size() < minKeepBytes {
			os.Remove(work) // ignore: an empty file goes with the folder of the job
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			if err == nil {
				err = errors.New("no picture and no sound in it")
			}
			said = append(said, err.Error())
			continue
		}
		// An error at the end is what a part looks like that was cut off in
		// the middle; what came before is in the file.
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return "", fileError(err, "create the download folder", outDir)
		}
		to := filepath.Join(outDir, freeName(outDir, name, nil)+ext)
		if err := moveFile(work, to); err != nil {
			return "", fileError(err, "write the finished file", to)
		}
		return to, nil
	}
	return "", fmt.Errorf("join the recorded parts: %s", strings.Join(said, "; "))
}

// moveFile moves a file, also to another drive. On another drive it is
// copied under a name of its own first, so a half file never has the name
// of the finished one.
func moveFile(from, to string) error { return placeFile(context.Background(), from, to) }

// placeFile is moveFile that can be stopped; from then stays as it was.
func placeFile(ctx context.Context, from, to string) error {
	if _, err := os.Lstat(to); err == nil {
		return fmt.Errorf("%s: %w", to, fs.ErrExist) // never write over a file
	}
	if err := os.Rename(from, to); err == nil {
		return nil
	}
	half := to + ".moving"
	if old, err := os.Lstat(half); err == nil && time.Since(old.ModTime()) > staleMove {
		os.Remove(half) // ignore: left by a power cut; if it stays, the next line says so
	}
	if err := copyWhole(ctx, from, half); err != nil {
		return err
	}
	var err error
	if _, serr := os.Lstat(to); serr == nil {
		err = fmt.Errorf("%s: %w", to, fs.ErrExist)
	} else {
		err = os.Rename(half, to)
	}
	if err != nil {
		os.Remove(half) // ignore: cleanup after the error that is returned
		return err
	}
	os.Remove(from) // ignore: it goes with the folder of the job
	return nil
}

// copyWhole makes the new file to from from, with its date, or nothing.
func copyWhole(ctx context.Context, from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close() // read only: a close error changes nothing
	st, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = io.CopyBuffer(struct{ io.Writer }{out}, stopReader{ctx, in}, make([]byte, 1<<20))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(to) // ignore: cleanup after the error that is returned
		return err
	}
	_ = os.Chtimes(to, time.Time{}, st.ModTime()) // ignore: then it has today's date
	return nil
}

// stopReader ends a copy when ctx is over.
type stopReader struct {
	ctx context.Context
	r   io.Reader
}

func (s stopReader) Read(b []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	return s.r.Read(b)
}

// mediaExts are the files that hold picture or sound.
var mediaExts = map[string]bool{".mp4": true, ".m4v": true, ".mkv": true, ".webm": true, ".mov": true, ".flv": true, ".avi": true,
	".ts": true, ".3gp": true, ".ogv": true, ".mpg": true, ".m4a": true, ".mp3": true, ".opus": true, ".ogg": true, ".aac": true,
	".flac": true, ".wav": true, ".weba": true}

func isMediaName(name string) bool { return mediaExts[strings.ToLower(filepath.Ext(name))] }

// notMedia says whether a file that should be a video is a page or a list
// in words: some sites answer with one instead of the video, and yt-dlp
// takes what it gets.
func notMedia(p string) bool {
	if !isMediaName(p) && !strings.HasSuffix(p, ".unknown_video") {
		return false // subtitles, pictures
	}
	return startsLikePage(p)
}

// startsLikePage says that a file begins like a page or a list, not like a
// video, or that nothing is in it.
func startsLikePage(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close() // read only: a close error changes nothing
	b := make([]byte, 512)
	n, err := io.ReadFull(f, b)
	if n == 0 {
		return errors.Is(err, io.EOF) // an empty file is no video either
	}
	head := strings.ToLower(strings.TrimLeft(string(b[:n]), "\ufeff \t\r\n"))
	for _, s := range []string{"#extm3u", "<!doctype", "<html", "<head", "<?xml", "<mpd", "<script", `{"`, "[{"} {
		if strings.HasPrefix(head, s) {
			return true
		}
	}
	return false
}

// fragment is a part of a stream that is not in the file yet.
var fragment = regexp.MustCompile(`\.part-Frag\d+(\.part)?$`)

// dropFragments makes temp, the folder of a run that was ended, ready to go
// on: the few parts that were on their way are loaded again. Of one that had
// just become whole yt-dlp asks for the rest, is refused (416) ten times,
// and gives the video up.
func dropFragments(temp string) {
	entries, _ := os.ReadDir(temp) // ignore: then there is nothing to drop
	for _, e := range entries {
		if fragment.MatchString(e.Name()) {
			os.Remove(filepath.Join(temp, e.Name())) // ignore: then yt-dlp says what is wrong
		}
	}
}
