// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// Makes the test films of the end to end test with FFmpeg: one short clip
// in all the forms sites hand out (a file, HLS with MP4 and with TS parts,
// HLS with a sound track of its own, DASH, picture and sound in two files,
// a copy protected one). Made once per folder.
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

export const seconds = 24;
const version = "2\n"; // raise it when the clips change

export function makeMedia(dir) {
  const done = path.join(dir, "done.txt");
  if (fs.existsSync(done) && fs.readFileSync(done, "utf8") === version) return;
  fs.rmSync(dir, { recursive: true, force: true });
  fs.mkdirSync(dir, { recursive: true });
  const ff = (...args) => execFileSync("ffmpeg", ["-hide_banner", "-loglevel", "error", "-y", ...args], { cwd: dir, stdio: ["ignore", "ignore", "inherit"] });
  const sub = (name) => fs.mkdirSync(path.join(dir, name), { recursive: true });

  // The clip: moving picture with noise (so that it has the size of a real
  // one) and a tone. A key frame every two seconds.
  ff("-f", "lavfi", "-i", `testsrc2=size=640x360:rate=24:duration=${seconds}`, "-f", "lavfi", "-i", `sine=frequency=440:duration=${seconds}`,
    "-vf", "noise=alls=18:allf=t", "-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-profile:v", "high",
    "-b:v", "1600k", "-maxrate", "1800k", "-bufsize", "3000k", "-g", "48", "-keyint_min", "48", "-sc_threshold", "0",
    "-c:a", "aac", "-b:a", "96k", "-ac", "2", "-movflags", "+faststart", "movie.mp4");
  ff("-i", "movie.mp4", "-vf", "scale=320:180", "-c:v", "libx264", "-preset", "veryfast", "-b:v", "300k", "-g", "48", "-keyint_min", "48",
    "-sc_threshold", "0", "-c:a", "copy", "-movflags", "+faststart", "small.mp4");

  // A film whose container says for each picture that it is shown right when
  // it is stored: it stutters in every player.
  ff("-i", "movie.mp4", "-c", "copy", "-bsf:v", "setts=pts=DTS", "disorder.mp4");

  const list = "#EXTM3U\n#EXT-X-VERSION:7\n" +
    '#EXT-X-STREAM-INF:BANDWIDTH=2000000,RESOLUTION=640x360,CODECS="avc1.64001e,mp4a.40.2"\nhigh/index.m3u8\n' +
    '#EXT-X-STREAM-INF:BANDWIDTH=500000,RESOLUTION=320x180,CODECS="avc1.64000d,mp4a.40.2"\nlow/index.m3u8\n';
  for (const [kind, ext, extra] of [["fmp4", "m4s", ["-hls_segment_type", "fmp4", "-hls_fmp4_init_filename", "init.mp4"]], ["ts", "ts", []]]) {
    for (const [q, file] of [["high", "movie.mp4"], ["low", "small.mp4"]]) {
      sub(`${kind}/${q}`);
      ff("-i", file, "-c", "copy", "-f", "hls", "-hls_time", "4", "-hls_playlist_type", "vod", "-hls_flags", "independent_segments", ...extra,
        "-hls_segment_filename", `${kind}/${q}/seg%d.${ext}`, `${kind}/${q}/index.m3u8`);
    }
    fs.writeFileSync(path.join(dir, kind, "master.m3u8"), list);
  }

  // Sound in a list of its own.
  sub("split/video");
  sub("split/audio");
  ff("-i", "movie.mp4", "-map", "0:v", "-c", "copy", "-f", "hls", "-hls_time", "4", "-hls_playlist_type", "vod", "-hls_segment_type", "fmp4",
    "-hls_fmp4_init_filename", "init.mp4", "-hls_segment_filename", "split/video/seg%d.m4s", "split/video/index.m3u8");
  ff("-i", "movie.mp4", "-map", "0:a", "-c", "copy", "-f", "hls", "-hls_time", "4", "-hls_playlist_type", "vod", "-hls_segment_type", "fmp4",
    "-hls_fmp4_init_filename", "init.mp4", "-hls_segment_filename", "split/audio/seg%d.m4s", "split/audio/index.m3u8");
  fs.writeFileSync(path.join(dir, "split", "master.m3u8"), "#EXTM3U\n#EXT-X-VERSION:7\n" +
    '#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="a",NAME="English",LANGUAGE="en",DEFAULT=YES,AUTOSELECT=YES,URI="audio/index.m3u8"\n' +
    '#EXT-X-STREAM-INF:BANDWIDTH=2000000,RESOLUTION=640x360,CODECS="avc1.64001e,mp4a.40.2",AUDIO="a"\nvideo/index.m3u8\n');

  sub("dash");
  ff("-i", "movie.mp4", "-map", "0:v", "-map", "0:a", "-c", "copy", "-f", "dash", "-seg_duration", "4", "-use_template", "1", "-use_timeline", "1",
    "-init_seg_name", "init-$RepresentationID$.m4s", "-media_seg_name", "chunk-$RepresentationID$-$Number$.m4s", "dash/manifest.mpd");

  // Picture and sound as two files a player loads piece by piece.
  const frag = ["-movflags", "frag_keyframe+empty_moov+default_base_moof"];
  ff("-i", "movie.mp4", "-map", "0:v", "-c", "copy", ...frag, "only-video.mp4");
  ff("-i", "movie.mp4", "-map", "0:a", "-c", "copy", "-frag_duration", "2000000", "-movflags", "empty_moov+default_base_moof", "only-audio.mp4");

  // Copy protection every browser can play with an open key (ClearKey): the
  // test only wants to see that the program keeps its hands off.
  ff("-i", "movie.mp4", "-map", "0:v", "-c", "copy", "-movflags", "frag_keyframe+empty_moov+default_base_moof", "-encryption_scheme", "cenc-aes-ctr",
    "-encryption_key", "00112233445566778899aabbccddeeff", "-encryption_kid", "0123456789abcdef0123456789abcdef", "locked.mp4");

  // Locked with a key the list names, the way any HLS player reads it.
  sub("aes");
  fs.writeFileSync(path.join(dir, "aes", "clip.key"), Buffer.from("00112233445566778899aabbccddeeff", "hex"));
  fs.writeFileSync(path.join(dir, "aes", "info.txt"), "clip.key\naes/clip.key\n");
  ff("-i", "movie.mp4", "-c", "copy", "-f", "hls", "-hls_time", "4", "-hls_playlist_type", "vod", "-hls_key_info_file", "aes/info.txt",
    "-hls_segment_filename", "aes/seg%d.ts", "aes/index.m3u8");

  // WebM, picture and sound apart.
  sub("webm");
  ff("-i", "small.mp4", "-map", "0:v", "-c:v", "libvpx-vp9", "-deadline", "realtime", "-cpu-used", "8", "-b:v", "500k", "-g", "48", "-cluster_time_limit", "2000", "webm/v.webm");
  ff("-i", "small.mp4", "-map", "0:a", "-c:a", "libopus", "-b:a", "64k", "-cluster_time_limit", "2000", "-live", "1", "webm/a.webm");
  fs.writeFileSync(done, version);
}

if (process.argv[1] && import.meta.url.endsWith(path.basename(process.argv[1]))) makeMedia(process.argv[2]);
