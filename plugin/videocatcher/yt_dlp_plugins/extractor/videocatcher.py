# VideoCatcher (https://github.com/burnersen/VideoCatcher)
# Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
# SPDX-License-Identifier: AGPL-3.0-only
#
# What Video-Catcher adds to yt-dlp's reader for sites yt-dlp has no reader
# of its own for ("generic"). yt-dlp loads it with --plugin-dirs; nothing of
# yt-dlp itself is changed, and every site with its own reader stays as it is.
#
#  1. A stream list (HLS, DASH) is known by what is in it, not by what the
#     server calls it, and it is asked for once: some links open only once.
#  2. A file without a usable extension gets the one its first bytes say.
#  3. If yt-dlp finds nothing on a page, the page is read more closely: links
#     in scripts and JSON, written with escapes, packed, as base64, and
#     embedded players two levels deep, each asked with the page it is on.
#     What the scripts of the page ask for (a list without a name, the
#     settings of the player as JSON) is asked as well.
#  4. A stream that is live says so.
#
# Everything read here comes from web pages: it is only ever searched for web
# links, never run. A page on the internet never leads into the own network
# (own_network): it could reach the router or a service of this computer.
import base64
import binascii
import functools
import hashlib
import html as htmllib
import ipaddress
import json
import re
import socket
import urllib.parse
import xml.etree.ElementTree

from yt_dlp.extractor.generic import GenericIE
from yt_dlp.utils import (
    PACKED_CODES_RE,
    ExtractorError,
    decode_packed_codes,
    smuggle_url,
    unsmuggle_url,
)

MAX_FRAMES = 10  # embedded pages read for one link
MAX_DEPTH = 3  # a player in a player in a player
MAX_TEXT = 6 << 20  # a page of script heavy sites has 1 to 3 MB
MAX_CHECKS = 6  # links without an extension that are looked into
MAX_CALLS = 6  # addresses the page's scripts ask, that are asked as well
MAX_ANSWER = 1 << 20  # of the answer to one of them

FILE_EXTS = 'mp4|m4v|webm|mkv|mov|flv|avi|ogv|mpg|mpeg|3gp|wmv'
AUDIO_EXTS = 'mp3|m4a|aac|ogg|opus|flac|wav'
LIST_EXTS = 'm3u8|mpd'

# Names of fields players keep their stream in.
KEYS = (
    r'file|src|source|url|video|stream|hls|dash|mp4|playlist|manifest|media|content'
    r'|(?:video|stream|hls|dash|mp4|media|content|file|play|playback|source|manifest|playlist|master|embed|progressive|download)_?(?:url|src|file|link|path|uri|hls|source)'
    r'|hls_?\w{0,12}|m3u8\w{0,8}|\w{0,12}m3u8|\d{3,4}p?|auto|hd|sd')

# Every length here has an end, and "//" does not follow a letter: on a page
# with megabytes of pictures written into it a search would take minutes.
RE_MEDIA = re.compile(
    rf'''(?ix)
    (?P<url>(?:https?:|(?<![\w+/:]))//[^\s"'<>\\|^`{{}}()\[\]]{{1,2000}}?\.(?:{FILE_EXTS}|{AUDIO_EXTS}|{LIST_EXTS})(?:/?\?[^\s"'<>\\|^`]*)?(?=$|[\s"'<>\\|^`,;)\]}}])
      |(?<=["'(=])/?[\w%~@+-][^\s"'<>\\|^`{{}}()\[\]:]{{0,300}}?\.(?:{FILE_EXTS}|{LIST_EXTS})(?:\?[^\s"'<>\\|^`]*)?(?=["')]))''')
# What stands before a file name that is only a name: many hosts call a video
# by its file, <meta name="og:title" content="Film.mp4">, "fileName": "Film.mp4".
RE_NAMED = re.compile(
    r'''(?i)(?:content|title|name|alt|label|caption|description|download|placeholder)["']?\s*[:=]\s*["']$''')
RE_KEYED = re.compile(
    rf'''(?ix)["']?\b(?P<key>{KEYS})["']?\s*[:=]\s*(?P<q>["'])(?P<url>(?:https?:)?//[^\s"'<>\\]+|/[\w%~@+-][^\s"'<>\\]*)(?P=q)''')
RE_FRAME = re.compile(
    r'''(?ix)<(?:iframe|frame|embed)\b[^<>]{0,8000}>''')
RE_FRAME_SRC = re.compile(
    r'''(?ix)(?:^|[\s"'])(?:data-)?(?:[a-z]+-)*(?:src|url|embed|iframe|frame|player|lazy|litespeed-src|link)\s*=\s*(?P<q>["']?)(?P<url>[^\s"'<>]+)(?P=q)''')
RE_FRAME_KEY = re.compile(
    r'''(?ix)["']?\b(?:embed_?url|embed_?link|iframe(?:_?(?:url|src))?|player_?(?:url|link|src)|frame_?(?:url|src))["']?\s*[:=]\s*(?P<q>["'])(?P<url>(?:https?:)?//[^\s"'<>\\]+|/[^\s"'<>\\]+)(?P=q)''')
# An address a script hands to something that loads or plays: fetch("..."),
# x.open("GET", "..."), $.getJSON("..."), hls.loadSource("..."), play(el, "...").
RE_CALLED = re.compile(
    r'''(?ix)(?:fetch|open|get|json|ajax|load\w{0,12}|play\w{0,12}|src|source|setup|hls\w{0,12}|stream\w{0,8}|video\w{0,8})\s*\((?:\s*["']GET["']\s*,)?
    [^"'`;{}]{0,80}(?P<q>["'`])(?P<url>(?:https?:)?//[^\s"'`<>\\]{4,1000}|/[\w%~@+-][^\s"'`<>\\]{0,1000})(?P=q)''')
# Only what sounds like the film is asked, and nothing that does something.
RE_FILM_CALL = re.compile(r'(?i)play|video|media|stream|source|config|episode|film|movie|watch|embed|hls|dash|manifest|m3u|clip|vod|content')
RE_NO_CALL = re.compile(
    r'(?i)log-?(?:in|out)|sign-?(?:in|out|up)|register|delete|remove|report|subscri|track|analytic|telemetry|beacon|stat(?:s|istic)|count|rating|vote|like|comment|history|progress|search|related|recommend|suggest|playlists?$'
    r'|\$\{|\.(?:js|mjs|css|html?|jpe?g|png|gif|webp|avif|svg|ico|woff2?|vtt|srt|wasm|mp3)(?:$|\?)')
RE_PICTURE = re.compile(r'(?i)data:(?:image|font|audio|application/(?:font|x-font))[\w/.+;=-]{0,80};base64,[A-Za-z0-9+/=]{100,}')
RE_HEIGHT = re.compile(r'(?i)(?<![0-9])(2160|1440|1080|720|576|540|480|360|320|270|240|180|144)p?(?![0-9])')
RE_DIMENSIONS = re.compile(r'(?<!\d)(\d{3,4})x(\d{3,4})(?!\d)')

# Not the film: what players show on the time line, on hover, or before it.
RE_SIDE = re.compile(
    r'(?i)(?:^|[/_.=-])(?:preview|previews|thumb|thumbs|thumbnail|thumbnails|sprite|sprites|storyboard|teaser|trailer|hover|poster|vast|vpaid|preroll|adverts?|ads?|banner|promo|placeholder|blank|loading|intro|silence|sample)(?:[/_.=0-9-]|$)')
# Frames that never hold the film.
RE_JUNK_HOST = re.compile(
    r'(?i)(?:^|\.)(?:google\.[a-z.]+|googletagmanager\.com|googlesyndication\.com|doubleclick\.net|gstatic\.com|recaptcha\.net|hcaptcha\.com|challenges\.cloudflare\.com'
    r'|disqus\.com|facebook\.net|addthis\.com|sharethis\.com|adnxs\.com|criteo\.com|amazon-adsystem\.com|taboola\.com|outbrain\.com|exoclick\.com|exosrv\.com|juicyads\.com'
    r'|trafficjunky\.net|adsterra\.com|popads\.net|cookiebot\.com|usercentrics\.eu|consensu\.org|hotjar\.com|intercom\.io|zendesk\.com|stripe\.com|paypal\.com)$')

# Names that say nothing: a file called "index" is not the same as the next.
PLAIN_IDS = {'', 'index', 'master', 'playlist', 'manifest', 'chunklist', 'main', 'video', 'stream', 'media', 'hls', 'dash',
             'file', 'play', 'player', 'embed', 'watch', 'view', 'mp4', 'download', 'source', 'output', 'default', 'prog_index', 'get'}


def magic_ext(data):
    """The extension the first bytes of a file stand for, or None."""
    if len(data) >= 12 and data[4:8] in (b'ftyp', b'styp', b'moov', b'moof'):
        return 'm4a' if data[8:11] == b'M4A' else 'mp4'
    if data.startswith(b'\x1a\x45\xdf\xa3'):
        return 'webm' if b'webm' in data[:64] else 'mkv'
    if data.startswith(b'FLV\x01'):
        return 'flv'
    if data.startswith(b'RIFF') and data[8:12] == b'AVI ':
        return 'avi'
    if data.startswith(b'OggS'):
        return 'ogg'
    if len(data) > 376 and data[0] == data[188] == data[376] == 0x47:
        return 'ts'
    if data.startswith((b'ID3', b'\xff\xfb')):
        return 'mp3'
    return None


def list_kind(data):
    """'hls' or 'dash' if this is a stream list, whatever its name."""
    head = data.lstrip(b'\xef\xbb\xbf \r\n\t')[:400]
    if head.startswith(b'#EXTM3U'):
        return 'hls'
    if re.match(rb'(?:<\?xml[^>]*>\s*)?(?:<!--.*?-->\s*)?<(?:\w+:)?MPD\b', head, re.DOTALL):
        return 'dash'
    return None


class Peeked:
    """A response of which the first bytes were read: they come again."""

    def __init__(self, response, head):
        self._response, self._head = response, head

    def read(self, amt=None):
        if amt is None or amt < 0:
            head, self._head = self._head, b''
            return head + self._response.read()
        head, self._head = self._head[:amt], self._head[amt:]
        return head if len(head) == amt else head + self._response.read(amt - len(head))

    def __getattr__(self, name):
        return getattr(self._response, name)


class FoundList(Exception):
    def __init__(self, kind, response, text):
        super().__init__(kind)
        self.kind, self.response, self.text = kind, response, text


def unescape_js(text):
    text = text.replace('\\/', '/')
    text = re.sub(r'\\u([0-9a-fA-F]{4})', lambda m: chr(int(m[1], 16)), text)
    return re.sub(r'\\x([0-9a-fA-F]{2})', lambda m: chr(int(m[1], 16)), text)


def base64_texts(text):
    """Base64 that holds a web link or JSON: a common way to hide one."""
    # aHR0c = "http", Ly9 = "//", eyJ = '{"', W3s = '[{', I0VYVE0 = "#EXTM"
    for m in list(re.finditer(r'(?:aHR0c|Ly9|eyJ|W3si|I0VYVE0)[A-Za-z0-9+/_=-]{16,}', text))[:60]:
        raw = m[0].rstrip('=').replace('-', '+').replace('_', '/')
        try:
            yield base64.b64decode(raw + '=' * (-len(raw) % 4)).decode('utf-8', 'ignore')
        except (binascii.Error, ValueError):
            continue


def layers(page):
    """The page, and what its scripts hold in other clothes."""
    page = RE_PICTURE.sub('', page)[:MAX_TEXT]
    text = unescape_js(page)
    if '&quot;' in text or '&#' in text or '&amp;' in text:
        text = unescape_js(htmllib.unescape(text))
    out = [text]
    for m in list(re.finditer(PACKED_CODES_RE, page))[:12]:
        try:
            out.append(unescape_js(decode_packed_codes(page[m.start():m.end()])))
        except Exception:  # a packer with a twist of its own: nothing to read there
            continue
    for t in list(out):
        out.extend(unescape_js(x) for x in base64_texts(t))
        # Written back to front, or as a row of character numbers.
        if re.search(r'(?:8u3m|4pm)\.', t):
            out.append(t[::-1])
        for m in list(re.finditer(r'(?:fromCharCode\(|\[)\s*((?:\d{2,3}\s*,\s*){12,}\d{2,3})\s*[)\]]', t))[:12]:
            out.append(''.join(chr(int(n)) for n in m[1].split(',')))
        if re.search(r'(?i)https?%3A%2F%2F', t):
            out.append(re.sub(r'(?i)https?%3A%2F%2F[^\s"\'<>&]+', lambda m: urllib.parse.unquote(m[0]), t))
    return out


@functools.lru_cache(maxsize=256)
def own_network(host):
    """Whether a host is this computer or in the own network, by its address."""
    try:
        found = {info[4][0].partition('%')[0] for info in socket.getaddrinfo(host, None)}
    except (OSError, UnicodeError):
        return False  # not known here: nothing can be reached there either, or a proxy asks for it
    return any(not ipaddress.ip_address(ip).is_global for ip in found)


def leads_inside(url, page_url):
    """A link of a page on the internet to an address in the own network."""
    host, page_host = (urllib.parse.urlparse(u).hostname or '' for u in (url, page_url))
    return host != page_host and own_network(host) and not own_network(page_host)


class Candidate:
    def __init__(self, url, pos, layer, height, sure):
        self.url, self.pos, self.layer, self.height, self.sure = url, pos, layer, height, sure
        self.path = urllib.parse.urlparse(url).path
        self.ext = (re.search(r'\.([a-z0-9]{2,4})/?$', self.path.lower()) or [None, ''])[1]

    @property
    def is_list(self):
        return self.ext in LIST_EXTS.split('|')

    @property
    def stem(self):
        """The address without the parts that name a quality."""
        s = re.sub(r'(?i)(?<![a-z0-9])(?:2160|1440|1080|720|576|540|480|360|320|270|240|180|144)p?(?:\d{2})?(?![0-9a-z])', '', self.path)
        return re.sub(r'(?i)(?<![a-z])(?:uhd|fhd|hd|sd|hq|lq|high|medium|low|mobile|web)(?![a-z])|\d{3,4}x\d{3,4}|\d{3,5}k(?:bps)?', '', s)


def height_near(text, start, end, url):
    """How high the picture of a link is, from the link or its label."""
    m = RE_DIMENSIONS.search(url)
    if m:
        return int(m[2])
    m = RE_HEIGHT.search(url.rpartition('//')[2].partition('/')[2])
    if m:
        return int(m[1])
    # {"label": "720p", "file": "..."}, "720p": "...", {file: "...", label: "720p"}
    before = re.split(r'[{}\[\]<>;]', text[max(0, start - 120):start])[-1]
    after = re.split(r'[{}\[\]<>;]', text[end:end + 120])[0]
    m = re.search(r'(?<![0-9])(2160|1440|1080|720|576|540|480|360|240|180|144)p?["\']?\s*[:=]\s*["\']?$', before)
    if m:
        return int(m[1])
    for part in (before, after):
        m = re.search(r'''(?i)["']?(?:label|res|resolution|quality|height|size|title|name|type|format)["']?\s*[:=]\s*["']?[^"',}]{0,16}?(2160|1440|1080|720|576|540|480|360|240|180|144)''', part)
        if m:
            return int(m[1])
    return None


def candidates(page, base):
    """All links on a page that may be video, in the order of the page."""
    found, seen = [], set()
    for n, text in enumerate(layers(page)):
        for sure, regex in ((True, RE_MEDIA), (False, RE_KEYED)):
            for m in regex.finditer(text):
                raw = m['url'].strip()
                if '/' not in raw and RE_NAMED.search(text[max(0, m.start('url') - 40):m.start('url')]):
                    continue
                # "/v.mp4?start=" + n: a script puts the piece it wants
                # behind it; without that it is the whole film.
                raw = re.sub(r'(?:[?&][\w-]+=)+$', '', raw)
                url = urllib.parse.urljoin(base, raw)
                if not url.startswith(('http://', 'https://')) or len(url) > 4096:
                    continue
                key = url.partition('#')[0]
                if key in seen or key == base.partition('#')[0]:
                    continue
                c = Candidate(url, m.start('url'), n, height_near(text, m.start('url'), m.end('url'), url), sure)
                if not sure and c.ext and not re.fullmatch(r'php\d?|aspx?|do|cgi|txt|json|m3u|bin|dat', c.ext):
                    continue  # a picture, a script, a page: known not to be video
                if RE_SIDE.search(c.path) or re.search(rf'\.(?:{FILE_EXTS})\.(?:jpe?g|png|webp|vtt)', url):
                    continue
                seen.add(key)
                found.append(c)
    found.sort(key=lambda c: (not c.sure, c.layer, c.pos))
    return found


def called(page, base):
    """Addresses the scripts of a page ask for, as far as they sound like the film."""
    seen, result = {base.partition('#')[0]}, []
    for text in layers(page):
        for m in RE_CALLED.finditer(text):
            url = urllib.parse.urljoin(base, m['url'].strip()).partition('#')[0]
            path = url.partition('//')[2].partition('/')[2]
            if url in seen or not url.startswith(('http://', 'https://')) or not RE_FILM_CALL.search(path) or RE_NO_CALL.search(path) or RE_SIDE.search('/' + path):
                continue
            seen.add(url)
            result.append(url)
    return result


def frames(page, base):
    """Addresses of embedded players, the likely ones first."""
    out = []
    for text in layers(page):
        for tag in RE_FRAME.finditer(text):
            m = None
            for m in RE_FRAME_SRC.finditer(tag[0]):
                url = m['url']
                if re.match(r'(?i)(?:about:|javascript:|data:|blob:|#)', url):
                    continue
                out.append(htmllib.unescape(url))
        out.extend(m['url'] for m in RE_FRAME_KEY.finditer(text))
    seen, result = set(), []
    for raw in out:
        url = urllib.parse.urljoin(base, raw).partition('#')[0]
        host = urllib.parse.urlparse(url).hostname or ''
        if not url.startswith(('http://', 'https://')) or url in seen or url == base.partition('#')[0] or RE_JUNK_HOST.search(host):
            continue
        seen.add(url)
        result.append(url)
    result.sort(key=lambda u: not re.search(r'(?i)embed|player|video|stream|/e/|/v/|play|watch', u))
    return result


class VideoCatcherGenericIE(GenericIE, plugin_name='videocatcher'):
    _vc_first = False
    _vc_head = b''

    # --- picture and sound in two files (plugin.go, pairLink) ---

    def _vc_pair(self, url):
        query = urllib.parse.parse_qs(urllib.parse.urlparse(url).query)
        links = [query.get(k, [''])[0] for k in 'va']
        if not all(re.match('https?://', link) for link in links):
            raise ExtractorError('Not a web link', expected=True)
        video_id = self._vc_id(links[0], self._generic_id(links[0]))
        formats = []
        for link, part in zip(links, ({'format_id': 'video', 'acodec': 'none'}, {'format_id': 'audio', 'vcodec': 'none'})):
            response = self._request_webpage(link, video_id, headers={'Range': 'bytes=0-511'})
            ext = magic_ext(response.read(512)) or 'mp4'
            response.close()
            if 'vcodec' in part and ext == 'mp4':
                ext = 'm4a'
            formats.append({'url': link, 'ext': ext, **part})
        return {'id': video_id, 'title': video_id, 'formats': formats}

    # --- 1 and 2: known by content ---

    def _request_webpage(self, *args, **kwargs):
        response = super()._request_webpage(*args, **kwargs)
        if not self._vc_first or response is False:
            return response
        self._vc_first = False
        head = response.read(512)
        self._vc_head = head
        kind = list_kind(head)
        if kind:
            data = head + response.read()
            raise FoundList(kind, response, data.decode('utf-8', 'ignore').lstrip('\ufeff'))
        return Peeked(response, head)

    def _real_extract(self, url):
        plain, smuggled = unsmuggle_url(url, {})
        if plain.startswith('videocatcher://pair?'):
            return self._vc_pair(plain)
        self._vc_first, self._vc_head = plain.startswith(('http://', 'https://')), b''
        try:
            info = super()._real_extract(url)
        except FoundList as found:
            return self._vc_list_info(plain, smuggled, found)
        finally:
            self._vc_first = False
        if info.get('_type', 'video') == 'video':
            self._vc_fix_file(plain, info)
        return info

    def _vc_id(self, url, video_id):
        if (video_id or '').lower() in PLAIN_IDS:
            return hashlib.sha256(url.partition('?')[0].encode()).hexdigest()[:8]
        return video_id

    def _vc_fix_file(self, url, info):
        ext = magic_ext(self._vc_head)
        if ext and info.get('direct'):
            for f in info.get('formats') or [info]:
                if f.get('ext') != ext and f.get('ext') not in ('m4v', 'mov', 'm4a', 'mp4', 'webm', 'mkv', '3gp', 'mts', 'm2ts'):
                    f['ext'] = ext
            info['id'] = self._vc_id(url, info.get('id'))

    def _vc_list_info(self, url, smuggled, found):
        video_id = self._vc_id(url, smuggled.get('force_videoid') or self._generic_id(url))
        base = found.response.url or url
        info = {'id': video_id, 'title': self._generic_title(url) or video_id}
        referer = smuggled.get('referer')
        if found.kind == 'hls':
            self.report_detected('HLS list')
            info['formats'], info['subtitles'], more = self._vc_hls(found.text, base, video_id, referer)
            info.update(more)
        else:
            self.report_detected('DASH list')
            doc = xml.etree.ElementTree.fromstring(found.text.encode())
            info['formats'], info['subtitles'] = self._parse_mpd_formats_and_subtitles(
                doc, mpd_base_url=base.partition('?')[0].rpartition('/')[0], mpd_url=base)
            info['live_status'] = 'is_live' if doc.get('type') == 'dynamic' else None
        if referer:
            info['http_headers'] = {'Referer': referer}
        return info

    def _vc_hls(self, text, url, video_id, referer=None):
        """Formats of an HLS list that is here already, its length, or that it is live."""
        headers = {'Referer': referer} if referer else {}
        formats, subtitles = self._parse_m3u8_formats_and_subtitles(text, url, 'mp4', m3u8_id='hls', headers=headers, video_id=video_id)
        # A list of qualities does not tell how long the video is or whether
        # it is live; the best quality's own list does. What was read stays
        # with the format, so it is not asked for again.
        best = max((f for f in formats if f.get('vcodec') != 'none'), key=lambda f: (f.get('height') or 0, f.get('tbr') or 0), default=None)
        if not best:
            return formats, subtitles, {}
        if '#EXT-X-TARGETDURATION' not in text:
            try:
                res = super()._request_webpage(best['url'], video_id, note='Reading the list of the best quality', headers=headers)
                text, url = res.read().decode('utf-8', 'ignore'), res.url
            except Exception as e:  # the download says what is wrong with it
                self.write_debug(f'list of the best quality not read: {e}')
                return formats, subtitles, {}
            if '#EXT-X-TARGETDURATION' not in text:
                return formats, subtitles, {}
        if '#EXT-X-ENDLIST' not in text and 'PLAYLIST-TYPE:VOD' not in text:
            return formats, subtitles, {'live_status': 'is_live'}
        best['url'], best['hls_media_playlist_data'] = url, text
        seconds = sum(float(x) for x in re.findall(r'(?m)^#EXTINF:\s*(\d+(?:\.\d+)?)', text))
        return formats, subtitles, {'duration': round(seconds) or None}

    # --- 3: read the page more closely ---

    def _extract_embeds(self, url, webpage, *, urlh=None, info_dict={}):
        embeds = list(super()._extract_embeds(url, webpage, urlh=urlh, info_dict=info_dict) or [])
        if embeds:
            return embeds
        plain, _ = unsmuggle_url(url, {})
        self.to_screen('Reading the page more closely')
        state = {'frames': 0, 'seen': {plain.partition('#')[0]}, 'checks': 0, 'calls': 0}
        info = self._vc_scan(urlh.url if urlh else plain, webpage, dict(info_dict), state, 1)
        return [info] if info else []

    def _vc_scan(self, page_url, page, info_dict, state, depth):
        video_id = self._vc_id(page_url, info_dict.get('id') or self._generic_id(page_url))
        found = candidates(page, page_url)
        info = self._vc_from_lists([c for c in found if c.is_list], page_url, video_id)
        files = self._vc_files([c for c in found if c.sure and not c.is_list], page_url, video_id)
        if info:
            return info
        if files:
            return files
        # Embedded players before links that only may be video.
        for frame in frames(page, page_url):
            if frame in state['seen'] or state['frames'] >= MAX_FRAMES:
                continue
            state['seen'].add(frame)
            state['frames'] += 1
            info = self._vc_frame(frame, page_url, info_dict, state, depth)
            if info:
                return info
        for c in found:
            if c.sure or state['checks'] >= MAX_CHECKS:
                continue
            state['checks'] += 1
            info = self._vc_look(c.url, page_url, video_id)
            if info:
                return info
        for url in called(page, page_url):
            if url in state['seen'] or state['calls'] >= MAX_CALLS:
                continue
            state['seen'].add(url)
            state['calls'] += 1
            answer = []
            info = self._vc_look(url, page_url, video_id, answer=answer)
            if not info and answer and depth < MAX_DEPTH:
                info = self._vc_scan(page_url, answer[0], info_dict, state, depth + 1)
            if info:
                return info
        return None

    def _vc_from_lists(self, lists, page_url, video_id):
        for c in lists[:MAX_CHECKS]:
            info = self._vc_look(c.url, page_url, video_id, c.height)
            if info:
                return info
        return None

    def _vc_open(self, url, page_url, video_id, **kwargs):
        """Asks for a link of a page, but never for one that leads into the own network."""
        refused = ExtractorError('The page leads into the own network', expected=True)
        if leads_inside(url, page_url):
            raise refused
        response = super()._request_webpage(url, video_id, **kwargs)
        if leads_inside(response.url or url, page_url):  # redirected there
            response.close()
            raise refused
        return response

    def _vc_look(self, url, page_url, video_id, height=None, answer=None):
        """Opens a link and says what it is, by its first bytes. Words go into answer, if that is a list."""
        try:
            response = self._vc_open(url, page_url, video_id, note='Looking into a link of the page',
                                     headers={'Referer': page_url, 'Accept-Encoding': 'identity'})
            head = response.read(512)
            kind = list_kind(head)
            if kind:
                info = self._vc_list_info(url, {'referer': page_url, 'force_videoid': video_id},
                                          FoundList(kind, response, (head + response.read()).decode('utf-8', 'ignore').lstrip('\ufeff')))
                del info['title']  # the page has a better one
                return info if info['formats'] else None
            ext = magic_ext(head)
            if not ext and answer is not None and b'\0' not in head:
                answer.append((head + response.read(MAX_ANSWER)).decode('utf-8', 'ignore'))
            response.close()
        except Exception as e:  # one link of many: the next one
            self.write_debug(f'link not usable: {e}')
            return None
        if not ext:
            return None
        self.report_detected('video file')
        return {'id': video_id, 'formats': [{'url': url, 'ext': ext, 'height': height, 'http_headers': {'Referer': page_url}}]}

    def _vc_files(self, files, page_url, video_id):
        """The first video of the page, with all its qualities."""
        group = []
        for c in files:
            if c.ext in AUDIO_EXTS.split('|') or leads_inside(c.url, page_url):
                continue
            if not group:
                group.append(c)
                continue
            last = group[-1]
            same = c.stem == group[0].stem and (c.height or group[0].height)
            listed = (c.layer == last.layer and c.pos - last.pos < 500 and c.height and last.height
                      and c.height not in [g.height for g in group])
            if same or listed:
                group.append(c)
        for c in group[1:] or []:
            if not c.height:
                group = [g for g in group if g.height] or group[:1]
                break
        good = []
        for c in sorted(group, key=lambda c: -(c.height or 0))[:8]:
            # One dead link must not end the download when others work.
            if len(group) > 1 and not self._is_valid_url(c.url, video_id, headers={'Referer': page_url, 'Range': 'bytes=0-1023'}):
                continue
            good.append({'url': c.url, 'format_id': f'{c.height}p' if c.height else 'file', 'height': c.height,
                         'ext': c.ext if c.ext != 'm4v' else 'mp4', 'http_headers': {'Referer': page_url}})
        if not good:
            return None
        self.report_detected('video file', len(good))
        return {'id': video_id, 'formats': good}

    def _vc_frame(self, frame, page_url, info_dict, state, depth):
        # A player yt-dlp knows (YouTube, Vimeo ...) goes to its reader.
        for ie in self._downloader._ies.values():
            if ie.ie_key() != 'Generic' and ie.suitable(frame):
                return self.url_result(smuggle_url(frame, {'referer': page_url}), ie)
        try:
            response = self._vc_open(frame, page_url, info_dict.get('id'), note='Reading an embedded player', headers={'Referer': page_url})
            head = response.read(512)
            kind, ext = list_kind(head), magic_ext(head)
            if ext:
                return {'id': self._vc_id(frame, self._generic_id(frame)), 'formats': [{'url': frame, 'ext': ext, 'http_headers': {'Referer': page_url}}]}
            body = (head + response.read(MAX_TEXT)).decode('utf-8', 'ignore')
        except Exception as e:  # one frame of many: the next one
            self.write_debug(f'embedded page not usable: {e}')
            return None
        if kind:
            info = self._vc_list_info(frame, {'referer': page_url}, FoundList(kind, response, body))
            del info['title']
            return info
        inner = dict(info_dict, id=self._vc_id(frame, self._generic_id(frame)))
        try:
            embeds = list(super()._extract_embeds(frame, body, urlh=response, info_dict=inner) or [])
        except ExtractorError as e:
            self.write_debug(f'embedded page: {e}')
            embeds = []
        if embeds:
            for f in embeds[0].get('formats') or []:
                f.setdefault('http_headers', {}).setdefault('Referer', response.url)
            return embeds[0]
        if depth >= MAX_DEPTH:
            return None
        return self._vc_scan(response.url, body, inner, state, depth + 1)
