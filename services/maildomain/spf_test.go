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
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/maildomain"
)

// spf is the domain's SPF record, the only TXT record a case needs.
func spf(record string) map[string][]string {
	return map[string][]string{"example.com": {record}}
}

// records are TXT records by name.
type records = map[string][]string

// chain is n domains, each including the next, the last with record.
func chain(n int, record string) records {
	out := records{}
	for i := range n {
		out[fmt.Sprintf("d%d.example.com", i)] = []string{fmt.Sprintf("v=spf1 include:d%d.example.com -all", i+1)}
	}
	out[fmt.Sprintf("d%d.example.com", n)] = []string{record}
	return out
}

func TestSPF(t *testing.T) {
	const timeout = "lookup %s on 192.0.2.53:53: i/o timeout"
	pass := func(term, domain string) maildomain.SPF {
		return maildomain.SPF{Result: maildomain.SPFPass, Term: term, Domain: domain}
	}
	failAll := maildomain.SPF{Result: maildomain.SPFFail, Term: "-all", Domain: "example.com"}
	elevenIncludes := records{"example.com": {"v=spf1" + strings.Repeat(" include:no.example.org", 11) + " ?all"}}
	elevenIncludes["no.example.org"] = []string{"v=spf1 -all"}
	tenIncludes := records{"example.com": {"v=spf1" + strings.Repeat(" include:no.example.org", 10) + " ?all"}}
	tenIncludes["no.example.org"] = []string{"v=spf1 -all"}
	manyMX := make([]string, 11)
	for i := range manyMX {
		manyMX[i] = fmt.Sprintf("mx%d.example.com", i)
	}

	tests := []struct {
		name    string
		txt     records
		mx      records
		addrs   records
		down    []string
		subject maildomain.Subject
		want    maildomain.SPF
	}{
		// The mechanisms and their qualifiers.
		{name: "ip4, the server's network", txt: spf("v=spf1 ip4:192.0.2.0/24 -all"),
			want: pass("ip4:192.0.2.0/24", "example.com")},
		{name: "ip4, the server's address alone", txt: spf("v=spf1 ip4:192.0.2.10 -all"),
			want: pass("ip4:192.0.2.10", "example.com")},
		{name: "ip4, another address", txt: spf("v=spf1 ip4:192.0.2.11 -all"), want: failAll},
		{name: "ip4, a whole network", txt: spf("v=spf1 ip4:0.0.0.0/0 -all"), want: pass("ip4:0.0.0.0/0", "example.com")},
		{name: "a -all", txt: spf("v=spf1 -all"), want: failAll},
		{name: "a ~all", txt: spf("v=spf1 ~all"),
			want: maildomain.SPF{Result: maildomain.SPFSoftFail, Term: "~all", Domain: "example.com"}},
		{name: "a ?all", txt: spf("v=spf1 ?all"),
			want: maildomain.SPF{Result: maildomain.SPFNeutral, Term: "?all", Domain: "example.com"}},
		{name: "a +all", txt: spf("v=spf1 +all"), want: pass("+all", "example.com")},
		{name: "all, unqualified", txt: spf("v=spf1 all"), want: pass("all", "example.com")},
		{name: "nothing matches and nothing is said", txt: spf("v=spf1 ip4:198.51.100.1"),
			want: maildomain.SPF{Result: maildomain.SPFNeutral, Domain: "example.com"}},
		{name: "an empty record", txt: spf("v=spf1"),
			want: maildomain.SPF{Result: maildomain.SPFNeutral, Domain: "example.com"}},
		{name: "a qualifier on a match", txt: spf("v=spf1 -ip4:192.0.2.10 +all"),
			want: maildomain.SPF{Result: maildomain.SPFFail, Term: "-ip4:192.0.2.10", Domain: "example.com"}},
		{name: "a softfail on a match", txt: spf("v=spf1 ~a:smtp.example.com -all"),
			want: maildomain.SPF{Result: maildomain.SPFSoftFail, Term: "~a:smtp.example.com", Domain: "example.com"}},
		{name: "a neutral on a match", txt: spf("v=spf1 ?mx -all"), mx: records{"example.com": {server}},
			want: maildomain.SPF{Result: maildomain.SPFNeutral, Term: "?mx", Domain: "example.com"}},
		{name: "the first match decides", txt: spf("v=spf1 ip4:192.0.2.10 -ip4:192.0.2.10 -all"),
			want: pass("ip4:192.0.2.10", "example.com")},
		{name: "names in any case", txt: spf("V=SPF1 IP4:192.0.2.10 -ALL"), want: pass("IP4:192.0.2.10", "example.com")},
		{name: "a, the domain's own address", txt: spf("v=spf1 a -all"), addrs: records{"example.com": {"192.0.2.10"}},
			want: pass("a", "example.com")},
		{name: "a, another name's network", txt: spf("v=spf1 a:other.example.org/24 -all"),
			addrs: records{"other.example.org": {"192.0.2.99"}}, want: pass("a:other.example.org/24", "example.com")},
		{name: "a, outside the name's network", txt: spf("v=spf1 a:other.example.org/28 -all"),
			addrs: records{"other.example.org": {"192.0.2.99"}}, want: failAll},
		{name: "a, a name with no address", txt: spf("v=spf1 a:nothing.example.org -all"), want: failAll},
		{name: "a, the domain's network on its own", txt: spf("v=spf1 a/24 -all"),
			addrs: records{"example.com": {"192.0.2.1"}}, want: pass("a/24", "example.com")},
		{name: "mx, the domain's mail server", txt: spf("v=spf1 mx -all"), mx: records{"example.com": {"mx1.example.com"}},
			addrs: records{"mx1.example.com": {"192.0.2.10"}}, want: pass("mx", "example.com")},
		{name: "mx, the second of its servers", txt: spf("v=spf1 mx:example.org -all"),
			mx:    records{"example.org": {"mx1.example.org", "mx2.example.org"}},
			addrs: records{"mx2.example.org": {"192.0.2.10"}}, want: pass("mx:example.org", "example.com")},
		{name: "mx, a network around its server", txt: spf("v=spf1 mx/24 -all"), mx: records{"example.com": {"mx1.example.com"}},
			addrs: records{"mx1.example.com": {"192.0.2.200"}}, want: pass("mx/24", "example.com")},
		{name: "mx, no mail server", txt: spf("v=spf1 mx -all"), want: failAll},
		{name: "mx, a null MX", txt: spf("v=spf1 mx -all"), mx: records{"example.com": {""}}, want: failAll},
		{name: "mx, more than ten servers", txt: spf("v=spf1 mx -all"), mx: records{"example.com": manyMX},
			want: maildomain.SPF{Result: maildomain.SPFTooManyLookups, Term: "mx", Domain: "example.com"}},
		{name: "ip6 against an IPv4 server", txt: spf("v=spf1 ip6:::/0 -all"), want: failAll},

		// An IPv6 server, and one with an address of each kind.
		{name: "an IPv6 server in ip6", txt: spf("v=spf1 ip6:2001:db8::/32 -all"),
			addrs: records{server: {"2001:db8::10"}}, want: pass("ip6:2001:db8::/32", "example.com")},
		{name: "an IPv6 server outside ip4", txt: spf("v=spf1 ip4:192.0.2.0/24 -all"),
			addrs: records{server: {"2001:db8::10"}}, want: failAll},
		{name: "an IPv6 server by a", txt: spf("v=spf1 a//64 -all"),
			addrs: records{server: {"2001:db8::10"}, "example.com": {"192.0.2.1", "2001:db8::1"}},
			want:  pass("a//64", "example.com")},
		{name: "an IPv6 server by both lengths", txt: spf("v=spf1 a:example.org/24//64 -all"),
			addrs: records{server: {"2001:db8::10"}, "example.org": {"2001:db8::1"}},
			want:  pass("a:example.org/24//64", "example.com")},
		{name: "an IPv6 server by mx", txt: spf("v=spf1 mx//48 -all"), mx: records{"example.com": {"mx1.example.com"}},
			addrs: records{server: {"2001:db8::10"}, "mx1.example.com": {"2001:db8::99"}}, want: pass("mx//48", "example.com")},
		{name: "an IPv6 server given as its address", txt: spf("v=spf1 ip6:2001:db8::10 -all"),
			subject: maildomain.Subject{From: from, Server: "2001:db8::10"}, want: pass("ip6:2001:db8::10", "example.com")},
		{name: "a server of both kinds, both allowed", txt: spf("v=spf1 ip4:192.0.2.0/24 ip6:2001:db8::/32 -all"),
			addrs: records{server: {"192.0.2.10", "2001:db8::10"}}, want: pass("ip4:192.0.2.0/24", "example.com")},
		{name: "a server of both kinds, one refused", txt: spf("v=spf1 ip4:192.0.2.0/24 -all"),
			addrs: records{server: {"192.0.2.10", "2001:db8::10"}},
			want:  maildomain.SPF{Result: maildomain.SPFFail, Term: "-all", Domain: "example.com", Address: "2001:db8::10"}},
		{name: "a server of both kinds, the first refused", txt: spf("v=spf1 ip6:2001:db8::/32 ~all"),
			addrs: records{server: {"192.0.2.10", "2001:db8::10"}},
			want:  maildomain.SPF{Result: maildomain.SPFSoftFail, Term: "~all", Domain: "example.com", Address: "192.0.2.10"}},
		{name: "an IPv4 address written as IPv6", txt: spf("v=spf1 ip4:192.0.2.10 -all"),
			subject: maildomain.Subject{From: from, Server: "::ffff:192.0.2.10"}, want: pass("ip4:192.0.2.10", "example.com")},
		{name: "a server given as its address", txt: spf("v=spf1 ip4:203.0.113.7 -all"),
			subject: maildomain.Subject{From: from, Server: "203.0.113.7"}, want: pass("ip4:203.0.113.7", "example.com")},
		{name: "a server inside a network beside one outside it", txt: spf("v=spf1 ip4:192.0.2.0/24 -all"),
			addrs: records{server: {"10.0.0.5", "192.0.2.10"}}, want: pass("ip4:192.0.2.0/24", "example.com")},

		// include and redirect.
		{name: "include, which passes", txt: records{
			"example.com": {"v=spf1 include:_spf.example.net -all"}, "_spf.example.net": {"v=spf1 ip4:192.0.2.0/24 -all"},
		}, want: pass("include:_spf.example.net", "example.com")},
		{name: "include, which does not", txt: records{
			"example.com": {"v=spf1 include:_spf.example.net ~all"}, "_spf.example.net": {"v=spf1 ip4:198.51.100.0/24 -all"},
		}, want: maildomain.SPF{Result: maildomain.SPFSoftFail, Term: "~all", Domain: "example.com"}},
		{name: "include, which is neutral", txt: records{
			"example.com": {"v=spf1 include:_spf.example.net -all"}, "_spf.example.net": {"v=spf1 ?all"},
		}, want: failAll},
		{name: "include, whose own include passes", txt: chain(3, "v=spf1 ip4:192.0.2.10 -all"),
			subject: maildomain.Subject{From: "billing@d0.example.com", Server: server},
			want:    pass("include:d1.example.com", "d0.example.com")},
		{name: "include of a domain with no record", txt: spf("v=spf1 include:_spf.example.net -all"),
			want: maildomain.SPF{Result: maildomain.SPFBroken, Why: maildomain.WhyNoRecord,
				Term: "include:_spf.example.net", Domain: "example.com"}},
		{name: "include of a domain with two records", txt: records{
			"example.com": {"v=spf1 include:_spf.example.net -all"}, "_spf.example.net": {"v=spf1 -all", "v=spf1 +all"},
		}, want: maildomain.SPF{Result: maildomain.SPFTwoRecords, Domain: "_spf.example.net"}},
		{name: "include of a record that is broken", txt: records{
			"example.com": {"v=spf1 include:_spf.example.net -all"}, "_spf.example.net": {"v=spf1 ipv4:192.0.2.10 -all"},
		}, want: maildomain.SPF{Result: maildomain.SPFBroken, Why: maildomain.WhySyntax, Term: "ipv4:192.0.2.10",
			Domain: "_spf.example.net"}},
		{name: "include of a record that cannot tell", txt: records{
			"example.com": {"v=spf1 include:_spf.example.net -all"}, "_spf.example.net": {"v=spf1 ptr -all"},
		}, want: maildomain.SPF{Result: maildomain.SPFCannotTell, Why: maildomain.WhyPTR, Term: "ptr",
			Domain: "_spf.example.net"}},
		{name: "include of a name in upper case", txt: records{
			"example.com": {"v=spf1 include:_SPF.Example.NET -all"}, "_spf.example.net": {"v=spf1 +all"},
		}, want: pass("include:_SPF.Example.NET", "example.com")},
		{name: "include of a name whose last label has a hyphen", txt: records{
			"example.com": {"v=spf1 include:_spf.example.xn--p1ai -all"}, "_spf.example.xn--p1ai": {"v=spf1 +all"},
		}, want: pass("include:_spf.example.xn--p1ai", "example.com")},
		{name: "redirect", txt: records{
			"example.com": {"v=spf1 redirect=_spf.example.net"}, "_spf.example.net": {"v=spf1 ip4:192.0.2.0/24 -all"},
		}, want: pass("ip4:192.0.2.0/24", "_spf.example.net")},
		{name: "redirect, after the mechanisms", txt: records{
			"example.com":      {"v=spf1 redirect=_spf.example.net ip4:198.51.100.1"},
			"_spf.example.net": {"v=spf1 -all"},
		}, want: maildomain.SPF{Result: maildomain.SPFFail, Term: "-all", Domain: "_spf.example.net"}},
		{name: "redirect, after a match", txt: records{
			"example.com": {"v=spf1 ip4:192.0.2.10 redirect=_spf.example.net"}, "_spf.example.net": {"v=spf1 -all"},
		}, want: pass("ip4:192.0.2.10", "example.com")},
		{name: "redirect, with all in the record", txt: records{
			"example.com": {"v=spf1 ?all redirect=_spf.example.net"}, "_spf.example.net": {"v=spf1 -all"},
		}, want: maildomain.SPF{Result: maildomain.SPFNeutral, Term: "?all", Domain: "example.com"}},
		{name: "redirect, to another redirect", txt: records{
			"example.com":       {"v=spf1 redirect=_spf.example.net"},
			"_spf.example.net":  {"v=spf1 redirect=_spf2.example.net"},
			"_spf2.example.net": {"v=spf1 ~all"},
		}, want: maildomain.SPF{Result: maildomain.SPFSoftFail, Term: "~all", Domain: "_spf2.example.net"}},
		{name: "redirect, to a domain with no record", txt: spf("v=spf1 redirect=_spf.example.net"),
			want: maildomain.SPF{Result: maildomain.SPFBroken, Why: maildomain.WhyNoRecord,
				Term: "redirect=_spf.example.net", Domain: "example.com"}},

		// The limits.
		{name: "ten lookups", txt: tenIncludes, want: maildomain.SPF{Result: maildomain.SPFNeutral, Term: "?all",
			Domain: "example.com"}},
		{name: "eleven lookups", txt: elevenIncludes,
			want: maildomain.SPF{Result: maildomain.SPFTooManyLookups, Term: "include:no.example.org", Domain: "example.com"}},
		{name: "lookups counted through an include", txt: records{
			"example.com":      {"v=spf1 a:a1.example.com a:a2.example.com include:_spf.example.net -all"},
			"_spf.example.net": {"v=spf1" + strings.Repeat(" ip4:198.51.100.1 a:a1.example.com", 8) + " -all"},
		}, addrs: records{"a1.example.com": {"198.51.100.1"}, "a2.example.com": {"198.51.100.2"}},
			want: maildomain.SPF{Result: maildomain.SPFTooManyLookups, Term: "a:a1.example.com",
				Domain: "_spf.example.net"}},
		{name: "a chain of ten includes", txt: chain(10, "v=spf1 +all"),
			subject: maildomain.Subject{From: "billing@d0.example.com", Server: server},
			want:    pass("include:d1.example.com", "d0.example.com")},
		{name: "a chain of includes past the limit", txt: chain(11, "v=spf1 +all"),
			subject: maildomain.Subject{From: "billing@d0.example.com", Server: server},
			want: maildomain.SPF{Result: maildomain.SPFTooManyLookups, Term: "include:d11.example.com",
				Domain: "d10.example.com"}},
		{name: "a loop of includes", txt: spf("v=spf1 include:example.com -all"),
			want: maildomain.SPF{Result: maildomain.SPFTooManyLookups, Term: "include:example.com", Domain: "example.com"}},
		{name: "a loop of redirects", txt: records{
			"example.com": {"v=spf1 redirect=example.org"}, "example.org": {"v=spf1 redirect=example.com"},
		}, want: maildomain.SPF{Result: maildomain.SPFTooManyLookups, Term: "redirect=example.org", Domain: "example.com"}},
		{name: "two lookups that find nothing", txt: spf("v=spf1 a:void1.example.com mx:void2.example.com -all"),
			want: failAll},
		{name: "three lookups that find nothing",
			txt:  spf("v=spf1 a:void1.example.com mx:void2.example.com a:void3.example.com -all"),
			want: maildomain.SPF{Result: maildomain.SPFTooManyVoid, Term: "a:void3.example.com", Domain: "example.com"}},

		// No record, or more than one.
		{name: "three lookups that find nothing, the last an mx",
			txt:  spf("v=spf1 a:void1.example.com a:void2.example.com mx:void3.example.com -all"),
			want: maildomain.SPF{Result: maildomain.SPFTooManyVoid, Term: "mx:void3.example.com", Domain: "example.com"}},
		{name: "no TXT record", want: maildomain.SPF{Result: maildomain.SPFNone, Domain: "example.com"}},
		{name: "TXT records, none SPF's", txt: spf("google-site-verification=abc123"),
			want: maildomain.SPF{Result: maildomain.SPFNone, Domain: "example.com"}},
		{name: "a version that is not SPF's", txt: spf("v=spf10 +all"),
			want: maildomain.SPF{Result: maildomain.SPFNone, Domain: "example.com"}},
		{name: "two records", txt: records{"example.com": {"v=spf1 -all", "spf2.0/pra", "v=spf1 +all"}},
			want: maildomain.SPF{Result: maildomain.SPFTwoRecords, Domain: "example.com"}},
		{name: "a from address on a name DNS does not look up",
			subject: maildomain.Subject{From: "billing@localhost", Server: server},
			want:    maildomain.SPF{Result: maildomain.SPFNone, Domain: "localhost"}},
		{name: "a from address in any case", txt: spf("v=spf1 ip4:192.0.2.10 -all"),
			subject: maildomain.Subject{From: "Billing@EXAMPLE.COM.", Server: server},
			want:    pass("ip4:192.0.2.10", "example.com")},

		// Records receivers treat as broken, whatever comes before what
		// breaks them.
		{name: "a from address with an empty label", txt: records{"example..com": {"v=spf1 +all"}},
			subject: maildomain.Subject{From: "billing@example..com", Server: server},
			want:    maildomain.SPF{Result: maildomain.SPFNone, Domain: "example..com"}},
		{name: "a mechanism there is not", txt: spf("v=spf1 ip4:192.0.2.10 foo -all"),
			want: maildomain.SPF{Result: maildomain.SPFBroken, Why: maildomain.WhySyntax, Term: "foo", Domain: "example.com"}},
		{name: "ip4 that is not an address", txt: spf("v=spf1 ip4:192.0.2 -all"),
			want: broken("ip4:192.0.2")},
		{name: "ip4 with an IPv6 address", txt: spf("v=spf1 ip4:2001:db8::1 -all"), want: broken("ip4:2001:db8::1")},
		{name: "ip6 with an IPv4 address", txt: spf("v=spf1 ip6:192.0.2.1 -all"), want: broken("ip6:192.0.2.1")},
		{name: "ip6 with a zone", txt: spf("v=spf1 ip6:fe80::1%eth0 -all"), want: broken("ip6:fe80::1%eth0")},
		{name: "ip4 with no address", txt: spf("v=spf1 ip4 -all"), want: broken("ip4")},
		{name: "ip4 longer than 32", txt: spf("v=spf1 ip4:192.0.2.0/33 -all"), want: broken("ip4:192.0.2.0/33")},
		{name: "ip6 longer than 128", txt: spf("v=spf1 ip6:2001:db8::/129 -all"), want: broken("ip6:2001:db8::/129")},
		{name: "a length with a zero in front", txt: spf("v=spf1 ip4:192.0.2.0/024 -all"),
			want: broken("ip4:192.0.2.0/024")},
		{name: "a length that is not a number", txt: spf("v=spf1 ip4:192.0.2.0/x -all"), want: broken("ip4:192.0.2.0/x")},
		{name: "a, with a length too long", txt: spf("v=spf1 a/33 -all"), want: broken("a/33")},
		{name: "mx, with an IPv6 length too long", txt: spf("v=spf1 mx//129 -all"), want: broken("mx//129")},
		{name: "a, the lengths the wrong way round", txt: spf("v=spf1 a:example.org//64/24 -all"),
			want: broken("a:example.org//64/24")},
		{name: "a, with a colon and no name", txt: spf("v=spf1 a: -all"), want: broken("a:")},
		{name: "a, with no colon before its name", txt: spf("v=spf1 a/ -all"), want: broken("a/")},
		{name: "include with no name", txt: spf("v=spf1 include -all"), want: broken("include")},
		{name: "include of a name with no dot", txt: spf("v=spf1 include:localhost -all"),
			want: broken("include:localhost")},
		{name: "include of a name whose last label is a number", txt: spf("v=spf1 include:example.123 -all"),
			want: broken("include:example.123")},
		{name: "include of a name ending in a hyphen", txt: spf("v=spf1 include:example.com- -all"),
			want: broken("include:example.com-")},
		{name: "include of a name with an underscore last", txt: spf("v=spf1 include:example._spf -all"),
			want: broken("include:example._spf")},
		{name: "include of a name beyond ASCII", txt: spf("v=spf1 include:exa\u00e9mple.com -all"),
			want: broken("include:exa\u00e9mple.com")},
		{name: "all with a name", txt: spf("v=spf1 all:example.com"), want: broken("all:example.com")},
		{name: "exists with no name", txt: spf("v=spf1 exists -all"), want: broken("exists")},
		{name: "ptr with a colon and no name", txt: spf("v=spf1 ptr: -all"), want: broken("ptr:")},
		{name: "a percent sign alone", txt: spf("v=spf1 include:%.example.com -all"), want: broken("include:%.example.com")},
		{name: "a percent sign last", txt: spf("v=spf1 include:example.com% -all"), want: broken("include:example.com%")},
		{name: "a macro never closed", txt: spf("v=spf1 include:%{d.example.com -all"),
			want: broken("include:%{d.example.com")},
		{name: "a macro letter there is not", txt: spf("v=spf1 include:%{x}.example.com -all"),
			want: broken("include:%{x}.example.com")},
		{name: "a macro letter only an explanation has", txt: spf("v=spf1 include:%{c}.example.com -all"),
			want: broken("include:%{c}.example.com")},
		{name: "a macro with no letter", txt: spf("v=spf1 include:%{}.example.com -all"),
			want: broken("include:%{}.example.com")},
		{name: "a macro with a delimiter there is not", txt: spf("v=spf1 include:%{d2r:}.example.com -all"),
			want: broken("include:%{d2r:}.example.com")},
		{name: "two redirects", txt: spf("v=spf1 redirect=a.example.com redirect=b.example.com"),
			want: broken("redirect=b.example.com")},
		{name: "two explanations", txt: spf("v=spf1 -all exp=a.example.com exp=b.example.com"),
			want: broken("exp=b.example.com")},
		{name: "an explanation with no name", txt: spf("v=spf1 -all exp="), want: broken("exp=")},
		{name: "a modifier whose value is no macro-string", txt: spf("v=spf1 -all note=%z"), want: broken("note=%z")},
		{name: "a modifier with a qualifier", txt: spf("v=spf1 +redirect=_spf.example.net"),
			want: broken("+redirect=_spf.example.net")},
		{name: "a name with a character a modifier has not", txt: spf("v=spf1 no:te=x -all"), want: broken("no:te=x")},

		// Modifiers receivers pass over.
		{name: "an explanation", txt: spf("v=spf1 -all exp=explain._spf.example.com"), want: failAll},
		{name: "an unknown modifier", txt: spf("v=spf1 moo.cow-2_x=%{d}.%% ip4:192.0.2.10 -all"),
			want: pass("ip4:192.0.2.10", "example.com")},

		// What cannot be told rightly without an email.
		{name: "a macro, before any match", txt: spf("v=spf1 include:%{ir}._spf.example.com -all"),
			want: maildomain.SPF{Result: maildomain.SPFCannotTell, Why: maildomain.WhyMacros,
				Term: "include:%{ir}._spf.example.com", Domain: "example.com"}},
		{name: "a macro, after a match", txt: spf("v=spf1 ip4:192.0.2.10 include:%{i}._spf.example.com -all"),
			want: pass("ip4:192.0.2.10", "example.com")},
		{name: "a macro at the end of a name", txt: spf("v=spf1 a:mail.%{d2} -all"),
			want: maildomain.SPF{Result: maildomain.SPFCannotTell, Why: maildomain.WhyMacros, Term: "a:mail.%{d2}",
				Domain: "example.com"}},
		{name: "a macro of escapes", txt: spf("v=spf1 mx:a%_b%-c%%.example.com -all"),
			want: maildomain.SPF{Result: maildomain.SPFCannotTell, Why: maildomain.WhyMacros,
				Term: "mx:a%_b%-c%%.example.com", Domain: "example.com"}},
		{name: "a macro in upper case", txt: spf("v=spf1 include:%{IR}.%{v}._spf.example.com -all"),
			want: maildomain.SPF{Result: maildomain.SPFCannotTell, Why: maildomain.WhyMacros,
				Term: "include:%{IR}.%{v}._spf.example.com", Domain: "example.com"}},
		{name: "a macro in a redirect", txt: spf("v=spf1 redirect=%{l1r-}.example.com"),
			want: maildomain.SPF{Result: maildomain.SPFCannotTell, Why: maildomain.WhyMacros,
				Term: "redirect=%{l1r-}.example.com", Domain: "example.com"}},
		{name: "exists", txt: spf("v=spf1 exists:%{i}.spf.example.com -all"),
			want: maildomain.SPF{Result: maildomain.SPFCannotTell, Why: maildomain.WhyExists,
				Term: "exists:%{i}.spf.example.com", Domain: "example.com"}},
		{name: "ptr", txt: spf("v=spf1 ptr -all"),
			want: maildomain.SPF{Result: maildomain.SPFCannotTell, Why: maildomain.WhyPTR, Term: "ptr", Domain: "example.com"}},
		{name: "ptr with a name", txt: spf("v=spf1 ?ptr:example.org -all"),
			want: maildomain.SPF{Result: maildomain.SPFCannotTell, Why: maildomain.WhyPTR, Term: "?ptr:example.org",
				Domain: "example.com"}},
		{name: "a relay on this server", txt: spf("v=spf1 +all"),
			subject: maildomain.Subject{From: from, Server: "localhost", Relay: true},
			want:    maildomain.SPF{Result: maildomain.SPFCannotTell, Why: maildomain.WhyRelay}},
		{name: "a server at this machine's address", txt: spf("v=spf1 +all"),
			subject: maildomain.Subject{From: from, Server: "127.0.0.1"},
			want:    maildomain.SPF{Result: maildomain.SPFCannotTell, Why: maildomain.WhyRelay}},
		{name: "a server inside a network", txt: spf("v=spf1 +all"),
			addrs: records{server: {"10.0.0.5", "fd00::5", "fe80::5", "100.64.0.5"}},
			want:  maildomain.SPF{Result: maildomain.SPFCannotTell, Why: maildomain.WhyRelay}},
		{name: "a server with no address", txt: spf("v=spf1 +all"), addrs: records{server: nil},
			want: maildomain.SPF{Result: maildomain.SPFCannotTell, Why: maildomain.WhyNoAddress}},

		// DNS not answering.
		{name: "the server's name unanswered", txt: spf("v=spf1 +all"), down: []string{server},
			want: maildomain.SPF{Result: maildomain.SPFUnanswered, Problem: fmt.Sprintf(timeout, server)}},
		{name: "the record unanswered", down: []string{"example.com"},
			want: maildomain.SPF{Result: maildomain.SPFUnanswered, Domain: "example.com",
				Problem: fmt.Sprintf(timeout, "example.com")}},
		{name: "an include unanswered", txt: spf("v=spf1 include:_spf.example.net -all"), down: []string{"_spf.example.net"},
			want: maildomain.SPF{Result: maildomain.SPFUnanswered, Domain: "_spf.example.net",
				Problem: fmt.Sprintf(timeout, "_spf.example.net")}},
		{name: "a unanswered", txt: spf("v=spf1 a:down.example.org -all"), down: []string{"down.example.org"},
			want: maildomain.SPF{Result: maildomain.SPFUnanswered, Domain: "example.com",
				Problem: fmt.Sprintf(timeout, "down.example.org")}},
		{name: "mx unanswered", txt: spf("v=spf1 mx:down.example.org -all"), down: []string{"down.example.org"},
			want: maildomain.SPF{Result: maildomain.SPFUnanswered, Domain: "example.com",
				Problem: fmt.Sprintf(timeout, "down.example.org")}},
		{name: "a mail server's address unanswered", txt: spf("v=spf1 mx -all"),
			mx: records{"example.com": {"mx1.example.com"}}, down: []string{"mx1.example.com"},
			want: maildomain.SPF{Result: maildomain.SPFUnanswered, Domain: "example.com",
				Problem: fmt.Sprintf(timeout, "mx1.example.com")}},
		{name: "a server of both kinds, one unanswered", txt: records{
			"example.com": {"v=spf1 ip6:2001:db8::/32 a:down.example.org -all"},
		}, addrs: records{server: {"192.0.2.10", "2001:db8::10"}}, down: []string{"down.example.org"},
			want: maildomain.SPF{Result: maildomain.SPFUnanswered, Domain: "example.com", Address: "192.0.2.10",
				Problem: fmt.Sprintf(timeout, "down.example.org")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			z := newZone(tt.txt, tt.mx, tt.addrs, tt.down...)
			s := tt.subject
			if s.From == "" {
				s = subject
			}
			if got := lookSPF(t, z, s); got != tt.want {
				t.Fatalf("SPF = %+v,\nwant %+v", got, tt.want)
			}
		})
	}
}

// lookSPF is s's SPF as z answers, but for the domain it was checked for,
// which is the from address's wherever bounced email has no address of its
// own.
func lookSPF(t *testing.T, z *zone, s maildomain.Subject) maildomain.SPF {
	t.Helper()
	got := maildomain.Look(t.Context(), z, s)
	if got.SPF.Of != got.Domain {
		t.Fatalf("SPF of %q, want %q", got.SPF.Of, got.Domain)
	}
	got.SPF.Of = ""
	return got.SPF
}

// broken is example.com's record broken by term.
func broken(term string) maildomain.SPF {
	return maildomain.SPF{Result: maildomain.SPFBroken, Why: maildomain.WhySyntax, Term: term, Domain: "example.com"}
}

// A provider's mail may leave from addresses other than its server's own,
// which its customers' records list rather than the server: a record that
// does not let a provider's server through cannot tell, keeping what decided
// it. A pass stands, and so does what is said of the record itself. A server
// of the from address's own organization, one given as an address, and one
// whose organization is not known are told of as they are.
func TestSPFThroughAProvider(t *testing.T) {
	const (
		provider = "smtp.example.net"
		timeout  = "lookup %s on 192.0.2.53:53: i/o timeout"
	)
	cannot := func(term, domain string) maildomain.SPF {
		return maildomain.SPF{Result: maildomain.SPFCannotTell, Why: maildomain.WhyProvider, Term: term, Domain: domain}
	}
	failAll := func(domain string) maildomain.SPF {
		return maildomain.SPF{Result: maildomain.SPFFail, Term: "-all", Domain: domain}
	}
	// refused is a record that lets none of the servers through.
	refused := spf("v=spf1 ip4:198.51.100.0/24 -all")
	tests := []struct {
		name   string
		from   string
		server string
		txt    records
		addrs  records
		down   []string
		want   maildomain.SPF
	}{
		// What does not let a provider's server through.
		{name: "a fail", txt: refused, want: cannot("-all", "example.com")},
		{name: "a softfail after the provider's include", txt: records{
			"example.com": {"v=spf1 include:_spf.example.net ~all"}, "_spf.example.net": {"v=spf1 ip4:198.51.100.0/24 -all"},
		}, want: cannot("~all", "example.com")},
		{name: "a neutral", txt: spf("v=spf1 ?all"), want: cannot("?all", "example.com")},
		{name: "a neutral no term decided", txt: spf("v=spf1 ip4:198.51.100.1"), want: cannot("", "example.com")},
		{name: "a fail where a redirect led", txt: records{
			"example.com": {"v=spf1 redirect=_spf.example.net"}, "_spf.example.net": {"v=spf1 ip4:198.51.100.0/24 -all"},
		}, want: cannot("-all", "_spf.example.net")},
		{name: "one address of two refused", txt: spf("v=spf1 ip4:192.0.2.0/24 -all"),
			addrs: records{provider: {"192.0.2.10", "2001:db8::10"}},
			want: maildomain.SPF{Result: maildomain.SPFCannotTell, Why: maildomain.WhyProvider, Term: "-all",
				Domain: "example.com", Address: "2001:db8::10"}},
		{name: "a subdomain's record", from: "billing@mail.example.com", txt: records{"mail.example.com": {"v=spf1 -all"}},
			want: cannot("-all", "mail.example.com")},
		{name: "a provider under the same suffix of two labels", from: "billing@example.co.uk",
			server: "smtp.example-mail.co.uk", txt: records{"example.co.uk": {"v=spf1 -all"}},
			want: cannot("-all", "example.co.uk")},
		{name: "a provider's server with DNS's dot", server: "smtp.example.net.", txt: refused,
			want: cannot("-all", "example.com")},

		// A pass, and what is said of the record itself.
		{name: "a pass", txt: records{
			"example.com": {"v=spf1 include:_spf.example.net -all"}, "_spf.example.net": {"v=spf1 ip4:192.0.2.0/24 -all"},
		}, want: maildomain.SPF{Result: maildomain.SPFPass, Term: "include:_spf.example.net", Domain: "example.com"}},
		{name: "no record", want: maildomain.SPF{Result: maildomain.SPFNone, Domain: "example.com"}},
		{name: "a term receivers cannot read", txt: spf("v=spf1 ipv4:192.0.2.10 -all"), want: broken("ipv4:192.0.2.10")},
		{name: "an include of no record", txt: spf("v=spf1 include:_spf.example.net -all"),
			want: maildomain.SPF{Result: maildomain.SPFBroken, Why: maildomain.WhyNoRecord,
				Term: "include:_spf.example.net", Domain: "example.com"}},
		{name: "too many lookups", txt: spf("v=spf1 include:example.com -all"),
			want: maildomain.SPF{Result: maildomain.SPFTooManyLookups, Term: "include:example.com", Domain: "example.com"}},
		{name: "too many names not there",
			txt:  spf("v=spf1 a:void1.example.com a:void2.example.com a:void3.example.com -all"),
			want: maildomain.SPF{Result: maildomain.SPFTooManyVoid, Term: "a:void3.example.com", Domain: "example.com"}},
		{name: "two records", txt: records{"example.com": {"v=spf1 -all", "v=spf1 ~all"}},
			want: maildomain.SPF{Result: maildomain.SPFTwoRecords, Domain: "example.com"}},
		{name: "the record unanswered", down: []string{"example.com"},
			want: maildomain.SPF{Result: maildomain.SPFUnanswered, Domain: "example.com",
				Problem: fmt.Sprintf(timeout, "example.com")}},
		{name: "a macro", txt: spf("v=spf1 include:%{i}._spf.example.com -all"),
			want: maildomain.SPF{Result: maildomain.SPFCannotTell, Why: maildomain.WhyMacros,
				Term: "include:%{i}._spf.example.com", Domain: "example.com"}},

		// Servers that are not known to be a provider's.
		{name: "the domain's own server", server: "smtp.example.com", txt: refused, want: failAll("example.com")},
		{name: "a server of a subdomain's organization", from: "billing@mail.example.com", server: "smtp.example.com",
			txt: records{"mail.example.com": {"v=spf1 -all"}}, want: failAll("mail.example.com")},
		{name: "a server of the organization under a suffix of two labels", from: "billing@example.co.uk",
			server: "smtp.example.co.uk", txt: records{"example.co.uk": {"v=spf1 -all"}}, want: failAll("example.co.uk")},
		{name: "the domain's own server in capitals", server: "SMTP.Example.COM", txt: refused,
			want: failAll("example.com")},
		{name: "a server given as its address", server: "192.0.2.10", txt: refused, want: failAll("example.com")},
		{name: "a server whose organization is not known", server: "mailhost", txt: refused,
			want: failAll("example.com")},
		{name: "a from address whose organization is not known", from: "billing@co.uk",
			txt: records{"co.uk": {"v=spf1 -all"}}, want: failAll("co.uk")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := maildomain.Subject{From: tt.from, Server: tt.server}
			if s.From == "" {
				s.From = from
			}
			if s.Server == "" {
				s.Server = provider
			}
			addrs := records{strings.ToLower(strings.TrimSuffix(s.Server, ".")): {"192.0.2.10"}}
			maps.Copy(addrs, tt.addrs)
			if got := lookSPF(t, newZone(tt.txt, nil, addrs, tt.down...), s); got != tt.want {
				t.Fatalf("SPF = %+v,\nwant %+v", got, tt.want)
			}
		})
	}
}

// The limit stops the lookups themselves, not only the answer: a record
// that would loop for ever makes eleven at the most, and DKIM and DMARC are
// looked up beside it.
func TestSPFStopsLookingAtItsLimit(t *testing.T) {
	z := newZone(spf("v=spf1 include:example.com -all"), nil, nil)
	maildomain.Look(t.Context(), z, subject)
	if got := z.lookups("TXT"); got != 11+1 {
		t.Fatalf("%d TXT lookups, want the record, ten includes and DMARC's: %q", got, z.asked)
	}
}

// Each state is drawn as its words say: what passes is right, what lets mail
// through less surely is worth a look, what refuses it or is broken is wrong,
// and what cannot be told is neither.
func TestSPFStates(t *testing.T) {
	for result, want := range map[string]string{
		maildomain.SPFPass: maildomain.OK, maildomain.SPFSoftFail: maildomain.Warn, maildomain.SPFNeutral: maildomain.Warn,
		maildomain.SPFNone: maildomain.Warn, maildomain.SPFFail: maildomain.Danger,
		maildomain.SPFTooManyLookups: maildomain.Danger, maildomain.SPFTooManyVoid: maildomain.Danger,
		maildomain.SPFTwoRecords: maildomain.Danger, maildomain.SPFBroken: maildomain.Danger,
		maildomain.SPFCannotTell: "", maildomain.SPFUnanswered: "",
	} {
		t.Run(result, func(t *testing.T) {
			if got := (maildomain.SPF{Result: result}).State(); got != want {
				t.Fatalf("State() = %q, want %q", got, want)
			}
		})
	}
}
