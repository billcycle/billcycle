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
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/maildomain"
)

func TestDKIM(t *testing.T) {
	const (
		name = "s1._domainkey.example.com"
		// key is a key as DNS holds one: base64, the length of no matter.
		key = "MCowBQYDK2VwAyEAGb9ECWmEzf6FQbrBZ9w7lshQhqowtrbLDFw4rXAxZuE="
	)
	found := func(result string) maildomain.DKIM {
		return maildomain.DKIM{Result: result, Selector: "s1", Name: name}
	}
	tests := []struct {
		name    string
		records []string
		down    bool
		want    maildomain.DKIM
	}{
		{name: "a key", records: []string{"v=DKIM1; k=ed25519; p=" + key}, want: found(maildomain.DKIMKey)},
		{name: "a key with no version", records: []string{"k=rsa; p=" + key}, want: found(maildomain.DKIMKey)},
		{name: "a key alone", records: []string{"p=" + key}, want: found(maildomain.DKIMKey)},
		{name: "a key folded with spaces", records: []string{"v=DKIM1; p=MCowBQYDK2Vw AyEAGb9ECWmEzf6FQbrBZ9w7lshQ hqowtrbLDFw4rXAxZuE= "},
			want: found(maildomain.DKIMKey)},
		{name: "tags spaced out", records: []string{" v = DKIM1 ;\tp = " + key + " ; "}, want: found(maildomain.DKIMKey)},
		{name: "a key revoked", records: []string{"v=DKIM1; k=rsa; p="}, want: found(maildomain.DKIMRevoked)},
		{name: "a key revoked, spaces left", records: []string{"v=DKIM1; p= ;"}, want: found(maildomain.DKIMRevoked)},
		{name: "a record with no key", records: []string{"v=DKIM1; k=rsa"}, want: found(maildomain.DKIMBroken)},
		{name: "a key that is not base64", records: []string{"v=DKIM1; p=not-a-key!"}, want: found(maildomain.DKIMBroken)},
		{name: "a key cut short", records: []string{"v=DKIM1; p=MCowBQYDK2V"}, want: found(maildomain.DKIMBroken)},
		{name: "tags in upper case, which DKIM's are not", records: []string{"V=DKIM1; P=" + key},
			want: found(maildomain.DKIMBroken)},
		{name: "another version", records: []string{"v=DKIM2; p=" + key}, want: found(maildomain.DKIMNoKey)},
		{name: "a version in lower case", records: []string{"v=dkim1; p=" + key}, want: found(maildomain.DKIMNoKey)},
		{name: "a version after another tag", records: []string{"k=rsa; v=DKIM1; p=" + key},
			want: found(maildomain.DKIMNoKey)},
		{name: "a record of another kind", records: []string{"v=spf1 -all"}, want: found(maildomain.DKIMNoKey)},
		{name: "no record", want: found(maildomain.DKIMNoKey)},
		{name: "a key beside a broken record", records: []string{"v=DKIM1; k=rsa", "v=DKIM1; p=" + key},
			want: found(maildomain.DKIMKey)},
		{name: "a revoked key after a broken record", records: []string{"v=DKIM1; k=rsa", "v=DKIM1; p="},
			want: found(maildomain.DKIMRevoked)},
		{name: "a broken record after a revoked key", records: []string{"v=DKIM1; p=", "v=DKIM1; k=rsa"},
			want: found(maildomain.DKIMRevoked)},
		{name: "a broken record after another kind", records: []string{"v=spf1 -all", "v=DKIM1; p=%"},
			want: found(maildomain.DKIMBroken)},
		{name: "DNS not answering", down: true, want: maildomain.DKIM{Result: maildomain.DKIMUnanswered,
			Selector: "s1", Name: name, Problem: "lookup " + name + " on 192.0.2.53:53: i/o timeout"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			txt := records{}
			if tt.records != nil {
				txt[name] = tt.records
			}
			var down []string
			if tt.down {
				down = []string{name}
			}
			s := subject
			s.Selector = "s1"
			if got := maildomain.Look(t.Context(), newZone(txt, nil, nil, down...), s).DKIM; got != tt.want {
				t.Fatalf("DKIM = %+v,\nwant %+v", got, tt.want)
			}
		})
	}
}

// With no selector, nothing is looked up for DKIM: there is nowhere to look.
func TestDKIMWithNoSelector(t *testing.T) {
	z := newZone(nil, nil, nil)
	got := maildomain.Look(t.Context(), z, subject).DKIM
	if got != (maildomain.DKIM{Result: maildomain.DKIMNoSelector}) {
		t.Fatalf("DKIM = %+v, want no selector", got)
	}
	for _, asked := range z.asked {
		if strings.Contains(asked, "_domainkey") {
			t.Fatalf("looked up %q", asked)
		}
	}
}

func TestDKIMStates(t *testing.T) {
	for result, want := range map[string]string{
		maildomain.DKIMKey: maildomain.OK, maildomain.DKIMNoKey: maildomain.Danger,
		maildomain.DKIMRevoked: maildomain.Danger, maildomain.DKIMBroken: maildomain.Danger,
		maildomain.DKIMNoSelector: "", maildomain.DKIMUnanswered: "",
	} {
		t.Run(result, func(t *testing.T) {
			if got := (maildomain.DKIM{Result: result}).State(); got != want {
				t.Fatalf("State() = %q, want %q", got, want)
			}
		})
	}
}
