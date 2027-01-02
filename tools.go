// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// The programs VideoCatcher runs: yt-dlp (does the downloading), FFmpeg
// (joins picture and sound, embeds subtitles, converts audio) and Deno
// (runs the JavaScript that YouTube requires since yt-dlp 2025.11.12).
// None of them is shipped; all are downloaded into one folder on first need.
//
// FFmpeg and Deno are pinned in runtime.json by size and SHA-256 (08 S4). A
// newer build: change runtime.json, run the workflow "Mirror runtime", then
// release. yt-dlp is the exception: it changes every few weeks because the
// sites change, so the newest release is used, but only if its checksum list
// is signed by the yt-dlp release key (ytdlp.go).
//
// tools.json remembers the SHA-256 of every installed program. At start the
// files are checked against it; a file that changed is downloaded again.

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/ulikunitz/xz"
)

//go:embed runtime.json
var runtimeJSON []byte

// runtimeEntry is one pinned download as runtime.json describes it.
type runtimeEntry struct {
	Tool     string   `json:"tool"`     // "ffmpeg" or "deno"
	Platform string   `json:"platform"` // GOOS/GOARCH
	Name     string   `json:"name"`
	File     string   `json:"file"`
	Size     int64    `json:"size"`
	SHA256   string   `json:"sha256"`
	License  string   `json:"license"`
	Build    string   `json:"build"`
	Source   string   `json:"source"`
	Extract  []string `json:"extract"` // paths inside the archive, below its root folder
	URLs     []string `json:"urls"`
}

type runtimeFile struct {
	Format int            `json:"format"`
	Tools  []runtimeEntry `json:"tools"`
}

var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

// loadRuntime reads the embedded runtime.json. A broken file is a build
// mistake, so the tests check it too.
func loadRuntime() (runtimeFile, error) {
	var rt runtimeFile
	if err := json.Unmarshal(runtimeJSON, &rt); err != nil {
		return rt, fmt.Errorf("read runtime.json: %w", err)
	}
	if rt.Format != 1 {
		return rt, fmt.Errorf("runtime.json: format %d, expected 1", rt.Format)
	}
	for _, e := range rt.Tools {
		switch {
		case e.Tool != "ffmpeg" && e.Tool != "deno":
			return rt, fmt.Errorf("runtime.json: unknown tool %q", e.Tool)
		case e.Size <= 0 || !sha256Hex.MatchString(e.SHA256) || len(e.URLs) == 0 || len(e.Extract) == 0:
			return rt, fmt.Errorf("runtime.json: %s %s needs size, sha256 (lower case hex), extract and urls", e.Tool, e.Platform)
		case e.License == "" || e.Source == "":
			return rt, fmt.Errorf("runtime.json: %s %s needs license and source", e.Tool, e.Platform)
		}
		for _, u := range e.URLs {
			if !strings.HasPrefix(u, "https://") || !strings.HasSuffix(u, "/"+e.File) {
				return rt, fmt.Errorf("runtime.json: url %s must be https and end with %s", u, e.File)
			}
		}
		for _, x := range e.Extract {
			if x != path.Clean(x) || strings.HasPrefix(x, "/") || strings.Contains(x, "..") {
				return rt, fmt.Errorf("runtime.json: extract path %q is not a plain relative path", x)
			}
		}
	}
	return rt, nil
}

// runtimeFor returns the pinned entry of tool for this computer.
func (rt runtimeFile) runtimeFor(tool, platform string) (runtimeEntry, bool) {
	for _, e := range rt.Tools {
		if e.Tool == tool && e.Platform == platform {
			return e, true
		}
	}
	return runtimeEntry{}, false
}

func thisPlatform() string { return runtime.GOOS + "/" + runtime.GOARCH }

func exeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// toolSet is where the programs are once installed.
type toolSet struct {
	Dir     string
	YtDlp   string
	FFmpeg  string
	FFprobe string
	Deno    string
	State   string // tools.json
	Plugins string // folder with our yt-dlp plugin (plugin.go); empty: without it
}

func newToolSet(dataDir string) toolSet {
	dir := filepath.Join(dataDir, "bin")
	return toolSet{
		Dir:     dir,
		YtDlp:   filepath.Join(dir, exeName("yt-dlp")),
		FFmpeg:  filepath.Join(dir, exeName("ffmpeg")),
		FFprobe: filepath.Join(dir, exeName("ffprobe")),
		Deno:    filepath.Join(dir, exeName("deno")),
		State:   filepath.Join(dataDir, "tools.json"),
	}
}

// toolsStateFormat is the version of tools.json (05 K10).
const toolsStateFormat = 1

// toolsState is what tools.json holds: per installed program its version
// and the SHA-256 of every file that belongs to it.
type toolsState struct {
	Format int                  `json:"format"`
	Tools  map[string]toolEntry `json:"tools"`
}

type toolEntry struct {
	Version string            `json:"version"`
	Files   map[string]string `json:"files"` // file name in the bin folder -> SHA-256
}

func loadToolsState(path string) (toolsState, error) {
	st := toolsState{Format: toolsStateFormat, Tools: map[string]toolEntry{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, fileError(err, "read", path)
	}
	var probe struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		// Broken: forget it. The worst case is one more download.
		return st, nil
	}
	if probe.Format > toolsStateFormat {
		return st, userError(fmt.Errorf("%s has format %d", path, probe.Format),
			"The list of installed programs was made by a newer version of VideoCatcher",
			"Please update VideoCatcher.")
	}
	if err := json.Unmarshal(data, &st); err != nil || st.Tools == nil {
		return toolsState{Format: toolsStateFormat, Tools: map[string]toolEntry{}}, nil
	}
	return st, nil
}

func saveToolsState(path string, st toolsState) error {
	st.Format = toolsStateFormat
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("encode tools state: %w", err)
	}
	return writeFileAtomic(path, append(data, '\n'), 0o644)
}

// intact says whether every file of an installed tool is still the one that
// was checked when it was installed.
func (ts toolSet) intact(e toolEntry) bool {
	if len(e.Files) == 0 {
		return false
	}
	for name, want := range e.Files {
		got, err := fileSHA256(filepath.Join(ts.Dir, name))
		if err != nil || got != want {
			return false
		}
	}
	return true
}

func fileSHA256(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close() // read only: a close error changes nothing
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// extractFiles unpacks exactly the wanted files from an archive (ZIP, or
// .tar.xz as the Linux builds have it) into dir and returns their SHA-256 by
// file name. An archive usually has one root folder
// ("ffmpeg-n9.0.2-.../bin/ffmpeg.exe"); a wanted path matches with or without
// it. Each file goes through ".part", so an interrupted unpack never leaves
// half a program behind.
func extractFiles(archive, dir string, wanted []string) (map[string]string, error) {
	found := map[string]string{}
	take := func(name string, open func() (io.ReadCloser, error)) error {
		name = strings.TrimPrefix(filepath.ToSlash(name), "./")
		_, belowRoot, _ := strings.Cut(name, "/")
		for _, w := range wanted {
			if name != w && belowRoot != w {
				continue
			}
			r, err := open()
			if err != nil {
				return fmt.Errorf("open %s in the archive: %w", name, err)
			}
			sum, err := extractOne(r, filepath.Join(dir, path.Base(w)))
			r.Close() // read only: a broken archive shows in the copy
			if err != nil {
				return err
			}
			found[path.Base(w)] = sum
		}
		return nil
	}
	each := eachInZip
	if strings.HasSuffix(archive, ".tar.xz") {
		each = eachInTarXZ
	}
	if err := each(archive, func() bool { return len(found) == len(wanted) }, take); err != nil {
		return nil, err
	}
	if len(found) != len(wanted) {
		return nil, fmt.Errorf("only %d of %d programs found in %s", len(found), len(wanted), filepath.Base(archive))
	}
	return found, nil
}

type takeFile func(name string, open func() (io.ReadCloser, error)) error

func eachInZip(archive string, _ func() bool, take takeFile) error {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return fileError(err, "open the archive", archive)
	}
	defer zr.Close() // read only
	for _, f := range zr.File {
		if err := take(f.Name, f.Open); err != nil {
			return err
		}
	}
	return nil
}

// eachInTarXZ stops as soon as done says so: unpacking the rest of the
// archive would take seconds for nothing.
func eachInTarXZ(archive string, done func() bool, take takeFile) error {
	f, err := os.Open(archive)
	if err != nil {
		return fileError(err, "open the archive", archive)
	}
	defer f.Close() // read only
	xr, err := xz.NewReader(bufio.NewReaderSize(f, 1<<20))
	if err != nil {
		return fileError(err, "open the archive", archive)
	}
	tr := tar.NewReader(xr)
	for !done() {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fileError(err, "read the archive", archive)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		if err := take(h.Name, func() (io.ReadCloser, error) { return io.NopCloser(tr), nil }); err != nil {
			return err
		}
	}
	return nil
}

func extractOne(rc io.Reader, dest string) (string, error) {
	part := dest + ".part"
	out, err := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return "", fileError(err, "create", part)
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, h), rc)
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(part, dest)
	}
	if err != nil {
		os.Remove(part) // ignore: cleanup after the error that is returned
		return "", fileError(err, "unpack", dest)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// installPinned downloads the pinned archive of e, unpacks its programs into
// the bin folder and records them in the state. The archive is removed
// afterwards; only the programs are kept.
func installPinned(ctx context.Context, client *http.Client, logger *slog.Logger, ts toolSet, st *toolsState, e runtimeEntry, show func(done, total int64)) error {
	if err := os.MkdirAll(ts.Dir, 0o755); err != nil {
		return fileError(err, "create the folder", ts.Dir)
	}
	zipPath := filepath.Join(ts.Dir, e.File)
	defer os.Remove(zipPath) // ignore: only the programs are kept
	f := pinnedFile{Name: e.Name, Size: e.Size, SHA256: e.SHA256}
	if err := fetchPinned(ctx, client, logger, f, e.URLs, zipPath, show); err != nil {
		return err
	}
	files, err := extractFiles(zipPath, ts.Dir, e.Extract)
	if err != nil {
		return userError(err, "Cannot unpack "+e.Name, "Try again. If it keeps failing, the log file has the details.")
	}
	st.Tools[e.Tool] = toolEntry{Version: e.Name, Files: files}
	logger.Info("installed", "tool", e.Tool, "name", e.Name)
	return nil
}
