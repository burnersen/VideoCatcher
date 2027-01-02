// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// Choosing a folder or videos on the page. A browser cannot give the page a
// path of the disk, so the program lists the folders itself. The page of
// this computer sees what its user sees; a page from another device only
// the folder of the downloads and what is below (remotePage).

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/burnersen/VideoCatcher/repair"
)

const maxListed = 2000 // entries shown of one folder; more nobody looks through

// FolderEntry is one folder or video.
type FolderEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// FolderView is one opened folder.
type FolderView struct {
	Path    string        `json:"path"`
	Parent  string        `json:"parent"` // "" at the top
	Folders []FolderEntry `json:"folders"`
	Files   []FolderEntry `json:"files"`
	Places  []FolderEntry `json:"places"` // where to begin: home, downloads, drives
	More    bool          `json:"more"`   // not everything is shown
}

// Browse opens a folder; "" or one that does not exist: the nearest above
// it, at last the folder of the downloads. videos: also list the videos.
func (a *App) Browse(dir string, videos bool) (FolderView, error) {
	return a.browse(dir, videos, "")
}

func (a *App) browse(dir string, videos bool, root string) (FolderView, error) {
	if dir == "" || !filepath.IsAbs(dir) {
		dir = a.downloadDir()
	}
	dir = filepath.Clean(dir)
	for !isDir(dir) && filepath.Dir(dir) != dir {
		dir = filepath.Dir(dir)
	}
	if root != "" && !within(root, dir) {
		dir = root
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return FolderView{}, a.uiError(userError(err, "This folder cannot be opened", dir))
	}
	v := FolderView{Path: dir, Folders: []FolderEntry{}, Files: []FolderEntry{}, Places: places(root)}
	if up := filepath.Dir(dir); up != dir && (root == "" || dir != filepath.Clean(root)) {
		v.Parent = up
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "$") {
			continue
		}
		p := filepath.Join(dir, name)
		if len(v.Folders)+len(v.Files) >= maxListed {
			v.More = true
			break
		}
		switch {
		case e.IsDir() || e.Type()&os.ModeSymlink != 0 && isDir(p):
			if root != "" && !within(root, p) {
				continue // a link that leads out
			}
			v.Folders = append(v.Folders, FolderEntry{Name: name, Path: p})
		case videos && e.Type().IsRegular() && repair.Known(name):
			var size int64
			if fi, err := e.Info(); err == nil {
				size = fi.Size()
			}
			v.Files = append(v.Files, FolderEntry{Name: name, Path: p, Size: size})
		}
	}
	for _, list := range [][]FolderEntry{v.Folders, v.Files} {
		sort.Slice(list, func(i, k int) bool { return strings.ToLower(list[i].Name) < strings.ToLower(list[k].Name) })
	}
	return v, nil
}

// MakeFolder makes a folder below parent and opens it.
func (a *App) MakeFolder(parent, name string) (FolderView, error) {
	return a.makeFolder(parent, name, "")
}

func (a *App) makeFolder(parent, name, root string) (FolderView, error) {
	name = strings.TrimSpace(name)
	if o := (DownloadOptions{FileName: name}); name == "" || strings.HasPrefix(name, ".") || o.checkFileName() != nil {
		return FolderView{}, a.uiError(userError(errors.New("folder name"), "This is not a name for a folder", `Letters, digits, spaces, - and _ work everywhere.`))
	}
	if !filepath.IsAbs(parent) || root != "" && !within(root, parent) {
		return FolderView{}, a.uiError(errOutside(parent))
	}
	dir := filepath.Join(parent, name)
	if err := os.Mkdir(dir, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
		return FolderView{}, a.uiError(fileError(err, "create the folder", dir))
	}
	return a.browse(dir, false, root)
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// places are the folders to begin with; a page with a root has only that.
func places(root string) []FolderEntry {
	if root != "" {
		return []FolderEntry{{Name: filepath.Base(root), Path: filepath.Clean(root)}}
	}
	var out []FolderEntry
	add := func(p string) {
		if p != "" && isDir(p) {
			out = append(out, FolderEntry{Name: p, Path: p})
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		add(home)
	}
	add(systemDownloads())
	if runtime.GOOS == "windows" {
		for c := 'C'; c <= 'Z'; c++ {
			add(string(c) + `:\`)
		}
		return out
	}
	add("/")
	for _, pattern := range []string{"/media/*/*", "/run/media/*/*", "/mnt/*"} {
		found, _ := filepath.Glob(pattern) // ignore: the patterns are constant
		for _, p := range found {
			add(p)
		}
	}
	return out
}

// within says whether p is root or below it, also after following links.
// What does not exist yet is judged by the nearest folder that does.
func within(root, p string) bool {
	if root == "" || !filepath.IsAbs(p) {
		return false
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	p = filepath.Clean(p)
	rest := ""
	for {
		real, err := filepath.EvalSymlinks(p)
		if err == nil {
			p = filepath.Join(real, rest)
			break
		}
		if !errors.Is(err, os.ErrNotExist) || filepath.Dir(p) == p {
			return false
		}
		rest = filepath.Join(filepath.Base(p), rest)
		p = filepath.Dir(p)
	}
	rel, err := filepath.Rel(realRoot, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func errOutside(p string) error {
	return userError(errors.New("outside of the folder for downloads: "+p), "Only the folder of the downloads can be used from here", "Choose a folder below it.")
}
