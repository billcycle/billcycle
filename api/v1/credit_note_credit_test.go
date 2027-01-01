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
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
)

// keptNote keeps a credit note of total to Kestrel Law, issued on November
// 20 and holding all it credits, as one is issued and kept as account
// credit.
func (a *api) keptNote(number string, total int64) {
	a.t.Helper()
	var c models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").Take(&c).Error; err != nil {
		a.t.Fatal(err)
	}
	at := time.Now()
	n := models.CreditNote{
		CustomerID: c.ID, Number: number, Status: models.CreditNoteOpen, Reason: "Website down Nov 12–14",
		IssuedOn: "2026-11-20", Currency: c.Currency, Amount: total, Total: total, Unused: total, IssuedBy: "Sam Ortiz",
		IssuedAt: at, UpdatedAt: at,
	}
	if err := a.db.Create(&n).Error; err != nil {
		a.t.Fatal(err)
	}
}

// creditFromBody is where staff are told a customer's account credit came
// from.
type creditFromBody struct {
	Number     string `json:"number"`
	ReceivedOn string `json:"received_on"`
	CreditNote bool   `json:"credit_note"`
	IssuedOn   string `json:"issued_on"`
	Reason     string `json:"reason"`
	Amount     int64  `json:"amount"`
}

// portalCreditFromBody is where the portal tells a customer their account
// credit came from.
type portalCreditFromBody struct {
	Receipt    string `json:"receipt"`
	ReceivedOn string `json:"received_on"`
	CreditNote string `json:"credit_note"`
	IssuedOn   string `json:"issued_on"`
	Reason     string `json:"reason"`
}

// paidByNoteBody is a share of an invoice as its page lists it, staff's,
// the portal's or its link's, with what tells a credit note's credit apart.
type paidByNoteBody struct {
	Payments []struct {
		Number     string `json:"number"`
		CreditNote bool   `json:"credit_note"`
		Receipt    string `json:"receipt"`
		FromCredit bool   `json:"from_credit"`
		Credit     bool   `json:"credit"`
		AppliedBy  string `json:"applied_by"`
		Amount     int64  `json:"amount"`
	} `json:"payments"`
}

// A credit note's credit is account credit wherever it is shown: staff and
// the customer are told it came from the credit note, by its number, with
// the day it was issued and why, the oldest credit first; and the invoice it
// is applied to lists its share by the credit note's number, as credit, with
// no receipt, on its page, in the portal and by its link.
func TestCreditNotesAsAccountCreditThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	sent := sentDraft(t, a, sam)
	token := tokenOf(t, a.emailed()[0])
	kept := checkBody(5000)
	kept["left_over"] = "credit"
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam, body: kept})
	expect(t, rec, http.StatusCreated, "")
	made := decode[paymentBody](t, rec)
	a.keptNote("CN-2026-0001", 3000)
	today := time.Now().UTC().Format(time.DateOnly)

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/credit/kestrel-law", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	staff := decode[struct {
		Amount int64            `json:"amount"`
		From   []creditFromBody `json:"from"`
	}](t, rec)
	want := []creditFromBody{
		{Number: "CN-2026-0001", CreditNote: true, IssuedOn: "2026-11-20", Reason: "Website down Nov 12–14", Amount: 3000},
		{Number: made.Number, ReceivedOn: made.ReceivedOn, Amount: 5000},
	}
	if staff.Amount != 8000 || !reflect.DeepEqual(staff.From, want) {
		t.Errorf("staff's credit: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/payments", cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	portal := decode[struct {
		Credit *struct {
			Amount int64                  `json:"amount"`
			From   []portalCreditFromBody `json:"from"`
		} `json:"credit"`
	}](t, rec)
	wantPortal := []portalCreditFromBody{
		{CreditNote: "CN-2026-0001", IssuedOn: "2026-11-20", Reason: "Website down Nov 12–14"},
		{Receipt: "RCT-" + today[:4] + "-0001", ReceivedOn: today},
	}
	if portal.Credit == nil || portal.Credit.Amount != 8000 || !reflect.DeepEqual(portal.Credit.From, wantPortal) {
		t.Errorf("the portal's credit: %s", rec.Body)
	}

	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments/credit", cookie: sam,
		body: map[string]any{"invoice": sent.Number, "amount": 4000}}), http.StatusOK, "")
	note := func(body paidByNoteBody) int {
		for i, p := range body.Payments {
			if p.Number == "CN-2026-0001" {
				return i
			}
		}
		return -1
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/" + sent.Number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	page := decode[paidByNoteBody](t, rec)
	if i := note(page); len(page.Payments) != 2 || i < 0 || !page.Payments[i].CreditNote || !page.Payments[i].FromCredit ||
		page.Payments[i].Amount != 3000 || page.Payments[i].AppliedBy != "Sam Ortiz" || page.Payments[1-i].CreditNote {
		t.Errorf("the invoice's page: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/invoices/" + sent.Number, cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	page = decode[paidByNoteBody](t, rec)
	if i := note(page); len(page.Payments) != 2 || i < 0 || !page.Payments[i].Credit || page.Payments[i].Receipt != "" ||
		page.Payments[1-i].Receipt == "" {
		t.Errorf("the portal's invoice: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/links/" + token})
	expect(t, rec, http.StatusOK, "")
	page = decode[paidByNoteBody](t, rec)
	if i := note(page); len(page.Payments) != 2 || i < 0 || page.Payments[i].Receipt != "" ||
		page.Payments[i].Amount != 3000 || page.Payments[1-i].Receipt == "" {
		t.Errorf("the invoice by its link: %s", rec.Body)
	}
}
