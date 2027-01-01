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

// Package earlierpath reads the paths of earlier links, the links the
// system a business moved from emailed its customers to their invoices and
// quotes: how long one may be, the one way it is written to be compared
// (Reduce), the hash it is kept as (Hash), and whether BillCycle answers it
// itself (Answered). It is apart from the package that leads an earlier
// link on (services/earlier), which reads the database, so that what reads
// an import file can check its paths without one (services/imports/
// importfile).
//
// An earlier path opens a document without signing in, as a document's
// link does, so it is a credential: only its hash is kept, and it is never
// logged, nor said back in a problem or on Activity.
package earlierpath

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// MaxPath is the longest an earlier path may be, in bytes, its query
// included: as long as an address any browser takes is.
const MaxPath = 2000

// Reduce is target, a path with its query as an address carries them after
// its host, written the one way BillCycle compares them in, so that a path
// as an email wrote it and as a browser sends it come to the same text.
//
// A browser drops tabs and line breaks anywhere in an address, and spaces
// and control characters at either end of it; sends nothing after a "#";
// takes a backslash in a path for a slash; resolves "." and ".." among the
// path's segments; and escapes what an address may not hold as it is,
// writing the escapes' hexadecimal digits as it likes. So each escape of a
// letter, a digit or one of "-._~" is written as the character, every
// other escape with capitals, and every other character an address may not
// hold is escaped. What an address holds as it is, as "&" and "=" in a
// query, stays as it is, and its escape stays an escape: the two mean
// different things.
func Reduce(target string) string {
	target = strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, target)
	target = strings.TrimFunc(target, func(r rune) bool { return r <= ' ' })
	target, _, _ = strings.Cut(target, "#")
	p, q, asks := strings.Cut(target, "?")
	out := dots(written(strings.ReplaceAll(p, `\`, "/"), false))
	if asks {
		out += "?" + written(q, true)
	}
	return out
}

// Hash is the hash an earlier path is kept as: the SHA-256 of target as
// Reduce writes it, in hexadecimal.
func Hash(target string) string {
	sum := sha256.Sum256([]byte(Reduce(target)))
	return hex.EncodeToString(sum[:])
}

// IsHash reports whether s is a hash as Hash writes one: 64 hexadecimal
// digits, in lowercase.
func IsHash(s string) bool {
	if len(s) != sha256.Size*2 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// Escaped reports whether every "%" in target starts an escape, two
// hexadecimal digits following it, as every one in an address a browser
// sends does: a server refuses one that does not before anything reads it.
func Escaped(target string) bool {
	for i := 0; i < len(target); i++ {
		if target[i] == '%' && (i+2 >= len(target) || !isHex(target[i+1]) || !isHex(target[i+2])) {
			return false
		}
	}
	return true
}

// written is s, a path or, when query is set, a query, with its escapes
// and its characters written as Reduce says.
func written(s string, query bool) string {
	const digits = "0123456789ABCDEF"
	var b strings.Builder
	escape := func(c byte) {
		b.WriteByte('%')
		b.WriteByte(digits[c>>4])
		b.WriteByte(digits[c&15])
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]):
			c = unhex(s[i+1])<<4 | unhex(s[i+2])
			i += 2
			if unreserved(c) {
				b.WriteByte(c)
			} else {
				escape(c)
			}
		case unreserved(c) || strings.IndexByte("!$&'()*+,;=:@/", c) >= 0 || query && c == '?':
			b.WriteByte(c)
		default:
			escape(c)
		}
	}
	return b.String()
}

// dots is p, a path, with its "." and ".." segments resolved, as a browser
// resolves them before it asks for the path: one at the end leaves the
// path ending in a slash, and ".." at the root stays there.
func dots(p string) string {
	if !strings.Contains(p, ".") || !strings.HasPrefix(p, "/") {
		return p
	}
	segments := strings.Split(p[1:], "/")
	out := make([]string, 0, len(segments))
	for i, s := range segments {
		last := i == len(segments)-1
		switch s {
		case ".":
		case "..":
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
		default:
			out = append(out, s)
			continue
		}
		if last {
			out = append(out, "")
		}
	}
	return "/" + strings.Join(out, "/")
}

// unreserved reports whether c is a letter, a digit or one of "-._~",
// which mean the same escaped or not.
func unreserved(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("-._~", c) >= 0
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

func unhex(c byte) byte {
	switch {
	case c <= '9':
		return c - '0'
	case c <= 'F':
		return c - 'A' + 10
	}
	return c - 'a' + 10
}
