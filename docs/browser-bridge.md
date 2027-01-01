# How links reach VideoCatcher-v2 from outside

VideoCatcher-v2 is built to be the one download manager for links from
everywhere: its own page, the command line, web pages and the browser
extension. All ways end in the same place (`App.accept` in `app.go`) and use
the settings of the page for quality, folder and file name.

## 1. Command line

```
videocatcher-v2 --add "https://www.youtube.com/watch?v=..."
```

If VideoCatcher-v2 is already running, the new start hands the link to the
running program and ends at once. If not, VideoCatcher-v2 starts and takes the
link. The download starts by itself.

## 2. `videocatcher-v2://` links

After "Open videocatcher-v2:// links from web pages" is turned on in the
settings, a link like this opens VideoCatcher-v2:

```
videocatcher-v2://add?url=<link, URL-encoded>&title=<title>&referer=<page>
```

A bookmarklet that sends the page you are on:

```
javascript:location.href='videocatcher-v2://add?url='+encodeURIComponent(location.href)+'&title='+encodeURIComponent(document.title)
```

**Links from web pages never start by themselves.** Any web page can create
such a link, so the job waits in the list with "A web page sent this link.
Download it?" until you click "Download". The registration lives only in
your user's part of the system (Windows: `HKEY_CURRENT_USER\Software\Classes\videocatcher-v2`,
Linux: an entry in `~/.local/share/applications`)
and needs no administrator rights; turning the setting off removes it.

## 3. The browser extension

The extension (`extension/`, for Firefox, Chrome and Edge) talks to a helper
through the browser's [native messaging](https://developer.chrome.com/docs/extensions/develop/concepts/native-messaging).
The helper is the program itself, started by the browser without a page (`nativehost.go`). The browser starts it only for the extension named
in the helper's manifest (Chrome and Edge: ID `nkaiggjbpiodjfgfnndjfdfjaebmknkl`,
fixed by the `key` in the extension's manifest; Firefox:
`videocatcher-v2@burnersen.de`); the extension needs no network port. (VideoCatcher-v2 opens
two on 127.0.0.1: its page, which answers nobody without its key, and the relay for the
speed slider for yt-dlp only, with a password that is new at every start. README, "What it does on the network".)

"Allow the browser extension" in the settings writes the two manifests to
`%LOCALAPPDATA%\VideoCatcher-v2\native\` and points these keys at them, all
below `HKEY_CURRENT_USER`:

```
Software\Google\Chrome\NativeMessagingHosts\de.burnersen.videocatcher_v2
Software\Chromium\NativeMessagingHosts\de.burnersen.videocatcher_v2
Software\Microsoft\Edge\NativeMessagingHosts\de.burnersen.videocatcher_v2
Software\Mozilla\NativeMessagingHosts\de.burnersen.videocatcher_v2
```

On Linux the manifests go into the folders the browsers read, such as
`~/.mozilla/native-messaging-hosts/` and `~/.config/google-chrome/NativeMessagingHosts/`.

Turning it off removes them. The program in another folder takes them over
at its start.

### How the extension finds videos

| Where | What it sees |
|---|---|
| `background.js` (`webRequest`) | every request of a tab that was answered with a video: streams and files by the end of the address, the type of the answer, a stream named behind the `?`, the file name of a download, and what the browser itself loads into a `<video>`; with the Referer the request really had. Requests of a service worker belong to the tab of its site |
| `page.js` (inside the page, world `MAIN`) | the start of what `fetch` and `XMLHttpRequest` bring, also in workers the page makes from memory: an answer that begins like an HLS list, a DASH or a Smooth Streaming manifest is a stream, and one that begins like a video file is a file (with picture, sound or both), whatever address and type say. It also knows whether an HLS list holds all qualities or one, how long that one is, and whether it is live. A list the player builds in the page's memory has no address; `page.js` passes on the list itself (see "A list built in memory" below). JSON answers, scripts and players in the page (JW Player, video.js) are looked through for links to streams and files ("named", listed after what was really loaded). It notes when a player asks for copy protection |
| `content.js` (next to the page, with `ahead.js`) | the videos the page names (`<video>`, `<audio>`, `<source>`, also in shadow trees), a video playing from memory (`blob:`), and a player inside a frame, whose address is listed as a page to send |

`page.js` tells `content.js` only the link (an event on the document),
`content.js` tells `background.js`, which checks every field again
(`pageItems` in `common.js`): a page can make such events up, and all that
may come of it is a link in a list the user reads. One link found in several
ways is one entry; what read the answer counts more than the address. When a
site goes to its next video without loading a new page, what was found
before keeps the title and address of its own page and moves down the list.

### Messages

Each message is 4 bytes of length (little endian) and then JSON, both ways.

| From the extension | Reply |
|---|---|
| `{"type":"ping"}` | `{"ok":true,"version":"0.11.0","can":["check","height","others","keep"],"quality":"best"}`; without `can` it is a version before 0.11.0, and the extension asks for none of these |
| `{"type":"add","url":...,"pageUrl":...,"title":...,"referer":...,"fileName":...,"cookies":...,"headers":{...},"list":...,"lists":[...],"soundUrl":...,"height":...,"others":[...]}` | `{"ok":true}` or `{"ok":false,"code":"bad-link"\|"start"\|"bad-message"\|"inbox","error":"..."}` |

| `{"type":"check", ...}`, the same fields as `add` | `{"ok":true,"check":{"state":"yes"\|"no"\|"maybe","by":...,"why":...,"error":...,"qualities":[{"width":...,"height":...,"rate":...,"size":...}],"duration":...,"live":...}}`; see "Checking a video" below |

The messages of a recording are in "Recording" below. `code` `start` means the program could not be started; the request stays in
the inbox and is taken at the next start.

### The same messages to a server

With an address under "My own server" the extension sends `ping`, `check` and `add` as JSON to
`POST https://<server>/api/extension` instead (`extension.go`, `deliver` in `common.js`); the answers are the
same. `ping` also names the folders right below the one for downloads (`folders`), and `add` may carry one of
them (`folder`: a name from that list, never a path). Recordings go to the helper only.

What counts is the session of the server's page in that browser (its cookie, `signin.go`); the extension keeps
no key. The address takes requests only from this extension's ID in Chrome and Edge and from extensions in
Firefox (every installation there has an ID of its own), never from a web page, and it answers no question of
a browser whether another origin may send (CORS), so an extension without the right for the server's address
gets nowhere either.

### Request files

For an `add`, the helper:

1. writes the request as a file into the folder `inbox` of its data
   (`%LOCALAPPDATA%\VideoCatcher-v2\`, Linux `~/.local/state/videocatcher-v2/`),
   named `<8 to 64 letters, digits or dashes>.json`,
2. starts `videocatcher-v2 --request <that name>`.

VideoCatcher-v2 reads the file, removes it and takes the link. Only plain names
inside the inbox are accepted, never a path. Request files that were left
behind are picked up within a few seconds while VideoCatcher-v2 runs.

The file holds, in version 1:

```json
{
  "v": 1,
  "url": "https://example.org/watch/123",
  "pageUrl": "https://example.org/watch/123",
  "title": "Title of the page",
  "referer": "https://example.org/",
  "fileName": "Title of the page",
  "source": "extension",
  "cookies": "# Netscape HTTP Cookie File\n...",
  "headers": { "User-Agent": "Mozilla/5.0 ...", "Accept-Language": "de-DE,de;q=0.9", "Origin": "https://example.org", "Authorization": "Bearer ..." },
  "list": "#EXTM3U\n#EXT-X-STREAM-INF:...\ndata:application/vnd.apple.mpegurl;base64,...\n",
  "lists": [ { "url": "https://cdn.example.org/m.m3u8?once=1", "text": "#EXTM3U\n..." } ],
  "soundUrl": "https://cdn.example.org/dl/8842",
  "recording": "0123456789abcdef0123456789abcdef"
}
```

| Field | Meaning |
|---|---|
| `v` | Format version. Anything but 1 is refused. |
| `url` | The link for yt-dlp: a page or a media stream (m3u8, mpd, mp4). http and https only. |
| `pageUrl`, `title`, `referer` | Optional. The title is shown in the list, the referer is sent with the download (some sites need it for streams). When the site refuses `url` (see "Links with a token" below), `pageUrl` is tried instead. |
| `fileName` | Optional. A name for the file without ending; characters Windows does not allow become spaces. The extension sends the page title for streams, whose links have no name of their own. Not used for a whole playlist. |
| `source` | `extension` starts the download like a link from the page. Anything else waits for the user's OK. |
| `cookies` | Optional. The cookies of the site in the Netscape cookie file format, for videos you only see when logged in. Without that option, only the proof of a bot check (see "Sites behind a bot check" below). |
| `keepLogin` | Optional. `true`: the cookies are also kept for later videos of their sites, until the user deletes them (`logins.json` in the data folder). Only from the extension, only with the tick "Remember the login". Added in 1.0.0; older versions ignore the field. |
| `headers` | Optional. Request headers the browser sent for the video, name to value (see below). Added in 0.6.0; older versions ignore the field. |
| `list` | Optional. An HLS list the player built in the page's memory, as text; `url` is then the page of the player (see "A list built in memory" below). Added in 0.8.0; older versions ignore the field and try the page. |
| `lists` | Optional. The player's own copies of the HLS lists behind `url`, first the one `url` leads to (at most 12). Used only when the link itself is refused (see "A list that opens only once" below). Added in 0.10.0. |
| `soundUrl` | Optional. The sound of a video whose picture (`url`) and sound are two files. Added in 0.10.0. |
| `height` | Optional. The lines chosen for this one video, 0 for the quality of the settings. Added in 0.11.0. |
| `others` | Optional. More links of the same video, the best first, at most 6, each with `url`, `referer`, `headers`, `list`, `lists` and `soundUrl` of its own. Tried one after the other when `url` does not work, before `pageUrl`. Added in 0.11.0. |
| `recording` | Optional. The name of a recording below `recordings\` in the data folder; only the helper writes it. Added in 0.10.0. |

**Cookies** are logins. VideoCatcher-v2 writes them into a file of its own for
exactly one download (`%LOCALAPPDATA%\VideoCatcher-v2\cookies\`, a folder only
your user can read), encrypted since 1.0.0-beta.26. While yt-dlp runs it gets a
plain copy, in memory where the system has a folder for that (a Linux server,
most Linux desktops). Both are deleted when the
download ends, however it ends. They never go into the log, the download list
or a command line. Leftover files from a crash are deleted after a day.

The extension takes the cookies of the video's address, of the page and of
the frame the player sits in, from the cookie store of the tab (a private
window and a Firefox container have their own). It also asks for the cookies
the browser keeps apart for an embedded player (partitioned cookies): that
player is often the one that holds the login. The same site can have a cookie
of the same name on its own and one in every page it is embedded in, and the
file knows only one: the one kept for the page of the tab goes first, then the
plain one (`inOrder` in `common.js`, since 0.10.8).

### Videos, not links

A player loads one film as many links. `quality.js` puts them together: the
HLS list of all qualities and the lists it names, links that stand next to
each other in the page's data with different heights, links that differ only
in the height ("film_720.mp4", "film_1080.mp4"), and finds that are equally
long (to the second, and at least a minute; ten minutes when they are in
players of different sites). What cannot be shown to be the same film stays
a video of its own. The list `background.js` keeps is not changed by it.

### Checking a video

The popup asks `check.js` for a check, which starts one helper per video, two
at a time, and keeps the answers next to the tab's list (`checks:<tab>` in
the session storage). The helper (`check.go`) starts yt-dlp like a download,
by the same ways in the same order (`ways.go`), ends it as soon as two parts
of a stream or 1 MB of a file are there, makes sure that what came is a video,
reads the size of the picture where nobody said it, and deletes everything.
It gives up after 45 seconds ("maybe", `slow`). `by` says what worked: the
link, the player's copy of the list, or the page. `why` is one word
(`errorRule.why` in `ytdlp_errors.go`); the extension has its own texts for
them. Closing the pipe ends the check.

**A check must not use up a link that opens only once.** By itself it looks
only at links the player has opened already: if such a link is good for one
time, it was used up before, and the check answers with the player's copy of
the list. A link nobody has opened is checked by itself only when another
link of the same server has just opened a second time; else only on a click.

### Links with a token

Many sites hand the player a link that is only good for a short time, for
one login or for one browser: a token in the address, a login in a request
header, a check of where the request comes from. Three things help such a
download through:

1. **Request headers.** For every video it lists, the extension remembers
   the headers its request had in the browser, and sends them along:
   `User-Agent`, `Accept-Language`, `Origin`, `Authorization` and the headers a player adds of
   its own (`X-...`). Headers yt-dlp sets itself for each request (`Host`,
   `Range`, `Accept` ...), `Cookie`, `Referer` and the browser's `Sec-...`
   headers are left out; the list is `skipHeaders` in `headers.go`, and the
   program checks every header again (name, printable ASCII, length, at most
   12). The `User-Agent` and the `Accept-Language` are kept with the job and
   passed to yt-dlp as arguments: some sites make a link for exactly these
   two and refuse it to any other. A link that is sent before the player
   asked for it had no request of its own; it goes with the two the browser
   last used for a page (`withBrowser`, since 0.10.7). All others are
   logins like cookies: they are written into a
   file next to the cookie file, in yt-dlp's configuration format, which
   yt-dlp reads with `--config-locations`; the file is deleted with the
   cookie file. yt-dlp sends these headers with every request of the
   download, also to another host that serves the parts of the stream.
2. **The browser's name.** With "Send the site's login along", the
   `User-Agent` goes with a page too: many sites accept a login only from
   the browser it was made in.
3. **The page instead.** When the site refuses the link of a video (HTTP
   401, 403 or 410, or it calls the link expired), the download tries
   `pageUrl` once, with the same cookies and `User-Agent` but without the
   referer and headers of the refused request. The list says "link refused,
   trying the page instead". If the page does not work either, the download
   fails with "The site no longer accepts the link of this video": send it
   again from the browser, and it starts with a fresh link.

### Sites behind a bot check

Many sites sit behind a wall (mostly Cloudflare) that looks at who is asking
and lets only browsers in. yt-dlp then gets "HTTP Error 403", whatever the
link. Three things help such a download through, in this order:

1. **The proof that you got in.** The wall hands a browser it let in a
   cookie that says so (`cf_clearance`, `__cf_bm`, `_cfuvid`, `__cflb`, and
   DDoS-Guard's `__ddg...`). The extension sends these cookies with every
   video and page, also without "Send the site's login along", together with
   the `User-Agent`: the proof is only good for the browser it was given to.
   They are no login; all other cookies stay in the browser unless the
   option is ticked. The list is `passCookie` in `common.js`.
2. **Answering like a browser.** When yt-dlp is turned away with a 403 or
   the wall is named in its error, the download runs once more with
   `--impersonate chrome` (or `firefox`, by the `User-Agent` of the browser
   the link came from): yt-dlp then answers the way that browser does. The
   list says "site wants a browser, trying as one". Same link, same cookies,
   same headers. This comes before "the page instead" above, and the page is
   then tried the same way. When all of that is refused too, the last try
   answers like the other browser (Firefox instead of Chrome, or the other
   way round), without the first one's `User-Agent`.
3. **A clear word at the end.** If the wall stays shut, the download fails
   with "The site checks for a real browser and did not let VideoCatcher-v2
   in", and "What yt-dlp said" keeps the lines of every try. A yt-dlp build
   without the part for this (possible on Windows on ARM) is told apart:
   "The site wants a real browser, and this yt-dlp cannot answer like one".

### A list built in memory

Some players never load a list of their stream: they build it in the page's
memory (the list of qualities as a `blob:`, each quality written into it as
a `data:` link) and load only the parts, often under names that say nothing
(`4800.html`). Such a stream has no link to send. `page.js` sees the list
when the player hands it to the browser and passes its text on; the popup
lists it as an HLS stream "built by the player", and it is sent as `list`.

The text comes out of a web page, so `memlist.go` trusts nothing in it. It
writes the list into files of the cookie folder, one per list, and what
comes out names only two kinds of links: web links (`http`, `https`), and
the files written for this one job (the qualities, and a key that was
written into the list itself). A list that names anything else, such as a
file of this PC, is refused as a whole. yt-dlp gets the first file with
`--enable-file-urls`; that option is on for such a job only, where every
`file:` link is one VideoCatcher-v2 wrote itself. The files are deleted with
the job's cookies, and their folder is taken out of what yt-dlp says before
it reaches the details. The parts are asked for the way the player asks:
with the player's page as `Referer` and `Origin`, as the same browser.

What this does not do: take a key out of a player. If the parts are locked
and the key is not a link a downloader can ask for (a `blob:` link), the
page says "The site keeps the key of this video in its player" and
nothing is downloaded. If the site hands the key only to its own script,
yt-dlp asks for it, is refused, and the download fails with the site's
answer.

### A list that opens only once

Some sites hand out the list of a stream once, or for a few seconds: the
player gets it, and yt-dlp, which comes second, is refused. `page.js` keeps
the text of the HLS lists the player loaded, the extension stores them with
the tab (in memory, at most 2 MB), and sends those that belong to the chosen
stream as `lists`. VideoCatcher-v2 checks them by the same rules as a list
built in memory and keeps them with the job. The link is tried first; when it
is refused, the download runs once more with the copy ("link refused, trying
the player's list"). Lists of a live stream are not used: they name only the
last seconds.

### Recording

The last way, for players that load their video in a form only they can read:
whatever they do, in the end they hand pieces of a normal video to the
browser. After "Record the video" the page loads anew, and `page.js` copies
what goes through the browser's `MediaSource` (and files a page puts together
itself and plays from a `blob:`), each piece with its place in time:

`page.js` → `content.js` (a `MessageChannel` only the two have) → `recorder.js`
in the background (a port) → the helper, which stays for the whole recording
(`connectNative`).

| From the extension | Reply |
|---|---|
| `{"type":"record","url":...,"pageUrl":...,"title":...,"fileName":...,"continue":...}` | `{"ok":true}`, or `code` `bad-link`, `disk`; with `continue` (since 0.12.0, see "Going on") also `busy`, `gone` |
| `{"type":"record-track","source":1,"track":1,"mime":"video/mp4; codecs=...","file":false}` | `{"ok":true}` |
| `{"type":"record-data","source":1,"track":1,"offset":0,"length":3430.74,"cut":false,"data":"<base64>"}` | `{"ok":true}`, or `code` `disk` |
| `{"type":"record-end","partial":true}` | `{"ok":true}`, with `partial` also `recording`, the name to go on with; or `code` `empty`: the recording becomes a request with `recording` |
| `{"type":"record-cancel"}` | `{"ok":true}`: everything is thrown away |

`source` is a player of the page (an advert and the film are two), `track`
one of its streams. `cut` says the player threw a half piece away before this
one, `offset` is how far it moves its times, `length` how long the player
says the whole video is (seconds, 0: not known; since 0.10.6). The helper writes the pieces of
each track into a file and one line per piece into `index.jsonl`
(`record.go`). When the browser goes away in the middle, what is there
counts.

The job then reads the pieces (`mediaparts.go`: fragments of MP4, clusters of
WebM), sorts them by their time, leaves out what was loaded twice (the later
one, usually the better quality, stays; after the page was loaded anew the
better one), handles a change of quality, and
FFmpeg puts picture and sound into one file without changing them. Holes are
counted and shown.

**As fast as it loads** (`ahead.js`, since 0.10.9): a player loads a piece of
the film ahead of the picture (hls.js for example 30 seconds) and waits then.
So `content.js` moves the picture to just before the end of what is there
without a hole, and the player goes on loading. It never moves past that end,
so nothing is left out. How far before: a third of what this player loads
ahead, 2 to 10 seconds (since 0.10.10). With less the picture would stop at
every part a slow site is late with, and some players then take a worse
quality or give up. `ahead.js` only decides, from what `content.js` reads
off the `<video>`:

- The first 8 seconds play as they are: time to choose the quality.
- A player that began in the middle is sent back to the start.
- When the picture gets better (a player in "Auto" begins small), `page.js`
  empties the player's store up to there, as browsers do it themselves when it
  gets full, and the player loads the start once more. The player does not
  notice, what it wants to do in that moment waits.
- Pieces the program does not sort by their time (MPEG-TS, raw AAC) cannot be
  put in order later, so with them nothing is loaded twice.
- When more than 32 MB are not written yet, it waits. The background script
  replies to every piece with `wrote`.
- A part that does not come within 20 seconds is skipped, and counted as a
  hole in the end.
- Videos under 90 seconds, files, and pages that take the jump back only play
  faster (`pace`): 4 times to begin with, slower when the player does not keep
  up or takes a worse picture, up to 16 times when all goes well. Live streams
  are left alone.
- When a player takes a worse picture, the jumps stop for 10 seconds (then 20
  and 40), so its store fills and the good one comes back.
- The slider of the popup is an upper limit (`recordLimit`: 0 none, 1 as it
  plays), also for the jumps.

**Going on** (since 0.12.0): `content.js` tells the background what is there
of which film (`memory`), every second. When the same page is loaded in the
tab once more, the recording stays, the page gets that memory with the answer
to `vc-recording`, and the new player is moved to its place once its picture
is as good as before (at most 30 seconds later). For the program it is a new
`source` of the same film. Any other page ends the recording.

- `care` in `ahead.js` says when a player hangs (nothing loaded and nothing
  left to play for 90 seconds, or 15 after it said that it cannot go on):
  then the background loads the page anew, at most 4 times without getting
  any further, and each time it waits longer. The same when no page answers
  within 45 seconds (the line is gone for a while).
- A video that stands still for 45 seconds although nobody clicked is started
  again; if the site stops it at once, `content.js` clicks what a user would
  ("Continue watching", or the player itself, never a link).
- A recording that ends without the whole film (`partial`) becomes a film
  all the same, but its pieces stay for a day, marked with a file `ready` once
  that film is made. `continue` gives them a new name, so only one can go on
  with them, and the longer film takes the place of the shorter one
  (`takePlace` in `queue.go`).
- MPEG-TS and films in one file cannot go on in the middle: loading the page
  anew ends those as before.

**Adverts:** many players let go of the film to show one, and feed it anew
afterwards, as a new `source`. So the end a player announces (`endOfStream`)
counts only when the video is there up to its length, and sources whose video
has the same `length` become one film, unless their pieces for the same time
differ (`sameVideo` in `record.go`).

**Firefox** gives `content.js` the pieces as objects of the page, which it may
not read; it works with a copy (`bytesOf`).

**Copy protection:** as soon as a player asks for it (`setMediaKeys`, a
licence request), the recording ends and is thrown away, and the popup says
why. The pieces of such a video would be locked anyway.

### Pages of sites yt-dlp does not know

yt-dlp has a general reader for them. VideoCatcher-v2 gives it a plugin
(`plugin/`, handed over with `--plugin-dirs`; yt-dlp itself is not changed)
that looks closer when that reader finds nothing: links to streams and files
in scripts (also packed ones, escaped or in base64), in settings of players,
and in the frames of the page, up to three deep. Each find is checked before
it counts. The plugin runs only for pages without a reader of their own.

### When a video is not found

"Copy a report" in the extension's window puts on the clipboard what the
extension saw on the page, for an issue: the videos it found, the last 300
requests of the tab (kind, status, type, size, top or frame) and a few notes
of `page.js` on how the player gets its video (a list it builds in memory, a
worker that does the asking, a video fed from memory). Links are shortened
by `brief` in `common.js`: host and path stay, every value behind the `?`
and every long name in the path becomes its length. No cookie, no header and
nothing of an answer is in it. The requests are kept in memory only, never
stored, and are gone when the tab closes or goes to another page.

`page.js` also watches the `fetch` and `XMLHttpRequest` of the frames a page
makes for itself: a player can ask for its video with the functions of an
empty frame to get around a page script like this one.

None of this gets around DRM, and none of it shows a video the login in the
browser cannot play.
