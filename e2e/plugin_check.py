# VideoCatcher (https://github.com/burnersen/VideoCatcher)
# Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
# SPDX-License-Identifier: AGPL-3.0-only
#
# What the end to end test cannot show, because its pages are on this
# computer themselves: a page on the internet never leads the plugin into
# the own network. Needs the Python that has yt-dlp:
#   python e2e/plugin_check.py
import pathlib
import socket
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent.parent / 'plugin' / 'videocatcher'))
from yt_dlp_plugins.extractor import videocatcher  # noqa: E402

NAMES = {'site.example': '93.184.216.34', 'cdn.example': '151.101.1.1', 'inside.example': '192.168.1.1', 'six.example': '::1'}
ask = socket.getaddrinfo


def answer(host, *args, **kwargs):
    if host in NAMES:
        return [(2, 1, 6, '', (NAMES[host], 0))]
    if host.endswith('.example'):
        raise socket.gaierror('not known')
    return ask(host, *args, **kwargs)


socket.getaddrinfo = answer
bad = 0
for link, page, want in [
        ('https://cdn.example/a.m3u8', 'https://site.example/watch', False),
        ('https://site.example/a.mp4', 'https://site.example/watch', False),
        ('https://unknown.example/a.mp4', 'https://site.example/watch', False),
        ('http://192.168.1.5/film.mp4', 'http://192.168.1.4/', False),  # from one computer at home to another
        ('http://inside.example/a.mp4', 'https://site.example/watch', True),
        ('http://six.example/a.mp4', 'https://site.example/watch', True),
        ('http://192.168.178.1/a.mp4', 'https://site.example/watch', True),
        ('http://10.0.0.1/', 'https://site.example/watch', True),
        ('http://127.0.0.1:8080/a', 'https://site.example/watch', True),
        ('http://localhost/a', 'https://site.example/watch', True),
        ('http://[::1]/a', 'https://site.example/watch', True),
        ('http://169.254.169.254/latest', 'https://site.example/watch', True),
        ('http://2130706433/a', 'https://site.example/watch', True)]:
    ok = videocatcher.leads_inside(link, page) == want
    bad += not ok
    print('ok   ' if ok else 'FAIL ', link, 'from', page)
sys.exit(1 if bad else 0)
