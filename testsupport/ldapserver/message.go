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

package ldapserver

import (
	"encoding/binary"
	"maps"
	"slices"
	"strings"
)

// What stands in front of the parts of a message (RFC 4511).
const (
	integer    = 0x02
	text       = 0x04
	enumerated = 0x0a
	sequence   = 0x30
	set        = 0x31

	bindRequest      = 0x60
	bindResponse     = 0x61
	searchRequest    = 0x63
	searchEntry      = 0x64
	searchDone       = 0x65
	searchReference  = 0x73
	extendedRequest  = 0x77
	extendedResponse = 0x78

	filterAnd        = 0xa0
	filterOr         = 0xa1
	filterNot        = 0xa2
	filterEqual      = 0xa3
	filterSubstrings = 0xa4
	filterPresent    = 0x87
	filterExtensible = 0xa9

	substringFirst = 0x80
	substringLast  = 0x82

	// The parts of an extensible match: the rule, the attribute and the
	// value.
	matchingRule = 0x81
	matchType    = 0x82
	matchValue   = 0x83
)

// inChain is Active Directory's rule that matches through groups in groups
// (LDAP_MATCHING_RULE_IN_CHAIN): (member:1.2.840.113556.1.4.1941:=<DN>)
// finds the groups that somebody is in, themself or through another group.
const inChain = "1.2.840.113556.1.4.1941"

// part is something in a message that has a tag and a length.
type part struct {
	tag     byte
	content []byte
}

// parts are those that a part consists of.
func (p part) parts() (parts []part) {
	for rest := p.content; len(rest) >= 2; {
		tag, length := rest[0], int(rest[1])
		rest = rest[2:]
		if length >= 0x80 {
			long := min(length-0x80, len(rest))
			length = part{content: rest[:long]}.number()
			rest = rest[long:]
		}
		length = min(length, len(rest))
		parts = append(parts, part{tag, rest[:length]})
		rest = rest[length:]
	}
	return parts
}

func (p part) number() (n int) {
	for _, digit := range p.content {
		n = n<<8 | int(digit)
	}
	return n
}

// put writes a part the way that Active Directory does: its length takes four
// bytes, however short it is.
func put(tag byte, contents ...[]byte) []byte {
	content := slices.Concat(contents...)
	return slices.Concat([]byte{tag, 0x84}, binary.BigEndian.AppendUint32(nil, uint32(len(content))), content) //nolint:gosec // it is short
}

func (r Result) parts() [][]byte {
	return [][]byte{put(enumerated, []byte{byte(r.Code)}), put(text), put(text, []byte(r.Message))} //nolint:gosec // none is higher
}

// write is an entry with those of its attributes that are wanted.
func (e Entry) write(wanted []part) []byte {
	var attributes [][]byte
	for _, all := range []map[string][]string{e.Attributes, e.Hidden} {
		for _, name := range slices.Sorted(maps.Keys(all)) {
			if !slices.ContainsFunc(wanted, func(w part) bool { return strings.EqualFold(string(w.content), name) }) {
				continue
			}
			var values [][]byte
			for _, value := range all[name] {
				values = append(values, put(text, []byte(value)))
			}
			attributes = append(attributes, put(sequence, put(text, []byte(name)), put(set, values...)))
		}
	}
	return put(searchEntry, put(text, []byte(e.DN)), put(sequence, attributes...))
}

// matches reports whether a filter finds an entry among all of them. It knows
// all that somebody could smuggle into one, because it has to find somebody
// when they do.
func (e Entry) matches(filter part, all []Entry) bool {
	matches := func(p part) bool { return e.matches(p, all) }
	switch filter.tag {
	case filterAnd:
		return !slices.ContainsFunc(filter.parts(), func(p part) bool { return !matches(p) })
	case filterOr:
		return slices.ContainsFunc(filter.parts(), matches)
	case filterNot:
		return !slices.ContainsFunc(filter.parts(), matches)
	case filterPresent:
		return len(e.values(string(filter.content))) > 0
	case filterEqual:
		sides := filter.parts()
		return slices.ContainsFunc(e.values(string(sides[0].content)), func(value string) bool {
			return strings.EqualFold(value, string(sides[1].content))
		})
	case filterSubstrings:
		sides := filter.parts()
		return slices.ContainsFunc(e.values(string(sides[0].content)), func(value string) bool {
			return hasAll(strings.ToLower(value), sides[1].parts())
		})
	case filterExtensible:
		var rule, name, value string
		for _, p := range filter.parts() {
			switch p.tag {
			case matchingRule:
				rule = string(p.content)
			case matchType:
				name = string(p.content)
			case matchValue:
				value = string(p.content)
			}
		}
		// Any other rule is one this directory does not know, and finds
		// nobody with, as OpenLDAP does.
		return rule == inChain && strings.EqualFold(name, "member") && e.hasInChain(value, all, map[string]bool{})
	}
	return false
}

// hasInChain reports whether dn is a member of e, or of a group that is,
// however far down, as Active Directory finds them with its rule. A group
// that is in itself through others is gone through once.
func (e Entry) hasInChain(dn string, all []Entry, seen map[string]bool) bool {
	seen[strings.ToLower(e.DN)] = true
	for _, member := range e.values("member") {
		if strings.EqualFold(member, dn) {
			return true
		}
		if seen[strings.ToLower(member)] {
			continue
		}
		for _, group := range all {
			if strings.EqualFold(group.DN, member) && group.hasInChain(dn, all, seen) {
				return true
			}
		}
	}
	return false
}

func hasAll(value string, pieces []part) bool {
	for _, piece := range pieces {
		wanted := strings.ToLower(string(piece.content))
		at := strings.Index(value, wanted)
		switch {
		case at < 0, piece.tag == substringFirst && at > 0, piece.tag == substringLast && !strings.HasSuffix(value, wanted):
			return false
		}
		value = value[at+len(wanted):]
	}
	return true
}

func (e Entry) values(name string) []string {
	for _, all := range []map[string][]string{e.Attributes, e.Hidden} {
		for known, values := range all {
			if strings.EqualFold(known, name) {
				return values
			}
		}
	}
	return nil
}
