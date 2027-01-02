# VideoCatcher: full guide

**[← Back to the overview](README.md)**

## ⚡ 30 seconds, no manual

1. Get the program for your system from the [latest release](https://github.com/burnersen/VideoCatcher/releases/latest), a single file:
   - **Windows:** `videocatcher.exe` (`videocatcher-arm64.exe` for Windows on ARM). Start it.
   - **Linux desktop:** one command, as your normal user:
     ```bash
     curl -fLo videocatcher https://github.com/burnersen/VideoCatcher/releases/latest/download/videocatcher-linux-$(uname -m) && chmod +x videocatcher && ./videocatcher install
     ```
   - **Linux server,** used from every device: [docs/server.md](docs/server.md).
2. The page opens in your browser. On the first start VideoCatcher fetches yt-dlp, FFmpeg and Deno (100 to 330 MB, once).
3. Paste a link: what is there is looked up by itself and the options open. Click **Download**, and they fold again. The video lands in `VideoCatcher` in your folder for downloads.

## ✨ What it does

- **Almost any site:** everything [yt-dlp supports](https://github.com/yt-dlp/yt-dlp/blob/master/supportedsites.md), from YouTube to small video portals, including videos you only see when logged in (with the logins of your browser).
- **See before you download:** title, length, every format with its size, subtitles in all languages, the entries of a playlist, and the exact file name it will get.
- **The settings that matter, in plain words:** quality (best, 4K to 360p, audio only), file format, audio format and quality, subtitles (in the video, as a file, or both), playlists (all or only some entries), file name patterns or a name of your own for one video, cover picture, chapters, YouTube sponsor segments, speed limit.
- **A real download manager:** a table with size, progress, speed and time left, several downloads at the same time, stop and try again (one, or all failed ones together), put a waiting download in front with **Next**, and the list survives a restart. The title of the browser tab shows how far the downloads are.
- **The list in the order you think in:** the download that began first is always at the very top, what waits comes below it, and of the finished ones the newest is first. Click a column (on a phone **Sort**) to sort by name, size, site or state instead; what is loading stays on top. The tabs show only what is loading, waiting, finished or failed, and the search finds the rest. **Clear up** takes what is finished out of the list, the videos stay; on a phone the button is right beside the finished ones.
- **Several at once:** tick downloads and pause, continue, save or remove them together with the buttons above the list.
- **What you downloaded, one click away:** a finished download shows its size, how long it took and when it ended. **Play** opens it, **Show in folder** finds it, a playlist lists all its files, and a click on the site's name copies the link.
- **Reads pages yt-dlp does not know:** for a site yt-dlp has no reader of its own for, VideoCatcher looks closer at the page: links in its scripts and settings (also packed ones), its embedded players, and what those load.
- **No second copy by accident:** when the folder already has a video of the same name, the download stops before it loads. The row says which file is there and how large it is, and you choose: **Leave it**, **Replace** (the old file goes only when the new one is complete) or **Keep both** (the new one gets a number). Live streams and recordings are always kept, and a playlist runs through without asking.
- **A film you have in another version:** the same question comes when the film is there in another resolution or format, for example `Film.720p.h264.mp4` when a page has it in 1080p, also in the folders below the download folder. You see both resolutions, so you know which is the better one. VideoCatcher goes by the title and compares the length: two episodes that only share a name are not taken for one film. When a site does not say how long its video is, only the download folder itself counts.
- **More than one way to a video:** a link that is refused is not the end. VideoCatcher answers like a browser, uses the player's own copy of the stream list, takes the next link of the same video when the browser knew more than one, looks for another quality, or goes to the page the video was found on, one after the other, and says what it is trying.
- **Streams with a hole:** when a few parts of a stream are gone on the server, the video is saved without them and the page says so.
- **Live streams:** **Stop and save** keeps what was recorded so far as a finished file, also when the stream breaks off.
- **Repairs videos, without converting them:** a download that comes with a fault, for example pictures in the wrong order (it stutters on every device), a wrong speed (picture and sound drift apart) or marks an iPhone shows no picture for, is repaired by itself. [**Repair videos**](#-repair-videos) at the top does the same for videos you already have, single ones or whole folders: it says what is wrong with each, and writes the repaired one as a new file beside it. Nothing of the quality is lost, and yours stays as it is.
- **Tries again by itself:** when the connection drops, a download waits half a minute, then two minutes, and goes on with what it has, instead of failing at once. Trouble with the video itself (login, DRM, deleted) is not tried again.
- **Playlists that are not perfect:** when single videos of a playlist cannot be loaded (private, deleted, blocked), the playlist is still done, says how many are missing and why.
- **Stays awake:** while downloads run or wait, the computer does not go to sleep by itself. You can still send the PC to sleep.
- **Pause and continue:** pause a download (or all of them) and continue it later where it stopped, also after a restart. Quitting VideoCatcher during a download pauses it; it goes on at the next start. Whether a half download can be continued depends on the site; if a link has expired, the download starts again from the beginning.
- **Speed slider, always in view:** at the bottom of the page, 1 to 100 % of your line, for all downloads together, and it works at once, also on downloads that are running. 100 % is the fastest speed VideoCatcher measured while there was no limit ([how it works](#-what-it-does-on-the-network)).
- **Keeps running without its page:** VideoCatcher is a program in the background, the page in your browser only shows it. Close the page, or let the browser crash: the downloads go on. The icon in the notification area (or starting VideoCatcher again) brings the page back. The page also opens in every browser of yours on this computer at `http://127.0.0.1:47924/`, as a bookmark too. In the settings you choose which browser a click on the icon opens, or none (then it copies the address). While no page is in front, the icon tells you when a download failed and when all are done.
- **On a server, for every device:** a Linux server can run VideoCatcher day and night, reached from PC and phone at a name of your own, over HTTPS and with a password, if you like also with a code from your phone (2FA) or simply with Face ID, a finger or Windows Hello (passkey). A finished video goes to the device you are holding with **To this device**, or plays right there ([how it works](docs/server.md)).
- **The phone with the address of the server:** connect your phone to your server with one QR code (WireGuard), so links that count for one internet address only can be loaded too. Off until you use it ([how](docs/server.md#a-phone-with-the-address-of-the-server)).
- **From the iPhone:** a button in Safari (with the free app Userscripts), the share menu or a bookmark sends the page you are on, with the videos it can see there, to your server. It holds no password.
- **Logins of sites:** give VideoCatcher the cookies of a site once (pasted, or as a file), and it uses them for downloads from that site only.
- **When all are done:** quit VideoCatcher, put the computer to sleep, hibernate or shut it down, after a 60 second countdown you can cancel. It holds for this run only.
- **Tidy file names:** letters and digits stay, everything else becomes a dot, never two in a row: `Holiday 2026 (Part #2) - Sea.mp4` becomes `Holiday.2026.Part.Nr2.Sea.mp4`. Letters of every script stay. Subtitles and cover pictures next to the video are renamed with it. On by default, one tick to turn it off.
- **Drag and drop, or Ctrl+V:** drag a link onto the page, or press Ctrl+V anywhere in it. One link is looked up, several open as a **list of links**; dropped `.txt` files with links and Internet shortcuts (`.url`) work too. A link that is already in the list is named before it is added a second time.
- **A whole list of links:** **List of links** beside the options takes up to 200 at once, from the clipboard, pasted, or from a text file. It shows what it found, without a tick what is in your list already, and one click downloads the rest with your standard (the options you saved with **Save as standard**), whatever the options beside the link say at the moment.
- **yt-dlp stays up to date by itself,** and safely: a new yt-dlp is only used if its release is signed by the yt-dlp release key built into VideoCatcher. 
- **VideoCatcher itself too, with one click:** when a newer version is out, the page says so at the top, with **Update now**. The file is checked against the checksums of the release and started once before it takes the place of the old one, which stays beside it as `.bak`. On a server it is the same button. With the tick **Install new versions of VideoCatcher by itself** it needs no click: it then updates when nothing is loading and no page is in front. The browser extension is not part of this; the release says when it needs a new one.
- **Errors in plain words:** "The site only shows this video to logged-in users" instead of a Python traceback, with what to do about it. What yt-dlp said is one click away, and **Copy details** puts everything a bug report needs into the clipboard.
- **Straight from the browser:** the VideoCatcher extension for Firefox, Chrome and Edge sees which videos a page loads, also inside embedded players, says in which quality they are and whether they can be downloaded, and sends the best with one click. When a player gives nothing away, it records the video, in full quality and as fast as it loads ([below](#-browser-extension)).
- **Links from outside:** `videocatcher.exe --add <link>`, `videocatcher://` links and a bookmarklet ([how it works](docs/browser-bridge.md)).
- **English and German,** light or dark like your system.

### What it is built not to do

- It never overwrites a file that is already in your download folder unless you choose **Replace**, and never writes outside the folder you chose.
- It never leaves half downloads in your folder: unfinished parts live in VideoCatcher's own folder. They are kept while a download is paused and removed when it ends, however it ends.
- A link from a web page never starts a download by itself. It waits in the list until you click **Download**.
- Your browser's logins (cookies, and logins a site keeps in request headers) are never saved in the list, the log or a command line. The files made with them for one download are encrypted while it waits and deleted when it ends.
- Nobody else on your network can open the page, unless you set up a server; then only with your password.
- No telemetry, no account with us, no advertising.

## 🧩 Browser extension

Some pages show a video without a link yt-dlp can use: the player is built by the page's scripts, often inside an embedded frame from another site, and often only after you click a play button. The extension watches what the page really loads and lists the videos it saw (HLS, DASH and Smooth Streaming streams, video files) in its toolbar button.

It finds them in several ways, because sites hide their videos differently: by the address and type of what the page loads; by looking at the start of the answers the player gets, for streams and files behind an address that says nothing (`/get.php?id=5`); by the videos the page names itself, in its text, its scripts and its data, also before they are loaded; and by the embedded player's own address, which yt-dlp often knows where the page around it says nothing (listed as **PLAYER**). A player that loads its video in a background worker is seen too, and picture and sound that come as two files are put together. The links of one film (its list of qualities, each quality, the same film as a file) are shown as one video with quality, length and size (worked out for streams, so "about"). The best video is on top; an advert goes behind the film, and so does what the page only names. When a video plays but the page keeps its stream out of sight, the button says so instead of "nothing found".

**How to use it:** open the page, start the video (if the page offers several players or hosts, click one), then click the VideoCatcher button in the toolbar and **Download the best**, or choose a quality in the list and click **Download** next to the video. When its first link does not work, VideoCatcher goes on with the next link of the same video by itself. **Send this page** sends the address of the page itself, which is best for the sites yt-dlp knows (YouTube and many more). There is also a right-click menu for pages, links and videos. A video from the extension gets the page title as its file name, and it is downloaded with the settings of the page; a quality chosen in the list counts for this one video.

**Works, does not work, not clear:** when you open the extension's window, VideoCatcher checks the best finds: it loads the first piece of the video the way a download would, throws it away again, and the list says whether it works, or why not (login needed, copy protected, expired ...). A link that nobody has opened yet may be good for one time only; it is left alone and gets a **Check** button instead. The tick **Check at once whether the videos found can be downloaded** turns the check off.

**Sites with a login or a token:** tick **Send the site's login (cookies) along** in the extension's window. The download then goes with the cookies of the page, of the video and of an embedded player (also from a private window or a Firefox container), and as the same browser. For a listed video the extension also passes on what the player sent to get it: where the request came from, a login in a header, the player's own headers. Links like these are often only good for a few minutes, so send a video soon after starting it; if the site refuses the link all the same, VideoCatcher tries the page itself before it gives up ([how it works](docs/browser-bridge.md#links-with-a-token)).

**Sites behind a bot check (Cloudflare):** such a site lets browsers in and turns everything else away. VideoCatcher then tries once more, answering the way your browser does, and the extension passes along the proof that the site let your browser in (a cookie of the bot check, not a login). Open the page until the video plays, then send it ([how it works](docs/browser-bridge.md#sites-behind-a-bot-check)).

**A stream without a link:** some players build the list of their stream in the page's memory and load only the parts. The extension lists such a stream as "built by the player" and sends the list itself; VideoCatcher checks it (it may only name web links) and hands it to yt-dlp ([how it works](docs/browser-bridge.md#a-list-built-in-memory)). Parts that are locked with a key the player keeps to itself stay locked.

**A list that opens only once:** some sites hand out the list of a stream a single time, to the player. The extension sends the player's copy along, and VideoCatcher uses it when the link is refused.

<a id="recording"></a>
**Record the video: works with almost every player.** Every player has to hand the video to the browser in the end. Click **Record the video** at the top of the extension's window: the page loads anew, you start the video and choose the quality in the player. What the player gets is written along as it is, in full quality, without picking up anything from the screen; VideoCatcher then puts it together in the right order. It ends by itself after the film, or with **Stop and save**.
   - **Speed**, the slider: at the right end (the usual) as fast as the video loads. The picture jumps again and again to just before the end of what the player has loaded, so the player goes on loading without a break. Nothing is left out: it never jumps past what is loaded. A film takes about as long as a download of it, the first seconds play normally so you can choose the quality. The film plays without sound meanwhile, the recording has it. Short videos and players that take the jumps back only play faster instead. VideoCatcher finds the right speed by itself: slower when the player does not keep up or takes a worse picture, faster when all goes well. The slider is the upper limit, from 1 to 16 times without steps; at the left end the film plays as it is, with sound, to watch along.
   - **When something gets in the way,** the recording looks after itself: a player that hangs gets its page loaded anew, the video goes back to its place, and one whole film comes out in the end. The same when you load the page anew yourself. A video the site has paused ("Are you still watching?") plays on after a moment; one you pause yourself stays paused. The PC does not go to sleep while it records.
   - **Record the rest:** the extension says how much is there ("43 of 90 min"). When a recording ends before the film does, VideoCatcher makes a file of what is there, and **Record the rest** in the extension's window goes on at that place; the longer film then takes the place of the first file. This works for a day and as long as the tab stays open. The recorded pieces take room on the disk until then; removing the download from the list deletes them.
   - Choose a **fixed quality** in the player if it has a choice. With "Auto" the player decides, and it may change in the middle of the film. What it loaded in a smaller picture at the start is loaded again in the better one.
   - A player that goes on where you stopped last time is sent back to the start.
   - Live streams: what is missed while a page loads anew is gone.
   - Leave the tab open and do not jump yourself. If a part is missing in the end, the page of VideoCatcher says so.
   - When the list below shows a video, **Download** next to it is the quicker way: it loads several parts at once. Some sites slow a single player down after a while, then recording takes longer too.
   - You can use other tabs meanwhile. Browsers slow down a tab that cannot be seen, so a window of its own for the recording is best. The picture jumps in steps, that is how it should look.
   - Adverts do not matter: the recording goes on through them, before the film and in the middle, and they are left out when they are much shorter than the film.
   - It takes room on the disk while it runs (about the size of the film, twice for a moment at the end).
   - Videos with copy protection (DRM: Netflix, Disney+, Prime Video and others) are not recorded; the extension says so.

**Straight to a server of yours:** if VideoCatcher also runs on [your own server](docs/server.md), open **My own server** at the bottom of the extension's window and type the address of its page. From then on you choose at the top where videos go: **This computer** or **My server**, and into which folder there. The server then checks and loads the video itself. You have to be signed in at the server's page in the same browser (not in a private window); the extension holds no password. VideoCatcher need not be installed on this computer for it. Recording still needs it here.

**A video is not found:** play it, click **Copy a report** in the extension's window and add the text to an [issue](https://github.com/burnersen/VideoCatcher/issues). It lists what the extension saw on the page, with the links shortened so that no key and no login is in it.

**Install it once:**

1. In VideoCatcher, open **Settings**, **General** and turn on **Allow the browser extension**. This tells the browsers where VideoCatcher is (only for your user, no administrator rights).
2. Download the extension from the [latest release](https://github.com/burnersen/VideoCatcher/releases/latest):
   - **Firefox:** `videocatcher-extension-firefox.xpi`, open it in Firefox (or drag it into its window) and confirm. If the release has only `videocatcher-extension-firefox.zip` (not signed by Mozilla yet), Firefox can load it until the next restart: `about:debugging` > This Firefox > Load Temporary Add-on > choose the zip.
   - **Chrome and Edge:** unpack `videocatcher-extension-chromium.zip` into a folder that stays (for example `VideoCatcher-extension` in your documents). Open `chrome://extensions` (Edge: `edge://extensions`), turn on **Developer mode**, click **Load unpacked** and choose that folder.
3. Click the puzzle piece in the toolbar and pin VideoCatcher. The button should say "Connected to VideoCatcher".

**What it may do, and why:** see the requests of the pages and look into the pages themselves (to find videos; it reads and changes nothing on them), keep a list per tab in the browser's memory until the tab or browser closes, add a right-click menu, read a site's cookies only when you tick "Send the site's login along" (without the tick, only the cookies of a bot check like Cloudflare's, which say "this browser was let in" and are no login), remember for a listed video the headers its request had (they leave the browser only with that video, when you click or it is checked), hand what a player gets to VideoCatcher while you record a tab, and talk to VideoCatcher on this PC. The extension sends nothing to the internet, except to a server of your own when you set one. Before you click **Download**, only the check described above goes to VideoCatcher on this PC (when you open the extension's window, and not with the tick off). Firefox lists at the installation what the extension passes on (login information, browsing activity, website content): that is the link, the headers and, if ticked, the cookies of a video you send, and they go to VideoCatcher on this PC only (or to your own server, when you chose it). If you moved the program, start it once from its new place; it updates what the browsers know. After installing or updating the extension, reload the pages that were already open.

The extension cannot get around DRM, and it cannot download what a site keeps from you.

## 🔁 From VideoCatcher-v2

Up to 1.0.0-beta.29 this program was called VideoCatcher-v2. **Update now** at the top of its page makes it VideoCatcher, on a PC and on a server, and takes everything along: settings, list, kept logins, password, signed-in devices, phones, the start with the computer. Your videos stay in the folder they are in. If a step fails, everything goes back to where it was and the program goes on under its old name.

- **The browser extension** has to be installed once more, because it has a new name inside, too: **Settings**, **General**, then as [above](#-browser-extension). If yours sends to a server, enter its address again in the new one. Then remove the old one (*VideoCatcher-v2*); until 2 March 2027 it still works.
- **The command on a server** is `videocatcher` now, for example `sudo videocatcher setup update`.
- **iPhone:** the button in Safari, the Shortcut and the bookmark go on working. An icon on the home screen gets the new name when you add it again.
- **Your authenticator app** goes on working under the old name.
- **The first VideoCatcher** (up to 0.13, a window on Windows) is replaced by this program. What it kept is put aside, not deleted: `%APPDATA%\VideoCatcher-v1` and `%LOCALAPPDATA%\VideoCatcher-v1`; its settings can be taken over in **Settings**, **General**. Do not start it any more, it would write into the folders of this one.
- The small files as they were before the move are in the folder `before-1.0.0` beside the list ([where its files live](#-where-its-files-live)). Going back to VideoCatcher-v2 is not possible with one click.

Links to the old address on GitHub lead to the new one.

## 🩹 Repair videos

**Repair videos** at the top of the page looks for faults in videos you already have. Choose videos or a folder (with everything below it), look at the list, tick, **Repair**. The repaired video is a new file beside yours, called `Name (repaired).mp4`; yours is never changed. Nothing is converted: picture and sound are copied as they are, only what the file says about them is put right. So it takes seconds to a few minutes, and no quality is lost.

| What it finds | What you notice | Can it be repaired? |
|---|---|---|
| Pictures in the wrong order | Stutters on every device, back and forth | Yes |
| Wrong speed (for example 25 instead of 23.976 pictures a second) | Picture and sound drift apart | Yes |
| Pictures at uneven times | Judders, although no picture is missing | Yes |
| H.265 with a mark Apple does not take | Sound, but no picture on iPhone, iPad and Mac | Yes |
| Several sound tracks switched on at once | Silent on Apple devices | Yes |
| No length in the file (a recording that broke off) | Players cannot jump in it | Yes |
| Index at the end of the file | Starts late over a network | Yes, but not ticked by itself: the video is fine otherwise |
| Every fifth, sixth or 25th picture twice | A small jerk again and again | Only by converting, with [ShrinkForge](https://github.com/burnersen/ShrinkForge) or [CryptCentral](https://github.com/burnersen/CryptCentral) |
| Pictures are missing | Stops and jumps all the time | No, they are gone. Another copy of the video helps |

Only what is proved is ticked by itself. "Probably" stands where the video itself does not say what is right: try it, your file stays. Every repaired video is looked at again before it gets its name; when something is wrong with it, it is thrown away and the list says so.

## 🔧 Settings

<img src="docs/settings.png" alt="The settings of VideoCatcher: on the left what they are about, on the right the page Downloads with their number, the folder and the usual options" width="860">

Everything can be set on the page: under **Settings**, where every change counts at once, and under **Options** beside the link, where **Save as standard** keeps them for new downloads. The same settings live in a text file you can edit too: `VideoCatcher.ini` ([where it is](#-where-its-files-live)). Your own comments in that file stay when the page saves. In a terminal: `videocatcher set parallelDownloads=3`.

| Setting | Default | Meaning |
|---|---|---|
| `downloadFolder` | empty | Folder for downloads; empty means `VideoCatcher` in your folder for downloads |
| `fileName` | `%(title)s [%(id)s].%(ext)s` | File name pattern of yt-dlp, below the download folder |
| `quality` | `best` | `best`, `2160`, `1440`, `1080`, `720`, `480`, `360`, `audio` |
| `container` | `auto` | `auto`, `mp4`, `phone` (an MP4 every phone plays), `mkv`, `webm` |
| `audioFormat`, `audioQuality` | `best` | For audio only: `mp3`, `m4a`, `opus`, `flac`, `wav`; 128 to 320 kbit/s |
| `subtitles`, `subtitleLanguages`, `autoSubtitles` | `none`, `de,en`, `false` | `embed`, `file` or `both`; languages separated by commas, or `all` |
| `playlist` | `single` | `single` (only the video) or `all` (the whole playlist) |
| `embedThumbnail`, `embedMetadata`, `embedChapters` | `false`, `true`, `true` | What goes into the file |
| `sponsorBlock` | `off` | YouTube sponsor segments: `mark` as chapters or `remove` |
| `speedLimit`, `fragments` | empty, `4` | e.g. `5M`; parts of a stream loaded at once (1 to 16) |
| `cookiesFromBrowser` | `none` | `firefox`, `chrome`, `edge`, `brave`, `opera`, `vivaldi`, `chromium` |
| `parallelDownloads` | `2` | 1 to 5 |
| `checkUpdatesAtStart` | `true` | Look for a new yt-dlp and a newer VideoCatcher at every start (for VideoCatcher also every six hours) |
| `autoUpdate` | `false` | Install a newer VideoCatcher by itself, when nothing is loading and no page is in front |
| `browser` | | The browser the program opens its page in; empty: the default browser, `none`: no browser |
| `language` | `auto` | `auto`, `en`, `de` |
| `watchClipboard` | `false` | Offer links as soon as they are copied |
| `linkTo` | empty | A button at the top that opens another page of yours, e.g. another program on the same server. Only a shortcut: it has nothing to do with where videos are saved |
| `tidyFileNames` | `true` | Rename downloaded files: letters and digits stay, everything else becomes one dot |
| `speedPercent` | `100` | The speed slider, 1 to 100; 100 means no limit |
| `measuredSpeed` | `0` | 100 % of the slider in bytes per second, measured by VideoCatcher itself; set it to `0` to measure again |
| `port` | `47924` | Port of the page on this computer; change it only when another program needs it |
| `serverAddress`, `serverHosts`, `serverFolder` | empty | Only for a server, written by its [setup](docs/server.md) |

An invalid value is reported in the activity log, and its default is used instead.

**Logins from the browser:** for videos you only see when logged in, log in to the site in your browser and choose that browser under **More options**. This is off until you choose it. VideoCatcher then reads the cookies of that browser anew for each download, also from an open Firefox and also logins without "stay signed in"; yt-dlp gets them in a copy that is deleted afterwards, and each site is sent only its own. To use it for everything, also for videos sent from a phone, press **Save as standard**. Firefox works best; Chrome and Edge often lock their cookies on Windows, then close the browser completely and try again.

**Logins as text or from a file:** under **Settings**, **Logins of sites**, paste the cookies of a site you are signed in to or add them as a file. Any form an extension of your browser gives them will do: Netscape (`cookies.txt`), JSON, header string or a copied cURL command; on an iPhone an app such as Cookie Editor copies them. When the text does not say which site it is from, the page asks. It is used for that site only, kept encrypted, never shown again, and deleted with one click. It is as good as a password: do not leave the file or the text lying around. Some sites tie a login to an internet address; then sign in from the computer VideoCatcher runs on.

**Remember the login:** in the browser extension, below *Send the site's login (cookies) along*, a second tick keeps the login of the site: later videos from it use it too, also links from your phone. Every video sent with both ticks renews it. Both ticks are off until you set them. When a site wants a login although it got one, VideoCatcher tries the next one there is by itself: the one sent with the video, then the browser you chose, then the one kept for the site.

**YouTube** can ask for a login even for free videos, above all when VideoCatcher runs on a server. First try it without one. If you need one, better take a second account: YouTube can lock an account that downloads a lot. It also ends logins sooner than other sites when you go on surfing with them; Firefox on the computer VideoCatcher runs on holds best.

## 📁 Where its files live

| What | Where |
|---|---|
| Settings | `%APPDATA%\VideoCatcher\VideoCatcher.ini` |
| yt-dlp, FFmpeg, Deno | `%LOCALAPPDATA%\VideoCatcher\bin\` |
| Download list | `%LOCALAPPDATA%\VideoCatcher\queue.json` |
| Recordings from the browser | `%LOCALAPPDATA%\VideoCatcher\recordings\` (removed when the film is made; one that nobody took goes after a day) |
| VideoCatcher's own part of yt-dlp | `%LOCALAPPDATA%\VideoCatcher\plugin\` (one Python file, written again at every start when it was changed) |
| Unfinished parts | `%LOCALAPPDATA%\VideoCatcher\partial\` (kept while a download is paused, removed when it ends; the finished video is checked, repaired and named here and only then put into your folder) |
| Log | `%LOCALAPPDATA%\VideoCatcher\logs\videocatcher.log` (the helper of the extension: `native-host.log` next to it) |
| What the browsers know about the extension's helper | `%LOCALAPPDATA%\VideoCatcher\native\` and `HKEY_CURRENT_USER\Software\...\NativeMessagingHosts\de.burnersen.videocatcher` (Chrome, Chromium, Edge, Mozilla) |

On **Linux**: settings in `~/.config/videocatcher/videocatcher.ini`, everything else in `~/.local/state/videocatcher/` with the same names, the log is `videocatcher.log` there.

**Portable (Windows):** put an empty file `portable.txt` next to the exe, and everything stays in that folder, also the key that opens the kept logins (else it is Windows that keeps them for your account). The log never grows past 2 MB; three older parts are kept.

## 🐧 Linux

`./videocatcher install` puts the program into `~/.local/bin`, with an entry in the start menu; nothing needs root. `videocatcher uninstall` takes both away again, your videos and settings stay.

- **To update,** click **Update now** on the page when it names a newer version, or run the command of the installation again. The version of before stays beside the program as `.bak`: to go back, quit VideoCatcher, delete the new file and take `.bak` off the name of the old one (on a server: `videocatcher setup back`).
- **To start it again,** when something does not work as it should: **Settings**, **General**, **Restart the program**. Running downloads go on afterwards where they were.
- **The icon in the notification area** needs a desktop that shows such icons (KDE, XFCE, Cinnamon and Ubuntu's GNOME do; plain GNOME needs the extension "AppIndicator"). Without it everything works the same: start VideoCatcher again to get its page back, end it with **Settings**, **General**, **Quit the program**.
- **Browser extension:** Ubuntu's own Firefox and Chromium are Snaps. A Snap may talk to other programs only after you allowed it: the browser asks the first time.
- **In a terminal:** `videocatcher status` says whether it runs, `videocatcher set key=value` changes a setting, `videocatcher --add LINK` adds a link.

## 🌐 What it does on the network

- The pages and media you ask it to download, through yt-dlp.
- GitHub, to find the newest yt-dlp and download it with its signed checksum list: at start (can be switched off) and when you click **Check for updates** (**Settings**, **Updates**).
- GitHub, at the same two moments and every six hours while the program runs, to see whether a newer VideoCatcher was released. It asks for the newest release and sends nothing about you or your version. The new version is downloaded only when you click **Update now**, or by itself when you ticked that.
- GitHub, to download FFmpeg and Deno once, when they are missing. Both are pinned to one version by size and SHA-256 ([runtime.json](runtime.json)).
- The preview pictures of the videos you look up, from the site itself.

For the speed slider, yt-dlp sends its downloads through a small relay inside VideoCatcher, which passes on only as many bytes per second as the slider allows. The relay listens on `127.0.0.1` only (not reachable from other PCs), on a port the system picks, with a password that is new at every start and that only yt-dlp gets; without it, it answers nothing. Encrypted (https) connections pass through it encrypted, and it adds nothing to the requests. A proxy set up in the system is not used for downloads then: the relay connects to the sites directly.

The browser extension only talks to VideoCatcher on this computer, or, when you typed the address of your own server and chose **My server**, to that server over HTTPS. It makes no other requests.

The page of VideoCatcher comes from the program itself, at `http://127.0.0.1:47924`, which only this computer can reach. It opens in every browser of yours: the program asks the system whose browser is calling. Another user of the computer or another web page gets nothing. Nothing else. Details in [CODE_SIGNING.md](CODE_SIGNING.md#privacy-policy).

## 💻 Requirements

Windows 10 or 11, or Linux (tested on Ubuntu 24.04), on x64 or ARM64, and a current browser: Firefox, Chrome, Edge or Safari.

<a id="smartscreen"></a>
**Windows SmartScreen** may warn because the files are not digitally signed yet. Choose "More info", then "Run anyway". Every release is built by GitHub Actions from this repository, never on a private PC, and `SHA256SUMS.txt` in the release lists the checksum of every file.

Only download what you are allowed to: videos you made, that are free, or that the site and the law let you keep. VideoCatcher cannot download videos protected by DRM.

## 🔧 Building it yourself

You need Go (the version in [`go.mod`](go.mod)) and, for the page checks, Node.js. There is no npm and no build step for the page: it is plain HTML, CSS and JavaScript in [`frontend/dist`](frontend/dist).

```
go test ./...
node frontend/app_check.js
node extension/extension_check.js
node extension/build.js 1.2.3      # the extension for Chrome/Edge and Firefox in extension/dist
bash build.sh 1.2.3                # the programs for Windows and Linux in dist
```

`go build` alone makes a program for your own computer that calls itself version `dev`.

## 📜 License

AGPL-3.0-only, see [LICENSE](LICENSE), with a few terms about name and origin: [NOTICE.md](NOTICE.md). Free to use, at home and at work. yt-dlp (Unlicense), FFmpeg (GPL) and Deno (MIT) are separate programs from their own projects; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## 💬 Feedback

Found a bug or have an idea? [Open an issue](https://github.com/burnersen/VideoCatcher/issues). Please attach the log file (see above) and say what you did and what happened. [docs/troubleshooting.md](docs/troubleshooting.md) explains the messages of the page.

## ☕ Support

VideoCatcher is free and made in my spare time, on my own hardware and electricity bill. If it saved you time and you'd like to say thanks, you can [drop a little something in the tip jar on Ko-fi](https://ko-fi.com/burnersen), it keeps motivation and coffee flowing. ☕ Completely optional, and either way: thank you for using it!

## ⚠️ Disclaimer

VideoCatcher is free hobby software, provided **"as is", without any warranty or condition of any kind**. It was built and tested with care, but you use it **at your own risk**. You are responsible for what you download: respect the rights of others and the terms of the sites you use.

Where this README describes what VideoCatcher does, checks or never does, that is how it is designed to work, not a promise or guarantee: software can have bugs, and systems, services and other programs do not always behave as expected. As far as the applicable law allows, the author is not liable for any damages or data loss arising from the use of this software. See sections 15 and 16 of the [license](LICENSE).
