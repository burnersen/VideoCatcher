// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// fakeSetup answers as linux/wireguard.sh does; that one is tested by
// linux/tests (setup_test.sh, and server.sh with a real WireGuard).
func fakeSetup(t *testing.T, fail func(what string) string) {
	t.Helper()
	dir := t.TempDir()
	oldDir, oldUnit := updateHelperDir, phonesUnit
	t.Cleanup(func() { updateHelperDir, phonesUnit = oldDir, oldUnit })
	updateHelperDir, phonesUnit = dir, filepath.Join(dir, "unit")
	if err := os.Mkdir(filepath.Join(dir, "requests"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(phonesUnit, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	t.Cleanup(func() { cancel(); <-done })
	form := regexp.MustCompile(`^([0-9a-f]{16}) (look|(add|remove) ([A-Za-z0-9+/]{42}[AEIMQUYcgkosw048]=))\n$`)
	go func() {
		defer close(done)
		var peers []string
		for ctx.Err() == nil {
			time.Sleep(5 * time.Millisecond)
			request := filepath.Join(dir, "requests", "wireguard")
			raw, err := os.ReadFile(request)
			if err != nil {
				continue
			}
			os.Remove(request) // ignore: read already
			m := form.FindStringSubmatch(string(raw))
			if m == nil {
				t.Errorf("the setup would not take %q", raw)
				continue
			}
			outcome := "ok"
			if why := fail(m[2]); why != "" {
				outcome = "failed " + why
			} else if m[3] == "add" {
				peers = append(peers, m[4])
			} else if m[3] == "remove" {
				for i, p := range peers {
					if p == m[4] {
						peers = append(peers[:i:i], peers[i+1:]...)
						break
					}
				}
			}
			answer := "asked " + m[1] + "\noutcome " + outcome + "\n"
			if len(peers) > 0 {
				answer += "server " + strings.Repeat("A", 43) + "=\nendpoint 203.0.113.7:51820\n"
			}
			for i, p := range peers {
				answer += fmt.Sprintf("peer %s 10.66.77.%d %d\n", p, i+2, i*1000)
			}
			if err := writeFileAtomic(filepath.Join(dir, "wireguard"), []byte(answer), 0o600); err != nil {
				t.Error(err)
			}
		}
	}()
}

type phoneAnswer struct {
	Can, Busy                                        bool
	Code, Token, Config, Picture, Key, Address, Port string
	Phones                                           []phoneView
}

func askPhones(t *testing.T, h http.Handler, v visit, body map[string]string, code int) phoneAnswer {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	v.path, v.body = "/api/phones", string(raw)
	w := v.to(h)
	var a phoneAnswer
	if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil || w.Code != code {
		t.Fatalf("%v: %d %s (%v)", body, w.Code, w.Body, err)
	}
	return a
}

func TestPhones(t *testing.T) {
	const pw = "ein gutes Wort"
	why := ""
	fakeSetup(t, func(what string) string {
		if strings.HasPrefix(what, "add") {
			return why
		}
		return ""
	})
	a, d, in := farTest(t)
	h := d.handler()
	askPhones(t, h, in, map[string]string{"what": "state"}, 401)
	in.cookie = cookieOf(t, in.to(h))
	if got := askPhones(t, h, in, map[string]string{"what": "state"}, 200); !got.Can || len(got.Phones) != 0 {
		t.Errorf("at first: %+v", got)
	}
	if got := askPhones(t, h, in, map[string]string{"what": "add", "password": "falsch"}, 403); got.Code != "wrong" {
		t.Errorf("a wrong password: %+v", got)
	}
	add := func(name string) (string, func(code int) phoneAnswer) {
		token := askPhones(t, h, in, map[string]string{"what": "add", "password": pw, "name": name}, 200).Token
		return token, func(code int) phoneAnswer {
			end := time.Now().Add(10 * time.Second)
			for {
				raw, busy := phoneAnswer{}, true
				if _, err := a.phones.fetch(token); err != nil {
					busy = false
				} else if raw = askPhones(t, h, in, map[string]string{"what": "made", "token": token}, 200); !raw.Busy {
					return raw
				}
				if !busy {
					return askPhones(t, h, in, map[string]string{"what": "made", "token": token}, code)
				}
				if time.Now().After(end) {
					t.Fatal("no phone")
				}
				time.Sleep(20 * time.Millisecond)
			}
		}
	}
	_, wait := add("  Mein   iPhone ")
	first := wait(200)
	for _, want := range []string{"PrivateKey = ", "Address = 10.66.77.2/32, fd66:77:77::2/128\n", "Endpoint = 203.0.113.7:51820\n", "AllowedIPs = 0.0.0.0/0, ::/0\n"} {
		if !strings.Contains(first.Config, want) {
			t.Errorf("no %q in\n%s", want, first.Config)
		}
	}
	if !strings.HasPrefix(first.Picture, "<svg") || first.Address != "203.0.113.7" || first.Port != "51820" || strings.Contains(first.Config, first.Key) {
		t.Errorf("%+v", first)
	}
	if !a.speed.relay.only4.Load() {
		t.Error("downloads do not take the address of the phone")
	}
	_, wait = add("")
	second := wait(200)
	list := askPhones(t, h, in, map[string]string{"what": "state"}, 200).Phones
	if len(list) != 2 || list[0].Name != "Mein iPhone" || list[1].Name != "iPhone" || list[1].Last != 1000 {
		t.Errorf("%+v", list)
	}
	// The private key is nowhere on the disk.
	private := regexp.MustCompile(`PrivateKey = (\S+)`).FindStringSubmatch(first.Config)[1]
	for _, dir := range []string{a.paths.DataDir, updateHelperDir} {
		err := filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return err
			}
			if raw, err := os.ReadFile(p); err == nil && strings.Contains(string(raw), private) {
				t.Errorf("the private key is in %s", p)
			}
			return nil
		})
		if err != nil {
			t.Error(err)
		}
	}
	askPhones(t, h, in, map[string]string{"what": "remove", "key": "x\nadd y"}, 400)
	askPhones(t, h, in, map[string]string{"what": "made", "token": "guess"}, 502)
	askPhones(t, h, in, map[string]string{"what": "remove", "key": first.Key}, 200)
	if got := askPhones(t, h, in, map[string]string{"what": "remove", "key": second.Key}, 200); len(got.Phones) != 0 {
		t.Errorf("both removed: %+v", got)
	}
	if a.speed.relay.only4.Load() {
		t.Error("without a phone downloads take any way again")
	}
	why = "kernel"
	_, wait = add("x")
	if got := wait(502); got.Code != "kernel" {
		t.Errorf("%+v", got)
	}
	phonesUnit += "-none"
	if got := askPhones(t, h, in, map[string]string{"what": "state"}, 200); got.Can {
		t.Error("a server set up by an older version")
	}
}

// With phones the relay takes IPv4, and still reaches a site without it.
func TestRelayOnlyIPv4(t *testing.T) {
	r := &relay{}
	var asked []string
	dial := r.out(func(_ context.Context, network, _ string) (net.Conn, error) {
		asked = append(asked, network)
		if network == "tcp4" {
			return nil, &net.OpError{Op: "dial", Err: &net.AddrError{Err: "no suitable address found"}}
		}
		return nil, nil
	})
	for _, only := range []bool{false, true} {
		r.only4.Store(only)
		if _, err := dial(context.Background(), "tcp", "example.org:443"); err != nil {
			t.Error(err)
		}
	}
	if got := strings.Join(asked, " "); got != "tcp tcp4 tcp" {
		t.Error(got)
	}
	// What net really says about a site without an IPv4 address.
	r.only4.Store(true)
	srv := httptest.NewUnstartedServer(http.NotFoundHandler())
	ln, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skip("no IPv6 here")
	}
	srv.Listener.Close() // ignore: replaced
	srv.Listener = ln
	srv.Start()
	defer srv.Close()
	c, err := r.out((&net.Dialer{}).DialContext)(context.Background(), "tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	c.Close() // ignore: only the connection counted
}
