# VideoCatcher (https://github.com/burnersen/VideoCatcher)
# Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
# SPDX-License-Identifier: AGPL-3.0-only
#
# A stream loaded with several parts at a time is stopped the hard way three
# times and gone on with: the film must have every part once
# (plugin/.../videocatcher_resume.py). Not on Windows (it ends process groups).
#   python e2e/resume_check.py [yt-dlp] [rounds] [--without]
# --without leaves the plugin out and shows what yt-dlp alone does.
import http.server
import os
import pathlib
import random
import signal
import subprocess
import sys
import tempfile
import threading
import time
from concurrent.futures import ThreadPoolExecutor

PARTS, SIZE = 40, 300_000
plugin = pathlib.Path(__file__).resolve().parent.parent / 'plugin'
args = [a for a in sys.argv[1:] if a != '--without']
exe, rounds = args[0] if args else 'yt-dlp', int(args[1]) if len(args) > 1 else 24
more = [] if '--without' in sys.argv else ['--plugin-dirs', str(plugin)]
parts = [os.urandom(16) * (SIZE // 16) for _ in range(PARTS)]


class Site(http.server.BaseHTTPRequestHandler):
    protocol_version = 'HTTP/1.1'

    def log_message(self, *_):
        pass

    def do_GET(self):
        if self.path == '/list.m3u8':
            body = ('#EXTM3U\n#EXT-X-TARGETDURATION:4\n' + ''.join(f'#EXTINF:4,\n{n}.ts\n' for n in range(PARTS)) + '#EXT-X-ENDLIST\n').encode()
        else:
            time.sleep(random.uniform(0.01, 0.15))
            body = parts[int(self.path[1:].partition('.')[0])]
        self.send_response(200)
        self.send_header('Content-Length', str(len(body)))
        self.end_headers()
        self.wfile.write(body)


class Server(http.server.ThreadingHTTPServer):
    daemon_threads = True

    def handle_error(self, *_):  # a stopped download hangs up in the middle
        pass


def film(url):
    """Loads the film with three stops and says what is wrong with it."""
    env = dict(os.environ, no_proxy='127.0.0.1')
    with tempfile.TemporaryDirectory() as d:
        out = pathlib.Path(d, 'film.mp4')
        cmd = [exe, '--ignore-config', '--no-cache-dir', '--quiet', '-N', '8', '--fixup', 'never', '-o', str(out), *more, url]
        for _ in range(3):
            p = subprocess.Popen(cmd, env=env, stderr=subprocess.DEVNULL, start_new_session=True)
            end = time.time() + 30
            while time.time() < end and p.poll() is None and not pathlib.Path(d, 'film.mp4.part').exists():
                time.sleep(0.01)
            try:
                p.wait(random.uniform(0.05, 0.3))
            except subprocess.TimeoutExpired:
                os.killpg(p.pid, signal.SIGKILL)
                p.wait()
        r = subprocess.run(cmd, env=env, capture_output=True, text=True)
        if not out.exists():
            return 'no film: ' + r.stderr[-300:]
        data = out.read_bytes()
        return '' if data == b''.join(parts) else f'{len(data) / SIZE:g} parts instead of {PARTS}, or in the wrong order'


def early(url):
    """Stopped after the first part was written and before it was noted."""
    env = dict(os.environ, no_proxy='127.0.0.1')
    with tempfile.TemporaryDirectory() as d:
        out = pathlib.Path(d, 'film.mp4')
        pathlib.Path(d, 'film.mp4.part').write_bytes(parts[0])
        pathlib.Path(d, 'film.mp4.ytdl').write_text('{"downloader": {"current_fragment": {"index": 0}, "fragment_count": %d}}' % PARTS)
        r = subprocess.run([exe, '--ignore-config', '--no-cache-dir', '--quiet', '-N', '8', '--fixup', 'never', '-o', str(out), *more, url],
                           env=env, capture_output=True, text=True)
        data = out.read_bytes() if out.exists() else b''
        return '' if data == b''.join(parts) else f'stopped at the first part: {len(data) / SIZE:g} parts instead of {PARTS} {r.stderr[-300:]}'


site = Server(('127.0.0.1', 0), Site)
threading.Thread(target=site.serve_forever, daemon=True).start()
with ThreadPoolExecutor(4) as pool:
    said = list(pool.map(lambda _: film(f'http://127.0.0.1:{site.server_port}/list.m3u8'), range(rounds)))
said.append(early(f'http://127.0.0.1:{site.server_port}/list.m3u8'))
rounds += 1
bad = [s for s in said if s]
print('\n'.join(bad + [f'{rounds - len(bad)} of {rounds} films whole']))
sys.exit(1 if bad else 0)
