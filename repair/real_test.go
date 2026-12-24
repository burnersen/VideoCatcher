// Package repair of VideoCatcher, CryptBridge-v2 and ShrinkForge
// Copyright (C) 2026 burnersen (https://github.com/burnersen)
// SPDX-License-Identifier: GPL-3.0-only

package repair

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// realTools are the FFmpeg of REPAIR_TEST_FFMPEG (ffprobe beside it)
// or of the PATH.
func realTools(t *testing.T) (Tools, func(t *testing.T, args ...string) string) {
	t.Helper()
	exe := os.Getenv("REPAIR_TEST_FFMPEG")
	if exe == "" {
		var err error
		if exe, err = exec.LookPath("ffmpeg"); err != nil {
			t.Skip("no ffmpeg here")
		}
	}
	if out, _ := exec.Command(exe, "-hide_banner", "-bsfs").Output(); !strings.Contains(string(out), "dts2pts") { // ignore: an old one has no such filter
		t.Skip("this ffmpeg is too old")
	}
	run := func(exe string) Runner {
		return func(ctx context.Context, args []string, line func(bool, string)) error {
			cmd := exec.CommandContext(ctx, exe, args...)
			out, err := cmd.StdoutPipe()
			if err != nil {
				return err
			}
			bad, err := cmd.StderrPipe()
			if err != nil {
				return err
			}
			if err := cmd.Start(); err != nil {
				return err
			}
			var mu sync.Mutex
			var wg sync.WaitGroup
			for i, r := range []io.Reader{out, bad} {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for s := bufio.NewScanner(r); s.Scan(); {
						mu.Lock()
						line(i == 1, s.Text())
						mu.Unlock()
					}
				}()
			}
			wg.Wait()
			return cmd.Wait()
		}
	}
	probe := filepath.Join(filepath.Dir(exe), strings.Replace(filepath.Base(exe), "ffmpeg", "ffprobe", 1))
	do := func(t *testing.T, args ...string) string {
		t.Helper()
		out, err := exec.Command(exe, append([]string{"-v", "error", "-y"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("ffmpeg %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	return Tools{FFmpeg: run(exe), FFprobe: run(probe)}, do
}

func look(t *testing.T, tools Tools, file string) Report {
	t.Helper()
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	r, err := Look(context.Background(), tools, Film{Src: file, Name: filepath.Base(file), Data: f, Size: fi.Size(), Pictures: true})
	if err != nil {
		t.Fatalf("%s: %v", filepath.Base(file), err)
	}
	return r
}

// TestWithRealFFmpeg makes every fault, finds it, puts it right and
// compares the pictures; films without a fault stay without a finding.
func TestWithRealFFmpeg(t *testing.T) {
	tools, do := realTools(t)
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	source := func(rate string, long int) []string {
		return []string{"-f", "lavfi", "-i", "testsrc2=s=320x180:r=" + rate, "-f", "lavfi", "-i", "sine", "-t", fmt.Sprint(long)}
	}
	x264 := []string{"-c:v", "libx264", "-preset", "veryfast", "-bf", "3", "-pix_fmt", "yuv420p", "-c:a", "aac"}
	make := func(name, rate string, long int, more ...string) {
		do(t, slices.Concat(source(rate, long), more, x264, []string{"-movflags", "+faststart", at(name)})...)
	}
	make("good.mp4", "25", 70)
	make("film.mp4", "24000/1001", 70)
	make("good.mkv", "30000/1001", 70)
	make("sixty.mp4", "60000/1001", 20)
	copyOf := func(from, to string, args ...string) {
		do(t, slices.Concat([]string{"-i", at(from), "-map", "0", "-c", "copy"}, args, []string{at(to)})...)
	}
	fast := []string{"-movflags", "+faststart"}
	copyOf("good.mp4", "order.mp4", append([]string{"-bsf:v", "setts=pts=DTS"}, fast...)...)
	copyOf("good.mp4", "speed.mp4", append([]string{"-bsf:v", "setts=pts=PTS*25/30:dts=DTS*25/30"}, fast...)...)
	copyOf("film.mp4", "slow.mp4", append([]string{"-bsf:v", "setts=pts=PTS*24000/1001/25:dts=DTS*24000/1001/25"}, fast...)...)
	copyOf("good.mp4", "speed.mkv", "-bsf:v", "setts=pts=PTS*25*1001/24000:dts=DTS*25*1001/24000")
	copyOf("good.mp4", "uneven.mp4", append([]string{"-bsf:v", "setts=pts=PTS+mod(N*7919\\,5)*50:dts=DTS"}, fast...)...)
	copyOf("good.mp4", "uneven.mkv", "-bsf:v", "setts=pts=PTS+mod(N*7919\\,5)*50:dts=DTS")
	// Blurred so much between the places looked at that an even grid would
	// put two pictures on one time.
	copyOf("good.mp4", "tangled.mp4", append([]string{"-bsf:v", "setts=pts=PTS+mod(N*7919\\,5)*50+between(N\\,400\\,600)*mod(N\\,2)*400:dts=DTS"}, fast...)...)
	copyOf("good.mp4", "index.mp4")
	do(t, "-i", at("good.mp4"), "-i", at("good.mp4"), "-map", "0", "-map", "1:a", "-c", "copy", "-disposition:a:0", "default", "-disposition:a:1", "default", "-movflags", "+faststart", at("sounds.mp4"))
	do(t, slices.Concat(source("24000/1001", 20), []string{"-c:v", "libx265", "-x265-params", "log-level=none", "-preset", "ultrafast", "-c:a", "aac", "-tag:v", "hev1", "-movflags", "+faststart", at("tag.mp4")})...)
	// A recording that was broken off: written to a pipe.
	copyOf("good.mkv", "length.mkv", "-f", "matroska", "-live", "1")
	// Blown up badly: every fifth, sixth and 25th picture twice.
	make("double30.mp4", "24", 40, "-vf", "fps=30")
	make("double60.mp4", "50", 40, "-vf", "fps=60")
	make("double25.mp4", "24", 40, "-vf", "fps=25")
	// Pictures that name no rate: only the sound says what is wrong.
	do(t, slices.Concat(source("25", 70), []string{"-c:v", "mpeg4", "-q:v", "4", "-c:a", "aac"}, fast, []string{at("quiet.mp4")})...)
	copyOf("quiet.mp4", "unsure.mp4", append([]string{"-bsf:v", "setts=pts=PTS*25/30:dts=DTS*25/30"}, fast...)...)
	// Pictures dropped: six move, four stand still.
	make("missing.mp4", "25", 40, "-vf", "select='lt(mod(n,10),6)',fps=25")
	// Drawn at a quarter of the rate, as cheap animation is.
	make("drawn.mp4", "6", 40, "-vf", "fps=24")
	// Sound films that look a little like it.
	make("half.mp4", "15", 40, "-vf", "fps=30")
	make("phone.mp4", "30", 40, "-vf", "select='lt(t,10)+gte(t,10)*not(mod(n,2))'", "-fps_mode", "vfr")
	do(t, "-i", at("good.mp4"), "-t", "40", "-c", "copy", "-an", "-movflags", "+faststart", at("silent.mp4"))
	do(t, "-i", at("good.mp4"), "-i", at("good.mp4"), "-map", "0:v", "-map", "1:a", "-c:v", "copy", "-c:a", "aac", "-af", "atrim=end=61", "-movflags", "+faststart", at("shortsound.mp4"))
	do(t, "-i", at("good.mp4"), "-c", "copy", at("good.ts"))

	pictures := func(t *testing.T, file string) (sums []string) {
		for _, l := range strings.Split(do(t, "-i", file, "-map", "0:v:0", "-fps_mode", "passthrough", "-f", "framemd5", "-"), "\n") {
			if c := strings.Split(l, ","); len(c) == 6 && !strings.HasPrefix(l, "#") {
				sums = append(sums, strings.TrimSpace(c[5]))
			}
		}
		return sums
	}
	t.Run("tangled.mp4", func(t *testing.T) {
		t.Parallel()
		r := look(t, tools, at("tangled.mp4"))
		if !r.Has(Uneven) {
			t.Fatalf("found %+v", r.Findings)
		}
		if err := Repair(context.Background(), tools, r, r.Proved(), at("tangled.mp4"), at("fixed-tangled.mp4"), nil); err == nil || !strings.Contains(err.Error(), "two pictures") {
			t.Errorf("two pictures at one time: %v", err)
		}
	})
	for _, c := range []struct {
		file, like string
		want       []Fault
		sure       bool
	}{
		{"good.mp4", "", nil, true},
		{"film.mp4", "", nil, true},
		{"good.mkv", "", nil, true},
		{"good.ts", "", nil, true},
		{"sixty.mp4", "", nil, true},
		{"half.mp4", "", nil, true},
		{"drawn.mp4", "", nil, true},
		{"phone.mp4", "", nil, true},
		{"silent.mp4", "", nil, true},
		{"shortsound.mp4", "", nil, true},
		{"order.mp4", "good.mp4", []Fault{Order}, true},
		{"speed.mp4", "good.mp4", []Fault{Speed}, true},
		{"slow.mp4", "film.mp4", []Fault{Speed}, true},
		{"speed.mkv", "good.mp4", []Fault{Speed}, true},
		{"unsure.mp4", "quiet.mp4", []Fault{Speed}, false},
		{"uneven.mp4", "good.mp4", []Fault{Uneven}, true},
		{"uneven.mkv", "good.mp4", []Fault{Uneven}, true},
		{"index.mp4", "good.mp4", []Fault{Index}, true},
		{"sounds.mp4", "good.mp4", []Fault{Sounds}, true},
		{"tag.mp4", "tag.mp4", []Fault{Tag}, true},
		{"length.mkv", "good.mkv", []Fault{Length}, true},
		{"double30.mp4", "", []Fault{Doubled}, true},
		{"double60.mp4", "", []Fault{Doubled}, true},
		{"double25.mp4", "", []Fault{Doubled}, true},
		{"missing.mp4", "", []Fault{Missing}, false},
	} {
		t.Run(c.file, func(t *testing.T) {
			t.Parallel()
			r := look(t, tools, at(c.file))
			var got []Fault
			for _, x := range r.Findings {
				got = append(got, x.Fault)
				if x.Sure != c.sure {
					t.Errorf("sure: %v", x.Sure)
				}
			}
			if !slices.Equal(got, c.want) {
				t.Fatalf("found %+v, want %v (%+v)", r.Findings, c.want, r.about)
			}
			t.Logf("%+v", r.Findings)
			if c.like == "" {
				return
			}
			out := at("fixed-" + c.file)
			if err := Repair(context.Background(), tools, r, r.Repairable(), at(c.file), out, nil); err != nil {
				t.Fatal(err)
			}
			if again := look(t, tools, out); len(again.Findings) > 0 {
				t.Errorf("still there: %+v", again.Findings)
			}
			a, b := pictures(t, at(c.like)), pictures(t, out)
			if len(a) != len(b) {
				t.Fatalf("%d pictures instead of %d", len(b), len(a))
			}
			for i := range a {
				// The last pictures of a film without order may change
				// places (package order).
				if a[i] != b[i] && (c.want[0] != Order || i < len(a)-8) {
					t.Fatalf("picture %d is another one", i)
				}
			}
		})
	}
}
