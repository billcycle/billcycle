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

package maildomain

import (
	"context"
	"net/url"
	"strings"
)

// DMARC's results: the policy a record asks for, or why there is none. They
// are API contract, which admin has words for: add freely, never repurpose.
const (
	// DMARCReject asks receivers to refuse mail that fails.
	DMARCReject = "reject"
	// DMARCQuarantine asks them to treat it as spam.
	DMARCQuarantine = "quarantine"
	// DMARCNone asks nothing of them: mail that fails is delivered anyway.
	DMARCNone = "none"
	// DMARCNoRecord is no record, at the domain or its organizational
	// domain.
	DMARCNoRecord = "no_record"
	// DMARCTwoRecords is more than one record, of which receivers use
	// neither.
	DMARCTwoRecords = "two_records"
	// DMARCBroken is a record with no policy receivers can read, which they
	// pass over.
	DMARCBroken = "broken"
	// DMARCUnanswered is DNS not answering, as Problem says.
	DMARCUnanswered = "unanswered"
)

// DMARC is what the domain's DMARC record asks receivers to do with mail that
// passes neither SPF nor DKIM for the domain.
type DMARC struct {
	// Result is one of DMARC's results.
	Result string
	// Domain is where the record was found: the from address's domain, or,
	// as it has none, its organizational domain, whose subdomain policy
	// (sp=) is a subdomain's when it has one. With no record at either, it
	// is the from address's.
	Domain string
	// Problem is what DNS said when it did not answer.
	Problem string
}

// State is how the result is drawn: refusing or quarantining mail that fails
// is as it should be; asking nothing of receivers, or giving them nothing to
// go by, is worth a look, as mail still goes; and DNS not answering is
// neither.
func (d DMARC) State() string {
	switch d.Result {
	case DMARCReject, DMARCQuarantine:
		return OK
	case DMARCNone, DMARCNoRecord, DMARCTwoRecords, DMARCBroken:
		return Warn
	}
	return ""
}

// lookUpDMARC finds domain's DMARC policy as RFC 7489 §6.6.3 does: the
// domain's own record, or, when it has none, its organizational domain's.
func lookUpDMARC(ctx context.Context, r Resolver, domain string) DMARC {
	d := dmarcAt(ctx, r, domain, false)
	if org := organizational(domain); d.Result == DMARCNoRecord && org != domain {
		if found := dmarcAt(ctx, r, org, true); found.Result != DMARCNoRecord {
			return found
		}
	}
	return d
}

// organizational is domain's organizational domain (RFC 7489 §3.2): its
// registrable domain, by the public suffix list the RFC goes by, so that
// a.b.example.co.uk's is example.co.uk. A domain with none, a public suffix
// itself, is its own.
func organizational(domain string) string {
	if org := registrable(domain); org != "" {
		return org
	}
	return domain
}

// dmarcAt reads the DMARC record at domain, for a subdomain of it when sub.
func dmarcAt(ctx context.Context, r Resolver, domain string, sub bool) DMARC {
	d := DMARC{Domain: domain}
	txts, err := r.LookupTXT(ctx, "_dmarc."+domain)
	switch {
	case notFound(err):
		d.Result = DMARCNoRecord
		return d
	case err != nil:
		d.Result, d.Problem = DMARCUnanswered, err.Error()
		return d
	}
	var records []tags
	for _, txt := range txts {
		// A record is one whose first tag is its version, written exactly
		// (§6.3); any other is passed over.
		if t := tagList(txt); len(t) > 0 && strings.EqualFold(t[0].name, "v") && t[0].value == "DMARC1" {
			records = append(records, t)
		}
	}
	switch len(records) {
	case 0:
		d.Result = DMARCNoRecord
		return d
	case 1:
	default:
		d.Result = DMARCTwoRecords
		return d
	}
	rec := records[0]
	p, valid := policy(rec, "p")
	_, hasSP := rec.get("sp", true)
	sp, spValid := policy(rec, "sp")
	switch {
	case !valid || hasSP && !spValid:
		// A policy that cannot be read is none when the record asks for
		// reports, and otherwise no policy at all (§6.6.3).
		if !reports(rec) {
			d.Result = DMARCBroken
			return d
		}
		d.Result = DMARCNone
	case sub && hasSP:
		d.Result = sp
	default:
		d.Result = p
	}
	return d
}

// policy is the policy the tag called name asks for, in lower case, and
// whether it is one.
func policy(rec tags, name string) (string, bool) {
	v, _ := rec.get(name, true)
	v = strings.ToLower(v)
	return v, v == DMARCNone || v == DMARCQuarantine || v == DMARCReject
}

// reports reports whether a record asks for its reports at an address that
// is one: a URI with a scheme, after which a size limit may follow a "!".
func reports(rec tags) bool {
	rua, ok := rec.get("rua", true)
	if !ok {
		return false
	}
	for uri := range strings.SplitSeq(rua, ",") {
		uri, _, _ = strings.Cut(strings.TrimSpace(uri), "!")
		if u, err := url.Parse(uri); err == nil && u.Scheme != "" && u.Opaque+u.Host+u.Path != "" {
			return true
		}
	}
	return false
}
