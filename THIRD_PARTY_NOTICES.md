# Third-party software

## Libraries built into the program

The Go libraries in [`go.mod`](go.mod) and their licenses, read from the
LICENSE file of each project on 2026-12-27. Their license texts are in their
source code; the Go module cache (`go mod download`) has them all.

| Library | License |
|---|---|
| `fyne.io/systray` (Linux) | Apache-2.0 |
| `github.com/burnersen/ShrinkForge/shrinkforge` (package `namen`) | GPL-3.0-only |
| `github.com/coder/websocket` | ISC |
| `github.com/godbus/dbus/v5` (Linux) | BSD-2-Clause |
| `github.com/makiuchi-d/gozxing` | MIT |
| `github.com/ulikunitz/xz` | BSD-3-Clause |
| `golang.org/x/crypto` | BSD-3-Clause |
| `golang.org/x/sys` | BSD-3-Clause |
| `golang.org/x/term` | BSD-3-Clause |
| `golang.org/x/text`, `golang.org/x/xerrors` | BSD-3-Clause |
| `rsc.io/qr` | BSD-3-Clause |

## Programs VideoCatcher-v2 downloads

Not part of the program itself. They are downloaded from their own projects
(or an unchanged copy in a release of VideoCatcher or CryptBridge-v2) when they
are needed, and run as separate programs.

| Program | License | Source |
|---|---|---|
| [yt-dlp](https://github.com/yt-dlp/yt-dlp), newest stable release | Unlicense | https://github.com/yt-dlp/yt-dlp |
| FFmpeg, build by [gyan.dev](https://github.com/GyanD/codexffmpeg) (Windows x64) and [BtbN](https://github.com/BtbN/FFmpeg-Builds) (all others), version in [runtime.json](runtime.json) | GPL-3.0-or-later | the `source` and `build` links in [runtime.json](runtime.json) |
| [Deno](https://deno.com), version in [runtime.json](runtime.json) | MIT | https://github.com/denoland/deno |
