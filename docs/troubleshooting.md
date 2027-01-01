# What the messages mean

The messages VideoCatcher-v2 shows when yt-dlp could not download something,
and what to do. "What yt-dlp said" below a failed download shows yt-dlp's
own words; **Copy details** puts them into the clipboard together with the
message, the link and the version, for a bug report.

| Message | What to do |
|---|---|
| There is no Firefox with logins on the computer VideoCatcher-v2 runs on | Open Firefox there (on a server: on its desktop, as the user the program runs as), sign in to the site and try again. Or choose "None" at "Logins from browser" (More options). |
| The cookies of the chosen browser could not be read | Close that browser completely and try again. Chrome and Edge often block this on Windows; Firefox works best. |
| The site only shows this video to logged-in users | Log in to the site in your browser, then choose it at "Logins from browser" (More options) and try again. Or send the video with the browser extension and tick "Send the site's login (cookies) along"; with "Remember the login" it counts for later videos too. |
| The site asks for a login, although it got the one of your browser | The login in that browser has ended, or it is another account. Open that browser on the computer VideoCatcher-v2 runs on (a server: its desktop), sign in to the site again and look whether the video plays there. Then try again. |
| The video has an age check | Log in to the site in your browser, then choose it at "Logins from browser" (More options) and try again. Or send the video with the browser extension and tick "Send the site's login (cookies) along"; with "Remember the login" it counts for later videos too. |
| The video is protected against copying (DRM) | yt-dlp cannot download protected videos. |
| The video is not available in your country | The site decides this by the location of your internet connection. |
| The video has not started yet | Try again when it is live or has been published. |
| yt-dlp does not know this site and found no video on this page | A page or a player of a site yt-dlp has no reader for cannot be downloaded by its address. In the browser extension, send a stream or file from its list instead of the page or the player. If the list shows none, the site keeps its stream out of sight: click "Record the video" at the top of the extension's window, and "Copy a report" there for an issue. |
| The chosen quality or format is not available for this video | Choose "best" or another quality and try again. |
| FFmpeg is missing for this download | Click "Check for updates" so VideoCatcher-v2 can install it, then try again. |
| The site is limiting downloads right now | Wait a few minutes and try again, or download fewer videos at the same time. |
| The site checks for a real browser and did not let VideoCatcher-v2 in | A bot wall (mostly Cloudflare) stands in front of the site. Open the page in your browser until it plays, then send the video again with the browser extension right away: it passes along the proof that you got in. If that fails too, tick "Send the site's login (cookies) along" there. VideoCatcher-v2 has tried once more answering like a browser before it says this; while it does, the download says "site wants a browser, trying as one", and at the end "still refused, trying as another browser". |
| The site wants a real browser, and this yt-dlp cannot answer like one | Click "Check for updates" to get the newest yt-dlp, then try again. The yt-dlp for Windows on ARM may come without the part for this. |
| The site refused the download | Click "Check for updates"; a new yt-dlp often fixes this. Cookies from your browser can help too. |
| The site no longer accepts the link of this video | Such links are only good for a short time, and often only for the player in the browser. Open the page again, start the video and send it once more; tick "Send the site's login (cookies) along" if you are logged in there. A VPN or proxy that only the browser uses (an add-on, for example) gets in the way too: many links are made for one internet address, and VideoCatcher-v2 has another one then. Turn it off for this video, or use a VPN for the whole PC. VideoCatcher-v2 has tried the page the video was found on before it says this; while it does, the download says "link refused, trying the page instead". |
| The video is not available | It may have been deleted or made private. Check the link in your browser. |
| The site sent a page instead of the video | Open the page in your browser, start the video and send it with the browser extension. What came was a page or a list in words, not a video, so the file was removed. |
| Some parts of this video are missing on the site's server | The download is done, but the picture may jump where a part is missing: the server does not have those parts, for the browser neither. VideoCatcher-v2 asks three times for a part before it goes on without it. If the download failed with this message, try again later. |
| Most of this stream is not on the server (any more) | Reload the page, start the video and send it again. If it stops playing there too, the site no longer has it. |
| The recording has gaps | The video is saved, but the player never loaded parts of it, so they are not in it. Record it again without jumping yourself. If it happens again, move the slider for the speed to the left. |
| There is no video in the recording | Record it again: start the video after the page has loaded, and let it play to the end. |
| The recording needs FFmpeg | Install it in the settings ("Updates", "Check for updates"), then click "Try again". The recording is kept until then. |
| The recording could not be made into a video | Click "Try again". If it stays, record it once more, or open an issue with the log. |
| The disk is full | Free some space or choose another download folder. |
| yt-dlp could not start: there is no room to unpack it | It needs about 100 MB on the disk VideoCatcher-v2 keeps its data on. Free some space there and try again. |
| yt-dlp ended with exit code 255 (up to 1.0.0-beta.27) | The folder for temporary files is full of stopped yt-dlp. Update; what lies there goes away when the computer starts again. |
| VideoCatcher-v2 may not write into the download folder | Choose another folder, or check that no other program has the file open. |
| The site could not be reached | Check the internet connection and try again. VideoCatcher-v2 has tried twice more by itself before it says this (after 30 seconds and after 2 minutes); while it does, the download says "site not reached, trying again soon". |
| Done, with "1 not downloaded" (a playlist) | The other videos are there. The message below and "What yt-dlp said" name the ones that are missing and why (private, deleted, blocked). "Try again" loads the playlist again; what is already in the folder is skipped. |
| The file is no longer there | **Play** could not find the file: it was moved, renamed or deleted after the download. |
| yt-dlp could not download this | The message shows what yt-dlp said. Click "Check for updates" and try again; if it stays, open an issue with the log. |

## What the list says while it tries

| Words in the list | What it means |
|---|---|
| parts are missing on the server, going on without them | A few parts of the stream are gone there; the video is saved without them. |
| site wants a browser, trying as one | The site turned yt-dlp away; it asks once more, answering like your browser. |
| still refused, trying as another browser | The last try: yt-dlp answers like Firefox instead of Chrome (or the other way round). Some sites know only one of the two. |
| link refused, trying the player's list | The link is used up; the copy of the list your browser had still names all parts. |
| this link does not work, trying the next one of the same video | The browser knew more than one link to this video; the next one is tried. |
| this quality does not load, looking for one that does | The site refuses the best quality; the next one that loads is taken. |
| link refused, trying the page instead | The link is no good any more; the page the video was found on is asked for a new one. |
| repairing the video | The film came with a fault, for example its pictures are stored without the right times, so it stutters in every player. It is repaired without converting it; the film stays as good as it was. What was wrong is said in the details of the download. |
| recording the live stream | "Stop and save" ends it and keeps what is there. |
| done, recorded until the stream broke off | The live stream ended without a goodbye; what was there is saved. |

## The browser extension

| Message | What to do |
|---|---|
| This video is copy protected (DRM ...) | Such videos are not downloaded and not recorded. |
| Works / Does not work / Not clear | What VideoCatcher-v2 found out when it loaded the first piece of the video. "Not clear" says nothing about the video: the site did not answer in time, wants a break or cannot be reached. **Check again** asks once more. |
| **Check** instead of an answer | Nobody has opened this link yet, and some links are good for one time only. A click on **Check** opens it; **Download** works without the check. |
| No answer at all, no **Check** button | VideoCatcher-v2 is older than 0.11.0 or not connected, or the tab is being recorded. |
| You are not signed in at your server in this browser | The extension uses the sign-in of the server's page in the same browser. Open it, sign in, open the extension's window again. A private window or a Firefox container has a sign-in of its own that does not count. |
| ... does not answer as a VideoCatcher-v2 server | The address is wrong, the server cannot be reached, or VideoCatcher-v2 there is older than 1.0.0-beta.2. Does its page open in the browser? |
| This needs a newer VideoCatcher-v2 | The extension is newer than the program. Update VideoCatcher-v2. |
| Nothing was recorded | No player fed a video to the browser after the page loaded anew. Start the video, and try the normal list first: a plain video file does not need a recording. |
| 43 of 90 min are recorded ... The rest is missing | The recording ended before the film did (stopped, or the player kept hanging). **Record the rest** goes on at that place. |
| VideoCatcher-v2 has not made the file of the first part yet | It is still putting the first part together, or that failed (FFmpeg missing, disk full): its page says which. Then try again. |
| The first part is not there any more | It is kept for one day, and only while its download stays in the list. Record the video from the start. |
| The recording could not be written | The disk of VideoCatcher-v2's data folder is full, or it may not write there. What came before is saved. |

## The page of VideoCatcher-v2

| Message | What to do |
|---|---|
| No connection to the program. Trying again ... | The page lost its program. It comes back by itself; if not, start VideoCatcher-v2 once more. Downloads do not need the page. |
| VideoCatcher-v2 could not see that this browser is yours | The page at its plain address opens only for browsers of the same user. A security program that reads along, or a browser started as another user, hides that. Choose this browser in the settings and click the icon, or start VideoCatcher-v2 again: it opens the page itself. |
| The update did not work | The old version runs on. The message says why; on a server `sudo videocatcher-v2 setup update` in a terminal does the same. |
| This can only be changed on the computer itself | A page from another device may not change this. Do it on the server, see [server.md](server.md). |
| This device cannot play the file | Save it with **To this device**, or load it again with the file format **MP4 that every phone plays**. |

## Programs

| Message | What to do |
|---|---|
| yt-dlp \<version\> was not installed: its signature is not valid | Nothing was changed, the installed yt-dlp keeps working. If this stays for days, please report it: the release does not carry the signature of the yt-dlp key. |
| Cannot find out which yt-dlp is the newest | GitHub could not be reached. The installed yt-dlp keeps working; try again later. |
| The download of \<program\> does not match its checksum | Nothing was installed. The file was damaged on the way or changed on the server. Try again; if it stays, please report it. |
| Downloads are running right now | yt-dlp is only replaced when no download runs. Check for updates when they are done. |
| The download list was made by a newer version of VideoCatcher-v2 | Update VideoCatcher-v2. The list is not changed by the older version. |
