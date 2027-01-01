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
	"net/netip"
	"strconv"
	"strings"
)

// SPF's results. Pass, fail, softfail, neutral and none are RFC 7208's own;
// a record receivers treat as broken (its permerror) is said by why, and so
// is an answer that could not be given. They are API contract, which admin
// has words for: add freely, never repurpose.
const (
	SPFPass     = "pass"
	SPFFail     = "fail"
	SPFSoftFail = "softfail"
	SPFNeutral  = "neutral"
	// SPFNone is a domain with no SPF record.
	SPFNone = "none"
	// SPFTooManyLookups is a record whose evaluation looks more than ten
	// names up, includes and redirects counted with the records they lead
	// to, or reaches an mx with more than ten mail servers.
	SPFTooManyLookups = "too_many_lookups"
	// SPFTooManyVoid is a record whose evaluation looks up more than two
	// names that hold nothing.
	SPFTooManyVoid = "too_many_void"
	// SPFTwoRecords is a domain with more than one SPF record.
	SPFTwoRecords = "two_records"
	// SPFBroken is a record receivers cannot use, as Why says.
	SPFBroken = "broken"
	// SPFCannotTell is an answer that could not be given rightly, as Why
	// says.
	SPFCannotTell = "cannot_tell"
	// SPFUnanswered is DNS not answering, as Problem says.
	SPFUnanswered = "unanswered"
)

// Why SPF is broken, or cannot tell. They are API contract: add freely, never
// repurpose.
const (
	// WhySyntax is a term that is not one RFC 7208 has (Term).
	WhySyntax = "syntax"
	// WhyNoRecord is an include or a redirect to a domain with no SPF record
	// (Term, and Domain the domain it is in).
	WhyNoRecord = "no_record"
	// WhyMacros is a term whose domain is made from the email itself, with
	// a macro (Term).
	WhyMacros = "macros"
	// WhyExists is an exists term, which asks DNS about each email (Term).
	WhyExists = "exists"
	// WhyPTR is a ptr term, which goes by the reverse DNS of the address
	// that sends (Term).
	WhyPTR = "ptr"
	// WhyRelay is a mail server whose address on the internet is not known
	// here: a relay on this server, or a name that leads only to addresses
	// inside a network.
	WhyRelay = "relay"
	// WhyNoAddress is a mail server whose name has no address in DNS.
	WhyNoAddress = "no_address"
	// WhyProvider is a provider's mail server, which the record does not let
	// through (Term, Domain and Address are what decided that): the
	// provider's mail may leave from addresses other than the server's own,
	// which the record may well include.
	WhyProvider = "provider"
)

// SPF is what the domain's SPF record says of the mail server.
type SPF struct {
	// Of is the domain it is checked for: the one the mail server is told
	// email comes from, which is the from address's unless bounced email
	// goes to an address elsewhere.
	Of string
	// Result is one of SPF's results.
	Result string
	// Why says why SPF is broken, or cannot tell.
	Why string
	// Term is the term of a record, as written, that decided the result,
	// broke the record, or could not be evaluated: "-all",
	// "include:_spf.example.net". It is "" for a neutral that no term
	// decided, and for an answer no term had a part in.
	Term string
	// Domain is the domain whose record Term is in, or that has no record
	// or more than one: the from address's, or one an include or a redirect
	// led to.
	Domain string
	// Address is the mail server's address the result is for, when it has
	// more than one and they came to different results: the worst is told.
	Address string
	// Problem is what DNS said when it did not answer.
	Problem string
}

// State is how the result is drawn: a pass is as it should be; a fail, or a
// record receivers treat as broken, is wrong; a softfail, a neutral and no
// record at all are worth a look, as mail still goes; and an answer that
// could not be given is neither.
func (s SPF) State() string {
	switch s.Result {
	case SPFPass:
		return OK
	case SPFSoftFail, SPFNeutral, SPFNone:
		return Warn
	case SPFFail, SPFTooManyLookups, SPFTooManyVoid, SPFTwoRecords, SPFBroken:
		return Danger
	}
	return ""
}

// worse orders SPF's results from the best news to the worst, for a server
// with more than one address, whose worst is told: an answer that could not
// be given is better news than any wrong one, and worse than a pass.
var worse = map[string]int{
	SPFPass: 0, SPFCannotTell: 1, SPFUnanswered: 2, SPFNone: 3, SPFNeutral: 4, SPFSoftFail: 5, SPFFail: 6,
	SPFTooManyVoid: 7, SPFTooManyLookups: 8, SPFTwoRecords: 9, SPFBroken: 10,
}

// The limits of an evaluation (RFC 7208 §4.6.4), beyond which receivers treat
// the record as broken.
const (
	// maxLookups is the most terms that look a name up an evaluation may
	// reach: include, a, mx, ptr and exists, and redirect.
	maxLookups = 10
	// maxVoid is the most of those lookups that may find nothing.
	maxVoid = 2
	// maxMX is the most mail servers an mx term may find.
	maxMX = 10
)

// sharedSpace is the shared address space of carrier-grade NAT (RFC 6598),
// which, like a private network's, is not an address on the internet.
var sharedSpace = netip.MustParsePrefix("100.64.0.0/10")

// lookUpSPF is what domain's SPF record says of server, as check_host (RFC
// 7208 §4) evaluates it for each address the server's name has. The server's
// own address stands for the one its mail leaves from, which for a server
// of the domain's own organization it is. A provider's server is often not
// where its mail leaves from: Microsoft 365's smtp.office365.com is outside
// the spf.protection.outlook.com its customers include, and the IPv4
// addresses of Google's smtp.gmail.com are outside Google's netblocks. So a
// record that does not let a provider's server through (provider) cannot
// tell, rather than fail a domain set up as the provider asks. A pass is a
// pass all the same, and what is said of the record itself, which is no
// matter of the server, stands.
func lookUpSPF(ctx context.Context, r Resolver, domain, server string, relay bool) SPF {
	if relay {
		return SPF{Result: SPFCannotTell, Why: WhyRelay}
	}
	addrs, err := serverAddresses(ctx, r, server)
	switch {
	case err == nil && len(addrs) == 0, notFound(err):
		return SPF{Result: SPFCannotTell, Why: WhyNoAddress}
	case err != nil:
		return SPF{Result: SPFUnanswered, Problem: err.Error()}
	}
	var public []netip.Addr
	for _, a := range addrs {
		if a = a.Unmap(); !internal(a) {
			public = append(public, a)
		}
	}
	if len(public) == 0 {
		return SPF{Result: SPFCannotTell, Why: WhyRelay}
	}
	var told SPF
	differ := false
	for i, ip := range public {
		got := (&evaluation{ctx: ctx, r: r, ip: ip}).checkHost(domain)
		got.Address = ip.String()
		switch {
		case i == 0:
			told = got
		case got.Result != told.Result:
			differ = true
			if worse[got.Result] > worse[told.Result] {
				told = got
			}
		}
	}
	if !differ {
		told.Address = ""
	}
	switch told.Result {
	case SPFFail, SPFSoftFail, SPFNeutral:
		if provider(domain, server) {
			told.Result, told.Why = SPFCannotTell, WhyProvider
		}
	}
	return told
}

// provider reports whether server is a provider's: given by name, in an
// organization other than domain's, the two registrable domains being
// known and different. One given as an address, or whose organization is
// not known, is taken as domain's own.
func provider(domain, server string) bool {
	own, theirs := registrable(domain), registrable(server)
	return own != "" && theirs != "" && own != theirs
}

// serverAddresses are the addresses of the mail server: the one it is, when
// it is given as one, or those its name has.
func serverAddresses(ctx context.Context, r Resolver, server string) ([]netip.Addr, error) {
	if a, err := netip.ParseAddr(server); err == nil {
		return []netip.Addr{a}, nil
	}
	return r.LookupNetIP(ctx, "ip", server)
}

// internal reports whether a is an address inside a network, or this
// machine's, rather than one on the internet, which mail cannot leave from.
func internal(a netip.Addr) bool {
	return a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsUnspecified() || sharedSpace.Contains(a)
}

// evaluation is one evaluation of check_host for the address ip, counting its
// lookups against the limits as it goes.
type evaluation struct {
	ctx     context.Context
	r       Resolver
	ip      netip.Addr
	lookups int
	voids   int
}

// checkHost is check_host(ip, domain) (RFC 7208 §4).
func (e *evaluation) checkHost(domain string) SPF {
	domain = strings.TrimSuffix(strings.ToLower(domain), ".")
	if !lookable(domain) {
		return SPF{Result: SPFNone, Domain: domain}
	}
	txts, err := e.r.LookupTXT(e.ctx, domain)
	switch {
	case notFound(err):
		return SPF{Result: SPFNone, Domain: domain}
	case err != nil:
		return SPF{Result: SPFUnanswered, Domain: domain, Problem: err.Error()}
	}
	var records []string
	for _, txt := range txts {
		if isSPF(txt) {
			records = append(records, txt)
		}
	}
	switch len(records) {
	case 0:
		return SPF{Result: SPFNone, Domain: domain}
	case 1:
	default:
		return SPF{Result: SPFTwoRecords, Domain: domain}
	}
	terms, bad := parseSPF(records[0])
	if bad != "" {
		return SPF{Result: SPFBroken, Why: WhySyntax, Term: bad, Domain: domain}
	}
	// A record with all anywhere in it never redirects (§6.1).
	var redirect *term
	all := false
	for i := range terms {
		switch {
		case terms[i].modifier && terms[i].name == "redirect":
			redirect = &terms[i]
		case !terms[i].modifier && terms[i].name == "all":
			all = true
		}
	}
	for _, t := range terms {
		if t.modifier {
			continue
		}
		matched, decided, done := e.mechanism(t, domain)
		if done {
			return decided
		}
		if matched {
			return SPF{Result: qualified(t.qualifier), Term: t.text, Domain: domain}
		}
	}
	if redirect == nil || all {
		return SPF{Result: SPFNeutral, Domain: domain}
	}
	if redirect.macros {
		return SPF{Result: SPFCannotTell, Why: WhyMacros, Term: redirect.text, Domain: domain}
	}
	if over, ok := e.lookUp(redirect.text, domain); !ok {
		return over
	}
	led := e.checkHost(redirect.domain)
	if led.Result == SPFNone {
		return SPF{Result: SPFBroken, Why: WhyNoRecord, Term: redirect.text, Domain: domain}
	}
	return led
}

// mechanism evaluates t, a mechanism of domain's record, and says whether it
// matched; or, done, the result it came to in place of an answer: a record
// broken, an answer that cannot be given, or DNS not answering.
func (e *evaluation) mechanism(t term, domain string) (matched bool, decided SPF, done bool) {
	switch t.name {
	case "all":
		return true, SPF{}, false
	case "ip4", "ip6":
		return t.prefix.Contains(e.ip), SPF{}, false
	case "ptr":
		return false, SPF{Result: SPFCannotTell, Why: WhyPTR, Term: t.text, Domain: domain}, true
	case "exists":
		return false, SPF{Result: SPFCannotTell, Why: WhyExists, Term: t.text, Domain: domain}, true
	}
	// include, a and mx look a name up: the domain being evaluated, unless
	// the term names another.
	if t.macros {
		return false, SPF{Result: SPFCannotTell, Why: WhyMacros, Term: t.text, Domain: domain}, true
	}
	target := t.domain
	if target == "" {
		target = domain
	}
	if over, ok := e.lookUp(t.text, domain); !ok {
		return false, over, true
	}
	switch t.name {
	case "include":
		return e.include(t, domain, target)
	case "a":
		return e.a(t, domain, target)
	}
	return e.mx(t, domain, target)
}

// include matches when target's record passes the address. Its fail,
// softfail or neutral is no match; no record there is a record broken.
func (e *evaluation) include(t term, domain, target string) (bool, SPF, bool) {
	got := e.checkHost(target)
	switch got.Result {
	case SPFPass:
		return true, SPF{}, false
	case SPFFail, SPFSoftFail, SPFNeutral:
		return false, SPF{}, false
	case SPFNone:
		return false, SPF{Result: SPFBroken, Why: WhyNoRecord, Term: t.text, Domain: domain}, true
	}
	return false, got, true
}

// a matches when one of target's addresses, of the address's own kind, is in
// the address's network, at the term's prefix length.
func (e *evaluation) a(t term, domain, target string) (bool, SPF, bool) {
	addrs, err := e.r.LookupNetIP(e.ctx, e.network(), target)
	if err != nil && !notFound(err) {
		return false, SPF{Result: SPFUnanswered, Domain: domain, Problem: err.Error()}, true
	}
	if len(addrs) == 0 {
		if over, ok := e.void(t.text, domain); !ok {
			return false, over, true
		}
		return false, SPF{}, false
	}
	return e.within(addrs, t), SPF{}, false
}

// mx matches when an address of one of target's mail servers is in the
// address's network, as a does. A server with no address of the kind is
// passed over.
func (e *evaluation) mx(t term, domain, target string) (bool, SPF, bool) {
	exchanges, err := e.r.LookupMX(e.ctx, target)
	if err != nil && !notFound(err) {
		return false, SPF{Result: SPFUnanswered, Domain: domain, Problem: err.Error()}, true
	}
	if len(exchanges) == 0 {
		if over, ok := e.void(t.text, domain); !ok {
			return false, over, true
		}
		return false, SPF{}, false
	}
	if len(exchanges) > maxMX {
		return false, SPF{Result: SPFTooManyLookups, Term: t.text, Domain: domain}, true
	}
	for _, x := range exchanges {
		// A null MX (RFC 7505), ".", names no server.
		host := strings.TrimSuffix(x.Host, ".")
		if host == "" {
			continue
		}
		addrs, err := e.r.LookupNetIP(e.ctx, e.network(), host)
		if err != nil && !notFound(err) {
			return false, SPF{Result: SPFUnanswered, Domain: domain, Problem: err.Error()}, true
		}
		if e.within(addrs, t) {
			return true, SPF{}, false
		}
	}
	return false, SPF{}, false
}

// network is the kind of address the evaluation is for, as LookupNetIP names
// it.
func (e *evaluation) network() string {
	if e.ip.Is4() {
		return "ip4"
	}
	return "ip6"
}

// within reports whether one of addrs, at t's prefix length for its kind, is
// the network the evaluated address is in. An address of the other kind
// never is: its network holds none of this kind, or its length is too long
// for it.
func (e *evaluation) within(addrs []netip.Addr, t term) bool {
	bits := t.bits6
	if e.ip.Is4() {
		bits = t.bits4
	}
	for _, a := range addrs {
		if p, err := a.Unmap().Prefix(bits); err == nil && p.Contains(e.ip) {
			return true
		}
	}
	return false
}

// lookUp counts a term that looks a name up, and says the record is broken
// once it has reached too many.
func (e *evaluation) lookUp(text, domain string) (SPF, bool) {
	e.lookups++
	if e.lookups > maxLookups {
		return SPF{Result: SPFTooManyLookups, Term: text, Domain: domain}, false
	}
	return SPF{}, true
}

// void counts a lookup that found nothing, and says the record is broken once
// there have been too many.
func (e *evaluation) void(text, domain string) (SPF, bool) {
	e.voids++
	if e.voids > maxVoid {
		return SPF{Result: SPFTooManyVoid, Term: text, Domain: domain}, false
	}
	return SPF{}, true
}

// qualified is the result a mechanism that matched gives, by its qualifier.
func qualified(q byte) string {
	switch q {
	case '-':
		return SPFFail
	case '~':
		return SPFSoftFail
	case '?':
		return SPFNeutral
	}
	return SPFPass
}

// lookable reports whether name is a domain check_host looks up (§4.3): two
// labels or more, none empty or longer than 63 bytes, and 253 bytes in all.
func lookable(name string) bool {
	if len(name) > 253 || !strings.Contains(name, ".") {
		return false
	}
	for label := range strings.SplitSeq(name, ".") {
		if label == "" || len(label) > 63 {
			return false
		}
	}
	return true
}

// isSPF reports whether a TXT record is an SPF record: "v=spf1", in any case,
// alone or before a space.
func isSPF(txt string) bool {
	return len(txt) >= 6 && strings.EqualFold(txt[:6], "v=spf1") && (len(txt) == 6 || txt[6] == ' ')
}

// term is one term of an SPF record: a mechanism, with its qualifier, or a
// modifier.
type term struct {
	// text is the term as written.
	text string
	// name is the mechanism's or the modifier's, in lower case.
	name     string
	modifier bool
	// qualifier is '+', '-', '~' or '?'.
	qualifier byte
	// domain is the domain the term names, as written; "" for the domain
	// being evaluated. macros is whether it has a macro in it.
	domain string
	macros bool
	// prefix is an ip4's or an ip6's network.
	prefix netip.Prefix
	// bits4 and bits6 are an a's or an mx's prefix lengths.
	bits4, bits6 int
}

// parseSPF reads the terms of an SPF record after its version (RFC 7208
// §12). A record with a term it cannot read is broken as a whole (§4.6),
// whatever comes before it: the term is returned in place of the terms.
func parseSPF(record string) ([]term, string) {
	fields := strings.Fields(record)[1:]
	terms := make([]term, 0, len(fields))
	seen := map[string]bool{}
	for _, f := range fields {
		t, ok := parseTerm(f)
		if !ok {
			return nil, f
		}
		// redirect and exp are each allowed once (§6).
		if t.modifier && (t.name == "redirect" || t.name == "exp") {
			if seen[t.name] {
				return nil, f
			}
			seen[t.name] = true
		}
		terms = append(terms, t)
	}
	return terms, ""
}

// parseTerm reads one term, and reports whether it is one RFC 7208 has. An
// unknown modifier is one: receivers pass it over.
func parseTerm(s string) (term, bool) {
	t := term{text: s, qualifier: '+', bits4: 32, bits6: 128}
	if name, value, ok := modifierOf(s); ok {
		t.modifier, t.name = true, name
		switch name {
		case "redirect":
			valid, macros := domainSpec(value)
			t.domain, t.macros = value, macros
			return t, valid
		case "exp":
			valid, _ := domainSpec(value)
			return t, valid
		}
		valid, _, _ := macroString(value)
		return t, valid
	}
	if strings.IndexByte("+-~?", s[0]) >= 0 {
		t.qualifier, s = s[0], s[1:]
	}
	name, arg := s, ""
	if i := strings.IndexAny(s, ":/"); i >= 0 {
		name, arg = s[:i], s[i:]
	}
	t.name = strings.ToLower(name)
	switch t.name {
	case "all":
		return t, arg == ""
	case "include", "exists":
		spec, named := strings.CutPrefix(arg, ":")
		return t.naming(spec, named)
	case "ptr":
		if arg == "" {
			return t, true
		}
		spec, named := strings.CutPrefix(arg, ":")
		return t.naming(spec, named)
	case "a", "mx":
		var ok4, ok6 bool
		arg, t.bits6, ok6 = cutLength(arg, "//", 128)
		arg, t.bits4, ok4 = cutLength(arg, "/", 32)
		if !ok4 || !ok6 {
			return t, false
		}
		if arg == "" {
			return t, true
		}
		spec, named := strings.CutPrefix(arg, ":")
		return t.naming(spec, named)
	case "ip4", "ip6":
		value, named := strings.CutPrefix(arg, ":")
		ok := named && t.network(value)
		return t, ok
	}
	return t, false
}

// naming takes spec as the domain the term names, which named says follows a
// colon, as it must.
func (t term) naming(spec string, named bool) (term, bool) {
	valid, macros := domainSpec(spec)
	t.domain, t.macros = spec, macros
	return t, named && valid
}

// network reads an ip4's or an ip6's network, "192.0.2.0/24" or
// "2001:db8::/32": an address of the term's own kind, written as RFC 7208
// writes it, with or without a prefix length.
func (t *term) network(value string) bool {
	addr, length, hasLength := strings.Cut(value, "/")
	a, err := netip.ParseAddr(addr)
	if err != nil || a.Zone() != "" {
		return false
	}
	most := 128
	if t.name == "ip4" {
		most = 32
	}
	if a.Is4() != (t.name == "ip4") {
		return false
	}
	bits := most
	if hasLength {
		n, ok := prefixLength(length, most)
		if !ok {
			return false
		}
		bits = n
	}
	t.prefix = netip.PrefixFrom(a, bits).Masked()
	return true
}

// cutLength takes a prefix length after sep off the end of arg ("/24" or
// "//64"), and returns what is left and the length, or most when there is
// none. A length that is not one is not a term.
func cutLength(arg, sep string, most int) (string, int, bool) {
	i := strings.LastIndex(arg, sep)
	if i < 0 {
		return arg, most, true
	}
	digits := arg[i+len(sep):]
	if digits == "" || strings.Trim(digits, "0123456789") != "" {
		// Not a length: "/" is allowed in a domain, which says whether it
		// is one.
		return arg, most, true
	}
	n, ok := prefixLength(digits, most)
	return arg[:i], n, ok
}

// prefixLength reads a prefix length of at most most, written with no zero in
// front of it.
func prefixLength(s string, most int) (int, bool) {
	if s == "" || len(s) > 1 && s[0] == '0' {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > most {
		return 0, false
	}
	return n, true
}

// modifierOf reads s as a modifier, a name and "=" (RFC 7208 §12), and
// reports whether it is one: a mechanism's name is never followed by "=".
func modifierOf(s string) (name, value string, ok bool) {
	i := strings.IndexByte(s, '=')
	if i <= 0 || !isAlpha(s[0]) {
		return "", "", false
	}
	for j := 1; j < i; j++ {
		if c := s[j]; !isAlpha(c) && !isDigit(c) && c != '-' && c != '_' && c != '.' {
			return "", "", false
		}
	}
	return strings.ToLower(s[:i]), s[i+1:], true
}

// domainSpec reports whether s is a domain-spec (RFC 7208 §7.1): a
// macro-string that ends with a macro, or with a dot and a top label, and
// whether it has a macro in it.
func domainSpec(s string) (valid, macros bool) {
	valid, macros, endsWithMacro := macroString(s)
	if !valid || s == "" || endsWithMacro {
		return valid && s != "", macros
	}
	name := strings.TrimSuffix(s, ".")
	dot := strings.LastIndexByte(name, '.')
	return dot >= 0 && topLabel(name[dot+1:]), macros
}

// macroString reports whether s is a macro-string (RFC 7208 §7.1), whether it
// has a macro in it, and whether it ends with one. The letters only the text
// of an explanation may use (c, r and t) are not allowed: a record holds
// none of that text.
func macroString(s string) (valid, macros, endsWithMacro bool) {
	for i := 0; i < len(s); {
		if s[i] != '%' {
			if s[i] < 0x21 || s[i] > 0x7e {
				return false, macros, false
			}
			i++
			endsWithMacro = false
			continue
		}
		if i+1 == len(s) {
			return false, macros, false
		}
		switch s[i+1] {
		case '%', '_', '-':
			i += 2
		case '{':
			end := strings.IndexByte(s[i:], '}')
			if end < 0 || !macroBody(s[i+2:i+end]) {
				return false, macros, false
			}
			i += end + 1
		default:
			return false, macros, false
		}
		macros, endsWithMacro = true, true
	}
	return true, macros, endsWithMacro
}

// macroBody reports whether s, between "%{" and "}", is a macro: its letter,
// then how many parts to keep and whether to reverse them, then the
// delimiters to split it at.
func macroBody(s string) bool {
	if s == "" || strings.IndexByte("slodiphv", lower(s[0])) < 0 {
		return false
	}
	s = strings.TrimLeft(s[1:], "0123456789")
	if s != "" && lower(s[0]) == 'r' {
		s = s[1:]
	}
	return strings.Trim(s, ".-+,/_=") == ""
}

// topLabel reports whether s is the last label of a domain as RFC 7208 has it:
// letters and digits with a letter among them, or letters, digits and hyphens
// with a hyphen among them, and neither first nor last.
func topLabel(s string) bool {
	if s == "" || s[0] == '-' || s[len(s)-1] == '-' {
		return false
	}
	letter, hyphen := false, false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case isAlpha(c):
			letter = true
		case c == '-':
			hyphen = true
		case !isDigit(c):
			return false
		}
	}
	return letter || hyphen
}

func isAlpha(c byte) bool { return 'a' <= lower(c) && lower(c) <= 'z' }

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

func lower(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}
