// Package repair of VideoCatcher, CryptBridge-v2 and ShrinkForge
// Copyright (C) 2026 burnersen (https://github.com/burnersen)
// SPDX-License-Identifier: GPL-3.0-only

package repair

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
)

// said is an FFmpeg that names these times, without and with the filter.
func said(plain, ordered []int, err error) Runner {
	return func(_ context.Context, args []string, line func(bool, string)) error {
		p := plain
		if slices.Contains(args, OrderFilter) {
			p = ordered
		}
		line(false, "#software: Lavf")
		for i, t := range p {
			line(false, fmt.Sprintf("0, %10d, %10d, %8d, %8d, 0x00000000", i, t, 1, 100))
		}
		return err
	}
}

func TestOrderLost(t *testing.T) {
	up := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	mixed := []int{0, 4, 1, 2, 3, 8, 5, 6, 7, 12, 9, 10, 11}
	for name, c := range map[string]struct {
		run  Runner
		want bool
	}{
		"lost":                        {said(up, mixed, nil), true},
		"the times are there":         {said(mixed, mixed, nil), false},
		"stored as shown":             {said(up, up, nil), false},
		"no codec for the filter":     {said(up, nil, errors.New("not supported")), false},
		"too short to say":            {said(up[:5], mixed[:5], nil), false},
		"cannot be read":              {said(nil, nil, errors.New("no such file")), false},
		"one step back is no proof":   {said(up, []int{0, 1, 3, 2, 4, 5, 6, 7, 8, 9, 10}, nil), false},
		"broken off, but proved well": {said(up, mixed, errors.New("cut off")), true},
	} {
		if got := OrderLost(context.Background(), c.run, "film.mp4"); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestMayLoseOrder(t *testing.T) {
	for name, want := range map[string]bool{"a.mp4": true, "a.MOV": true, "a.mkv": true, "a.webm": false, "a.mp3": false, "a": false} {
		if MayLoseOrder(name) != want {
			t.Errorf("%s: %v", name, !want)
		}
	}
}
