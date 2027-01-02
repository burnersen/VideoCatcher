# VideoCatcher (https://github.com/burnersen/VideoCatcher)
# Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
# SPDX-License-Identifier: AGPL-3.0-only
#
# Hands a finished film to VideoCatcher while it is still in the folder
# for unfinished parts (place.go). The program looks at it, repairs it, gives
# it its name and puts it into the download folder in one step; this waits so
# long. Without an answer yt-dlp moves the file itself, as ever.
#
#   out:    VCREADY {"n": 1, "file": "<temp>/Film.mp4", "dir": "<folder>"}
#   answer: <temp>/placed-1.json with {"file": "<folder>/Film.mp4"}, or ""
import json
import os
import time

from yt_dlp.postprocessor.common import PostProcessor

LONGEST = 5 * 3600  # seconds; the program stops yt-dlp long before


class VideoCatcherPlacePP(PostProcessor):
    """Runs before the download and puts the real one behind all others."""

    def run(self, info):
        ydl = self._downloader
        if not getattr(ydl, '_videocatcher_place', False):
            ydl._videocatcher_place = True
            ydl.add_post_processor(_HandOverPP(), when='post_process')
        return [], info


class _HandOverPP(PostProcessor):
    asked = 0

    def run(self, info):
        temp = (self._downloader.params.get('paths') or {}).get('temp')
        file = info.get('filepath')
        folder = info.get('__finaldir')
        if not temp or not file or not folder or not os.path.isfile(file):
            return [], info
        if os.path.abspath(os.path.dirname(file)) == os.path.abspath(folder):
            return [], info  # it was there already
        self.asked += 1
        answer = os.path.join(temp, f'placed-{self.asked}.json')
        if os.path.exists(answer):
            os.remove(answer)  # of a run before
        self._downloader.to_stdout('VCREADY ' + json.dumps({
            'n': self.asked, 'file': os.path.abspath(file), 'dir': os.path.abspath(folder)}))
        end = time.monotonic() + LONGEST
        while not os.path.exists(answer):
            if time.monotonic() > end:
                return [], info
            time.sleep(0.05)
        with open(answer, encoding='utf-8') as f:
            to = json.load(f)['file']
        os.remove(answer)
        if to:
            self._follow(info, os.path.basename(file), to)
            info['filepath'] = to
            info['__finaldir'] = os.path.dirname(to)
        return [], info

    @staticmethod
    def _follow(info, name, to):
        """Subtitles and the cover picture go by the name of the film."""
        old, new = os.path.splitext(name)[0], os.path.splitext(to)[0]
        moves = info.get('__files_to_move') or {}
        for at, goal in moves.items():
            rest = os.path.basename(goal or at)
            if rest.startswith(old + '.'):
                moves[at] = new + rest[len(old):]
