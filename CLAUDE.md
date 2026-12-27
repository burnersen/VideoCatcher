# Instructions for AI in this project

Applies to every AI working here (`AGENTS.md` points here). This file is public: only write what anyone may read. Private notes go to `_notizen/` (not committed). Where the work stands: `PROJECT_CONTEXT.md`.

## Basis

- This project follows the **dev-starterkit** (`burnersen/dev-starterkit`, private). Kit version when created: 1.1, last compared with **3.7** (23.12.2026), template `go-wails` (left with v2: no Wails any more). Before larger work, fetch the kit, read `00-INDEX.md` and only the guides the task needs (`03` to `09`). If the kit is newer than the version above, say in one sentence what changed according to the newest entries at the top of `CHANGELOG.md`.
- **Language**: everything written into this repo is English (code, comments, commits, README, docs, release notes). The chat with the user is German, casual, without dashes. The page and the extension speak English and German; every new text needs both (`frontend/dist/i18n.js`, `extension/src/_locales`).
- First say how you understood the task, wait for an okay on anything larger.
- Commands the user runs: one complete block to copy, with a backup first and the command to undo (`01-workflow.md`).

## Profile

| | |
|---|---|
| Purpose | The successor of VideoCatcher (Windows only) for Windows and Linux, also as a server for PC and phone. A modern page and download manager for yt-dlp: catch videos from almost any site, by link or straight from the browser |
| Visibility | public (GitHub Actions cost nothing here) |
| Language of code, comments, commits, docs | English |
| Language of the user interface | German and English (switchable) |
| Platforms | Windows and Linux, x64 and ARM64: one program file each, running in the background; its page opens in the browser. Linux also as a server (`linux/setup.sh`) |
| License | GPL-3.0-only |

## Commands

```
gofmt -l .                      # must stay empty
go vet ./... && GOOS=windows go vet ./...
go test -race -count=1 ./...
node frontend/app_check.js          # the page without a browser (loads i18n.js, app.js and jobs.js)
node extension/extension_check.js   # the extension without a browser: lists, messages, manifests
node extension/player_check.js      # the same for the harder cases and recording
node e2e/run.mjs [case ...]         # the whole way with a real browser, yt-dlp and FFmpeg (see "End to end")
node extension/build.js 1.2.3       # builds extension/dist/chromium and extension/dist/firefox
bash linux/tests/setup_test.sh      # the setup of a server without changing the computer; the real one: linux/tests/server.sh (only in CI)
bash build.sh 1.2.3 [TARGET ...]    # the four programs into dist
```

Release: write `.github/release-notes/1.2.3.md`, merge, then start "Release > Run workflow" with the version (or push the tag `v1.2.3`). Program and extension have the same version, except a `-beta.N` (extension 0.100.N, see `release.yml`). `releases/latest` never leads to a pre-release.

## Structure

See the head comment in `main.go` (list of all files). `queue.go` is the download manager (one yt-dlp run per job and try), `options.go` turns the settings into yt-dlp's arguments, `toolbox.go`/`tools.go`/`ytdlp.go` fetch and check yt-dlp, FFmpeg and Deno, `intake.go` takes links from outside (format in `docs/browser-bridge.md`). Every method in `app.go` and `page.go` returns errors to the page only through `uiError` (first line message, second line hint), the technical cause goes to the log. A failure at start shows a message box (`showFatal`), never `log.Fatal`. The page is in `frontend/dist` (HTML, CSS, JS separate, no npm; `app.js` is the window, `jobs.js` the list). `logging.go`, `paths.go` and `files.go` are the same as in the kit's Go templates.

**Version 2: no Wails** (decided with the user on 27.12.2026: as stable as possible; a window of WebView2 took the program down with it, `12-troubleshooting.md` of the kit). The program runs in the background, its page is in the browser, as in CryptBridge-v2:
- `single.go`: one program per user (`run.lock`, `instance.json`); a second start hands its arguments over and opens the page. `server.go`: the page calls methods of `App` by name (`POST api/call/<Method>`, only those of `pageMethods`), events come over a WebSocket (`events.go`; after a reconnect the page asks `Initial` again, `seq`). `bridge.js` gives the page the same `window.go.main.App` as Wails did, so `app.js` and `jobs.js` stay close to the first VideoCatcher.
- Two doors. Local (`guard.go`): 127.0.0.1, a key cookie from a one-time ticket the program opens the browser with. Far (`signin.go`): only for a server, `serverAddress` on 127.0.0.1 behind Caddy with HTTPS, one password (Argon2id), and `remotepage.go` in front of `App`: paths stay in the folder of the videos, nothing touches the computer. **A new method of the page needs a thought there first.** `Initial.Service`: the program runs without a desktop, so its local page plays and saves files in the browser too.
- Any browser (beta 3, the user's wish: no token, no default browser forced on them): `peer_*.go` asks the system whose program made the connection to 127.0.0.1; the same user gets the key cookie at the plain address (`guard.go`, `fromThisUser`). `browsers*.go`: the one the program opens, or none (`showPage`, `copyAddress`). `TestPlainAddressInEveryBrowser` runs on Windows too.
- The update (beta 3, the user's wish): `appupdate.go` finds it (a pre-release looks among all releases, a finished version never goes to a pre-release), `selfupdate.go` installs it: `.new`, checksum, one start with `-version`, `.bak`, the new one with `--after-update` waits for the lock. On a server an empty file in `/var/lib/videocatcher-v2/requests` starts `linux/setup.sh helper` as root. By itself only with the tick, when nothing loads and no page is in front. `TestUpdateWithRealPrograms` (two real programs, Windows and Linux), `linux/tests/server.sh`.
- The next link while something loads (beta 4): a list from memory has only the page of its player as link, so two of them are told apart by `Job.ListMark` (`Pending` in `queue.go`), or the second one was dropped as a double. On the page only the newest look at a link counts (`looking`, `endLook` in `app.js`).
- A phone on its side (beta 5, the user missed half of the page): wide but some 350 pixels high, so a low window scrolls as a whole like a narrow one (`max-height: 600px` in `style.css`), and the row of a download goes by the width of the list (`@container jobs`). `e2e/program.mjs` looks at both ways to hold it.
- The look (beta 6, the user found it not pretty): **Download** is the one coloured button, the options are folded with a line that says what is set (`showOptionsLine`; open where there is room), a phone has a menu at the top, every download is a card, and buttons that would do nothing are hidden (`renderCounts` in `jobs.js`). After the bookmark of the iPhone the page stays (`showSent` in `send.js`): save the video right there, or go back.
- `filelinks.go`: finished videos to the device; iPhone from the home screen goes through Safari (`x-safari-`). `send.go`, `send.js`: the bookmark for iPhone, **without a key in it** (the user's wish: only they can use it; it opens the page, which asks). `logins.go`: cookies.txt by site, never given back.
- `extension.go` (beta 2, the user's wish: choose at home, the server loads): the extension sends `ping`, `check`, `add` to `POST /api/extension` of the far door, by the session of that browser, the only address that takes another origin (`fromExtension`). `deliver` in `common.js` chooses between helper and server. The login of a site stays a tick (the user's wish). Case `to-server` (`e2e/server.mjs`, Linux, Chromium and Firefox).
- Linux: `tray_other.go` (fyne systray, no cgo), notifications, sleep and staying awake over D-Bus (`desktop_other_test.go` plays the desktop), `install_other.go` (`install`, `setup`, `uninstall`), `linux/setup.sh` (modelled on CryptBridge-v2's; its line goes to the very top of the Caddyfile, or CryptBridge-v2's setup would write the file anew, which looks at the first line).
- Own names everywhere (`appinfo.go`: folders, scheme `videocatcher-v2://`, helper, extension IDs), so both VideoCatchers can be installed; `oldsettings.go` takes the old settings over on a click. `plugin/` and `repair/` are the same as in VideoCatcher, byte for byte: a change goes into all of them.

**The program, since when** (up to 0.13 in VideoCatcher; where it says window, it is the page now):
- 0.3.0: `speed.go`, the speed slider, a small proxy on 127.0.0.1 only with a password per start that only yt-dlp gets (`--proxy`); the only open port. `names.go` tidies file names, `afterall.go` does "when all are done", `tray_windows.go` the icon (plain Win32). Paused jobs keep their parts in `partial\<job>`.
- 0.5.0: a job whose site could not be reached waits and tries again (`retryDelays`; which errors: `again` at the rule in `ytdlp_errors.go`). `notify.go`, `appupdate.go` (only a note with a link), `awake` in `power_*.go`. `OpenFile` gives only video and audio files to Windows (`playable`).
- 0.6.0: headers of the real request (`headers.go`, `splitHeaders`, the same list of exceptions as in `common.js`, a check compares both): the User-Agent stays with the job, all others are logins like cookies: a file in the cookie folder, read with `--config-locations`, never a command line, the list or the log.
- 0.10.7: a link can be made for one User-Agent and one `Accept-Language` only (`Job.Language`, `withBrowser` in `common.js`, the cases `bound` and `bound-early`; the test browser speaks German on purpose, in English it hides the fault).
- 0.10.8: a bare file name after `title`, `name`, `content` and the like is a name, no link (`RE_NAMED` in the plugin, the case `page-title`). Cookies of an embedded player: the one kept for the page of the tab counts (`inOrder` in `common.js`), as in CryptBridge-v2. Measured in Chromium and Firefox; on an http test page Firefox leaves cookies marked Secure out. Some hosts bind a link to the internet address: in a test the browser and the program need the same way out, or every link gets a 403.
- 0.10.9 (the user's wish: faster than 4 times, without gaps, and recording as the first button): `ahead.js` plans, `content.js` moves the picture to just before the end of what is loaded, `page.js` (`drop`) lets the start be loaded again when the picture gets better. Tried with hls.js, shaka, dash.js and video.js in Chromium and Firefox. **Never past the end of what is loaded, and nothing is loaded twice when the pieces do not say their own time** (`raw`: MPEG-TS, which Playwright's Chromium takes and shaka then prefers: the film was broken there). A page in the background has slow timers, the events of a video are not slowed: both drive it. Cases `record-fast`, `record-resume`, `record-better`, `record-back`.
- 0.10.10: the picture stays a third of what the player loads ahead before the end (`reach`, 2 to 10 s; 2 s were gone at every part a slow site was late with), and a player that knows the length before its first part is not taken for a file any more (it played 4 times as fast for the whole recording). Measured with JW Player on a site that slows one connection down after about 90 MB. Case `record-slow`. The popup says that Download is quicker when a video was found.
- 0.10.11 (the user's film stuttered on every device; since 0.13.0 `repair/order.go`): proves from the packets, without decoding, that a film lost the order of its pictures (an MP4 without `ctts`: by the container every picture is shown when it is stored, by the pictures themselves not) and gives the times back with FFmpeg's filter `dts2pts`, without encoding; `mend.go` does it after a download, only on proof, and puts the copy in place only when it is whole. Case `file-disorder`.
- 0.13.0 (the user's wish: check and repair files and folders, in all three programs): `repair/` finds nine faults (`Fault` in `repair.go`), each proved from the times of the packets, the sound and what the codec itself says (`look.go`), and puts seven right without encoding; every copy is looked at again (`Check`). **No program needs another one for it** (the user's wish): VideoCatcher-v2, CryptBridge-v2 (`internal/repair`) and ShrinkForge (`shrinkforge/repair`) each carry the whole folder. **Whoever changes it compares first (`bash repair/compare.sh`, `--take` takes a newer copy), raises the version afterwards (`--seal`) and takes it over in the other two in the same work, with their tests**; `TestCopyIsSealed` and a line in the CI notice when that was forgotten. A new fault gets a film in `real_test.go` first, and the sound films there must stay without a finding. `repairs.go`, `frontend/dist/repair.js`: the window "Repair videos", a new file beside the original, always. "When all are done" and staying awake count these repairs too (`working` in `app.go`).
- 0.11.0 (the user's wish: a ranking by quality, checked whether it can be downloaded): `extension/src/quality.js` (pure, no browser API: which links are one film, its qualities, the order, `choose`, `toCheck`) is only for the popup; **the list of `background.js` and its order stay as they were** (`items[0]` is what the context menu and the tests send). `check.go` and `extension/src/check.js`: the check is a download that ends after the first parts, by the same `Job.plan` and `nextWay`. **It must never use up a link that opens once** (`toCheck`, case `check-once`). `ways.go`: `nextLink`, more links of the same video (`Job.Others`) before the page. `peekConfig`: the helper reads the settings and never writes them. An older program answers `ping` without `can`; then the popup leaves check, height and others out. Tested through the real popup: `send: "popup"`, cases `check-pick`, `check-no`, `check-once`, `next-link`.
- 0.12.0 (the user's wish: long recordings that look after themselves, one film in the end): the recording survives a new page of the same address (`newPage` in `recorder.js`, the memory of `ahead.js` goes back to `content.js`; for the program a new `source`, `sameVideo` puts it together; `inOrder` keeps the better picture when `Again` differs, the later one within one player as before). `care` in `ahead.js`: reload a player that hangs, start again what the site paused, **never what the user paused**. `pace`: the speed of what cannot jump; the slider (`recordLimit`) is only the upper limit. A part that is missing: `partial`, the pieces stay a day (`recordReady`), `continueRecorder` renames them first, `takePlace` puts the longer film in the place of the shorter. Cases `record-hang`, `record-asks`, `record-rest`, `record-watch` (`run.mjs` shortens the waiting times of `ahead.js` in its own copy).
- 0.7.0: sites behind a bot check: `--impersonate` (`AsBrowser`, `browserTarget`); the message at the end is built from the lines of all tries (`explainEnd`). 0.10.3: the last try answers like another browser (`OtherBrowser`, `otherTarget`, the case `page-check`).
- 0.8.0: a list built in memory (`memlist.go`, `writeList`): only web links and files written for this job come out, everything else is refused; only such a job gets `--enable-file-urls`. It never takes a key out of a player (`errListKey`); locked parts are noticed (`peekPart`, `looksLocked`).
- 0.10.0 (the user's wish: a universal downloader):
  - `ways.go`: what a job tries after a failure, each once, in the order of `nextWay`: leave missing parts out (`SkipGaps`; `partsWatch` stops yt-dlp after three 404 for one part, at most 1 of 20 parts may be missing), answer like a browser, the player's own copy of the list (`ListLater`, `UseList`, `writeKnownLists`; a live list is never used), the page the video was found on (`ViaPage`), another quality (`CheckFormats`).
  - `plugin/` (package `plugin`, since 0.10.1 also used by CryptBridge-v2, by version: the rules for reading a page are kept here only) and `plugin.go`: a yt-dlp plugin that overrides the generic extractor and looks closer at pages of sites yt-dlp has no reader for (scripts, packed scripts, player settings, frames; limits at the top of the file); written into the data folder at every start, handed over with `--plugin-dirs`. A page on the internet never leads it into the own network (`leads_inside`, `e2e/plugin_check.py`). `videocatcher_resume.py` beside it (0.10.2) puts right what yt-dlp notes about a stopped download with several parts at a time (`-N`): without it about one resumed film in six lacks parts or has some twice (`e2e/resume_check.py`, weekly in "Live test" with the newest yt-dlp). `videocatcher://pair?v=&a=` (`pairLink`) is only for the plugin: picture and sound in two files; `checkURL` lets it in from nowhere.
  - `keep.go`: a stopped or broken live stream becomes a finished file (`keepParts`, `joinParts`); what is a page instead of a video is thrown away (`notMedia`, `dropPages`).
  - `record.go`, `mediaparts.go`: recordings. The helper writes them (`recordings\<id>\`, one file per track and `index.jsonl`), the job sorts fragments (MP4) and clusters (WebM) by time, drops doubles, handles a change of quality and joins with FFmpeg. A recording stays until its film is made, one without a job goes after 24 h (`removeOrphans`). 0.10.6: an advert in the place of the film neither ends a recording (`hasAll` in `page.js`) nor cuts it in two (`sameVideo`, by the length the player says).
  - Same name at the same time: yt-dlp says the file before it loads (`VCNAME`), `nameTaken` gives the second job a name with a number and starts it again (`clash`); `takeFromTemp` rescues a film that was done first and found its name taken. `onSecondInstance` returns at once, or many starts at the same moment freeze the window. `yt-dlp.exe` prints in the code page of Windows unless it gets `--encoding utf-8`.
  - `--print` makes yt-dlp quiet: `--no-quiet` in `options.go` brings back the lines `partsWatch` reads.

**The extension** (`extension/src`, Manifest V3, one code base, `build.js` makes the two versions) talks over native messaging with `videocatcher-v2.exe` itself (`nativehost.go`, no window). Table of what sees what: `docs/browser-bridge.md`.
- `background.js` sees the requests, `page.js` runs in the page itself (world `MAIN`) and reads what `fetch` and `XMLHttpRequest` bring, `content.js` reads the markup and passes everything on. What comes from a page is input from outside: checked in `pageItems` and `pageTexts` (`common.js`). Scripts loaded together share one global namespace: `common.js` and `recorder.js` keep everything in a function.
- `page.js` has one core (`core(win, tell)`) for the page, its own frames (`watchFrames`) and workers made from memory (the core is put in front of their script). It must never break a page: every hook calls the original first or in any case, errors are swallowed.
- `popup.js` shows videos (`quality.js`), not links; `check.js` runs in the background and asks the helper.
- `messageFor` in `common.js` builds what is sent, for the popup, the context menu and the end to end test alike.
- `ahead.js` (0.10.9) runs beside `content.js` and only decides (`next`), it touches nothing: `player_check.js` plays whole films through it.
- `recorder.js`: one helper connection per recording, state for the popup in `rec:<tab>`. `page.js` copies what goes into `SourceBuffer.appendBuffer` (and whole films from a `blob:`). **Copy protection ends a recording and throws it away; this stays so.**
- The Chrome ID hangs on `key` in the manifest (`TestExtensionIDMatchesKey`).

## End to end

`e2e/site.mjs` has one case per way a site hides its video; each says what is sent and what the film must be (length, lines, sound), and the film is decoded to its last picture. Linux: `YTDLP=<yt-dlp with curl_cffi> E2E_DIR=<folder> node e2e/run.mjs [case ...]`, `E2E_MAX` ends it after so many seconds; four cases run at a time, several runs side by side need folders of their own. `E2E_FIREFOX=<firefox>` does the same with a real Firefox (0.10.6, `e2e/browser.mjs`: Marionette instead of Playwright, the extension loaded for the run, unsigned): **what works in Chromium says nothing about Firefox**, there every recording was empty until 0.10.6 (a content script may not read an `ArrayBuffer` of the page, only a copy). `e2e/program.mjs` starts the real program (Windows: `E2E_EXE`), with its own downloads of yt-dlp and the rest, and uses its page in the test browser. Case `lost-page`: the browser is killed in the middle, the download goes on. The workflow runs once per pull request, and only when the program or the extension changed (the user's wish of 23.12.2026: no tests twice, none for texts). **A new way a site hides its video gets a case here first, then the fix.**

## Deliberate exceptions from the kit

- **S4, yt-dlp without a pinned checksum** (`check-project.sh` reports it as a warning): yt-dlp must be new or sites stop working. So the newest stable version is taken, but only when its checksum list is signed with the built-in yt-dlp key (fingerprint in `ytdlp.go`) and the file matches the list. `ytdlp.go`, `pgp.go`, `tools_test.go`. FFmpeg and Deno are pinned in `runtime.json` as usual.

## Live test

`live_test.go` fetches the real programs and does a real download. It runs only with `VIDEOCATCHER_TEST_LIVE=1`, in the workflow "Live test" on GitHub (by hand, weekly, and on changes to the download parts), never in a cloud session.

## Open

- YouTube and the other sites yt-dlp has readers for depend on yt-dlp alone; the end to end test covers sites without a reader.
- Not covered on purpose: DRM, keys a player keeps to itself (recording works for those that are not DRM).
- Firefox is tested end to end on Linux only (the extension is the same on Windows, the helper is tested there with Chromium).
- An iPhone is tested in WebKit's size only, never on a real one.

## Before every commit

Go through the checklists of `03` to `09` in the kit, at least: gofmt empty, vet and tests green, no new `_ =` without a comment, no secrets and private paths, README, MANUAL and release notes updated when something changes for users. Then `bash <kit>/tools/check-project.sh .`

## The kit learns along

If something comes up that helps other projects too (a bug that can come back, a good solution, a library with a good or bad result, a build trick, a better rule), add it to the kit right away, without asking, and tell the user afterwards in one sentence what went in. Append only, never reload whole files: `21-kit-learns.md` of the kit.
