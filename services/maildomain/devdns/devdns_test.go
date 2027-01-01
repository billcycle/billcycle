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

package devdns_test

import (
	"fmt"
	"testing"

	"github.com/billcycle/billcycle/services/maildomain"
	"github.com/billcycle/billcycle/services/maildomain/devdns"
)

// The stand-in answers as the drawing shows the row: SPF allows the server,
// DKIM's key is in DNS, and DMARC is p=none, for any domain, server and
// selector.
func TestTheStandInAnswersAsDrawn(t *testing.T) {
	for _, s := range []maildomain.Subject{
		{From: "billing@example.com", Server: "smtp.example.net", Selector: "s1"},
		{From: "billing@mail.example.org", Server: "smtp.example.org.", Selector: "default"},
		{From: "billing@example.com", Server: "2001:db8::587", Selector: "s1"},
	} {
		t.Run(s.From+" through "+s.Server, func(t *testing.T) {
			a := maildomain.Look(t.Context(), devdns.New(), s)
			if a.SPF.Result != maildomain.SPFPass || a.DKIM.Result != maildomain.DKIMKey ||
				a.DMARC.Result != maildomain.DMARCNone {
				t.Fatalf("SPF %+v, DKIM %+v, DMARC %+v: want pass, a key and p=none", a.SPF, a.DKIM, a.DMARC)
			}
			if a.SPF.Address != "" || a.Trouble() != nil || a.NeedLook() != 1 {
				t.Fatalf("answer %+v: want both addresses passing, nothing unanswered and DMARC alone worth a look", a)
			}
		})
	}
}

// No name has a mail server, so an mx in a record finds nothing.
func TestTheStandInHasNoMailServers(t *testing.T) {
	mx, err := devdns.New().LookupMX(t.Context(), "example.com")
	if len(mx) != 0 || err == nil {
		t.Fatalf("LookupMX = %v, %v: want no such host", mx, err)
	}
}

func TestTheStandInsAddresses(t *testing.T) {
	for network, want := range map[string]string{
		"ip": "[192.0.2.25 2001:db8::25]", "ip4": "[192.0.2.25]", "ip6": "[2001:db8::25]",
	} {
		t.Run(network, func(t *testing.T) {
			got, err := devdns.New().LookupNetIP(t.Context(), network, "smtp.example.net")
			if err != nil {
				t.Fatal(err)
			}
			if s := fmt.Sprint(got); s != want {
				t.Fatalf("LookupNetIP(%s) = %s, want %s", network, s, want)
			}
		})
	}
}
