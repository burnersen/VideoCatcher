// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// What was tried at the sign-in from other devices, for a notice on the page
// (the user's wish of 01.01.2027: nobody is shut out, so they want to know
// when somebody tries). It only counts, it never slows anybody down (gate.go
// does that). The page shows a notice when
//
//   - somebody had the right password and never got past the code,
//   - somebody from elsewhere signed in after more wrong tries than a person
//     makes, or
//   - many wrong passwords came, at most once a day.
//
// What a person mistypes before they are in is forgotten as they come in.
// Known devices and sessions are not counted at all. Every account has a book
// of its own and the owner one over all of them; who has read the notice
// closes only their own.
//
// The same file is in CryptCentral (internal/access/tally.go): a change
// goes into both.

import (
	"encoding/json"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// TallyOwner is the book over all tries, and the owner in it.
	TallyOwner = "owner"

	tallyShow   = 20               // wrong tries worth a notice
	tallyQuiet  = 24 * time.Hour   // after one was read, for wrong passwords alone
	tallySlips  = 10               // what a person mistypes before they are in
	tallyRipe   = 10 * time.Minute // so long somebody may look for their code
	tallyOwn    = 6                // stopped at the code at home: only then worth a notice
	tallyLines  = 200              // connections counted apart, and as many once more of those with the right password
	tallyForget = 30 * 24 * time.Hour
	tallySave   = 10 * time.Second // the disk is written at most this often
)

// Tally counts tries.
type Tally struct {
	now   func() time.Time
	write func([]byte)

	saving sync.Mutex // before mu: with mu nobody waits for the disk
	mu     sync.Mutex
	books  map[string]*tallyBook
	dirty  bool
	saved  time.Time
}

type tallyBook struct {
	Since int64         `json:"since"` // the first try in it
	Last  int64         `json:"last"`
	Read  int64         `json:"read,omitempty"` // when the last notice was closed
	Tries []*tallyEntry `json:"tries"`
}

// tallyEntry are the tries for one account from one connection.
type tallyEntry struct {
	Line  string `json:"line"`            // "": all further ones
	Who   string `json:"who,omitempty"`   // the account; "": there is none of this name
	Wrong int    `json:"wrong,omitempty"` // passwords and codes
	Coded int    `json:"coded,omitempty"` // had the right password, but no right code
	First int64  `json:"first,omitempty"` // of Coded
	Last  int64  `json:"last,omitempty"`  // of Coded
	In    int64  `json:"in,omitempty"`    // signed in after all that
}

// TallyNotice is what the page shows. Times are Unix seconds.
type TallyNotice struct {
	Wrong  int      `json:"wrong"`
	Since  int64    `json:"since"`
	Last   int64    `json:"last"`
	Places int      `json:"places"`          // connections
	Own    bool     `json:"own"`             // all of them: the one that asks, or the home network
	Coded  int64    `json:"coded,omitempty"` // somebody had the right password, last at
	In     int64    `json:"in,omitempty"`    // somebody came in after many wrong tries, at
	Who    []string `json:"who,omitempty"`   // whose password, for Coded and In
	Until  int64    `json:"until"`           // for Close
}

// NewTally goes on with what was kept; write keeps it.
func NewTally(now func() time.Time, kept []byte, write func([]byte)) *Tally {
	t := &Tally{now: now, write: write}
	if json.Unmarshal(kept, &t.books) != nil || t.books == nil {
		t.books = map[string]*tallyBook{} // none yet, or damaged: it starts anew
	}
	for who, b := range t.books {
		if b == nil || slices.Contains(b.Tries, nil) {
			delete(t.books, who)
		}
	}
	return t
}

// Wrong counts a wrong password for who, "" when there is no such account.
func (t *Tally) Wrong(line GateLine, who string) { t.count(line, who, 1, 0) }

// NoCode: the password was right, and a code is asked for now. Right takes it
// back.
func (t *Tally) NoCode(line GateLine, who string) { t.count(line, who, 0, 1) }

// WrongCode: the password was right, the code was not.
func (t *Tally) WrongCode(line GateLine, who string) { t.count(line, who, 1, 1) }

func (t *Tally) count(line GateLine, who string, wrong, coded int) {
	if line.known {
		return
	}
	t.mu.Lock()
	now := t.now()
	for _, reader := range tallyReaders(who) {
		b := t.books[reader]
		if b == nil {
			b = &tallyBook{}
			t.books[reader] = b
		}
		if now.Sub(time.Unix(b.Last, 0)) > tallyForget {
			b.Tries = nil
		}
		if len(b.Tries) == 0 {
			b.Since = now.Unix()
		}
		b.Last = now.Unix()
		e := b.entry(line.key, who, coded > 0)
		e.Wrong += wrong
		if coded > 0 {
			if e.Coded == 0 {
				e.First = now.Unix()
			}
			e.Coded += coded
			e.Last = now.Unix()
		}
	}
	t.dirty = true
	t.mu.Unlock()
	t.save(false)
}

func tallyReaders(who string) []string {
	if who == "" || who == TallyOwner {
		return []string{TallyOwner}
	}
	return []string{TallyOwner, who}
}

func (b *tallyBook) find(line, who string) int {
	return slices.IndexFunc(b.Tries, func(e *tallyEntry) bool { return e.Line == line && e.Who == who })
}

func (b *tallyBook) entry(line, who string, coded bool) *tallyEntry {
	most := tallyLines
	if coded { // strangers cannot fill these up
		most *= 2
	}
	i := b.find(line, who)
	if i < 0 && len(b.Tries) >= most {
		line = ""
		i = b.find(line, who)
	}
	if i < 0 {
		i = len(b.Tries)
		b.Tries = append(b.Tries, &tallyEntry{Line: line, Who: who})
	}
	return b.Tries[i]
}

// Right: who signed in. A few wrong tries before were their own and are
// forgotten; after many it is worth a notice, unless they are sure to be who
// they say (a passkey).
func (t *Tally) Right(line GateLine, who string, sure bool) {
	t.mu.Lock()
	for _, reader := range tallyReaders(who) {
		b := t.books[reader]
		if b == nil || line.known {
			continue
		}
		i := b.find(line.key, who)
		if i < 0 {
			continue
		}
		t.dirty = true
		if e := b.Tries[i]; e.Wrong <= tallySlips {
			b.Tries = slices.Delete(b.Tries, i, i+1)
		} else if !sure {
			e.In = t.now().Unix()
		}
	}
	t.mu.Unlock()
	t.save(false)
}

// Notice is what reader has to know, asked from line; false: nothing.
func (t *Tally) Notice(reader string, line GateLine) (TallyNotice, bool) {
	t.save(true)
	t.mu.Lock()
	defer t.mu.Unlock()
	now, b := t.now(), t.books[reader]
	if b == nil || now.Sub(time.Unix(b.Last, 0)) > tallyForget {
		return TallyNotice{}, false
	}
	n := TallyNotice{Since: b.Since, Last: b.Last, Own: true, Until: now.Unix()}
	places := map[string]bool{}
	for _, e := range b.Tries {
		own := e.Line != "" && (e.Line == line.key || tallyHome(e.Line))
		coded := e.Coded > 0 && e.ripe(now.Unix()) && (!own || e.Coded >= tallyOwn)
		if coded {
			n.Coded = max(n.Coded, e.Last)
		}
		if !own {
			n.In = max(n.In, e.In)
		}
		if (coded || e.In > 0 && !own) && !slices.Contains(n.Who, e.Who) {
			n.Who = append(n.Who, e.Who)
		}
		if n.Wrong += e.Wrong; e.Wrong > 0 || coded {
			places[e.Line] = true
			n.Own = n.Own && own
		}
	}
	n.Places = len(places)
	many := n.Wrong >= tallyShow && now.Sub(time.Unix(b.Read, 0)) >= tallyQuiet
	return n, many || n.Coded > 0 || n.In > 0
}

// ripe: they had time enough to type their code.
func (e *tallyEntry) ripe(now int64) bool { return now-e.First >= int64(tallyRipe/time.Second) }

// tallyHome: an address of the home network or of this computer.
func tallyHome(line string) bool {
	addr, _, _ := strings.Cut(line, "/")
	ip, err := netip.ParseAddr(addr)
	return err == nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast())
}

// Close: reader has read the notice with this Until. What came after it stays.
func (t *Tally) Close(reader string, until int64) {
	t.mu.Lock()
	if b := t.books[reader]; b != nil {
		now := t.now().Unix()
		until = min(until, now)
		b.Read = now
		b.Tries = slices.DeleteFunc(b.Tries, func(e *tallyEntry) bool {
			return e.In <= until && (e.Coded == 0 || e.ripe(until) && e.Last <= until)
		})
		b.Since = now
		t.dirty = true
	}
	t.mu.Unlock()
	t.save(true)
}

// save keeps the books: at once, or when the last time is a while ago.
func (t *Tally) save(atOnce bool) {
	if atOnce {
		t.saving.Lock()
	} else if !t.saving.TryLock() {
		return // somebody writes just now, the next one takes this along
	}
	defer t.saving.Unlock()
	t.mu.Lock()
	now := t.now()
	if !t.dirty || !atOnce && now.Sub(t.saved) < tallySave {
		t.mu.Unlock()
		return
	}
	for who, b := range t.books { // also those of deleted accounts
		if now.Sub(time.Unix(b.Last, 0)) > tallyForget {
			delete(t.books, who)
		}
	}
	raw, err := json.Marshal(t.books)
	t.dirty, t.saved = false, now
	t.mu.Unlock()
	if err == nil { // maps and numbers of our own: never another way
		t.write(raw)
	}
}
