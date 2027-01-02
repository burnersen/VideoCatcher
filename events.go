// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// What the program tells its open pages: one WebSocket per page. A
// WebSocket and not an event stream, because browsers allow only six
// lasting requests per address over plain HTTP: with six pages open the
// seventh, and every click in the others, would wait for ever.
//
// Every event has a number. A page that connects asks for the whole state
// (Initial, with the number it was made at) and leaves out older events, so
// nothing is lost or shown twice. A page that is too slow or lost its line
// is cut off; it connects again and asks for the state anew.

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

const (
	pageBacklog = 512              // events one page may be behind; progress of a long list needs a few dozen
	beatEvery   = 20 * time.Second // keeps proxies from closing a quiet line, and tells the page that it still stands
	sendTimeout = 15 * time.Second
)

type event struct {
	Seq  uint64 `json:"seq"`
	Name string `json:"name"`
	Data any    `json:"data"`
}

type openPage struct {
	send    chan []byte
	gone    chan struct{} // closed when the hub gives this page up
	remote  bool
	visible bool
}

// hub hands events to every open page.
type hub struct {
	mu     sync.Mutex
	seq    uint64
	pages  map[*openPage]bool
	closed bool
}

func newHub() *hub { return &hub{pages: map[*openPage]bool{}} }

// Emit never waits for a page.
func (h *hub) Emit(name string, data any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.seq++
	if len(h.pages) == 0 {
		return
	}
	raw, err := json.Marshal(event{h.seq, name, data})
	if err != nil {
		return // only types of our own come here; TestEventsAreJSON
	}
	for p := range h.pages {
		select {
		case p.send <- raw:
		default:
			h.dropLocked(p)
		}
	}
}

// Seq is the number of the last event.
func (h *hub) Seq() uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.seq
}

func (h *hub) add(remote bool) *openPage {
	p := &openPage{send: make(chan []byte, pageBacklog), gone: make(chan struct{}), remote: remote}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		close(p.gone)
		return p
	}
	h.pages[p] = true
	return p
}

func (h *hub) dropLocked(p *openPage) {
	if h.pages[p] {
		delete(h.pages, p)
		close(p.gone)
	}
}

func (h *hub) drop(p *openPage) {
	h.mu.Lock()
	h.dropLocked(p)
	h.mu.Unlock()
}

func (h *hub) setVisible(p *openPage, on bool) {
	h.mu.Lock()
	p.visible = on
	h.mu.Unlock()
}

// Seen says whether somebody at this computer has a page in front.
func (h *hub) Seen() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for p := range h.pages {
		if p.visible && !p.remote {
			return true
		}
	}
	return false
}

// Close ends every connection.
func (h *hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for p := range h.pages {
		h.dropLocked(p)
	}
}

// serve is one page, until it goes. alive is asked with every beat (a
// session that ended takes its page with it); nil: always.
func (h *hub) serve(w http.ResponseWriter, r *http.Request, remote bool, alive func() bool) {
	// Accept refuses other web pages: Origin must be the address it was sent to.
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return // Accept has answered
	}
	defer c.CloseNow() // ignore: closed properly below, or gone already
	c.SetReadLimit(1 << 10)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	p := h.add(remote)
	defer h.drop(p)
	go func() {
		defer cancel()
		for {
			_, msg, err := c.Read(ctx)
			if err != nil {
				return
			}
			h.setVisible(p, string(msg) == "visible") // the only two words a page says: visible, hidden
		}
	}()
	write := func(msg []byte) bool {
		wctx, done := context.WithTimeout(ctx, sendTimeout)
		defer done()
		return c.Write(wctx, websocket.MessageText, msg) == nil
	}
	if !write([]byte(`{"name":"hello","data":"` + version + `"}`)) {
		return
	}
	beat := time.NewTicker(beatEvery)
	defer beat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-p.gone:
			c.Close(websocket.StatusGoingAway, "") // ignore: the page connects again or the program ends
			return
		case msg := <-p.send:
			if !write(msg) {
				return
			}
		case <-beat.C:
			if alive != nil && !alive() || !write([]byte(`{"name":"beat"}`)) {
				return
			}
		}
	}
}
