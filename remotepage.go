// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// The page of another device (signin.go): the same as the one of this
// computer, except that its paths stay inside the folder for downloads and
// that it can do nothing to the computer itself.

import "path/filepath"

type remotePage struct{ *App }

// root is the folder a page from afar may use: serverFolder, else the
// folder of the downloads.
func (p remotePage) root() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cfg.ServerFolder != "" {
		return p.cfg.ServerFolder
	}
	return p.downloadDirLocked()
}

// fit checks what a download from afar may ask for.
func (p remotePage) fit(o *DownloadOptions) error {
	if o.OutputDir == "" {
		o.OutputDir = p.root()
	}
	if !within(p.root(), o.OutputDir) {
		return p.uiError(errOutside(o.OutputDir))
	}
	return nil
}

func (p remotePage) Initial() Initial {
	st := p.App.Initial()
	st.Remote, st.CanWatch, st.Space = true, false, p.Space()
	st.Choices.AfterAll = []string{"none"}
	st.LogFile, st.ConfigFile, st.Address, st.Browsers = "", "", "", nil
	return st
}

func (p remotePage) Preview(probeID string, o DownloadOptions) (string, error) {
	if err := p.fit(&o); err != nil {
		return "", err
	}
	return p.App.Preview(probeID, o)
}

func (p remotePage) Add(link string, o DownloadOptions, title string) (Job, error) {
	if err := p.fit(&o); err != nil {
		return Job{}, err
	}
	return p.App.Add(link, o, title)
}

// AddList: every link by way of Add, so the folder of the usual options has
// to be inside as well.
func (p remotePage) AddList(links []string) ListAdded {
	p.mu.Lock()
	o := p.cfg.Defaults
	o.OutputDir = p.downloadDirLocked()
	p.mu.Unlock()
	return addAll(links, o, p.Add)
}

func (p remotePage) SetAfterAll(action string) (AfterAllState, error) {
	if action != "none" {
		return p.after.State(), p.uiError(errOnlyHere)
	}
	return p.App.SetAfterAll(action)
}

func (p remotePage) SaveSettings(s Settings) error {
	if s.DownloadDir != "" && !within(p.root(), s.DownloadDir) {
		return p.uiError(errOutside(s.DownloadDir))
	}
	p.mu.Lock()
	if s.DownloadDir != p.cfg.DownloadDir && p.cfg.ServerFolder == "" {
		// The folder for downloads is the limit itself until a folder is
		// set for the server: from afar it does not move.
		p.mu.Unlock()
		return p.uiError(errOnlyHere)
	}
	s.WatchClipboard, s.Browser = p.cfg.WatchClipboard, p.cfg.Browser
	p.mu.Unlock()
	return p.App.SaveSettings(s)
}

func (p remotePage) Browse(dir string, videos bool) (FolderView, error) {
	return p.browse(dir, videos, p.root())
}

func (p remotePage) MakeFolder(parent, name string) (FolderView, error) {
	return p.makeFolder(parent, name, p.root())
}

func (p remotePage) RepairAdd(paths []string) ([]RepairItem, error) {
	for _, f := range paths {
		if !within(p.root(), filepath.Clean(f)) {
			return nil, p.uiError(errOutside(f))
		}
	}
	return p.App.RepairAdd(paths)
}

var errOnlyHere = userError(nil, "This can only be changed on the computer itself", "")

// SpaceState is the room on the disk of the downloads.
type SpaceState struct {
	Free  int64 `json:"free"`
	Total int64 `json:"total"` // 0: not known
}

func (a *App) Space() SpaceState {
	dir := a.downloadDir()
	for !isDir(dir) && filepath.Dir(dir) != dir {
		dir = filepath.Dir(dir)
	}
	free, total, err := diskSpace(dir)
	if err != nil {
		return SpaceState{}
	}
	return SpaceState{Free: free, Total: total}
}
