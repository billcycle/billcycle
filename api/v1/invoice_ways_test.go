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

package v1_test

import (
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"testing"

	"github.com/billcycle/billcycle/models"
)

// waysBody is what a draft and a sent invoice say of the ways to pay turned
// off for them, and a sent one of how it said it is paid.
type waysBody struct {
	ID      uint64   `json:"id"`
	Number  string   `json:"number"`
	Balance int64    `json:"balance"`
	WaysOff []string `json:"ways_off"`
	Parts   *bool    `json:"parts"`
	SentAs  struct {
		Paying *struct {
			Methods    []string `json:"methods"`
			OnlineOnly bool     `json:"online_only"`
		} `json:"paying"`
	} `json:"sent_as"`
}

// waysOwedBody is what the Pay page is told each invoice takes.
type waysOwedBody struct {
	Owed     int64    `json:"owed"`
	Methods  []string `json:"methods"`
	Least    int64    `json:"least"`
	Invoices []struct {
		Number  string   `json:"number"`
		Methods []string `json:"methods"`
		Parts   bool     `json:"parts"`
	} `json:"invoices"`
	NotOnline []string `json:"not_online"`
}

// Staff turn ways to pay, and part payments, off for an invoice on its
// draft; sent, it says the rest alone, its link and the portal offer only
// those, and paying it some other way, or in part, is refused. Another sent
// with nothing turned off takes every way, and one paid by check alone is
// named apart from what is paid online.
func TestTheWaysAnInvoiceIsPaidByHTTP(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{"part_payments": true, "part_payment_least": 5000}}), http.StatusOK, "")

	// draft makes a draft with ways turned off, and send sends it.
	draft := func(body map[string]any) waysBody {
		t.Helper()
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam, body: body})
		expect(t, rec, http.StatusCreated, "")
		return decode[waysBody](t, rec)
	}
	send := func(d waysBody) waysBody {
		t.Helper()
		rec := a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d/send", d.ID),
			cookie: sam, body: sendBody("billing@kestrel.example")})
		expect(t, rec, http.StatusOK, "")
		return decode[waysBody](t, rec)
	}
	with := func(parts bool, off ...string) map[string]any {
		body := redesignBody("kestrel-law")
		body["ways_off"], body["parts"] = off, parts
		return body
	}

	// The editor offers to turn part payments off, and says the least of one.
	choices := a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/choices", cookie: sam})
	expect(t, choices, http.StatusOK, "")
	if got := decode[struct {
		Least int64 `json:"least"`
	}](t, choices); got.Least != 5000 {
		t.Errorf("the editor's least part = %d", got.Least)
	}

	all := send(draft(redesignBody("kestrel-law")))
	if len(all.WaysOff) != 0 || all.WaysOff == nil || all.SentAs.Paying == nil || all.SentAs.Paying.OnlineOnly {
		t.Fatalf("sent with nothing turned off: %+v", all)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: with(true, models.InvoiceWays...)}), http.StatusUnprocessableEntity, "validation_failed")
	d := draft(with(false, models.WayByHand, models.MethodCard))
	if !slices.Equal(d.WaysOff, []string{models.MethodCard, models.WayByHand}) || d.Parts == nil || *d.Parts {
		t.Fatalf("the draft keeps %+v", d)
	}
	bank := send(d)
	left := []string{models.MethodPayPal, models.MethodBankAccount}
	if !slices.Equal(bank.WaysOff, d.WaysOff) || bank.SentAs.Paying == nil || !bank.SentAs.Paying.OnlineOnly ||
		!slices.Equal(bank.SentAs.Paying.Methods, left) {
		t.Errorf("sent, it says %+v, paid by %+v", bank, bank.SentAs.Paying)
	}
	check := send(draft(with(true, models.MethodCard, models.MethodPayPal, models.MethodBankAccount)))
	if check.SentAs.Paying != nil {
		t.Errorf("paid by check alone, it says %+v", check.SentAs.Paying)
	}

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/pay", cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	got := decode[waysOwedBody](t, rec)
	ways := []string{models.MethodCard, models.MethodPayPal, models.MethodBankAccount}
	if !slices.Equal(got.Methods, ways) || got.Least != 5000 || !slices.Equal(got.NotOnline, []string{check.Number}) ||
		got.Owed != all.Balance+bank.Balance || len(got.Invoices) != 2 {
		t.Fatalf("the Pay page is told %s", rec.Body)
	}
	for i, want := range []struct {
		number string
		ways   []string
		parts  bool
	}{{all.Number, ways, true}, {bank.Number, left, false}} {
		if inv := got.Invoices[i]; inv.Number != want.number || !slices.Equal(inv.Methods, want.ways) || inv.Parts != want.parts {
			t.Errorf("of %s it is told %+v, want %+v", want.number, inv, want)
		}
	}
	card := paying(bank.Number, cardPays)
	card["invoices"] = []string{all.Number, bank.Number}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel, body: card}),
		http.StatusUnprocessableEntity, "validation_failed")

	// The three emails, the latest last, each open their own invoice.
	links := a.emailed()
	for i, want := range []*[]string{&ways, &left, nil} {
		offered := a.opened(tokenOf(t, links[i])).Pay
		switch {
		case want == nil && offered != nil:
			t.Errorf("the link of one paid by check offers %+v", offered)
		case want != nil && (offered == nil || !reflect.DeepEqual(offered.Methods, *want) || (offered.Least > 0) != (i == 0)):
			t.Errorf("link %d offers %+v, want %v", i, offered, *want)
		}
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/links/" + tokenOf(t, links[1]) + "/payments",
		body: payingByLink(bank.Balance, cardPays)}), http.StatusUnprocessableEntity, "validation_failed")
}
