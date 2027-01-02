<div align="center">

# VideoCatcher

**English** · [Deutsch](README.de.md)

### Catch videos from almost any site

**A modern page and download manager for [yt-dlp](https://github.com/yt-dlp/yt-dlp).** Paste a link, pick quality and subtitles, and watch the queue. One file for Windows or Linux, or a server of your own for all your devices. VideoCatcher fetches yt-dlp itself and keeps it up to date.

[![CI](https://github.com/burnersen/VideoCatcher/actions/workflows/ci.yml/badge.svg)](https://github.com/burnersen/VideoCatcher/actions/workflows/ci.yml)
[![Windows x64 | ARM64](https://img.shields.io/badge/Windows-10%2F11%20x64%20%7C%20ARM64-0078D6?logo=windows)](#-requirements)
[![Linux x86_64 | ARM64](https://img.shields.io/badge/Linux-x86__64%20%7C%20ARM64-E95420?logo=linux&logoColor=white)](#-requirements)
[![Made with Go](https://img.shields.io/badge/Made%20with-Go-00ADD8?logo=go)](MANUAL.md#-building-it-yourself)
[![License: AGPLv3](https://img.shields.io/badge/License-AGPLv3-blue)](#-license)
**[⬇️ Download the latest release](https://github.com/burnersen/VideoCatcher/releases/latest)** · **[☕ Buy me a coffee](https://ko-fi.com/burnersen)**

*Free for everyone, at home or at work. Open source under the [AGPLv3](#-license).*

<img src="docs/screenshot.png" alt="The page of VideoCatcher: a field for the link at the top, below it the table of the downloads with size, progress and speed, the running ones first, and the speed slider at the bottom" width="860">

<sub>The real page, with made-up example downloads.</sub>

</div>

> 💜 **Using VideoCatcher and happy with it?** A ⭐ on GitHub is the easiest way to let me know,
> and it does more than you'd think: stars are how small projects like this one qualify for
> free code signing, which makes the Windows warning go away for everyone. Or
> [tell me what you use it for](https://github.com/burnersen/VideoCatcher/issues/new), I read every message.
> Thanks for being here!

---

> **New name:** up to 1.0.0-beta.29 this program was called **VideoCatcher-v2**. It is VideoCatcher now, and **Update now** on its page takes
> everything along: settings, list, logins and password, on a PC and on a server. Only the browser extension has to be installed once
> more ([what to do](MANUAL.md#-from-videocatcher-v2)). It also takes the place of the first VideoCatcher (up to 0.13), which goes on as
> [VideoCatcher-v1](https://github.com/burnersen/VideoCatcher-v1) without new versions.

## ⚡ 30 seconds, no manual

1. Get the program for your system from the [latest release](https://github.com/burnersen/VideoCatcher/releases/latest), a single file:
   - **Windows:** `videocatcher.exe` (`videocatcher-arm64.exe` for Windows on ARM). Start it.
   - **Linux desktop:** one command, as your normal user:
     ```bash
     curl -fLo videocatcher https://github.com/burnersen/VideoCatcher/releases/latest/download/videocatcher-linux-$(uname -m) && chmod +x videocatcher && ./videocatcher install
     ```
   - **Linux server,** used from every device: [docs/server.md](docs/server.md).
2. The page opens in your browser. On the first start VideoCatcher fetches yt-dlp, FFmpeg and Deno (100 to 330 MB, once).
3. Paste a link, VideoCatcher looks by itself what is there. Then click **Download**. The video lands in `VideoCatcher` in your folder for downloads.

## ✨ What it does

- **Almost any site:** everything [yt-dlp supports](https://github.com/yt-dlp/yt-dlp/blob/master/supportedsites.md), from YouTube to small video portals, including videos you only see when logged in (with the logins of your browser).
- **See before you download:** title, length, every format with its size, subtitles in all languages, the entries of a playlist, and the exact file name it will get.
- **The settings that matter, in plain words:** quality (best, 4K to 360p, audio only), file format, audio format and quality, subtitles (in the video, as a file, or both), playlists (all or only some entries), file name patterns or a name of your own for one video, cover picture, chapters, YouTube sponsor segments, speed limit.
- **A real download manager:** a table with size, progress, speed and time left, several downloads at the same time, stop and try again (one, or all failed ones together), put a waiting download in front with **Next**, and the list survives a restart. The title of the browser tab shows how far the downloads are.
- **The list in the order you think in:** the download that began first is always at the very top, what waits comes below it, and of the finished ones the newest is first. Click a column (on a phone **Sort**) to sort by name, size, site or state instead; what is loading stays on top. The tabs show only what is loading, waiting, finished or failed, and the search finds the rest.
- **Several at once:** tick downloads and pause, continue, save or remove them together with the buttons above the list.
- **What you downloaded, one click away:** a finished download shows its size, how long it took and when it ended. **Play** opens it, **Show in folder** finds it, a playlist lists all its files, and a click on the site's name copies the link.
- **Reads pages yt-dlp does not know:** for a site yt-dlp has no reader of its own for, VideoCatcher looks closer at the page: links in its scripts and settings (also packed ones), its embedded players, and what those load.
- **More than one way to a video:** a link that is refused is not the end. VideoCatcher answers like a browser, uses the player's own copy of the stream list, takes the next link of the same video when the browser knew more than one, looks for another quality, or goes to the page the video was found on, one after the other, and says what it is trying.
- **Streams with a hole:** when a few parts of a stream are gone on the server, the video is saved without them and the page says so.
- **Live streams:** **Stop and save** keeps what was recorded so far as a finished file, also when the stream breaks off.
- **Repairs videos, without converting them:** a download that comes with a fault, for example pictures in the wrong order (it stutters on every device), a wrong speed (picture and sound drift apart) or marks an iPhone shows no picture for, is repaired by itself. **Repair videos** at the top does the same for videos you already have, single ones or whole folders: it says what is wrong with each, and writes the repaired one as a new file beside it. Nothing of the quality is lost, and yours stays as it is.
- **Tries again by itself:** when the connection drops, a download waits half a minute, then two minutes, and goes on with what it has, instead of failing at once. Trouble with the video itself (login, DRM, deleted) is not tried again.
- **Playlists that are not perfect:** when single videos of a playlist cannot be loaded (private, deleted, blocked), the playlist is still done, says how many are missing and why.
- **Stays awake:** while downloads run or wait, the computer does not go to sleep by itself. You can still send the PC to sleep.
- **Pause and continue:** pause a download (or all of them) and continue it later where it stopped, also after a restart. Quitting VideoCatcher during a download pauses it; it goes on at the next start. Whether a half download can be continued depends on the site; if a link has expired, the download starts again from the beginning.
- **Speed slider, always in view:** at the bottom of the page, 1 to 100 % of your line, for all downloads together, and it works at once, also on downloads that are running. 100 % is the fastest speed VideoCatcher measured while there was no limit ([how it works](MANUAL.md#-what-it-does-on-the-network)).
- **Keeps running without its page:** VideoCatcher is a program in the background, the page in your browser only shows it. Close the page, or let the browser crash: the downloads go on. The icon in the notification area (or starting VideoCatcher again) brings the page back. The page also opens in every browser of yours on this computer at `http://127.0.0.1:47924/`, as a bookmark too. In the settings you choose which browser a click on the icon opens, or none (then it copies the address). While no page is in front, the icon tells you when a download failed and when all are done.
- **On a server, for every device:** a Linux server can run VideoCatcher day and night, reached from PC and phone at a name of your own, over HTTPS and with a password, if you like also with a code from your phone (2FA) or simply with Face ID, a finger or Windows Hello (passkey). A finished video goes to the device you are holding with **To this device**, or plays right there ([how it works](docs/server.md)).
- **The phone with the address of the server:** connect your phone to your server with one QR code (WireGuard), so links that count for one internet address only can be loaded too. Off until you use it.
- **From the iPhone:** a button in Safari (with the free app Userscripts), the share menu or a bookmark sends the page you are on, with the videos it can see there, to your server. It holds no password.
- **Logins of sites:** give VideoCatcher the cookies of a site once (pasted, or as a file), and it uses them for downloads from that site only.
- **When all are done:** quit VideoCatcher, put the computer to sleep, hibernate or shut it down, after a 60 second countdown you can cancel. It holds for this run only.
- **Tidy file names:** letters and digits stay, everything else becomes a dot, never two in a row: `Holiday 2026 (Part #2) - Sea.mp4` becomes `Holiday.2026.Part.Nr2.Sea.mp4`. Letters of every script stay. Subtitles and cover pictures next to the video are renamed with it. On by default, one tick to turn it off.
- **Drag and drop, or Ctrl+V:** drag a link onto the page, or press Ctrl+V anywhere in it. One link is looked up, several open as a list with ticks, up to 200 at once (also with the button **List of links**), and load with your saved standard; dropped `.txt` files with links and Internet shortcuts (`.url`) work too. A link that is already in the list is named before it is added a second time.
- **yt-dlp stays up to date by itself,** and safely: a new yt-dlp is only used if its release is signed by the yt-dlp release key built into VideoCatcher. 
- **VideoCatcher itself too, with one click:** when a newer version is out, the page says so at the top, with **Update now**. The file is checked against the checksums of the release and started once before it takes the place of the old one, which stays beside it as `.bak`. On a server it is the same button. With the tick **Install new versions of VideoCatcher by itself** it needs no click: it then updates when nothing is loading and no page is in front. The browser extension is not part of this; the release says when it needs a new one.
- **Errors in plain words:** "The site only shows this video to logged-in users" instead of a Python traceback, with what to do about it. What yt-dlp said is one click away, and **Copy details** puts everything a bug report needs into the clipboard.
- **Straight from the browser:** the VideoCatcher extension for Firefox, Chrome and Edge sees which videos a page loads, also inside embedded players, says in which quality they are and whether they can be downloaded, and sends the best with one click. When a player gives nothing away, it records the video, in full quality and as fast as it loads, goes on by itself when a player hangs, and records the rest later when something is missing ([below](MANUAL.md#-browser-extension)). It can also send videos straight to VideoCatcher on a [server of yours](docs/server.md), which loads them itself.
- **Links from outside:** `videocatcher.exe --add <link>`, `videocatcher://` links and a bookmarklet ([how it works](docs/browser-bridge.md)).
- **English and German,** light or dark like your system.

### What it is built not to do

- It never overwrites a file that is already in your download folder, and never writes outside the folder you chose.
- It never leaves half downloads in your folder: unfinished parts live in VideoCatcher's own folder. They are kept while a download is paused and removed when it ends, however it ends.
- A link from a web page never starts a download by itself. It waits in the list until you click **Download**.
- Your browser's logins (cookies, and logins a site keeps in request headers) are never saved in the list, the log or a command line. The files made with them for one download are encrypted while it waits and deleted when it ends.
- Nobody else on your network can open the page, unless you set up a server; then only with your password.
- No telemetry, no account with us, no advertising.

## 💻 Requirements

Windows 10 or 11, or Linux (tested on Ubuntu 24.04), on x64 or ARM64, and a current browser: Firefox, Chrome, Edge or Safari.

<a id="smartscreen"></a>
**Windows SmartScreen** may warn because the files are not digitally signed yet. Choose "More info", then "Run anyway". Every release is built by GitHub Actions from this repository, never on a private PC, and `SHA256SUMS.txt` in the release lists the checksum of every file.

Only download what you are allowed to: videos you made, that are free, or that the site and the law let you keep. VideoCatcher cannot download videos protected by DRM.

## 📖 More

**[Full guide](MANUAL.md):** the browser extension for Firefox, Chrome and Edge, all settings, Linux, where its files live, what it does on the network, and building it yourself.

**Forgotten the password of your server, or lost the phone with the codes?** Open `http://127.0.0.1:47924` in a browser on the server itself, then **Settings**, **Account and safety**, **Change user name and password**; the old one is not needed there. Without a desktop: `sudo videocatcher setup password`. [Step by step](docs/server.md#forgotten-the-password-or-the-phone-is-gone).

## ☕ Support

VideoCatcher is free and made in my spare time. If it helped you, a ⭐ or a [coffee on Ko-fi](https://ko-fi.com/burnersen) is very welcome, but completely optional.

## ⚠️ Disclaimer

VideoCatcher is free hobby software, provided "as is", without any warranty, at your own risk. You are responsible for what you download: respect the rights of others and the terms of the sites you use. As far as the law allows, the author is not liable for any damages or data loss. See sections 15 and 16 of the [license](LICENSE).

## 📜 License

AGPL-3.0-only, see [LICENSE](LICENSE), with a few terms about name and origin: [NOTICE.md](NOTICE.md). Free to use, at home and at work. Whoever passes it on or runs a changed version for others keeps the license, shows the source code, says where it comes from and gives it a name of its own. yt-dlp (Unlicense), FFmpeg (GPL) and Deno (MIT) are separate programs from their own projects; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## 💬 Feedback

Found a bug or have an idea? [Open an issue](https://github.com/burnersen/VideoCatcher/issues). Please attach the log file ([where it is](MANUAL.md#-where-its-files-live)) and say what you did and what happened. [docs/troubleshooting.md](docs/troubleshooting.md) explains the messages of the page.
