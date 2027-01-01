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
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/maildomain"
)

func TestDMARC(t *testing.T) {
	const timeout = "lookup _dmarc.example.com on 192.0.2.53:53: i/o timeout"
	at := func(domain, result string) maildomain.DMARC {
		return maildomain.DMARC{Result: result, Domain: domain}
	}
	own := func(record ...string) records { return records{"_dmarc.example.com": record} }
	tests := []struct {
		name string
		from string
		txt  records
		down []string
		want maildomain.DMARC
	}{
		{name: "p=reject", txt: own("v=DMARC1; p=reject; rua=mailto:dmarc@example.com"),
			want: at("example.com", maildomain.DMARCReject)},
		{name: "p=quarantine", txt: own("v=DMARC1; p=quarantine"), want: at("example.com", maildomain.DMARCQuarantine)},
		{name: "p=none", txt: own("v=DMARC1; p=none"), want: at("example.com", maildomain.DMARCNone)},
		{name: "a policy in upper case", txt: own("v=DMARC1; P=REJECT"), want: at("example.com", maildomain.DMARCReject)},
		{name: "tags spaced out", txt: own("v=DMARC1 ; p = quarantine ;"),
			want: at("example.com", maildomain.DMARCQuarantine)},
		{name: "a version tag in upper case", txt: own("V=DMARC1; p=reject"), want: at("example.com", maildomain.DMARCReject)},
		{name: "a subdomain policy, for the domain itself", txt: own("v=DMARC1; p=reject; sp=none"),
			want: at("example.com", maildomain.DMARCReject)},
		{name: "among other TXT records", txt: own("google-site-verification=abc123", "v=DMARC1; p=reject"),
			want: at("example.com", maildomain.DMARCReject)},

		// A subdomain's own record, or its organizational domain's.
		{name: "a subdomain's own record", from: "billing@mail.example.com", txt: records{
			"_dmarc.mail.example.com": {"v=DMARC1; p=quarantine"}, "_dmarc.example.com": {"v=DMARC1; p=none"},
		}, want: at("mail.example.com", maildomain.DMARCQuarantine)},
		{name: "a subdomain under its organization's record", from: "billing@mail.example.com",
			txt: own("v=DMARC1; p=reject"), want: at("example.com", maildomain.DMARCReject)},
		{name: "a subdomain under its organization's subdomain policy", from: "billing@mail.example.com",
			txt: own("v=DMARC1; p=reject; sp=none"), want: at("example.com", maildomain.DMARCNone)},
		{name: "a subdomain several labels down", from: "billing@a.b.example.com", txt: own("v=DMARC1; p=quarantine"),
			want: at("example.com", maildomain.DMARCQuarantine)},
		{name: "a subdomain with no record anywhere", from: "billing@mail.example.com",
			want: at("mail.example.com", maildomain.DMARCNoRecord)},
		{name: "a subdomain whose organization's record is unanswered", from: "billing@mail.example.com",
			down: []string{"_dmarc.example.com"},
			want: maildomain.DMARC{Result: maildomain.DMARCUnanswered, Domain: "example.com", Problem: timeout}},
		{name: "a subdomain whose own record is unanswered", from: "billing@mail.example.com",
			txt: own("v=DMARC1; p=reject"), down: []string{"_dmarc.mail.example.com"},
			want: maildomain.DMARC{Result: maildomain.DMARCUnanswered, Domain: "mail.example.com",
				Problem: "lookup _dmarc.mail.example.com on 192.0.2.53:53: i/o timeout"}},

		// The organizational domain is the registrable one, by the public
		// suffix list: under a suffix of two labels, it has three.
		{name: "a subdomain under a suffix of two labels", from: "billing@a.b.example.co.uk", txt: records{
			"_dmarc.example.co.uk": {"v=DMARC1; p=quarantine"}, "_dmarc.co.uk": {"v=DMARC1; p=reject"},
		}, want: at("example.co.uk", maildomain.DMARCQuarantine)},
		{name: "a domain under a suffix of two labels", from: "billing@example.co.uk",
			txt: records{"_dmarc.co.uk": {"v=DMARC1; p=reject"}}, want: at("example.co.uk", maildomain.DMARCNoRecord)},
		{name: "a public suffix", from: "billing@co.uk", txt: records{"_dmarc.uk": {"v=DMARC1; p=reject"}},
			want: at("co.uk", maildomain.DMARCNoRecord)},

		// No record, or more than one.
		{name: "no record", want: at("example.com", maildomain.DMARCNoRecord)},
		{name: "TXT records, none DMARC's", txt: own("v=spf1 -all"), want: at("example.com", maildomain.DMARCNoRecord)},
		{name: "a version not first", txt: own("p=reject; v=DMARC1"), want: at("example.com", maildomain.DMARCNoRecord)},
		{name: "a version in lower case", txt: own("v=dmarc1; p=reject"), want: at("example.com", maildomain.DMARCNoRecord)},
		{name: "two records", txt: own("v=DMARC1; p=reject", "v=DMARC1; p=none"),
			want: at("example.com", maildomain.DMARCTwoRecords)},

		// A policy that cannot be read.
		{name: "no policy", txt: own("v=DMARC1"), want: at("example.com", maildomain.DMARCBroken)},
		{name: "a policy there is not", txt: own("v=DMARC1; p=block"), want: at("example.com", maildomain.DMARCBroken)},
		{name: "a subdomain policy there is not", txt: own("v=DMARC1; p=reject; sp=maybe"),
			want: at("example.com", maildomain.DMARCBroken)},
		{name: "no policy, but reports asked for", txt: own("v=DMARC1; rua=mailto:dmarc@example.com"),
			want: at("example.com", maildomain.DMARCNone)},
		{name: "a subdomain policy there is not, but reports asked for",
			txt:  own("v=DMARC1; p=reject; sp=maybe; rua=mailto:dmarc@example.com"),
			want: at("example.com", maildomain.DMARCNone)},
		{name: "reports asked for with a size limit", txt: own("v=DMARC1; p=; rua=mailto:dmarc@example.com!10m"),
			want: at("example.com", maildomain.DMARCNone)},
		{name: "reports asked for at a second address", txt: own("v=DMARC1; rua=dmarc, https://example.com/dmarc"),
			want: at("example.com", maildomain.DMARCNone)},
		{name: "reports asked for at an address with no scheme", txt: own("v=DMARC1; rua=dmarc@example.com"),
			want: at("example.com", maildomain.DMARCBroken)},
		{name: "reports asked for at a scheme alone", txt: own("v=DMARC1; rua=mailto:"),
			want: at("example.com", maildomain.DMARCBroken)},
		{name: "reports asked for at no address", txt: own("v=DMARC1; rua=%zz:x"),
			want: at("example.com", maildomain.DMARCBroken)},

		{name: "DNS not answering", down: []string{"_dmarc.example.com"},
			want: maildomain.DMARC{Result: maildomain.DMARCUnanswered, Domain: "example.com", Problem: timeout}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := subject
			if tt.from != "" {
				s.From = tt.from
			}
			if got := maildomain.Look(t.Context(), newZone(tt.txt, nil, nil, tt.down...), s).DMARC; got != tt.want {
				t.Fatalf("DMARC = %+v,\nwant %+v", got, tt.want)
			}
		})
	}
}

// With no record, the domain's own is looked up, then its organizational
// domain's; a domain that is its own organizational domain is looked up
// once.
func TestDMARCLookups(t *testing.T) {
	for _, tt := range []struct {
		from string
		want []string
	}{
		{from: "billing@example.com", want: []string{"_dmarc.example.com"}},
		{from: "billing@example.co.uk", want: []string{"_dmarc.example.co.uk"}},
		{from: "billing@a.b.example.co.uk", want: []string{"_dmarc.a.b.example.co.uk", "_dmarc.example.co.uk"}},
	} {
		t.Run(tt.from, func(t *testing.T) {
			z := newZone(nil, nil, nil)
			maildomain.Look(t.Context(), z, maildomain.Subject{From: tt.from, Server: server})
			var got []string
			for _, asked := range z.asked {
				if name, ok := strings.CutPrefix(asked, "TXT "); ok && strings.HasPrefix(name, "_dmarc.") {
					got = append(got, name)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("looked up %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDMARCStates(t *testing.T) {
	for result, want := range map[string]string{
		maildomain.DMARCReject: maildomain.OK, maildomain.DMARCQuarantine: maildomain.OK,
		maildomain.DMARCNone: maildomain.Warn, maildomain.DMARCNoRecord: maildomain.Warn,
		maildomain.DMARCTwoRecords: maildomain.Warn, maildomain.DMARCBroken: maildomain.Warn,
		maildomain.DMARCUnanswered: "",
	} {
		t.Run(result, func(t *testing.T) {
			if got := (maildomain.DMARC{Result: result}).State(); got != want {
				t.Fatalf("State() = %q, want %q", got, want)
			}
		})
	}
}
