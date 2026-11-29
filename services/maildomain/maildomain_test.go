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
	"testing"

	"github.com/billcycle/billcycle/services/maildomain"
)

// A check needs an address to look at the domain of, and a server it lets
// send: without either, nothing is looked up.
func TestLookWithNothingToCheck(t *testing.T) {
	tests := []struct {
		name    string
		subject maildomain.Subject
		want    maildomain.Answer
	}{
		{name: "no address", subject: maildomain.Subject{Server: server},
			want: maildomain.Answer{State: maildomain.NoFrom, Server: server}},
		{name: "an address with no domain", subject: maildomain.Subject{From: "billing@", Server: server},
			want: maildomain.Answer{State: maildomain.NoFrom, From: "billing@", Server: server}},
		{name: "an address with no @", subject: maildomain.Subject{From: "billing", Server: server},
			want: maildomain.Answer{State: maildomain.NoFrom, From: "billing", Server: server}},
		{name: "no server", subject: maildomain.Subject{From: from, Selector: "s1"},
			want: maildomain.Answer{State: maildomain.NoServer, From: from, Domain: "example.com"}},
		{name: "neither", want: maildomain.Answer{State: maildomain.NoFrom}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			z := newZone(spf("v=spf1 +all"), nil, nil)
			if got := maildomain.Look(t.Context(), z, tt.subject); got != tt.want {
				t.Fatalf("Look = %+v,\nwant %+v", got, tt.want)
			}
			if len(z.asked) != 0 {
				t.Fatalf("looked up %q", z.asked)
			}
		})
	}
}

// An answer says what it checked, and each of SPF, DKIM and DMARC.
func TestLook(t *testing.T) {
	z := newZone(records{
		"example.com":               {"v=spf1 include:_spf.example.net -all"},
		"_spf.example.net":          {"v=spf1 ip4:192.0.2.0/24 ~all"},
		"s1._domainkey.example.com": {"v=DKIM1; p=MCowBQYDK2VwAyEAGb9ECWmEzf6FQbrBZ9w7lshQhqowtrbLDFw4rXAxZuE="},
		"_dmarc.example.com":        {"v=DMARC1; p=reject"},
	}, nil, nil)
	got := maildomain.Look(t.Context(), z, maildomain.Subject{From: "Billing@Example.com", Server: server, Selector: "s1"})
	want := maildomain.Answer{
		State: maildomain.Checked, From: "Billing@Example.com", Domain: "example.com", Server: server,
		SPF: maildomain.SPF{Of: "example.com", Result: maildomain.SPFPass, Term: "include:_spf.example.net",
			Domain: "example.com"},
		DKIM:  maildomain.DKIM{Result: maildomain.DKIMKey, Selector: "s1", Name: "s1._domainkey.example.com"},
		DMARC: maildomain.DMARC{Result: maildomain.DMARCReject, Domain: "example.com"},
	}
	if got != want {
		t.Fatalf("Look = %+v,\nwant %+v", got, want)
	}
	if n := got.NeedLook(); n != 0 {
		t.Fatalf("NeedLook() = %d, want 0", n)
	}
	if err := got.Trouble(); err != nil {
		t.Fatalf("Trouble() = %v, want nil", err)
	}
}

// Receivers check SPF for the domain the mail server says email comes from:
// that of the address bounced email goes to, when it has one. DKIM and DMARC
// stay the from address's.
func TestLookWithBouncesElsewhere(t *testing.T) {
	z := newZone(records{
		"example.com":               {"v=spf1 -all"},
		"bounces.example.org":       {"v=spf1 ip4:192.0.2.0/24 -all"},
		"s1._domainkey.example.com": {"v=DKIM1; p=MCowBQYDK2VwAyEAGb9ECWmEzf6FQbrBZ9w7lshQhqowtrbLDFw4rXAxZuE="},
		"_dmarc.example.com":        {"v=DMARC1; p=reject"},
	}, nil, nil)
	got := maildomain.Look(t.Context(), z, maildomain.Subject{
		From: from, Bounces: "billing@Bounces.Example.org.", Server: server, Selector: "s1",
	})
	want := maildomain.SPF{Of: "bounces.example.org", Result: maildomain.SPFPass, Term: "ip4:192.0.2.0/24",
		Domain: "bounces.example.org"}
	if got.SPF != want || got.Domain != "example.com" || got.DKIM.Name != "s1._domainkey.example.com" ||
		got.DMARC.Domain != "example.com" {
		t.Fatalf("Look = %+v,\nwant SPF %+v", got, want)
	}
}

// What is worth a look or wrong is counted; what could not be told is not.
func TestNeedLook(t *testing.T) {
	tests := []struct {
		name   string
		answer maildomain.Answer
		want   int
	}{
		{name: "nothing checked", answer: maildomain.Answer{State: maildomain.NoServer}},
		{name: "all as they should be", answer: maildomain.Answer{
			SPF: maildomain.SPF{Result: maildomain.SPFPass}, DKIM: maildomain.DKIM{Result: maildomain.DKIMKey},
			DMARC: maildomain.DMARC{Result: maildomain.DMARCQuarantine},
		}},
		{name: "DMARC asking nothing", answer: maildomain.Answer{
			SPF: maildomain.SPF{Result: maildomain.SPFPass}, DKIM: maildomain.DKIM{Result: maildomain.DKIMKey},
			DMARC: maildomain.DMARC{Result: maildomain.DMARCNone},
		}, want: 1},
		{name: "SPF failing, no selector", answer: maildomain.Answer{
			SPF: maildomain.SPF{Result: maildomain.SPFFail}, DKIM: maildomain.DKIM{Result: maildomain.DKIMNoSelector},
			DMARC: maildomain.DMARC{Result: maildomain.DMARCReject},
		}, want: 1},
		{name: "all three", answer: maildomain.Answer{
			SPF: maildomain.SPF{Result: maildomain.SPFSoftFail}, DKIM: maildomain.DKIM{Result: maildomain.DKIMNoKey},
			DMARC: maildomain.DMARC{Result: maildomain.DMARCNoRecord},
		}, want: 3},
		{name: "none that could be told", answer: maildomain.Answer{
			SPF: maildomain.SPF{Result: maildomain.SPFCannotTell}, DKIM: maildomain.DKIM{Result: maildomain.DKIMUnanswered},
			DMARC: maildomain.DMARC{Result: maildomain.DMARCUnanswered},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.answer.NeedLook(); got != tt.want {
				t.Fatalf("NeedLook() = %d, want %d", got, tt.want)
			}
		})
	}
}

// Trouble is DNS not answering, which a check says it had, for the first of
// SPF, DKIM and DMARC it had it with.
func TestTrouble(t *testing.T) {
	tests := []struct {
		name string
		down []string
		want string
	}{
		{name: "none", want: ""},
		{name: "SPF's", down: []string{"example.com", "_dmarc.example.com"},
			want: "SPF could not be looked up: lookup example.com on 192.0.2.53:53: i/o timeout"},
		{name: "DKIM's", down: []string{"s1._domainkey.example.com", "_dmarc.example.com"},
			want: "DKIM could not be looked up: lookup s1._domainkey.example.com on 192.0.2.53:53: i/o timeout"},
		{name: "DMARC's", down: []string{"_dmarc.example.com"},
			want: "DMARC could not be looked up: lookup _dmarc.example.com on 192.0.2.53:53: i/o timeout"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := subject
			s.Selector = "s1"
			err := maildomain.Look(t.Context(), newZone(spf("v=spf1 +all"), nil, nil, tt.down...), s).Trouble()
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != tt.want {
				t.Fatalf("Trouble() = %q, want %q", got, tt.want)
			}
		})
	}
}
