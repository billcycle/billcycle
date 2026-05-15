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
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// devMorning makes the reminders worker's morning pass now, the day's late
// fees and the reminders after them, on the development server.
const devMorning = "/api/v1/admin/dev/reminders"

// lateFeeBody is a late fee standing on an invoice, as its page and its
// sheet list it.
type lateFeeBody struct {
	FeeNo   int    `json:"fee_no"`
	AddedOn string `json:"added_on"`
	Amount  int64  `json:"amount"`
	Tax     int64  `json:"tax"`
	Total   int64  `json:"total"`
}

// feesBody is what an invoice's page and its sheet say of its late fees.
type feesBody struct {
	Number    string        `json:"number"`
	Status    string        `json:"status"`
	Total     int64         `json:"total"`
	Balance   int64         `json:"balance"`
	TermsText string        `json:"terms_text"`
	LateFees  []lateFeeBody `json:"late_fees"`
	// NextFee is the portal's: the late fee to come if it stays unpaid.
	NextFee *struct {
		On     string `json:"on"`
		Amount int64  `json:"amount"`
	} `json:"next_fee"`
	History []struct {
		ActorName string         `json:"actor_name"`
		Action    string         `json:"action"`
		Details   map[string]any `json:"details"`
	} `json:"history"`
}

// ruleBody is the late fee's rule, as the forms are sent it.
type ruleBody struct {
	Percent  float64 `json:"percent"`
	Smallest int64   `json:"smallest"`
	After    int     `json:"after"`
	Every    int     `json:"every"`
	Most     int     `json:"most"`
}

// drawnRule is the drawing's rule, as the forms are sent it.
var drawnRule = ruleBody{Percent: 1.5, Smallest: 2500, After: 14, Every: 30, Most: 3}

// figuresBody is what Settings › Late fees says of the fees added.
type figuresBody struct {
	LateFeeFigures *struct {
		Count  int64 `json:"count"`
		Totals []struct {
			Currency string `json:"currency"`
			Total    int64  `json:"total"`
		} `json:"totals"`
		Example *struct {
			Number   string    `json:"number"`
			Customer namedBody `json:"customer"`
			Currency string    `json:"currency"`
			DueOn    string    `json:"due_on"`
			Base     int64     `json:"base"`
			Fee      *struct {
				AddedOn  string  `json:"added_on"`
				Percent  float64 `json:"percent"`
				Smallest int64   `json:"smallest"`
			} `json:"fee"`
		} `json:"example"`
	} `json:"late_fee_figures"`
}

// feesOn turns late fees on as the drawing has them, as Sam.
func (a *api) feesOn(sam *http.Cookie) {
	a.t.Helper()
	expect(a.t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/late-fees", cookie: sam,
		body: map[string]any{"add_fees": true}}), http.StatusOK, "")
}

// dueBack moves the due date of the invoice with id back days, and when it
// was sent back by its terms too, as though it had been sent that long
// before; and returns the day it was due.
func (a *api) dueBack(id uint64, days int) string {
	a.t.Helper()
	now := time.Now().UTC()
	day := now.AddDate(0, 0, -days).Format(time.DateOnly)
	if err := a.db.Model(&models.Invoice{}).Where("id = ?", id).
		Updates(map[string]any{"due_on": day, "sent_at": now.AddDate(0, 0, -days-15)}).Error; err != nil {
		a.t.Fatal(err)
	}
	return day
}

// figures are Settings › Late fees' figures, as whoever holds cookie reads
// them.
func (a *api) figures(cookie *http.Cookie) figuresBody {
	a.t.Helper()
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings", cookie: cookie})
	expect(a.t, rec, http.StatusOK, "")
	return decode[figuresBody](a.t, rec)
}

// With late fees on, Kestrel Law's redesign is sent under the rule, its terms
// saying so. Fourteen days overdue, the morning's pass, asked for on the
// development server, adds it a fee of 1.5% of what it owes, which is more
// than the smallest, and emails the firm, then sends the day's reminder;
// asked for again, it adds none, and the reminder stays sent. The invoice's
// page, the portal's, which says when the next comes, and Settings › Late
// fees say so.
//
// Billing removes the fee, which nobody is emailed of. Removing it again is
// refused, and so are a fee the invoice never had and a number that is not
// one; a Viewer may not remove one. With none standing, Settings works the
// rule out on the open invoice due longest.
func TestLateFeesThroughTheAPI(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	a.feesOn(sam)
	sent := sentDraft(t, a, sam)
	page := "/api/v1/admin/invoices/" + sent.Number
	today := time.Now().UTC().Format(time.DateOnly)
	read := func(path string, cookie *http.Cookie) feesBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: path, cookie: cookie})
		expect(t, rec, http.StatusOK, "")
		return decode[feesBody](t, rec)
	}
	if got := read(page, sam); got.TermsText != "Payment is due within 15 days. A late fee of 1.5% a month, at least "+
		"$25.00, is added from 14 days after the due date." || got.LateFees == nil || len(got.LateFees) != 0 {
		t.Fatalf("sent: %q, fees %v", got.TermsText, got.LateFees)
	}
	due := a.dueBack(sent.ID, 14)

	morning := func(fees int) {
		t.Helper()
		rec := a.do(request{method: http.MethodPost, path: devMorning, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		if got := decode[struct {
			Fees     int `json:"fees"`
			Reminded int `json:"reminded"`
		}](t, rec); got.Fees != fees || got.Reminded != 1 {
			t.Fatalf("the morning: %s, want %d fees", rec.Body, fees)
		}
	}
	morning(1)
	morning(0)

	// The Overdue tab's notice says when the first fee comes, as Settings
	// says it now.
	notice := a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/overdue", cookie: sam})
	expect(t, notice, http.StatusOK, "")
	if got := decode[struct {
		FeesAfter *int `json:"fees_after"`
	}](t, notice); got.FeesAfter == nil || *got.FeesAfter != 14 {
		t.Fatalf("overdue: %s", notice.Body)
	}

	// 1.5% of $2,274.12 is $34.11.
	fee := lateFeeBody{FeeNo: 1, AddedOn: today, Amount: 3411, Total: 3411}
	got := read(page, sam)
	if len(got.LateFees) != 1 || got.LateFees[0] != fee || got.Total != 230823 || got.Balance != 230823 {
		t.Fatalf("the invoice: %+v, total %d", got.LateFees, got.Total)
	}
	// The reminder came after the fee, and asked for it.
	if h := got.History[0]; h.Action != "invoices.reminded" || h.Details["total"] != float64(230823) {
		t.Errorf("its history: %+v", h)
	}
	if h := got.History[1]; h.Action != "invoices.late_fee_added" || h.ActorName != "BillCycle" ||
		h.Details["amount"] != float64(3411) || h.Details["rate"] != float64(1500) {
		t.Errorf("its history: %+v", h)
	}
	if templates, _ := a.emailsTo("billing@kestrel.example"); !slices.Contains(templates, "late_fee") {
		t.Errorf("emailed %q", templates)
	}
	// Record a payment says the fee beside the invoice, which it pays with it.
	toPay := a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/open/kestrel-law", cookie: sam})
	expect(t, toPay, http.StatusOK, "")
	if open := decode[openBody](t, toPay); len(open.Invoices) != 1 || open.Invoices[0].LateFees != 1 ||
		open.Invoices[0].FeesTotal != 3411 || open.Invoices[0].Balance != 230823 {
		t.Errorf("to pay: %s", toPay.Body)
	}
	kestrel := a.kestrelSignedIn()
	next := time.Now().UTC().AddDate(0, 0, 30).Format(time.DateOnly)
	if got := read("/api/v1/portal/invoices/"+sent.Number, kestrel); len(got.LateFees) != 1 || got.LateFees[0] != fee ||
		got.Total != 230823 || got.NextFee == nil || got.NextFee.On != next || got.NextFee.Amount != 3411 {
		t.Errorf("the portal's: %+v, total %d, next %+v", got.LateFees, got.Total, got.NextFee)
	}
	f := a.figures(kim).LateFeeFigures
	if f == nil || f.Count != 1 || len(f.Totals) != 1 || f.Totals[0].Currency != "USD" || f.Totals[0].Total != 3411 {
		t.Fatalf("this year: %+v", f)
	}
	if e := f.Example; e == nil || e.Number != sent.Number || e.Customer != (namedBody{"kestrel-law", "Kestrel Law"}) ||
		e.Currency != "USD" || e.DueOn != due || e.Base != 227412 || e.Fee == nil || e.Fee.AddedOn != today ||
		e.Fee.Percent != 1.5 || e.Fee.Smallest != 2500 {
		t.Fatalf("the example: %+v", e)
	}

	remove := page + "/late-fees/1"
	expect(t, a.do(request{method: http.MethodDelete, path: remove, cookie: kim}), http.StatusForbidden, "forbidden")
	mails := a.rows(&models.Email{})
	rec := a.do(request{method: http.MethodDelete, path: remove, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	got = decode[feesBody](t, rec)
	if len(got.LateFees) != 0 || got.Total != 227412 || got.Status != "overdue" ||
		got.History[0].Action != "invoices.late_fee_removed" || got.History[0].ActorName != "Sam Ortiz" {
		t.Fatalf("removed: %+v, total %d, %s", got.LateFees, got.Total, got.Status)
	}
	if n := a.rows(&models.Email{}); n != mails {
		t.Errorf("removing the fee emailed %d", n-mails)
	}
	for _, tt := range []struct {
		name, path string
		status     int
		code, says string
	}{
		{"again", remove, http.StatusConflict, "conflict", "That late fee was removed from " + sent.Number + " already."},
		{"never added", page + "/late-fees/2", http.StatusNotFound, "not_found", sent.Number + " has no late fee 2."},
		{"not a number", page + "/late-fees/last", http.StatusBadRequest, "bad_request",
			`fee must be a positive integer, got "last"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodDelete, path: tt.path, cookie: sam})
			expect(t, rec, tt.status, tt.code)
			if e := decode[errorBody](t, rec); e.Error != tt.says {
				t.Errorf("refused saying %q, want %q", e.Error, tt.says)
			}
		})
	}

	f = a.figures(sam).LateFeeFigures
	if f.Count != 0 || len(f.Totals) != 0 || f.Example == nil || f.Example.Number != sent.Number ||
		f.Example.Base != 227412 || f.Example.Fee != nil {
		t.Errorf("with none standing: %+v, %+v", f, f.Example)
	}
}

// The editor offers the rule a draft is sent under, null while late fees are
// off, and a draft left out of them stays out until it is put back, and is
// sent under none, its terms saying nothing of a fee. The customer form
// offers the rule too, and leaves a customer out of late fees.
func TestLeavingOutOfLateFeesThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	ruleOf := func(path string) *ruleBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: path, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[struct {
			LateFee *ruleBody `json:"late_fee"`
		}](t, rec).LateFee
	}
	// A customer's page says whether Settings adds fees, as it says
	// whether theirs take any only while it does.
	addsFees := func() *bool {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/kestrel-law", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[struct {
			AddsFees *bool `json:"adds_fees"`
		}](t, rec).AddsFees
	}
	for _, path := range []string{"/api/v1/admin/invoices/choices", "/api/v1/admin/customers/choices"} {
		if r := ruleOf(path); r != nil {
			t.Errorf("%s while fees are off: %+v", path, r)
		}
	}
	if adds := addsFees(); adds == nil || *adds {
		t.Errorf("the customer's page while fees are off: %v", adds)
	}
	a.feesOn(sam)
	for _, path := range []string{"/api/v1/admin/invoices/choices", "/api/v1/admin/customers/choices"} {
		if r := ruleOf(path); r == nil || *r != drawnRule {
			t.Errorf("%s: %+v", path, r)
		}
	}
	if adds := addsFees(); adds == nil || !*adds {
		t.Errorf("the customer's page while fees are on: %v", adds)
	}

	type draft struct {
		ID       uint64 `json:"id"`
		LateFees bool   `json:"late_fees"`
	}
	body := redesignBody("kestrel-law")
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam, body: body})
	expect(t, rec, http.StatusCreated, "")
	d := decode[draft](t, rec)
	if !d.LateFees {
		t.Fatalf("a new draft is left out: %s", rec.Body)
	}
	path := fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", d.ID)
	for _, tt := range []struct {
		name string
		set  any
		want bool
	}{
		{"left out", false, false},
		{"not said", nil, false},
		{"put back", true, true},
		{"left out again", false, false},
	} {
		if tt.set == nil {
			delete(body, "late_fees")
		} else {
			body["late_fees"] = tt.set
		}
		rec := a.do(request{method: http.MethodPut, path: path, cookie: sam, body: body})
		expect(t, rec, http.StatusOK, "")
		if got := decode[draft](t, rec); got.LateFees != tt.want {
			t.Errorf("%s: %s", tt.name, rec.Body)
		}
	}
	rec = a.do(request{method: http.MethodPost, path: path + "/send", cookie: sam, body: sendBody("billing@kestrel.example")})
	expect(t, rec, http.StatusOK, "")
	if got := decode[feesBody](t, rec); got.TermsText != "" {
		t.Errorf("sent left out, its terms say %q", got.TermsText)
	}
	var kept models.Invoice
	if err := a.db.Where("id = ?", d.ID).Take(&kept).Error; err != nil || kept.SentAs.LateFee != nil || !kept.LateFeesOff {
		t.Errorf("sent left out under %+v, left out %v (%v)", kept.SentAs.LateFee, kept.LateFeesOff, err)
	}

	customer := map[string]any{
		"name": "Kestrel Law", "contact": "Maya Brooks", "email": "billing@kestrel.example",
		"address_line1": "12 Church Street", "city": "Burlington", "region": "VT", "postcode": "05401", "country": "us",
		"late_fees": false,
	}
	for _, tt := range []struct {
		name string
		set  any
		want bool
	}{
		{"left out", false, false},
		{"not said", nil, false},
		{"put back", true, true},
	} {
		if tt.set == nil {
			delete(customer, "late_fees")
		} else {
			customer["late_fees"] = tt.set
		}
		rec := a.do(request{method: http.MethodPut, path: "/api/v1/admin/customers/kestrel-law", cookie: sam, body: customer})
		expect(t, rec, http.StatusOK, "")
		if got := decode[struct {
			LateFees bool `json:"late_fees"`
		}](t, rec); got.LateFees != tt.want {
			t.Errorf("%s: %s", tt.name, rec.Body)
		}
	}
}

// A database that fails while the figures are read fails the settings, as
// any figure of theirs does; after a save, which stands, they are null.
func TestLateFeeFiguresWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "late_fees"})
	failed(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings", cookie: sam}))
	rec := a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/late-fees", cookie: sam,
		body: map[string]any{"add_fees": true}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Settings figuresBody `json:"settings"`
	}](t, rec); got.Settings.LateFeeFigures != nil {
		t.Errorf("after the save: %+v", got.Settings.LateFeeFigures)
	}
	if !a.settings.Current().LateFees.AddFees {
		t.Error("the save did not stand")
	}
}

// A database that fails during the morning's pass, asked for on the
// development server, is a 500 that says nothing of why.
func TestTheMorningWhenTheDatabaseFails(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "invoices"})
	failed(t, a.do(request{method: http.MethodPost, path: devMorning, cookie: sam}))
}
