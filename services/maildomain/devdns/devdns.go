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

// Package devdns is the development stand-in for DNS, which the domain check
// on Settings › Sending mail asks in place of it on a server that writes its
// email to its log (MAIL_SENDER=log).
//
// It answers as the domain of any from address would if it were set up for
// any mail server, and as the drawing of the page shows it: SPF allows the
// server, DKIM's key is there under any selector, and DMARC asks receivers
// nothing (p=none), which is worth a look. Everything after the resolver is
// the code that runs in production, so the domain check can be worked on,
// and tested end to end, without looking anything up: a development server
// makes no lookups, as it sends no email.
//
// Every name it is asked the address of is at an address set aside for
// documentation (RFC 5737 and RFC 3849), which reaches nothing.
package devdns

import (
	"context"
	"net"
	"net/netip"
	"strings"
)

// The addresses every name is at: one of each kind, so that SPF is evaluated
// for both.
var (
	IPv4 = netip.MustParseAddr("192.0.2.25")
	IPv6 = netip.MustParseAddr("2001:db8::25")
)

// The records it answers with.
const (
	// SPF is every domain's SPF record: the networks of the two addresses
	// above, and nothing else.
	SPF = "v=spf1 ip4:192.0.2.0/24 ip6:2001:db8::/32 -all"
	// DKIM is the key under every selector: RFC 8463's example key.
	DKIM = "v=DKIM1; k=ed25519; p=11qYAYKxCrfVS/7TyWQHOg7hcvPapiMlrwIaaPcHURo="
	// DMARC is every domain's DMARC record.
	DMARC = "v=DMARC1; p=none"
)

// Resolver is the stand-in. It satisfies maildomain.Resolver.
type Resolver struct{}

// New returns the stand-in.
func New() Resolver { return Resolver{} }

// LookupTXT answers a DMARC record at _dmarc, a key under _domainkey, and
// the SPF record anywhere else.
func (Resolver) LookupTXT(_ context.Context, name string) ([]string, error) {
	name = strings.ToLower(strings.TrimSuffix(name, "."))
	switch {
	case strings.HasPrefix(name, "_dmarc."):
		return []string{DMARC}, nil
	case strings.Contains(name, "._domainkey."):
		return []string{DKIM}, nil
	}
	return []string{SPF}, nil
}

// LookupMX answers that no name has a mail server: the SPF record above
// names none.
func (Resolver) LookupMX(_ context.Context, name string) ([]*net.MX, error) {
	return nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
}

// LookupNetIP answers the address of each kind asked for.
func (Resolver) LookupNetIP(_ context.Context, network, _ string) ([]netip.Addr, error) {
	switch network {
	case "ip4":
		return []netip.Addr{IPv4}, nil
	case "ip6":
		return []netip.Addr{IPv6}, nil
	}
	return []netip.Addr{IPv4, IPv6}, nil
}
