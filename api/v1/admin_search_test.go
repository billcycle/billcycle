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
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// customerHitBody is a customer as the search box shows one.
type customerHitBody struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Contact  string `json:"contact"`
	Email    string `json:"email"`
	Archived bool   `json:"archived"`
	Owed     []struct {
		Currency string `json:"currency"`
		Total    int64  `json:"total"`
	} `json:"owed"`
}

// invoiceHitBody is an invoice as the search box shows one.
type invoiceHitBody struct {
	ID        uint64    `json:"id"`
	Number    string    `json:"number"`
	Status    string    `json:"status"`
	Scheduled bool      `json:"scheduled"`
	Title     string    `json:"title"`
	Customer  namedBody `json:"customer"`
	Currency  string    `json:"currency"`
	Total     int64     `json:"total"`
	Balance   int64     `json:"balance"`
	DueOn     string    `json:"due_on"`
	PaidOn    string    `json:"paid_on"`
	Autopay   string    `json:"autopay"`
	NextTry   string    `json:"next_try"`
}

// quoteHitBody is a quote as the search box shows one.
type quoteHitBody struct {
	Number       string    `json:"number"`
	Status       string    `json:"status"`
	Title        string    `json:"title"`
	Customer     namedBody `json:"customer"`
	Currency     string    `json:"currency"`
	Total        int64     `json:"total"`
	MonthlyTotal int64     `json:"monthly_total"`
}

// paymentHitBody is a payment as the search box shows one.
type paymentHitBody struct {
	Number     string    `json:"number"`
	Status     string    `json:"status"`
	Customer   namedBody `json:"customer"`
	Currency   string    `json:"currency"`
	Amount     int64     `json:"amount"`
	Method     string    `json:"method"`
	Reference  string    `json:"reference"`
	Card       string    `json:"card"`
	Bank       string    `json:"bank"`
	Last4      string    `json:"last4"`
	ReceivedOn string    `json:"received_on"`
	Invoices   []string  `json:"invoices"`
	// ProviderPayment and ProviderCharge are the provider's IDs for a
	// payment online.
	ProviderPayment string `json:"provider_payment"`
	ProviderCharge  string `json:"provider_charge"`
}

// subscriptionHitBody is a subscription as the search box shows one.
type subscriptionHitBody struct {
	ID        uint64 `json:"id"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	Cancelled *struct {
		EndsOn string `json:"ends_on"`
	} `json:"cancelled"`
	Customer   namedBody `json:"customer"`
	Currency   string    `json:"currency"`
	Amount     int64     `json:"amount"`
	EveryCount int       `json:"every_count"`
	EveryUnit  string    `json:"every_unit"`
	OnDay      int       `json:"on_day"`
	NextRunOn  *string   `json:"next_run_on"`
}

// searchBody is what a search found.
type searchBody struct {
	Customers struct {
		Total int64             `json:"total"`
		Items []customerHitBody `json:"items"`
	} `json:"customers"`
	Invoices struct {
		Total int64            `json:"total"`
		Items []invoiceHitBody `json:"items"`
		Of    *namedBody       `json:"of"`
	} `json:"invoices"`
	Quotes struct {
		Total int64          `json:"total"`
		Items []quoteHitBody `json:"items"`
	} `json:"quotes"`
	Payments struct {
		Total int64            `json:"total"`
		Items []paymentHitBody `json:"items"`
	} `json:"payments"`
	Subscriptions struct {
		Total int64                 `json:"total"`
		Items []subscriptionHitBody `json:"items"`
	} `json:"subscriptions"`
	Tries struct {
		Total int64 `json:"total"`
		Items []struct {
			Invoice  string    `json:"invoice"`
			Attempt  int       `json:"attempt"`
			Customer namedBody `json:"customer"`
			At       time.Time `json:"at"`
			Currency string    `json:"currency"`
			Amount   int64     `json:"amount"`
			Method   string    `json:"method"`
			Card     string    `json:"card"`
			Bank     string    `json:"bank"`
			Last4    string    `json:"last4"`
			Code     string    `json:"code"`
			Reason   string    `json:"reason"`
		} `json:"items"`
	} `json:"tries"`
	Suggestion *customerHitBody `json:"suggestion"`
}

// openedBody is what the records opened lately are now.
type openedBody struct {
	Items []struct {
		Kind     string           `json:"kind"`
		Customer *customerHitBody `json:"customer"`
		Invoice  *invoiceHitBody  `json:"invoice"`
		Quote    *quoteHitBody    `json:"quote"`
		Payment  *paymentHitBody  `json:"payment"`
	} `json:"items"`
}

// searched is a search for q, as the box asks it.
func (a *api) searched(cookie *http.Cookie, q string) searchBody {
	a.t.Helper()
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/search?q=" + url.QueryEscape(q), cookie: cookie})
	expect(a.t, rec, http.StatusOK, "")
	return decode[searchBody](a.t, rec)
}

// What is typed into the search box is found among the customers, with what
// each owes, the invoices, sent and drafts, a number first, and the payments,
// by a check's number or the invoice they paid but not by whose they are; the
// box is told when the invoices found are every one of a customer's; nothing
// found offers the nearest name. The records opened lately come back as they
// are now, in the order asked.
func TestSearchingThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	draft := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam,
		body: checkBody(5000, sent.Number, 5000)})
	expect(t, rec, http.StatusCreated, "")
	check := decode[paymentBody](t, rec)

	t.Run("a name", func(t *testing.T) {
		got := a.searched(sam, "kestrel")
		if got.Customers.Total != 1 || len(got.Customers.Items) != 1 {
			t.Fatalf("customers = %+v, want Kestrel Law", got.Customers)
		}
		c := got.Customers.Items[0]
		if c.Slug != "kestrel-law" || c.Name != "Kestrel Law" || c.Contact != "Maya Brooks" ||
			c.Email != "billing@kestrel.example" || c.Archived || len(c.Owed) != 1 || c.Owed[0].Currency != "USD" ||
			c.Owed[0].Total != sent.Total-5000 {
			t.Errorf("customer = %+v, want Kestrel Law owing what the check left of the invoice sent, %d", c,
				sent.Total-5000)
		}
		if got.Invoices.Total != 2 || len(got.Invoices.Items) != 2 || got.Invoices.Of == nil ||
			got.Invoices.Of.Slug != "kestrel-law" || got.Invoices.Of.Name != "Kestrel Law" {
			t.Errorf("invoices = %+v, want both of Kestrel Law's, said to be all of theirs", got.Invoices)
		}
		if got.Payments.Total != 0 || got.Payments.Items == nil || len(got.Payments.Items) != 0 {
			t.Errorf("payments = %+v, want none: a name finds the customer, whose page lists them", got.Payments)
		}
		if got.Suggestion != nil {
			t.Errorf("suggestion = %+v, want none when something was found", got.Suggestion)
		}
	})

	t.Run("a check's number", func(t *testing.T) {
		got := a.searched(sam, "3134")
		if got.Payments.Total != 1 || len(got.Payments.Items) != 1 {
			t.Fatalf("payments = %+v, want the check", got.Payments)
		}
		p := got.Payments.Items[0]
		if p.Number != check.Number || p.Status != models.PaymentSucceeded || p.Customer.Slug != "kestrel-law" ||
			p.Customer.Name != "Kestrel Law" || p.Currency != "USD" || p.Amount != 5000 || p.Method != "check" ||
			p.Reference != "3134" || p.ReceivedOn != check.ReceivedOn || len(p.Invoices) != 1 ||
			p.Invoices[0] != sent.Number {
			t.Errorf("payment = %+v, want %s as recorded", p, check.Number)
		}
		if got.Suggestion != nil {
			t.Errorf("suggestion = %+v, want none when a payment was found", got.Suggestion)
		}
	})

	t.Run("a number", func(t *testing.T) {
		got := a.searched(sam, sent.Number[len(sent.Number)-4:])
		if len(got.Invoices.Items) == 0 {
			t.Fatalf("invoices = %+v, want the one sent", got.Invoices)
		}
		inv := got.Invoices.Items[0]
		if inv.ID != sent.ID || inv.Number != sent.Number || inv.Status != models.InvoiceDue || inv.Scheduled ||
			inv.Title != "Website redesign" || inv.Customer.Slug != "kestrel-law" || inv.Currency != "USD" ||
			inv.Total != sent.Total || inv.Balance != sent.Total-5000 || inv.DueOn != sent.DueOn || inv.PaidOn != "" {
			t.Errorf("first = %+v, want %s, due, as sent, less the check", inv, sent.Number)
		}
		if len(got.Payments.Items) != 1 || got.Payments.Items[0].Number != check.Number {
			t.Errorf("payments = %+v, want the check towards it beside it", got.Payments)
		}
	})

	t.Run("a draft", func(t *testing.T) {
		got := a.searched(sam, "redesign")
		var drafts int
		for _, inv := range got.Invoices.Items {
			if inv.ID == draft.ID && inv.Number == "" && inv.Status == models.InvoiceDraft {
				drafts++
			}
		}
		if drafts != 1 {
			t.Errorf("invoices = %+v, want the draft among them, without a number", got.Invoices.Items)
		}
	})

	t.Run("nothing, and the nearest name", func(t *testing.T) {
		got := a.searched(sam, "kestral")
		if got.Customers.Total != 0 || got.Invoices.Total != 0 || got.Payments.Total != 0 ||
			got.Subscriptions.Total != 0 || got.Customers.Items == nil || got.Invoices.Items == nil ||
			got.Payments.Items == nil || got.Subscriptions.Items == nil {
			t.Errorf("found %+v, want nothing, as empty lists", got)
		}
		if got.Suggestion == nil || got.Suggestion.Slug != "kestrel-law" || got.Suggestion.Contact != "Maya Brooks" ||
			got.Suggestion.Owed == nil {
			t.Errorf("suggestion = %+v, want Kestrel Law", got.Suggestion)
		}
	})

	t.Run("opened lately", func(t *testing.T) {
		q := url.Values{"r": {
			fmt.Sprintf("invoice:%d", draft.ID), "customer:kestrel-law", "customer:nobody", "payment:" + check.Number,
			"payment:PAY-1999-0001", fmt.Sprintf("invoice:%d", sent.ID),
		}}
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/search/opened?" + q.Encode(), cookie: sam})
		expect(t, rec, http.StatusOK, "")
		got := decode[openedBody](t, rec)
		var said []string
		for _, o := range got.Items {
			switch {
			case o.Kind == "invoice" && o.Invoice != nil && o.Customer == nil && o.Payment == nil:
				said = append(said, fmt.Sprintf("invoice %d %s", o.Invoice.ID, o.Invoice.Status))
			case o.Kind == "customer" && o.Customer != nil && o.Invoice == nil && o.Payment == nil:
				said = append(said, "customer "+o.Customer.Slug)
			case o.Kind == "payment" && o.Payment != nil && o.Customer == nil && o.Invoice == nil:
				said = append(said, fmt.Sprintf("payment %s %s %s", o.Payment.Number, o.Payment.Status,
					o.Payment.Customer.Slug))
			default:
				t.Errorf("an item %+v", o)
			}
		}
		want := fmt.Sprintf("invoice %d draft|customer kestrel-law|payment %s succeeded kestrel-law|invoice %d due",
			draft.ID, check.Number, sent.ID)
		if strings.Join(said, "|") != want {
			t.Errorf("opened = %q, want %q", said, want)
		}
	})

	t.Run("nothing opened", func(t *testing.T) {
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/search/opened", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		if got := decode[openedBody](t, rec); got.Items == nil || len(got.Items) != 0 {
			t.Errorf("opened = %+v, want an empty list", got)
		}
	})

	t.Run("an invoice paid", func(t *testing.T) {
		expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam,
			body: checkBody(sent.Total-5000, sent.Number, sent.Total-5000)}), http.StatusCreated, "")
		got := a.searched(sam, sent.Number)
		if len(got.Invoices.Items) != 1 || got.Invoices.Items[0].Status != models.InvoicePaid ||
			got.Invoices.Items[0].Balance != 0 || got.Invoices.Items[0].PaidOn != check.ReceivedOn {
			t.Errorf("invoices = %+v, want %s paid today, owing nothing", got.Invoices.Items, sent.Number)
		}
		if got.Payments.Total != 2 {
			t.Errorf("payments = %+v, want both checks towards it", got.Payments)
		}
	})

	// A bank payment Kestrel Law started, which its bank has yet to clear,
	// written in as the provider's would be: it is found pending, from its
	// bank account, by the bank's name and the last four digits.
	t.Run("a bank payment clearing", func(t *testing.T) {
		var p models.Payment
		if err := a.db.Where("number = ?", check.Number).Take(&p).Error; err != nil {
			t.Fatal(err)
		}
		now := time.Now().UTC()
		if err := a.db.Create(&models.Payment{
			Number: "PAY-2026-9001", CustomerID: p.CustomerID, Status: models.PaymentPending,
			Method: models.MethodBankAccount, Amount: 65000, Currency: "USD", ReceivedOn: check.ReceivedOn,
			CreatedAt: now, UpdatedAt: now, Provider: "stripe", BankName: "Ledyard Bank", Last4: "3307",
		}).Error; err != nil {
			t.Fatal(err)
		}
		got := a.searched(sam, "9001")
		if len(got.Payments.Items) != 1 {
			t.Fatalf("payments = %+v, want the bank payment", got.Payments)
		}
		if b := got.Payments.Items[0]; b.Number != "PAY-2026-9001" || b.Status != models.PaymentPending ||
			b.Method != models.MethodBankAccount || b.Bank != "Ledyard Bank" || b.Last4 != "3307" || b.Card != "" ||
			b.ReceivedOn != check.ReceivedOn || len(b.Invoices) != 0 {
			t.Errorf("payment = %+v, want the bank payment clearing", b)
		}
	})
}

// The subscriptions are found by what they bill for and by their customer's
// name, the next to run first, as their list finds them; a cancelled one
// says the day it ends, and has no next run.
func TestSearchFindsSubscriptions(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()}),
		http.StatusCreated, "")
	subscribe := func(customer, start string) subscriptionBody {
		t.Helper()
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam,
			body: careBody(customer, start)})
		expect(t, rec, http.StatusCreated, "")
		return decode[subscriptionBody](t, rec)
	}
	harbor, kestrel := subscribe("harbor-pine-dental", firstOfMonths(2)), subscribe("kestrel-law", firstOfMonths(1))

	got := a.searched(sam, "managed")
	if got.Subscriptions.Total != 2 || len(got.Subscriptions.Items) != 2 ||
		got.Subscriptions.Items[0].ID != kestrel.ID || got.Subscriptions.Items[1].ID != harbor.ID {
		t.Fatalf("subscriptions = %+v, want Kestrel Law's and then Harbor & Pine's", got.Subscriptions)
	}
	if s := got.Subscriptions.Items[0]; s.Name != "Managed IT" || s.Status != models.SubscriptionScheduled ||
		s.Cancelled != nil || s.Customer != (namedBody{Slug: "kestrel-law", Name: "Kestrel Law"}) ||
		s.Currency != "USD" || s.Amount != kestrel.Amount || s.EveryCount != 1 || s.EveryUnit != models.EveryMonths ||
		s.OnDay != 1 || s.NextRunOn == nil || *s.NextRunOn != firstOfMonths(1) {
		t.Errorf("Kestrel Law's = %+v, as made", s)
	}
	if got.Suggestion != nil {
		t.Errorf("suggestion = %+v, want none when a subscription was found", got.Suggestion)
	}
	if got := a.searched(sam, "pine"); got.Subscriptions.Total != 1 || got.Subscriptions.Items[0].ID != harbor.ID {
		t.Errorf("subscriptions = %+v, want Harbor & Pine's, by their name", got.Subscriptions)
	}

	// Kestrel's starts now, and they cancel it in the portal: it runs to the
	// end of the month its invoice bills.
	expect(t, a.do(request{method: http.MethodPost, cookie: sam,
		path: fmt.Sprintf("/api/v1/admin/subscriptions/%d/run-now", kestrel.ID)}), http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodPost, cookie: a.kestrelSignedIn(), body: map[string]any{},
		path: fmt.Sprintf("/api/v1/portal/subscriptions/%d/cancel", kestrel.ID)}), http.StatusOK, "")
	ends := time.Date(time.Now().UTC().Year(), time.Now().UTC().Month()+1, 0, 0, 0, 0, 0, time.UTC).
		Format(time.DateOnly)
	got = a.searched(sam, "kestrel")
	if len(got.Subscriptions.Items) != 1 {
		t.Fatalf("subscriptions = %+v, want Kestrel Law's", got.Subscriptions)
	}
	if s := got.Subscriptions.Items[0]; s.Status != models.SubscriptionActive || s.Cancelled == nil ||
		s.Cancelled.EndsOn != ends || s.NextRunOn != nil {
		t.Errorf("Kestrel Law's = %+v, want it cancelled, ending %s, with no next run", s, ends)
	}
}

// A quote is found by its number, what it is for or its customer's name,
// whenever it is dated, as it stands on the business's day, with what it
// comes to once and every month; one opened lately comes back as it is now.
func TestSearchFindsQuotes(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/quotes/choices", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	today := decode[struct {
		Today string `json:"today"`
	}](t, rec).Today
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes", cookie: sam,
		body: planBody("kestrel-law", today)})
	expect(t, rec, http.StatusCreated, "")
	made := decode[quoteBody](t, rec)
	want := quoteHitBody{
		Number: made.Number, Status: models.QuoteDraft, Title: "Second office",
		Customer: namedBody{Slug: "kestrel-law", Name: "Kestrel Law"}, Currency: "USD", Total: made.Total,
		MonthlyTotal: 15000,
	}
	for _, q := range []string{"second office", made.Number, "kestrel"} {
		got := a.searched(sam, q)
		if got.Quotes.Total != 1 || len(got.Quotes.Items) != 1 || got.Quotes.Items[0] != want {
			t.Errorf("Search(%s) quotes = %+v, want %+v", q, got.Quotes, want)
		}
		if got.Suggestion != nil {
			t.Errorf("Search(%s) suggests %+v, want nothing when a quote was found", q, got.Suggestion)
		}
	}

	// Sent long ago and never answered, it is found all the same, run out.
	long := "2024-03-01"
	if err := a.db.Model(&models.Quote{}).Where("number = ?", made.Number).Updates(map[string]any{
		"status": models.QuotePending, "issued_on": long, "valid_until": long,
	}).Error; err != nil {
		t.Fatal(err)
	}
	want.Status = models.QuoteExpired
	if got := a.searched(sam, made.Number); got.Quotes.Total != 1 || got.Quotes.Items[0] != want {
		t.Errorf("quotes = %+v, want it run out", got.Quotes)
	}
	rec = a.do(request{method: http.MethodGet, cookie: sam,
		path: "/api/v1/admin/search/opened?r=quote:" + made.Number + "&r=quote:QUO-1999-0001"})
	expect(t, rec, http.StatusOK, "")
	opened := decode[openedBody](t, rec)
	if len(opened.Items) != 1 || opened.Items[0].Kind != "quote" || opened.Items[0].Quote == nil ||
		*opened.Items[0].Quote != want || opened.Items[0].Customer != nil || opened.Items[0].Invoice != nil ||
		opened.Items[0].Payment != nil {
		t.Errorf("opened = %+v, want the quote as it is now, and nothing of one nobody has", opened.Items)
	}
}

// Typing an invoice's number finds autopay's tries the bank declined against
// it, and the invoice says autopay is retrying it, and when it tries next,
// found or opened lately; an invoice autopay never charged says neither.
func TestSearchingAutopayTriesThroughTheAPI(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	sent, other := sentDraft(t, a, sam), sentDraft(t, a, sam)
	a.kestrelAutopaysWith(t, cardShort)
	if err := a.db.Model(&models.Invoice{}).Where("number = ?", sent.Number).Updates(map[string]any{
		"autopay_state": models.AutopayWaiting, "autopay_on": "2026-01-02",
	}).Error; err != nil {
		t.Fatal(err)
	}
	expect(t, a.do(request{method: http.MethodPost, path: devAutopay, cookie: sam}), http.StatusOK, "")

	got := a.searched(sam, sent.Number)
	if got.Tries.Total != 1 || len(got.Tries.Items) != 1 {
		t.Fatalf("tries = %+v, want the one declined", got.Tries)
	}
	if tr := got.Tries.Items[0]; tr.Invoice != sent.Number || tr.Attempt != 1 || tr.Customer.Slug != "kestrel-law" ||
		tr.At.IsZero() || tr.Currency != "USD" || tr.Amount != sent.Total || tr.Method != models.MethodCard ||
		tr.Card != "visa" || tr.Bank != "" || tr.Last4 != "9995" || tr.Code != "insufficient_funds" ||
		tr.Reason != "Your card has insufficient funds." {
		t.Errorf("try = %+v", tr)
	}
	if len(got.Invoices.Items) != 1 || got.Invoices.Items[0].Autopay != models.AutopayRetrying ||
		got.Invoices.Items[0].NextTry == "" || got.Suggestion != nil {
		t.Errorf("invoices = %+v, want %s retrying, with its next try", got.Invoices.Items, sent.Number)
	}
	if none := a.searched(sam, other.Number); none.Tries.Total != 0 || none.Tries.Items == nil ||
		len(none.Invoices.Items) != 1 || none.Invoices.Items[0].Autopay != "" || none.Invoices.Items[0].NextTry != "" {
		t.Errorf("%s found %+v", other.Number, none)
	}

	rec := a.do(request{method: http.MethodGet, cookie: sam,
		path: fmt.Sprintf("/api/v1/admin/search/opened?r=invoice:%d", sent.ID)})
	expect(t, rec, http.StatusOK, "")
	if o := decode[openedBody](t, rec); len(o.Items) != 1 || o.Items[0].Invoice == nil ||
		o.Items[0].Invoice.NextTry != got.Invoices.Items[0].NextTry {
		t.Errorf("opened = %+v, want it with its next try", o)
	}
}

// A search longer than anybody types, and a record named in no way the box
// names one, are refused, naming what was wrong.
func TestTheSearchRefusesWhatItCannotRead(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	for name, path := range map[string]string{
		"a search too long":   "/api/v1/admin/search?q=" + strings.Repeat("a", 101),
		"a record of no kind": "/api/v1/admin/search/opened?r=estimate:4",
		"a payment unnamed":   "/api/v1/admin/search/opened?r=payment:",
		"too many records":    "/api/v1/admin/search/opened?" + strings.Repeat("r=invoice:1&", 11),
	} {
		t.Run(name, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodGet, path: path, cookie: sam}), http.StatusUnprocessableEntity,
				"validation_failed")
		})
	}
}

// Every role searches, as every role sees the customers and their invoices;
// nobody signed in does not.
func TestWhoSearches(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	for _, path := range []string{"/api/v1/admin/search?q=kestrel", "/api/v1/admin/search/opened?r=customer:kestrel-law"} {
		t.Run("a Viewer "+path, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodGet, path: path, cookie: kim}), http.StatusOK, "")
		})
		t.Run("nobody "+path, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodGet, path: path}), http.StatusUnauthorized, "")
		})
	}
}

// A database that fails a search fails it as any other request: a 500 that
// says nothing of why.
func TestSearchingWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sentDraft(t, a, sam)
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	for name, tt := range map[string]struct {
		fault testsupport.Fault
		path  string
	}{
		"finding":                {q("customers", 0), "/api/v1/admin/search?q=kestrel"},
		"finding payments":       {q("payments", 0), "/api/v1/admin/search?q=3134"},
		"finding subscriptions":  {q("subscriptions", 0), "/api/v1/admin/search?q=kestrel"},
		"finding tries":          {q("payment_tries", 0), "/api/v1/admin/search?q=3134"},
		"opened lately":          {q("customers", 0), "/api/v1/admin/search/opened?r=customer:kestrel-law"},
		"payments opened lately": {q("payments", 0), "/api/v1/admin/search/opened?r=payment:PAY-2026-0001"},
		"finding quotes":         {q("quotes", 0), "/api/v1/admin/search?q=kestrel"},
		"quotes opened lately":   {q("quotes", 0), "/api/v1/admin/search/opened?r=quote:QUO-2026-0001"},
	} {
		t.Run(name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			failed(t, a.do(request{method: http.MethodGet, path: tt.path, cookie: sam}))
		})
	}
}
