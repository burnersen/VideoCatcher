// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2027 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// goOnAs starts the program under its new file name with the arguments of
// this start. It waits for the lock, which this process no longer takes.
func goOnAs(exe string, args []string) error { return startDetached(exe, args...) }

// moveStartMenu: on Windows the program makes no entry itself (moveShortcuts
// follows those the user made).
func moveStartMenu(string) error { return nil }

// moveShortcuts points the shortcuts of this user (desktop, start menu, task
// bar) from the program file of before to the one of today. Windows would
// look for a renamed file itself, but not find this one: the update had put
// it in the place of another.
func moveShortcuts(from, to string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", shortcutScript)
	cmd.Env = append(os.Environ(), "VC_FROM="+from, "VC_TO="+to, "VC_OLD_NAME="+oldName, "VC_NAME="+displayName)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}

// A shortcut one named oneself keeps its name; one with the old name in it
// gets the one of today, unless there is such a file already.
const shortcutScript = `$ErrorActionPreference = 'Stop'
$shell = New-Object -ComObject WScript.Shell
$places = @([Environment]::GetFolderPath('Desktop'), [Environment]::GetFolderPath('Programs'),
  ($env:APPDATA + '\Microsoft\Internet Explorer\Quick Launch'))
$failed = 0
foreach ($place in $places) {
  if (-not $place -or -not (Test-Path -LiteralPath $place)) { continue }
  foreach ($file in Get-ChildItem -LiteralPath $place -Filter *.lnk -Recurse -File -ErrorAction SilentlyContinue) {
    try {
      $link = $shell.CreateShortcut($file.FullName)
      if ($link.TargetPath -ne $env:VC_FROM) { continue }
      $link.TargetPath = $env:VC_TO
      if ($link.IconLocation -like ($env:VC_FROM + ',*')) { $link.IconLocation = $env:VC_TO + ',0' }
      $link.Save()
      $name = $file.Name -replace [regex]::Escape($env:VC_OLD_NAME), $env:VC_NAME
      if ($name -ne $file.Name -and -not (Test-Path -LiteralPath (Join-Path $file.DirectoryName $name))) {
        Rename-Item -LiteralPath $file.FullName -NewName $name
      }
    } catch { $failed = 1 }
  }
}
exit $failed
`
