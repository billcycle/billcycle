// Copyright 2026 The BillCycle Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package maildomain_test

import (
	"context"
	"maps"
	"net"
	"net/netip"
	"strings"
	"sync"

	"github.com/billcycle/billcycle/services/maildomain"
)

// zone is DNS as a test has it, so that no test reaches the network: the TXT
// records, mail servers and addresses of each name. A name with nothing of
// the kind asked for is not found, as DNS says of one, and a name that is
// down is not answered for. It keeps every lookup made, which the checks
// make at once.
type zone struct {
	txt   map[string][]string
	mx    map[string][]string
	addrs map[string][]string
	down  map[string]bool

	mu    sync.Mutex
	asked []string
}

// server is the mail server the tests send through, at an address of its
// own, and from the address email is from. The server is of the from
// address's own organization, so that what SPF says of it stands, as it
// would not for a provider's.
const (
	server = "smtp.example.com"
	from   = "billing@example.com"
)

// subject is the check of from through server, with no selector.
var subject = maildomain.Subject{From: from, Server: server}

// newZone is a zone with the records given, and the mail server at
// 192.0.2.10 unless addrs says where it is.
func newZone(txt, mx, addrs map[string][]string, down ...string) *zone {
	z := &zone{
		txt: map[string][]string{}, mx: map[string][]string{}, down: map[string]bool{},
		addrs: map[string][]string{server: {"192.0.2.10"}},
	}
	maps.Copy(z.txt, txt)
	maps.Copy(z.mx, mx)
	maps.Copy(z.addrs, addrs)
	for _, name := range down {
		z.down[name] = true
	}
	return z
}

// ask keeps a lookup, and says whether the name is down.
func (z *zone) ask(kind, name string) (string, error) {
	name = strings.ToLower(strings.TrimSuffix(name, "."))
	z.mu.Lock()
	z.asked = append(z.asked, kind+" "+name)
	down := z.down[name]
	z.mu.Unlock()
	if down {
		return name, &net.DNSError{Err: "i/o timeout", Name: name, Server: "192.0.2.53:53", IsTimeout: true}
	}
	return name, nil
}

// setDown has DNS stop answering for name, or answer for it again.
func (z *zone) setDown(name string, down bool) {
	z.mu.Lock()
	defer z.mu.Unlock()
	z.down[name] = down
}

func missing(name string) error {
	return &net.DNSError{Err: "no such host", Name: name, Server: "192.0.2.53:53", IsNotFound: true}
}

func (z *zone) LookupTXT(_ context.Context, name string) ([]string, error) {
	name, err := z.ask("TXT", name)
	if err != nil {
		return nil, err
	}
	if records, ok := z.txt[name]; ok {
		return records, nil
	}
	return nil, missing(name)
}

func (z *zone) LookupMX(_ context.Context, name string) ([]*net.MX, error) {
	name, err := z.ask("MX", name)
	if err != nil {
		return nil, err
	}
	hosts, ok := z.mx[name]
	if !ok {
		return nil, missing(name)
	}
	out := make([]*net.MX, len(hosts))
	for i, h := range hosts {
		out[i] = &net.MX{Host: h + ".", Pref: uint16(10 * (i + 1))}
	}
	return out, nil
}

func (z *zone) LookupNetIP(_ context.Context, network, host string) ([]netip.Addr, error) {
	host, err := z.ask(network, host)
	if err != nil {
		return nil, err
	}
	var out []netip.Addr
	for _, s := range z.addrs[host] {
		a := netip.MustParseAddr(s)
		if network == "ip" || network == "ip4" && a.Is4() || network == "ip6" && a.Is6() {
			out = append(out, a)
		}
	}
	if len(out) == 0 {
		return nil, missing(host)
	}
	return out, nil
}

// lookups are how many lookups of kind were made.
func (z *zone) lookups(kind string) int {
	z.mu.Lock()
	defer z.mu.Unlock()
	n := 0
	for _, a := range z.asked {
		if strings.HasPrefix(a, kind+" ") {
			n++
		}
	}
	return n
}
