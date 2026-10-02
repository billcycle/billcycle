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

package twostep

import (
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestLink(t *testing.T) {
	const tail = "?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ&issuer="
	const rest = "&algorithm=SHA1&digits=6&period=30"
	tests := []struct {
		name, issuer, account string
		label, param          string
	}{
		{"a plain name", "BillCycle", "alex", "BillCycle:alex", "BillCycle"},
		{"a space is %20, never +", "Fjord Works", "alex", "Fjord%20Works:alex", "Fjord%20Works"},
		{"unreserved characters stay", "a-b.c_d~e", "first.last_2-x", "a-b.c_d~e:first.last_2-x", "a-b.c_d~e"},
		{"reserved characters are encoded", "A&B=C?D#E/F+G%H", "a@b", "A%26B%3DC%3FD%23E%2FF%2BG%25H:a%40b",
			"A%26B%3DC%3FD%23E%2FF%2BG%25H"},
		{"other letters as UTF-8, in capitals", "Café Žena", "jöe", "Caf%C3%A9%20%C5%BDena:j%C3%B6e",
			"Caf%C3%A9%20%C5%BDena"},
		{"a colon in the issuer is a space", "Acme: Billing", "alex", "Acme%20Billing:alex", "Acme%20Billing"},
		{"a colon with no space beside it", "Fjord:Works", "alex", "Fjord%20Works:alex", "Fjord%20Works"},
		{"a colon in the account is a space", "BillCycle", "corp:alex", "BillCycle:corp%20alex", "BillCycle"},
		{"colons at the ends are dropped", ":Acme:", ":alex:", "Acme:alex", "Acme"},
		{"runs of space fold into one", "  Fjord \t Works  ", "alex", "Fjord%20Works:alex", "Fjord%20Works"},
		{"no business name is BillCycle", "", "alex", "BillCycle:alex", "BillCycle"},
		{"a name of colons and spaces is BillCycle", " : :: ", "alex", "BillCycle:alex", "BillCycle"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := "otpauth://totp/" + tt.label + tail + tt.param + rest
			if got := Link(tt.issuer, tt.account, rfcSecret); got != want {
				t.Fatalf("Link(%q, %q) =\n%s\nwant\n%s", tt.issuer, tt.account, got, want)
			}
		})
	}
}

// What a standard parser reads from a link is what was meant: the label
// splits at its one colon, and the parameters are the secret and the issuer
// as typed, less their colons.
func TestLinkReadsBack(t *testing.T) {
	secret := NewSecret()
	link := Link("Fjord & Sons: Plumbing + Heating, 100% Ltd.", "o'brien", secret)
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "otpauth" || u.Host != "totp" {
		t.Fatalf("scheme %q and host %q", u.Scheme, u.Host)
	}
	issuer, account, found := strings.Cut(strings.TrimPrefix(u.Path, "/"), ":")
	if !found || strings.Contains(account, ":") {
		t.Fatalf("the label %q does not split at one colon", u.Path)
	}
	const name = "Fjord & Sons Plumbing + Heating, 100% Ltd."
	if issuer != name || account != "o'brien" {
		t.Fatalf("label = %q and %q", issuer, account)
	}
	q := u.Query()
	if q.Get("secret") != base32Key.EncodeToString(secret) || q.Get("issuer") != name || q.Get("algorithm") != "SHA1" ||
		q.Get("digits") != "6" || q.Get("period") != "30" || len(q) != 5 {
		t.Fatalf("parameters = %v", q)
	}
	if strings.Contains(link, "+") || strings.Contains(link, " ") {
		t.Fatalf("the link has a plus or a space: %s", link)
	}
}

// Either half of the label keeps its first 64 characters, so that the
// longest name a business may have, in the widest characters there are,
// still makes a link a QR code holds: at most 2,331 bytes, at the error
// correction the QR code is drawn with.
func TestLinkCutsLongNames(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"64 characters stay", strings.Repeat("a", 64), strings.Repeat("a", 64)},
		{"65 are cut to 64", strings.Repeat("a", 65), strings.Repeat("a", 64)},
		{"characters, not bytes", strings.Repeat("é", 70), strings.Repeat("é", 64)},
		{"a space left at the cut goes", strings.Repeat("a", 63) + " bcd", strings.Repeat("a", 63)},
		{"space folded first", "a  " + strings.Repeat("b", 62) + "c", "a " + strings.Repeat("b", 62)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := labelPart(tt.in); got != tt.want {
				t.Fatalf("labelPart = %q (%d characters), want %q", got, utf8.RuneCountInString(got), tt.want)
			}
		})
	}

	// The widest: 200 characters of four bytes each, encoded twice, and the
	// longest username, 64 bytes, each encoded.
	link := Link(strings.Repeat("😀", 200), strings.Repeat("ü", 32), NewSecret())
	if len(link) > 2331 {
		t.Fatalf("the longest link is %d bytes, more than a QR code holds", len(link))
	}
}
