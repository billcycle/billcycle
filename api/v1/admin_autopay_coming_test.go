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
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// comingAutopayBody is a row of Coming up with what autopay's rows carry,
// and how many of a day's runs autopay pays.
type comingAutopayBody struct {
	Kind     string     `json:"kind"`
	Local    string     `json:"local"`
	Emails   int        `json:"emails"`
	Customer *namedBody `json:"customer"`
	Runs     int        `json:"runs"`
	Autopay  int        `json:"autopay"`
	Try      *struct {
		Number       string `json:"number"`
		Subscription *struct {
			ID uint64 `json:"id"`
		} `json:"subscription"`
		RunOn   string `json:"run_on"`
		Bank    bool   `json:"bank"`
		Receipt bool   `json:"receipt"`
		Notice  bool   `json:"notice"`
	} `json:"try"`
	Before *struct {
		On        string   `json:"on"`
		Customers []string `json:"customers"`
	} `json:"before"`
}

// Coming up lists autopay's try at an invoice it waits to charge, at 7:00 on
// its day where the business is, with the receipt it sends when it goes
// through and the notice when it is declined; a run whose invoice autopay
// charges that day says so on its own row, rather than as a try; and the
// emails before the charges go each at 7:00 three days before, a row for
// each day, naming the customer. A run's invoice charged on another day is a
// try of its own.
func TestAutopayComingThroughTheAPI(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/autopay", cookie: sam,
		body: map[string]any{"email_before": true}}), http.StatusOK, "")
	sent := sentDraft(t, a, sam)
	a.kestrelAutopaysWith(t, cardShort)
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/choices", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	today, err := time.Parse(time.DateOnly, decode[struct {
		Today string `json:"today"`
	}](t, rec).Today)
	if err != nil {
		t.Fatal(err)
	}
	day := func(n int) string { return today.AddDate(0, 0, n).Format(time.DateOnly) }
	monthly := careBody("kestrel-law", day(4))
	monthly["on_day"], monthly["charge_itself"] = today.AddDate(0, 0, 4).Day(), true
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam, body: monthly}),
		http.StatusCreated, "")
	if err := a.db.Model(&models.Invoice{}).Where("number = ?", sent.Number).Updates(map[string]any{
		"autopay_state": models.AutopayWaiting, "autopay_on": day(5),
	}).Error; err != nil {
		t.Fatal(err)
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails/coming-up", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	var runs, tries, befores []comingAutopayBody
	for _, row := range decode[struct {
		Items []comingAutopayBody `json:"items"`
	}](t, rec).Items {
		switch row.Kind {
		case "runs":
			runs = append(runs, row)
		case "autopay_try":
			tries = append(tries, row)
		case "autopay_before":
			befores = append(befores, row)
		}
	}
	if len(runs) != 1 || runs[0].Local != day(4)+"T06:00" || runs[0].Runs != 1 || runs[0].Autopay != 1 {
		t.Errorf("the run: %+v", runs)
	}
	if len(tries) != 1 {
		t.Fatalf("autopay's tries: %+v", tries)
	}
	if try := tries[0]; try.Local != day(5)+"T07:00" || try.Emails != 1 || try.Customer == nil ||
		try.Customer.Name != "Kestrel Law" || try.Try == nil || try.Try.Number != sent.Number ||
		try.Try.Subscription != nil || try.Try.RunOn != "" || try.Try.Bank || !try.Try.Receipt || !try.Try.Notice {
		t.Errorf("the try: %+v, %+v", try, try.Try)
	}
	if len(befores) != 2 {
		t.Fatalf("the emails before the charges: %+v", befores)
	}
	for i, want := range []struct{ local, on string }{{day(1) + "T07:00", day(4)}, {day(2) + "T07:00", day(5)}} {
		b := befores[i]
		if b.Local != want.local || b.Emails != 1 || b.Customer == nil || b.Customer.Name != "Kestrel Law" ||
			b.Before == nil || b.Before.On != want.on || len(b.Before.Customers) != 1 ||
			b.Before.Customers[0] != "Kestrel Law" {
			t.Errorf("the emails before the charge on %s: %+v, %+v", want.on, b, b.Before)
		}
	}

	// Charged on its due date, a day after the run, the run's invoice is a
	// try of its own, named by its subscription and the day of the run, as it
	// has no number yet; and its email before the charge goes with the
	// invoice's.
	if err := a.db.Model(&models.Customer{}).Where("slug = ?", "kestrel-law").
		Update("autopay_charge_on", models.ChargeOnDue).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.db.Model(&models.Subscription{}).Where("charge_itself = ?", true).
		Update("terms_days", 1).Error; err != nil {
		t.Fatal(err)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails/coming-up", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	runs, tries, befores = nil, nil, nil
	for _, row := range decode[struct {
		Items []comingAutopayBody `json:"items"`
	}](t, rec).Items {
		switch row.Kind {
		case "runs":
			runs = append(runs, row)
		case "autopay_try":
			tries = append(tries, row)
		case "autopay_before":
			befores = append(befores, row)
		}
	}
	if len(runs) != 1 || runs[0].Autopay != 0 || len(tries) != 2 || len(befores) != 1 {
		t.Fatalf("runs %+v, tries %+v, emails before %+v", runs, tries, befores)
	}
	if try := tries[1]; try.Local != day(5)+"T07:00" || try.Try == nil || try.Try.Number != "" ||
		try.Try.Subscription == nil || try.Try.RunOn != day(4) || !try.Try.Receipt {
		t.Errorf("the run's try: %+v, %+v", try, try.Try)
	}
	if b := befores[0]; b.Local != day(2)+"T07:00" || b.Emails != 2 || b.Before == nil ||
		len(b.Before.Customers) != 1 {
		t.Errorf("the emails before the charges: %+v, %+v", b, b.Before)
	}

	// A list that cannot be read whole is not given in part: the method of
	// the invoice's try, and then of its email before the charge, the two
	// reads before it being the tries'.
	for _, after := range []int{0, 2} {
		t.Run(fmt.Sprintf("failing after %d", after), func(t *testing.T) {
			testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "payment_methods", After: after})
			failed(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails/coming-up", cookie: sam}))
		})
	}
}
