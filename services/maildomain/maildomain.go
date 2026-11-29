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

// Package maildomain checks whether the domain of the address BillCycle's
// email is from lets the mail server send for it, as the servers that receive
// that email check it: what the domain's SPF record says of the mail server,
// whether DNS holds the key DKIM signs with, and what the domain's DMARC
// record asks receivers to do with mail that fails both. Settings › Sending
// mail shows the answer as its Your domain row.
//
// The records are looked up through a Resolver: the standard library's on a
// server that sends its email, and on a development server, which writes its
// email to its log, a stand-in (devdns) that answers as a domain set up for
// its server would. Nothing here reaches DNS any other way, so the tests
// answer from a zone of their own.
//
// A Checker keeps the answer for the settings as they stand, in memory, and
// checks again as the server starts, each morning, whenever what it checks
// is saved, and when staff ask; and, while DNS does not answer, after a
// wait that doubles from a minute up to an hour.
//
// What cannot be answered rightly is not guessed at. An SPF record whose
// answer turns on the email itself (a macro, exists or ptr) cannot be
// evaluated without one, a relay on this server sends from an address
// BillCycle does not know, and a provider's mail may leave from addresses
// other than its server's: each is "cannot tell", with why. A lookup that
// DNS did not answer is "unanswered", with what DNS said, so the next check
// can try again.
package maildomain

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"sync"

	"golang.org/x/net/publicsuffix"
)

// Resolver looks names up in DNS: *net.Resolver, or a stand-in for it. A
// name that does not exist, or holds nothing of the kind asked for, is a
// *net.DNSError that says IsNotFound; anything else that goes wrong is DNS
// not answering.
type Resolver interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
	LookupMX(ctx context.Context, name string) ([]*net.MX, error)
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// Subject is what a check looks at, as Settings › Sending mail has it saved.
type Subject struct {
	// From is the address email is from, and Bounces the one bounced email
	// goes to, when that is another: receivers check SPF for its domain.
	From    string
	Bounces string
	// Server is the mail server, by name or address. Relay is whether it is
	// a relay on this server, which keeps no connection private (security
	// none): it sends on from this server's own address on the internet,
	// which is not known here.
	Server string
	Relay  bool
	// Selector is the selector DKIM signs with, which says where in DNS its
	// key is; "" when none is set.
	Selector string
}

// The states of an answer. They are API contract, which admin has words
// for: add freely, never repurpose.
const (
	// Checked is an answer of what DNS holds.
	Checked = "checked"
	// NoServer is no answer, as there is no mail server to check for.
	NoServer = "no_server"
	// NoFrom is no answer, as there is no address email is from.
	NoFrom = "no_from"
)

// The states of each part of an answer, as admin draws its dot. They are API
// contract: add freely, never repurpose. A part in none of them ("") is
// neither right nor wrong: SPF cannot tell, DKIM has no selector to look
// under, or DNS did not answer.
const (
	// OK is as it should be.
	OK = "ok"
	// Warn is worth a look: mail goes, but less surely than it could.
	Warn = "warn"
	// Danger is wrong: receivers may refuse mail, or treat it as spam.
	Danger = "danger"
)

// Answer is what a check found.
type Answer struct {
	// State is Checked, or why there was nothing to check.
	State string
	// From is the address email is from, Domain its domain, in lower case,
	// and Server the mail server it leaves through.
	From   string
	Domain string
	Server string
	SPF    SPF
	DKIM   DKIM
	DMARC  DMARC
}

// Look checks s's domain in DNS through r, at once. DKIM's key and the DMARC
// record are looked up beside SPF's evaluation, which takes the most
// lookups, so that a check takes about as long as SPF does.
func Look(ctx context.Context, r Resolver, s Subject) Answer {
	a := Answer{From: s.From, Server: s.Server, Domain: domainOf(s.From)}
	switch {
	case a.Domain == "":
		a.State = NoFrom
		return a
	case s.Server == "":
		a.State = NoServer
		return a
	}
	a.State = Checked
	var others sync.WaitGroup
	others.Go(func() { a.DKIM = lookUpDKIM(ctx, r, s.Selector, a.Domain) })
	others.Go(func() { a.DMARC = lookUpDMARC(ctx, r, a.Domain) })
	sender := a.Domain
	if d := domainOf(s.Bounces); d != "" {
		sender = d
	}
	a.SPF = lookUpSPF(ctx, r, sender, s.Server, s.Relay)
	a.SPF.Of = sender
	others.Wait()
	return a
}

// domainOf is address's domain, in lower case; "" for no address.
func domainOf(address string) string {
	at := strings.LastIndexByte(address, '@')
	if at < 0 {
		return ""
	}
	return strings.TrimSuffix(strings.ToLower(address[at+1:]), ".")
}

// NeedLook is how many of SPF, DKIM and DMARC are worth a look or wrong,
// which Settings › Server says of the check.
func (a Answer) NeedLook() int {
	n := 0
	for _, state := range []string{a.SPF.State(), a.DKIM.State(), a.DMARC.State()} {
		if state == Warn || state == Danger {
			n++
		}
	}
	return n
}

// Trouble is what DNS said when it did not answer for SPF, DKIM or DMARC, the
// first of them it did not answer for; nil when it answered for all three.
func (a Answer) Trouble() error {
	for _, p := range []struct{ part, problem string }{
		{"SPF", a.SPF.Problem}, {"DKIM", a.DKIM.Problem}, {"DMARC", a.DMARC.Problem},
	} {
		if p.problem != "" {
			return errors.New(p.part + " could not be looked up: " + p.problem)
		}
	}
	return nil
}

// notFound reports whether err is DNS saying that a name does not exist, or
// holds nothing of the kind asked for, rather than DNS not answering.
func notFound(err error) bool {
	var dnsErr *net.DNSError
	return errors.As(err, &dnsErr) && dnsErr.IsNotFound
}

// registrable is name's registrable domain, by the public suffix list
// (publicsuffix.org) this build carries: the public suffix name ends in,
// such as com or co.uk, and the label before it. It is "" when name has
// none: when it is a public suffix itself, an address, or has an empty
// label.
func registrable(name string) string {
	r, err := publicsuffix.EffectiveTLDPlusOne(strings.TrimSuffix(strings.ToLower(name), "."))
	if err != nil {
		return ""
	}
	return r
}

// tags are the tags of a DKIM key or a DMARC record (RFC 6376 §3.2, RFC 7489
// §6.4), "name=value" between semicolons, in the order written, each trimmed
// of the spaces around its name and its value.
type tags []tag

type tag struct{ name, value string }

func tagList(record string) tags {
	var out tags
	for part := range strings.SplitSeq(record, ";") {
		name, value, _ := strings.Cut(part, "=")
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		out = append(out, tag{name: name, value: strings.TrimSpace(value)})
	}
	return out
}

// get is the value of the first tag called name, which fold says to match in
// any case.
func (t tags) get(name string, fold bool) (string, bool) {
	for _, g := range t {
		if g.name == name || fold && strings.EqualFold(g.name, name) {
			return g.value, true
		}
	}
	return "", false
}
