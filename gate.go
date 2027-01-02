// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// The gate of the sign-in from other devices. What the user asked for: whoever
// has the right login gets in, however often a wrong one was typed before, and
// nobody else can shut them out. So nothing here ever blocks an address; wrong
// tries only cost time:
//
//   - Every connection waits in a line of its own (LineOf). The first wrong
//     tries are free, then each one doubles the wait, up to gateMost. After it
//     the next try is really checked, and a right one is in.
//   - A device somebody signed in on before has a line for itself (KnownLine):
//     neither strangers nor the others behind the same router are in its way.
//   - Passkeys, streaming passwords and spare codes wait in no line: nobody
//     can guess one.
//   - Strangers are checked one after the other, known devices beside them.
//     When many wrong tries come from everywhere, strangers are checked one a
//     second: that is all a thousand computers get together.
//   - Somebody who has the password already and guesses the code: after
//     codesFree wrong codes of one account the codes of the app from unknown
//     devices wait longer. Spare codes, known devices and passkeys do not.
//
// The same file is in CryptCentral (internal/access/gate.go): a change goes
// into both.

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	gateFree   = 4 // wrong tries without waiting
	gateMost   = 30 * time.Second
	gateForget = time.Hour // without a try
	gateLanes  = 10000     // the lines kept at least, twice as many at most
	gateNames  = 50        // names counted apart in one line
	gateCrowd  = 100       // wrong tries of strangers within an hour or two
	gatePace   = time.Second
	gateQueue  = 20 * time.Second // the longest wait for the check itself

	codesFree   = 20
	codesMost   = 5 * time.Minute
	codesForget = 24 * time.Hour

	// KnownTime: how long a device stays a known one after its last sign-in.
	KnownTime = 365 * 24 * time.Hour
)

// ErrBusy: so many want to sign in that this try was not checked.
var ErrBusy = errors.New("too many sign-ins at the moment")

// Gate lets sign-ins through one by one.
type Gate struct {
	now       func() time.Time
	strangers chan struct{}
	known     chan struct{}

	mu           sync.Mutex
	lanes, older map[string]*gateLane // older: not used since lanes was full
	crowd, early int                  // wrong tries of strangers in this hour, and in the one before
	hour         int64

	codeMu sync.Mutex // one code after the other
	codes  map[string]*gateLane
}

type gateLane struct {
	wrong map[string]int // by name; a try counts as wrong until it proved right
	all   int
	until time.Time
	last  time.Time
}

// GateLine is where a device waits.
type GateLine struct {
	key   string
	known bool
}

// GatePass is one try that is being checked.
type GatePass struct {
	g     *Gate
	line  GateLine
	lane  *gateLane
	name  string // as it is counted in the line
	whose string
}

// NewGate makes one; now is the clock.
func NewGate(now func() time.Time) *Gate {
	return &Gate{now: now, strangers: make(chan struct{}, 1), known: make(chan struct{}, 1),
		lanes: map[string]*gateLane{}, older: map[string]*gateLane{}, codes: map[string]*gateLane{}}
}

// LineOf is the line of a connection. A home with IPv6 has a whole network of
// addresses (a /56, or a /64 inside it): it counts as one.
func LineOf(client string) GateLine {
	ip, err := netip.ParseAddr(client)
	if err != nil {
		return GateLine{key: client}
	}
	ip = ip.Unmap().WithZone("")
	if ip.Is6() && !ip.IsLinkLocalUnicast() {
		if p, err := ip.Prefix(56); err == nil {
			return GateLine{key: p.String()}
		}
	}
	return GateLine{key: ip.String()}
}

// SessionLine is the line of somebody signed in who types a password once
// more; id is their session.
func SessionLine(id string) GateLine { return GateLine{key: "session:" + id, known: true} }

// NewKnown is the cookie of a device that signed in as id. It opens nothing,
// it only gives the device its own line. mac signs, with a key that stays over
// a restart.
func NewKnown(id string, now time.Time, mac func(parts ...string) string) (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	device, until := hex.EncodeToString(raw), strconv.FormatInt(now.Add(KnownTime).Unix(), 10)
	return device + "." + until + "." + mac(id, device, until), nil
}

// KnownLine is the line of the device with this cookie, when it signed in as
// id before.
func KnownLine(cookie, id string, now time.Time, mac func(parts ...string) string) (GateLine, bool) {
	p := strings.Split(cookie, ".")
	if len(p) != 3 || len(cookie) > 300 || subtle.ConstantTimeCompare([]byte(p[2]), []byte(mac(id, p[0], p[1]))) != 1 {
		return GateLine{}, false
	}
	if until, err := strconv.ParseInt(p[1], 10, 64); err != nil || now.Unix() >= until {
		return GateLine{}, false
	}
	return GateLine{key: "known:" + p[0], known: true}, true
}

// laneLocked finds or makes the line with this key. It never grows without
// end: the lines nobody used for the longest time go first.
func (g *Gate) laneLocked(key string) *gateLane {
	l := g.lanes[key]
	if l == nil {
		if len(g.lanes) >= gateLanes {
			g.older, g.lanes = g.lanes, map[string]*gateLane{}
		}
		if l = g.older[key]; l == nil {
			l = &gateLane{wrong: map[string]int{}}
		}
		delete(g.older, key)
		g.lanes[key] = l
	}
	if g.now().Sub(l.last) > gateForget {
		*l = gateLane{wrong: map[string]int{}}
	}
	return l
}

func gateGap(wrong, free int, most time.Duration) time.Duration {
	over := wrong - free
	if over <= 0 {
		return 0
	}
	return min(most, time.Duration(1<<min(over, 20))*time.Second)
}

// Enter is one try to sign in as name; wait > 0: not yet. It counts as a
// wrong one until Right or Undo, so many at the same moment get no further
// than one after the other.
func (g *Gate) Enter(line GateLine, name string) (p *GatePass, wait time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now, l := g.now(), g.laneLocked(line.key)
	if d := l.until.Sub(now); d > 0 {
		return nil, d
	}
	p = &GatePass{g: g, line: line, lane: l, name: name, whose: name}
	if _, have := l.wrong[name]; !have && len(l.wrong) >= gateNames {
		p.name = "\x00others"
	}
	l.wrong[p.name]++
	l.all++
	l.last, l.until = now, now.Add(gateGap(l.all, gateFree, gateMost))
	return p, 0
}

// Check runs the slow check of a password when it is its turn.
func (p *GatePass) Check(ctx context.Context, check func()) error {
	slot := p.g.strangers
	if p.line.known {
		slot = p.g.known
	}
	ctx, cancel := context.WithTimeout(ctx, gateQueue)
	defer cancel()
	select {
	case slot <- struct{}{}:
	case <-ctx.Done():
		p.Undo()
		return ErrBusy
	}
	began := time.Now()
	defer func() {
		rest := gatePace - time.Since(began)
		if p.line.known || rest <= 0 || !p.g.crowded() {
			<-slot
			return
		}
		time.AfterFunc(rest, func() { <-slot })
	}()
	check()
	return nil
}

func (g *Gate) crowded() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.turnHourLocked()
	return g.crowd+g.early > gateCrowd
}

func (g *Gate) turnHourLocked() {
	switch hour := g.now().Unix() / 3600; hour {
	case g.hour:
	case g.hour + 1:
		g.hour, g.early, g.crowd = hour, g.crowd, 0
	default:
		g.hour, g.early, g.crowd = hour, 0, 0
	}
}

// Wrong: it was a wrong one.
func (p *GatePass) Wrong() {
	p.g.mu.Lock()
	defer p.g.mu.Unlock()
	if p.g.turnHourLocked(); !p.line.known {
		p.g.crowd++
	}
}

// Undo takes the try back: it was not wrong, but proved nothing either.
func (p *GatePass) Undo() { p.back(1) }

// Right: signed in. Only the wrong tries with the same name are forgotten, or
// somebody with a login of their own could guess the one of another for ever.
func (p *GatePass) Right() {
	p.g.mu.Lock()
	n := p.lane.wrong[p.name]
	p.g.mu.Unlock()
	if p.name != p.whose {
		n = 1
	}
	p.back(n)
	p.g.codeMu.Lock()
	delete(p.g.codes, p.whose)
	p.g.codeMu.Unlock()
}

func (p *GatePass) back(n int) {
	p.g.mu.Lock()
	defer p.g.mu.Unlock()
	l := p.lane
	n = min(n, l.wrong[p.name])
	if l.wrong[p.name] -= n; l.wrong[p.name] == 0 {
		delete(l.wrong, p.name)
	}
	l.all -= n
	l.until = time.Time{}
}

// Code checks a code of the second step, after the right password. spare: it
// has the form of a spare code. right says whether it was the right one;
// wait > 0: it was not looked at.
func (p *GatePass) Code(spare bool, right func() bool) (wait time.Duration) {
	g := p.g
	g.codeMu.Lock()
	defer g.codeMu.Unlock()
	now, l := g.now(), g.codes[p.whose]
	if l != nil && now.Sub(l.last) > codesForget {
		l = nil
	}
	free := spare || p.line.known
	if l != nil && !free {
		if d := l.until.Sub(now); d > 0 {
			return d
		}
	}
	if right() || free {
		return 0
	}
	if l == nil {
		l = &gateLane{}
		g.codes[p.whose] = l // one for each login there is
	}
	l.all++
	l.last, l.until = now, now.Add(gateGap(l.all, codesFree, codesMost))
	return 0
}

// Challenges are what a passkey has to answer. They are signed, not kept: a
// list that is full could push out the one of somebody who is signing in.
type Challenges struct {
	now func() time.Time
	key []byte

	mu   sync.Mutex
	used map[string]time.Time
}

// NewChallenges makes them; those of before a restart do not count.
func NewChallenges(now func() time.Time) *Challenges {
	key := make([]byte, 32)
	_, _ = rand.Read(key) // never fails (Go 1.24 and newer)
	return &Challenges{now: now, key: key, used: map[string]time.Time{}}
}

const challengeHead = 24 // random, and when it was given out

func (c *Challenges) sign(head []byte, what string) []byte {
	m := hmac.New(sha256.New, c.key)
	m.Write(head)
	m.Write([]byte(what))
	return m.Sum(nil)
}

// Give makes one for what.
func (c *Challenges) Give(what string) (string, error) {
	head := make([]byte, 16, challengeHead)
	if _, err := rand.Read(head); err != nil {
		return "", err
	}
	head = binary.BigEndian.AppendUint64(head, uint64(c.now().UnixMilli()))
	return base64.RawURLEncoding.EncodeToString(append(head, c.sign(head, what)...)), nil
}

// Good reports whether text was given out for what, a moment ago, and was not
// used yet.
func (c *Challenges) Good(text, what string) bool {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(text)
	if err != nil || len(raw) != challengeHead+sha256.Size || !hmac.Equal(raw[challengeHead:], c.sign(raw[:challengeHead], what)) {
		return false
	}
	age := c.now().Sub(time.UnixMilli(int64(binary.BigEndian.Uint64(raw[16:challengeHead]))))
	c.mu.Lock()
	defer c.mu.Unlock()
	_, used := c.used[text]
	return !used && age >= 0 && age < PasskeyTime
}

// Use uses it up; false: somebody was faster. Call it only for an answer that
// was right (or from somebody signed in), or strangers could fill the list.
func (c *Challenges) Use(text string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	for k, at := range c.used {
		if now.Sub(at) > PasskeyTime {
			delete(c.used, k)
		}
	}
	if _, used := c.used[text]; used {
		return false
	}
	c.used[text] = now
	return true
}
