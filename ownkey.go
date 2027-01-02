// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // photos
	_ "image/png"  // pictures of the screen
	"net/url"
	"strconv"
	"strings"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

// The user's own key of the second step (beta 22, as a QR code since beta 23): one
// entry in the app serves several programs. The same in CryptCentral
// (internal/access/ownkey.go); a change goes into both.

const (
	minSecret     = 10      // bytes, 16 characters: what many programs give out
	maxPicture    = 1 << 20 // bytes; the page makes pictures small before it sends them
	maxPictureDim = 2000    // pixels on one side
)

// Why a key of one's own is not taken.
var (
	errBadSecret   = errors.New("this is no key for codes of six digits every 30 seconds")
	errNoQR        = errors.New("no QR code found in the picture")
	errManySecrets = errors.New("the QR code holds several entries")
)

// ownSecret reads a key the user brings along: typed with gaps and in small
// letters, or what a QR code says: the otpauth link of a program, or one
// entry moved out of Google Authenticator.
func ownSecret(typed string) (string, error) {
	typed = strings.TrimSpace(typed)
	if u, err := url.Parse(typed); err == nil {
		switch strings.ToLower(u.Scheme) {
		case "otpauth":
			q := u.Query()
			is := func(key, want string) bool { v := q.Get(key); return v == "" || strings.EqualFold(v, want) }
			if !strings.EqualFold(u.Host, "totp") || !is("algorithm", "SHA1") || !is("digits", "6") || !is("period", strconv.Itoa(totpStep)) {
				return "", errBadSecret
			}
			typed = q.Get("secret")
		case "otpauth-migration":
			return movedSecret(u.Query().Get("data"))
		}
	}
	secret := strings.TrimRight(strings.ToUpper(strings.NewReplacer(" ", "", "-", "", "\u00a0", "").Replace(typed)), "=")
	raw, err := totpSecrets.DecodeString(secret)
	cut := strings.Contains("136", strconv.Itoa(len(secret)%8)) // no whole bytes: a character is missing or too many
	if err != nil || cut || len(raw) < minSecret || len(secret) > 128 || strings.ContainsAny(secret, "\r\n") {
		return "", errBadSecret
	}
	return secret, nil
}

// movedSecret reads the QR code of "Transfer accounts" of Google
// Authenticator: a protobuf message, its field 1 is one entry each.
func movedSecret(data string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(data, " ", "+")) // a + in a query reads as a gap
	if err != nil {
		return "", errBadSecret
	}
	var entries [][]byte
	if !protoFields(raw, func(n, _ uint64, b []byte) {
		if n == 1 && b != nil {
			entries = append(entries, b)
		}
	}) || len(entries) == 0 {
		return "", errBadSecret
	}
	if len(entries) > 1 {
		return "", errManySecrets
	}
	var secret []byte
	fits := true
	ok := protoFields(entries[0], func(n, v uint64, b []byte) {
		switch n {
		case 1:
			secret = b
		case 4: // the way: 0 not said, 1 SHA-1
			fits = fits && v <= 1
		case 5: // digits: 0 not said, 1 six
			fits = fits && v <= 1
		case 6: // kind: 0 not said, 2 by time
			fits = fits && (v == 0 || v == 2)
		}
	})
	if !ok || !fits || len(secret) < minSecret || len(secret) > 80 {
		return "", errBadSecret
	}
	return totpSecrets.EncodeToString(secret), nil
}

// protoFields goes through the fields of a protobuf message: numbers (v) and
// bytes (b, never nil); false when it is damaged.
func protoFields(raw []byte, each func(n, v uint64, b []byte)) bool {
	for len(raw) > 0 {
		tag, n := binary.Uvarint(raw)
		if n <= 0 {
			return false
		}
		raw = raw[n:]
		v, n := binary.Uvarint(raw)
		if n <= 0 {
			return false
		}
		raw = raw[n:]
		switch tag & 7 {
		case 0:
			each(tag>>3, v, nil)
		case 2:
			if v > uint64(len(raw)) {
				return false
			}
			each(tag>>3, 0, raw[:v:v])
			raw = raw[v:]
		default: // no other kind is in there
			return false
		}
	}
	return true
}

// readQR gives the text of the QR code in a photo or a picture of a screen
// (JPEG or PNG).
func readQR(picture []byte) (text string, err error) {
	defer func() { // the picture is from outside: a fault of the library must not end the request
		if p := recover(); p != nil {
			text, err = "", fmt.Errorf("%w: %v", errNoQR, p)
		}
	}()
	if len(picture) > maxPicture {
		return "", errNoQR
	}
	c, _, err := image.DecodeConfig(bytes.NewReader(picture))
	if err != nil || c.Width > maxPictureDim || c.Height > maxPictureDim {
		return "", errNoQR
	}
	img, _, err := image.Decode(bytes.NewReader(picture))
	if err != nil {
		return "", errNoQR
	}
	hints := map[gozxing.DecodeHintType]interface{}{gozxing.DecodeHintType_TRY_HARDER: true}
	// A sharp photo is sometimes read only when it is smaller.
	for _, by := range []int{1, 2, 3} {
		src := gozxing.NewLuminanceSourceFromImage(smaller(img, by))
		for _, b := range []gozxing.Binarizer{gozxing.NewHybridBinarizer(src), gozxing.NewGlobalHistgramBinarizer(src)} {
			bits, err := gozxing.NewBinaryBitmap(b)
			if err != nil {
				continue
			}
			if r, err := qrcode.NewQRCodeReader().Decode(bits, hints); err == nil {
				return r.GetText(), nil
			}
		}
	}
	return "", errNoQR
}

// smaller puts by times by pixels together, on white where the picture is
// transparent.
func smaller(img image.Image, by int) *image.Gray {
	in := img.Bounds()
	out := image.NewGray(image.Rect(0, 0, in.Dx()/by, in.Dy()/by))
	for y := range out.Rect.Dy() {
		for x := range out.Rect.Dx() {
			var sum uint32
			for dy := range by {
				for dx := range by {
					r, g, b, a := img.At(in.Min.X+x*by+dx, in.Min.Y+y*by+dy).RGBA()
					sum += (299*r+587*g+114*b)/1000 + 0xffff - a
				}
			}
			out.Pix[y*out.Stride+x] = uint8(sum / uint32(by*by) >> 8)
		}
	}
	return out
}
