// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/url"
	"testing"

	"rsc.io/qr"
)

// photo draws the QR code of text on a grey page, turned by a quarter when
// asked, as a JPEG.
func photo(t *testing.T, text string, scale int, turned bool) []byte {
	t.Helper()
	c, err := qr.Encode(text, qr.M)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewGray(image.Rect(0, 0, 900, 1200))
	for y := range 1200 {
		for x := range 900 {
			u, v := (x-150)/scale, (y-300)/scale
			if turned {
				u, v = v, c.Size-1-u
			}
			grey := uint8(150)
			if x > 100 && y > 250 && u < c.Size+3 && v < c.Size+3 {
				grey = 220
				if x >= 150 && y >= 300 && u >= 0 && v >= 0 && c.Black(u, v) {
					grey = 45
				}
			}
			img.SetGray(x, y, color.Gray{Y: grey})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestReadQR(t *testing.T) {
	link := totpLink("JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP", "videos.example.org")
	for _, scale := range []int{4, 8, 12} {
		for _, turned := range []bool{false, true} {
			if got, err := readQR(photo(t, link, scale, turned)); err != nil || got != link {
				t.Errorf("squares of %d pixels, turned %v: %q, %v", scale, turned, got, err)
			}
		}
	}
	c, err := qr.Encode(link, qr.M)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := readQR(c.PNG()); err != nil || got != link {
		t.Errorf("a PNG: %q, %v", got, err)
	}
	var empty, huge bytes.Buffer
	if err := errors.Join(png.Encode(&empty, image.NewGray(image.Rect(0, 0, 300, 300))), png.Encode(&huge, image.NewGray(image.Rect(0, 0, maxPictureDim+1, 10)))); err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string][]byte{"none": nil, "no picture": []byte("hello"), "no QR code": empty.Bytes(), "too large": huge.Bytes(), "a pixel": c.PNG()[:60]} {
		if got, err := readQR(p); !errors.Is(err, errNoQR) {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

// The QR code of "Transfer accounts" of Google Authenticator.
func TestMovedSecret(t *testing.T) {
	field := func(n byte, b string) string { return string([]byte{n<<3 | 2, byte(len(b))}) + b }
	number := func(n, v byte) string { return string([]byte{n << 3, v}) }
	entry := func(alg, digits, kind byte) string {
		return field(1, field(1, "Hello!\xde\xad\xbe\xef")+field(2, "Anna")+field(3, "Films")+number(4, alg)+number(5, digits)+number(6, kind))
	}
	link := func(entries string) string {
		return "otpauth-migration://offline?data=" + url.QueryEscape(base64.StdEncoding.EncodeToString([]byte(entries+number(2, 1)+number(3, 1))))
	}
	if got, err := ownSecret(link(entry(1, 1, 2))); err != nil || got != "JBSWY3DPEHPK3PXP" {
		t.Errorf("one entry: %q, %v", got, err)
	}
	for name, c := range map[string]struct {
		link string
		want error
	}{
		"two entries":  {link(entry(1, 1, 2) + entry(1, 1, 2)), errManySecrets},
		"SHA-256":      {link(entry(2, 1, 2)), errBadSecret},
		"eight digits": {link(entry(1, 2, 2)), errBadSecret},
		"by counter":   {link(entry(1, 1, 1)), errBadSecret},
		"none":         {link(""), errBadSecret},
		"cut off":      {link(entry(1, 1, 2)[:9]), errBadSecret},
		"no base64":    {"otpauth-migration://offline?data=%25", errBadSecret},
	} {
		if got, err := ownSecret(c.link); !errors.Is(err, c.want) {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}
