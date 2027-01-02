// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// The words of the icon in the notification area and of its messages. They
// come from the page, in its language, and are kept for the next start,
// which may be without a page (with the computer, or by the extension).

import (
	"encoding/json"
	"log/slog"
	"path/filepath"
)

// TrayTexts come from the page.
type TrayTexts struct {
	Open         string `json:"open"`         // menu: open the page
	Copy         string `json:"copy"`         // menu: copy the address of the page
	Quit         string `json:"quit"`         // menu: quit VideoCatcher
	Running      string `json:"running"`      // tooltip while downloads run, "{n}" is their number
	BalloonTitle string `json:"balloonTitle"` // at the first start: the program is here from now on
	BalloonText  string `json:"balloonText"`
	AddressTitle string `json:"addressTitle"` // the address was copied
	AddressText  string `json:"addressText"`  // "{a}" is the address
	// Without a browser to open: the countdown of "when all are done" runs.
	CountdownTitle string `json:"countdownTitle"`
	CountdownText  string `json:"countdownText"`
	// What happened while no page was in front (notify.go): "{d}" downloads
	// done, "{f}" failed, "{t}" the title of the one that failed.
	AllDoneTitle string `json:"allDoneTitle"`
	AllDoneText  string `json:"allDoneText"`
	AllDoneBad   string `json:"allDoneBad"` // the text when some failed
	FailedTitle  string `json:"failedTitle"`
	FailedText   string `json:"failedText"`
	AddedTitle   string `json:"addedTitle"`  // a link from the browser; the text is its title
	ThereTitle   string `json:"thereTitle"`  // the folder has a video of this name; the text is the file
	CopiedTitle  string `json:"copiedTitle"` // a copied link; the text is the link
}

func trayTextsFile(dataDir string) string { return filepath.Join(dataDir, "traytexts.json") }

func loadTrayTexts(dataDir string) (TrayTexts, bool) {
	raw, err := readLimited(trayTextsFile(dataDir), 16<<10)
	t := defaultTrayTexts()
	if err != nil || json.Unmarshal(raw, &t) != nil {
		return TrayTexts{}, false // the first start, or broken: the page sends them again
	}
	return t, true
}

func saveTrayTexts(dataDir string, t TrayTexts, logger *slog.Logger) {
	if old, ok := loadTrayTexts(dataDir); ok && old == t {
		return
	}
	raw, err := json.Marshal(t)
	if err == nil {
		err = writeFileAtomic(trayTextsFile(dataDir), raw, 0o644)
	}
	if err != nil {
		logger.Warn("words of the icon not saved", "err", err)
	}
}
