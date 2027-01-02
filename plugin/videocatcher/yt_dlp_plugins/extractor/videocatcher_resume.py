# VideoCatcher (https://github.com/burnersen/VideoCatcher)
# Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
# SPDX-License-Identifier: AGPL-3.0-only
#
# Going on with a stream that was stopped in the middle (paused, or the
# program ended) without losing or doubling a part of it.
#
# yt-dlp notes in a file beside the video (.ytdl) how many parts are in it.
# With several parts at a time it notes how many have arrived instead, which
# are more: the parts in between would be missing in the film, without a
# word (e2e/resume_check.py: about one film in six). And when that file was
# half written at the end, yt-dlp begins anew but behind what is there.
#
# So the note says the number of the part that was really written, and how
# long the video was then; what came after that is cut off before going on.
# This is not an extractor: yt-dlp loads every file in this folder, and
# there is no other place to put it. If yt-dlp changes these functions one
# day, everything goes on as without this file.
import contextlib
import json
import os
import re

from yt_dlp.downloader.fragment import FragmentFD


def _length(path):
    try:
        return os.path.getsize(path)
    except OSError:
        return 0


def _patch():
    write, read = FragmentFD._write_ytdl_file, FragmentFD._read_ytdl_file

    def _write_ytdl_file(self, ctx):
        part = re.search(r'-Frag(\d+)$', ctx.get('fragment_filename_sanitized') or '')
        if not part:
            # The beginning: yt-dlp would write behind what an earlier run left.
            if not ctx.get('fragment_index') and 'dest_stream' not in ctx and _length(ctx['tmpfilename']):
                os.truncate(ctx['tmpfilename'], 0)
            return write(self, ctx)
        # In one go: stopped between the number and the length, the next run
        # would not know what to cut off, and have the part after it twice.
        now = {**ctx, 'fragment_index': int(part[1])}
        note = self.ytdl_filename(ctx['filename'])
        try:
            new = ctx['filename'] + '.new'
            write(self, {**now, 'filename': new})
            new = self.ytdl_filename(new)
            with open(new, encoding='utf-8') as f:
                data = json.load(f)
            data['downloader']['current_fragment']['length'] = _length(ctx['tmpfilename'])
            with open(new, 'w', encoding='utf-8') as f:
                json.dump(data, f)
            os.replace(new, note)
        except (OSError, ValueError, KeyError):
            write(self, now)  # without the length it is still the right part

    def _read_ytdl_file(self, ctx):
        read(self, ctx)
        if ctx.get('ytdl_corrupt') is True:
            return
        if not ctx['fragment_index']:  # stopped before the first part was noted: it comes again
            if _length(ctx['tmpfilename']):
                os.truncate(ctx['tmpfilename'], 0)
            return
        with contextlib.suppress(OSError, ValueError, KeyError):
            with open(self.ytdl_filename(ctx['filename']), encoding='utf-8') as f:
                length = json.load(f)['downloader']['current_fragment']['length']
            have = _length(ctx['tmpfilename'])
            if have > length:
                os.truncate(ctx['tmpfilename'], length)
            elif have < length:
                ctx['ytdl_corrupt'] = True

    FragmentFD._write_ytdl_file, FragmentFD._read_ytdl_file = _write_ytdl_file, _read_ytdl_file
    FragmentFD._vc_resume = True


if not hasattr(FragmentFD, '_vc_resume') and hasattr(FragmentFD, '_write_ytdl_file') and hasattr(FragmentFD, '_read_ytdl_file'):
    _patch()
