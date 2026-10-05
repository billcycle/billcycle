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
	"encoding/base64"
	"strings"
)

// DKIM's results. They are API contract, which admin has words for: add
// freely, never repurpose.
const (
	// DKIMKey is a key in DNS under the selector.
	DKIMKey = "key"
	// DKIMNoKey is nothing under the selector: no record, or none of DKIM's.
	DKIMNoKey = "no_key"
	// DKIMRevoked is a key taken back: a record whose key is empty.
	DKIMRevoked = "revoked"
	// DKIMBroken is a record of DKIM's that holds no key receivers can read.
	DKIMBroken = "broken"
	// DKIMNoSelector is no selector to look under: nothing is looked up.
	DKIMNoSelector = "no_selector"
	// DKIMUnanswered is DNS not answering, as Problem says.
	DKIMUnanswered = "unanswered"
)

// DKIM is whether DNS holds the key DKIM signs the domain's email with,
// under the selector Settings › Sending mail names: the name the mail server
// puts in each signature, which says where its key is.
type DKIM struct {
	// Result is one of DKIM's results.
	Result string
	// Selector is the selector, and Name where its key is looked for:
	// "s1._domainkey.example.com".
	Selector string
	Name     string
	// Problem is what DNS said when it did not answer.
	Problem string
}

// State is how the result is drawn: a key is as it should be; no key, one
// revoked or one that cannot be read is wrong, as mail signed with the
// selector fails DKIM; and no selector, or DNS not answering, is neither.
func (d DKIM) State() string {
	switch d.Result {
	case DKIMKey:
		return OK
	case DKIMNoKey, DKIMRevoked, DKIMBroken:
		return Danger
	}
	return ""
}

// lookUpDKIM looks for the key under selector at domain. Of several records
// there, a key wins, then one revoked, then one that cannot be read.
func lookUpDKIM(ctx context.Context, r Resolver, selector, domain string) DKIM {
	if selector == "" {
		return DKIM{Result: DKIMNoSelector}
	}
	d := DKIM{Selector: selector, Name: selector + "._domainkey." + domain}
	txts, err := r.LookupTXT(ctx, d.Name)
	switch {
	case notFound(err):
		d.Result = DKIMNoKey
		return d
	case err != nil:
		d.Result, d.Problem = DKIMUnanswered, err.Error()
		return d
	}
	d.Result = DKIMNoKey
	for _, txt := range txts {
		switch held := keyOf(txt); {
		case held == DKIMKey:
			d.Result = DKIMKey
			return d
		case held == DKIMRevoked, held == DKIMBroken && d.Result == DKIMNoKey:
			d.Result = held
		}
	}
	return d
}

// keyOf is what a record under a selector holds (RFC 6376 §3.6.1): a key; a
// key revoked, its p= empty; a record of DKIM's with no key that can be read;
// or nothing of DKIM's, a record whose version is another's, which is passed
// over. A version, when there is one, comes first. Tags are named in lower
// case, as DKIM's names are read as written.
func keyOf(txt string) string {
	t := tagList(txt)
	if v, versioned := t.get("v", false); versioned && (t[0].name != "v" || v != "DKIM1") {
		return DKIMNoKey
	}
	p, ok := t.get("p", false)
	if !ok {
		return DKIMBroken
	}
	// A key may be folded with spaces, which are not part of it.
	p = strings.Join(strings.Fields(p), "")
	if p == "" {
		return DKIMRevoked
	}
	if _, err := base64.StdEncoding.DecodeString(p); err != nil {
		return DKIMBroken
	}
	return DKIMKey
}
