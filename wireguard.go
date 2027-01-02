// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

// Phones with the internet address of the server: some sites make a link
// for one address only, so a video looked up on the phone and loaded by the
// server fails. Over WireGuard the phone goes into the internet through the
// server, and both have the same address.
//
// Only on a server, switched on by the first phone and off with the last.
// WireGuard needs root, so the setup does it (linux/wireguard.sh), asked by
// a file as for an update; it answers with a file of public keys. The
// private key of a phone is made here, shown on the page once (picture and
// file) and never written to the disk.
//
// A new phone needs the password of the page once more: its key opens the
// way into the internet in the name of this server.

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"rsc.io/qr"
)

const (
	phoneLookTime = 20 * time.Second
	phoneMakeTime = 6 * time.Minute  // the packages may have to be installed first
	phoneKeepTime = 10 * time.Minute // how long the page may fetch a new key
	maxPhoneName  = 40
)

// phonesUnit is written by the setup: without it (a server set up by an older
// version) nobody would answer.
var phonesUnit = "/etc/systemd/system/" + appID + "-wireguard.path"

// phoneError is a reason the page has words for: "packages", "kernel",
// "place", "many", "other" from the setup, "silent" when it does not answer.
type phoneError string

func (e phoneError) Error() string { return "WireGuard: " + string(e) }

// phoneState is the answer of the setup.
type phoneState struct {
	Server, Endpoint string
	Peers            []phonePeer
}

type phonePeer struct {
	Key, Address string
	Last         int64 // connected last, unix seconds; 0: not yet
}

// phoneView is one phone for the page.
type phoneView struct {
	Name string `json:"name"`
	Key  string `json:"key"` // the public one
	Last int64  `json:"last"`
}

// newPhone is what the page gets once.
type newPhone struct {
	Config  string `json:"config"`
	Picture string `json:"picture"`
	Key     string `json:"key"`
	Address string `json:"address"` // what the phone shows as its own afterwards
	Port    string `json:"port"`
}

type phoneWay struct {
	names string // the file with the names, by public key
	ipv4  func(bool)

	asking sync.Mutex // one request to the setup at a time

	mu    sync.Mutex
	token string // of the phone that is being made, or waits to be fetched
	made  *newPhone
	err   error
	since time.Time
}

func newPhoneWay(dataDir string, ipv4 func(bool)) *phoneWay {
	p := &phoneWay{names: filepath.Join(dataDir, "phones.json"), ipv4: ipv4}
	if _, st, _, err := readPhones(); err == nil {
		ipv4(len(st.Peers) > 0)
	}
	return p
}

func canConnectPhones() bool {
	return fileExists(phonesUnit) && isDir(filepath.Join(updateHelperDir, "requests"))
}

// readPhones reads the last answer of the setup, and which request it is for.
func readPhones() (asked string, st phoneState, outcome, err error) {
	raw, err := readLimited(filepath.Join(updateHelperDir, "wireguard"), 16<<10)
	if err != nil {
		return "", st, nil, err
	}
	for line := range strings.Lines(string(raw)) {
		f := strings.Fields(line)
		switch {
		case len(f) == 2 && f[0] == "asked":
			asked = f[1]
		case len(f) == 3 && f[0] == "outcome" && f[1] == "failed":
			outcome = phoneError(f[2])
		case len(f) == 2 && f[0] == "server":
			st.Server = f[1]
		case len(f) == 2 && f[0] == "endpoint":
			st.Endpoint = f[1]
		case len(f) == 4 && f[0] == "peer":
			last, err := strconv.ParseInt(f[3], 10, 64)
			if err != nil {
				last = 0 // only shown
			}
			st.Peers = append(st.Peers, phonePeer{Key: f[1], Address: f[2], Last: last})
		}
	}
	return asked, st, outcome, nil
}

// ask hands one request to the setup and waits for its answer.
func (p *phoneWay) ask(ctx context.Context, most time.Duration, what string) (phoneState, error) {
	p.asking.Lock()
	defer p.asking.Unlock()
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return phoneState{}, err
	}
	id := hex.EncodeToString(raw)
	request := filepath.Join(updateHelperDir, "requests", "wireguard")
	// Written beside first: the setup looks as soon as the file is there.
	if err := os.WriteFile(request+".new", []byte(id+" "+what+"\n"), 0o600); err != nil {
		return phoneState{}, err
	}
	if err := os.Rename(request+".new", request); err != nil {
		return phoneState{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, most)
	defer cancel()
	t := time.NewTicker(150 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			os.Remove(request) // ignore: the setup may have taken it already
			return phoneState{}, phoneError("silent")
		case <-t.C:
		}
		asked, st, outcome, err := readPhones()
		if err != nil || asked != id {
			continue // the answer to another request, or none yet
		}
		p.ipv4(len(st.Peers) > 0)
		return st, outcome
	}
}

// phoneKeys makes the pair of keys of a phone.
func phoneKeys() (private, public string, err error) {
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", fmt.Errorf("make the key of a phone: %w", err)
	}
	b := base64.StdEncoding
	return b.EncodeToString(k.Bytes()), b.EncodeToString(k.PublicKey().Bytes()), nil
}

// phoneConfig is the file the WireGuard app reads. All traffic goes to the
// server. It has no IPv6 of its own there, so what the phone has of it may
// not go past the server either: it has an address without a way out, and
// takes IPv4.
func phoneConfig(private, address string, st phoneState) string {
	last := address[strings.LastIndexByte(address, '.')+1:]
	return "[Interface]\nPrivateKey = " + private +
		"\nAddress = " + address + "/32, fd66:77:77::" + last + "/128" +
		"\nDNS = 9.9.9.9, 1.1.1.1\nMTU = 1280\n\n[Peer]\nPublicKey = " + st.Server +
		"\nEndpoint = " + st.Endpoint +
		"\nAllowedIPs = 0.0.0.0/0, ::/0\nPersistentKeepalive = 25\n"
}

func (p *phoneWay) make(ctx context.Context, name string) (*newPhone, error) {
	private, public, err := phoneKeys()
	if err != nil {
		return nil, err
	}
	st, err := p.ask(ctx, phoneMakeTime, "add "+public)
	if err != nil {
		return nil, err
	}
	for _, peer := range st.Peers {
		if peer.Key != public {
			continue
		}
		host, port, err := net.SplitHostPort(st.Endpoint)
		if err != nil {
			return nil, fmt.Errorf("the address for phones: %w", err)
		}
		config := phoneConfig(private, peer.Address, st)
		picture, err := qrPicture(config, qr.L)
		if err != nil {
			return nil, err
		}
		if err := p.keepName(public, name); err != nil {
			return nil, err
		}
		return &newPhone{Config: config, Picture: picture, Key: public, Address: host, Port: port}, nil
	}
	return nil, phoneError("other")
}

// begin makes a phone in the background: the first one installs WireGuard,
// and a browser does not wait that long for one answer.
func (p *phoneWay) begin(ctx context.Context, name string, done func(error)) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.token != "" && p.made == nil && p.err == nil {
		return "", false // one at a time
	}
	p.token, p.made, p.err, p.since = rand.Text(), nil, nil, time.Now()
	token := p.token
	go func() {
		made, err := p.make(ctx, name)
		done(err)
		p.mu.Lock()
		defer p.mu.Unlock()
		p.made, p.err, p.since = made, err, time.Now()
		// The key does not stay longer than the page needs it.
		time.AfterFunc(phoneKeepTime, func() { p.forget(token) })
	}()
	return token, true
}

func (p *phoneWay) forget(token string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.token == token {
		p.token, p.made, p.err = "", nil, nil
	}
}

// fetch gives the new phone to the page that asked for it; nil and no error:
// not ready yet.
func (p *phoneWay) fetch(token string) (*newPhone, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if token == "" || token != p.token {
		return nil, phoneError("late")
	}
	return p.made, p.err
}

func (p *phoneWay) making() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.token != "" && p.made == nil && p.err == nil
}

func (p *phoneWay) readNames() (map[string]string, error) {
	names := map[string]string{}
	raw, err := readLimited(p.names, 64<<10)
	if errors.Is(err, os.ErrNotExist) {
		return names, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &names)
	}
	return names, err
}

func (p *phoneWay) keepName(key, name string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	names, err := p.readNames()
	if err != nil {
		names = map[string]string{} // only names: a broken file is written anew
	}
	if name == "" {
		delete(names, key)
	} else {
		names[key] = name
	}
	raw, err := json.MarshalIndent(names, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(p.names, raw, 0o600)
}

func (p *phoneWay) view(st phoneState) []phoneView {
	names, err := p.readNames()
	if err != nil {
		names = nil // they are shown by their address then
	}
	list := []phoneView{}
	for _, peer := range st.Peers {
		name := names[peer.Key]
		if name == "" {
			name = peer.Address
		}
		list = append(list, phoneView{Name: name, Key: peer.Key, Last: peer.Last})
	}
	return list
}

func validPhoneKey(key string) bool {
	raw, err := base64.StdEncoding.Strict().DecodeString(key)
	return err == nil && len(raw) == 32
}

// phones is what the page asks: "state", "add" (with the password; answers
// with a token), "made" (with the token), "remove".
func (d *farDoor) phones(w http.ResponseWriter, r *http.Request) {
	p := d.a.phones
	var ask struct{ What, Password, Name, Token, Key string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&ask); err != nil || len(ask.Password) > maxPassword {
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "error"})
		return
	}
	fail := func(err error) {
		d.a.logger.Error("phones", "what", ask.What, "err", err)
		code := "other"
		var pe phoneError
		if errors.As(err, &pe) {
			code = string(pe)
		}
		writeJSON(w, http.StatusBadGateway, map[string]string{"code": code})
	}
	if !canConnectPhones() {
		writeJSON(w, http.StatusOK, map[string]any{"can": false})
		return
	}
	switch ask.What {
	case "state":
		if p.making() {
			writeJSON(w, http.StatusOK, map[string]any{"can": true, "busy": true, "phones": []phoneView{}})
			return
		}
		st, err := p.ask(r.Context(), phoneLookTime, "look")
		if err != nil {
			fail(err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"can": true, "phones": p.view(st)})
	case "add":
		name := clip(strings.Join(strings.Fields(ask.Name), " "), maxPhoneName)
		if name == "" {
			name = "iPhone"
		}
		if !d.knows(w, r, d.in.userName(), ask.Password, nil, http.StatusForbidden) {
			return
		}
		client := d.client(r)
		token, ok := p.begin(d.a.ctx, name, func(err error) {
			if err != nil {
				d.a.logger.Error("a phone could not be added", "err", err)
				return
			}
			d.a.logger.Info("a phone was added to WireGuard", "client", client)
		})
		if !ok {
			writeJSON(w, http.StatusConflict, map[string]string{"code": "busy"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"token": token})
	case "made":
		made, err := p.fetch(ask.Token)
		switch {
		case err != nil:
			fail(err)
		case made == nil:
			writeJSON(w, http.StatusOK, map[string]any{"busy": true})
		default:
			writeJSON(w, http.StatusOK, made)
		}
	case "remove":
		if !validPhoneKey(ask.Key) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"code": "error"})
			return
		}
		st, err := p.ask(d.a.ctx, time.Minute, "remove "+ask.Key)
		if err == nil {
			err = p.keepName(ask.Key, "")
		}
		if err != nil {
			fail(err)
			return
		}
		d.a.logger.Info("a phone was removed from WireGuard", "client", d.client(r))
		writeJSON(w, http.StatusOK, map[string]any{"can": true, "phones": p.view(st)})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "error"})
	}
}
