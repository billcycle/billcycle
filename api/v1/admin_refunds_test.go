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
	"github.com/billcycle/billcycle/services/payments"
)

// refundedBody is a payment as its page is sent it, with what went back of
// it and what still can, and how much of each was the card fee.
type refundedBody struct {
	listedPaymentBody
	Refunds []struct {
		Amount     int64  `json:"amount"`
		Fee        int64  `json:"fee"`
		Reason     string `json:"reason"`
		Note       string `json:"note"`
		RefundedOn string `json:"refunded_on"`
		RefundedBy string `json:"refunded_by"`
		ReversedOn string `json:"reversed_on"`
		Invoices   []struct {
			Number string `json:"number"`
			Title  string `json:"title"`
			Amount int64  `json:"amount"`
		} `json:"invoices"`
	} `json:"refunds"`
	Refundable         int64  `json:"refundable"`
	RefundableFee      int64  `json:"refundable_fee"`
	DisputeFee         *int64 `json:"dispute_fee"`
	DisputeFeeCurrency string `json:"dispute_fee_currency"`
}

// keptForDisputes is what the payment page b says the provider kept for
// the payment's disputes, as "15.00 USD", or "none".
func (b refundedBody) keptForDisputes() string {
	if b.DisputeFee == nil {
		return "none"
	}
	return fmt.Sprintf("%d %s", *b.DisputeFee, b.DisputeFeeCurrency)
}

// A card payment goes back to the card through the API: part of it with the
// card fee kept, then the rest with the fee, once staff ask for it too. The
// payment's page says what can still go back, the fee counted in, and how
// much of that is the fee.
func TestRefundingACardPaymentThroughTheAPI(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{"card_fee": true, "card_fee_percent": 3, "card_fee_fixed": 0}}), http.StatusOK, "")
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
		body: paying(sent.Number, cardPays)})
	expect(t, rec, http.StatusCreated, "")
	number := decode[triedBody](t, rec).Number
	fee := payments.CardFee(a.settings.Current().Payments, sent.Total)
	path := "/api/v1/admin/payments/" + number

	rec = a.do(request{method: http.MethodGet, path: path, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[refundedBody](t, rec); got.Refundable != sent.Total+fee || got.RefundableFee != fee {
		t.Fatalf("before any refund: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodPost, path: path + "/refunds", cookie: sam,
		body: map[string]any{"amount": 5000, "fee": false, "reason": "customer_asked"}})
	expect(t, rec, http.StatusCreated, "")
	got := decode[refundedBody](t, rec)
	if got.Status != "part_refunded" || got.Refundable != sent.Total+fee-5000 || got.RefundableFee != fee ||
		len(got.Refunds) != 1 || got.Refunds[0].Amount != 5000 || got.Refunds[0].Fee != 0 {
		t.Fatalf("part refunded: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodPost, path: path + "/refunds", cookie: sam,
		body: map[string]any{"amount": sent.Total + fee - 5000, "fee": true, "reason": "billed_by_mistake"}})
	expect(t, rec, http.StatusCreated, "")
	got = decode[refundedBody](t, rec)
	if got.Status != "refunded" || got.Refundable != 0 || got.RefundableFee != 0 || len(got.Refunds) != 2 ||
		got.Refunds[1].Fee != fee || got.Refunds[1].Invoices[0].Amount != sent.Total-5000 {
		t.Fatalf("refunded in full: %s", rec.Body)
	}
}

// Part of Kestrel Law's check is given back from the invoice it paid, which
// is then due again for that much: the payment's page lists the refund and
// says what can still go back, and the invoice's history says it went back.
// The rest going back leaves nothing that can.
func TestRefundsThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	today := time.Now().UTC().Format(time.DateOnly)
	number := "PAY-" + today[:4] + "-0001"
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam,
		body: checkBody(sent.Total, sent.Number, sent.Total)}), http.StatusCreated, "")

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/" + number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[refundedBody](t, rec); got.Refundable != sent.Total || got.Refunds == nil || len(got.Refunds) != 0 {
		t.Fatalf("before any refund: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments/" + number + "/refunds", cookie: sam,
		body: map[string]any{"amount": 5000, "reason": "customer_asked", "note": "Two hours not worked",
			"invoice": sent.Number}})
	expect(t, rec, http.StatusCreated, "")
	got := decode[refundedBody](t, rec)
	if got.Status != "part_refunded" || got.Refundable != sent.Total-5000 || len(got.Refunds) != 1 {
		t.Fatalf("refunded: %s", rec.Body)
	}
	r := got.Refunds[0]
	if r.Amount != 5000 || r.Reason != "customer_asked" || r.Note != "Two hours not worked" || r.RefundedOn != today ||
		r.RefundedBy != "Sam Ortiz" || len(r.Invoices) != 1 || r.Invoices[0].Number != sent.Number ||
		r.Invoices[0].Title != "Website redesign" || r.Invoices[0].Amount != 5000 {
		t.Errorf("the refund: %+v", r)
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/" + sent.Number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	inv := decode[sentBody](t, rec)
	if inv.Status != "due" || inv.AmountPaid != sent.Total-5000 || inv.Balance != 5000 || inv.PaidOn != "" ||
		!slices.Equal(historyOf(inv), []string{"payments.refunded", "payments.recorded", "invoices.sent",
			"invoices.draft_made"}) {
		t.Fatalf("the invoice due again: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments/" + number + "/refunds", cookie: sam,
		body: map[string]any{"amount": sent.Total - 5000, "reason": "billed_by_mistake"}})
	expect(t, rec, http.StatusCreated, "")
	if got := decode[refundedBody](t, rec); got.Status != "refunded" || got.Refundable != 0 || len(got.Refunds) != 2 {
		t.Fatalf("refunded in full: %s", rec.Body)
	}

	// Payments' Refunds tab lists both, the last given back first, with what
	// this year's came to; the list of payments counts them beside All.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/refunds?limit=1", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	refunds := decode[struct {
		Items []struct {
			Payment  string `json:"payment"`
			Customer struct {
				Slug string `json:"slug"`
				Name string `json:"name"`
			} `json:"customer"`
			Method     string `json:"method"`
			Reference  string `json:"reference"`
			Currency   string `json:"currency"`
			Amount     int64  `json:"amount"`
			Reason     string `json:"reason"`
			Note       string `json:"note"`
			RefundedOn string `json:"refunded_on"`
			RefundedBy string `json:"refunded_by"`
		} `json:"items"`
		Total    int64 `json:"total"`
		Limit    int   `json:"limit"`
		ThisYear []struct {
			Currency string `json:"currency"`
			Amount   int64  `json:"amount"`
		} `json:"this_year"`
	}](t, rec)
	if refunds.Total != 2 || refunds.Limit != 1 || len(refunds.Items) != 1 || len(refunds.ThisYear) != 1 ||
		refunds.ThisYear[0].Currency != "USD" || refunds.ThisYear[0].Amount != sent.Total {
		t.Fatalf("refunds: %s", rec.Body)
	}
	if r := refunds.Items[0]; r.Payment != number || r.Customer.Slug != "kestrel-law" || r.Method != "check" ||
		r.Reference != "3134" || r.Currency != "USD" || r.Amount != sent.Total-5000 || r.Reason != "billed_by_mistake" ||
		r.Note != "" || r.RefundedOn != today || r.RefundedBy != "Sam Ortiz" {
		t.Errorf("the latest refund: %+v", r)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Refunds int64 `json:"refunds"`
	}](t, rec); got.Refunds != 2 {
		t.Errorf("payments: %s", rec.Body)
	}
}

// Payments' Refunds tab is sent where each refund's money went back: through
// the payment provider a payment paid online came through, to its card or
// bank account, by the card's brand or the bank's name and the last four
// digits, or to its PayPal account; one recorded by hand came through none.
func TestTheRefundsTabSaysWhereTheMoneyWentBack(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	var inv models.Invoice
	if err := a.db.Where("number = ?", sent.Number).Take(&inv).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	today := now.Format(time.DateOnly)
	for _, tt := range []struct {
		name    string
		payment models.Payment
		want    string
	}{
		{"a card", models.Payment{
			Number: payNumber("9101"), Method: models.MethodCard, Provider: "stripe", CardBrand: "visa", Last4: "4242",
		}, "card stripe visa  4242"},
		{"a bank account", models.Payment{
			Number: payNumber("9102"), Method: models.MethodBankAccount, Provider: "stripe", BankName: "Ledyard Bank",
			Last4: "3307",
		}, "bank_account stripe  Ledyard Bank 3307"},
		{"PayPal", models.Payment{
			Number: payNumber("9103"), Method: models.MethodPayPal, Provider: "paypal",
			PayerEmail: "maya@kestrel.example",
		}, "paypal paypal   "},
		{"a check", models.Payment{Number: payNumber("9104"), Method: models.MethodCheck, Reference: "3134"},
			"check    "},
	} {
		p := tt.payment
		p.CustomerID, p.Status, p.Amount, p.Currency, p.ReceivedOn = inv.CustomerID, models.PaymentRefunded, 5000,
			inv.Currency, today
		p.CreatedAt, p.UpdatedAt = now, now
		if err := a.db.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
		if err := a.db.Create(&models.Refund{
			PaymentID: p.ID, Amount: 5000, Reason: models.RefundCustomerAsked, RefundedOn: today, RefundedBy: "Sam Ortiz",
			CreatedAt: now,
		}).Error; err != nil {
			t.Fatal(err)
		}
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/refunds", cookie: sam})
			expect(t, rec, http.StatusOK, "")
			for _, r := range decode[struct {
				Items []struct {
					Payment  string `json:"payment"`
					Method   string `json:"method"`
					Provider string `json:"provider"`
					Card     string `json:"card"`
					Bank     string `json:"bank"`
					Last4    string `json:"last4"`
				} `json:"items"`
			}](t, rec).Items {
				if r.Payment != p.Number {
					continue
				}
				if got := fmt.Sprintf("%s %s %s %s %s", r.Method, r.Provider, r.Card, r.Bank, r.Last4); got != tt.want {
					t.Errorf("went back to %q, want %q", got, tt.want)
				}
				return
			}
			t.Errorf("%s's refund is not listed: %s", p.Number, rec.Body)
		})
	}
}

// givingBackBody is Payments' Refunds tab as staff are sent it, but for the
// refunds themselves: the money marked to give back, and what it comes to.
type givingBackBody struct {
	Total      int64 `json:"total"`
	ToGiveBack []struct {
		Payment  string `json:"payment"`
		Customer struct {
			Slug string `json:"slug"`
			Name string `json:"name"`
		} `json:"customer"`
		ReceivedOn string `json:"received_on"`
		Method     string `json:"method"`
		Reference  string `json:"reference"`
		RecordedBy string `json:"recorded_by"`
		Currency   string `json:"currency"`
		Amount     int64  `json:"amount"`
	} `json:"to_give_back"`
	GiveBack []struct {
		Currency string `json:"currency"`
		Amount   int64  `json:"amount"`
	} `json:"give_back"`
}

// Money marked to give back is listed on Payments' Refunds tab, and counted
// beside All, until a refund of the payment takes it, when the refund is
// listed in its place.
func TestMoneyToGiveBackOnTheRefundsTab(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	today := time.Now().UTC().Format(time.DateOnly)
	number := "PAY-" + today[:4] + "-0001"
	body := checkBody(sent.Total+7500, sent.Number, sent.Total)
	body["left_over"] = "give_back"
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam, body: body}),
		http.StatusCreated, "")

	tab := func() givingBackBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/refunds", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[givingBackBody](t, rec)
	}
	counted := func() int64 {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[struct {
			Refunds int64 `json:"refunds"`
		}](t, rec).Refunds
	}
	got := tab()
	if got.Total != 0 || len(got.ToGiveBack) != 1 || len(got.GiveBack) != 1 || got.GiveBack[0].Currency != "USD" ||
		got.GiveBack[0].Amount != 7500 {
		t.Fatalf("the tab: %+v", got)
	}
	if g := got.ToGiveBack[0]; g.Payment != number || g.Customer.Slug != "kestrel-law" || g.ReceivedOn != today ||
		g.Method != "check" || g.Reference != "3134" || g.RecordedBy != "Sam Ortiz" || g.Currency != "USD" ||
		g.Amount != 7500 {
		t.Errorf("the money to give back: %+v", g)
	}
	if n := counted(); n != 1 {
		t.Errorf("the tab counts %d", n)
	}

	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments/" + number + "/refunds", cookie: sam,
		body: map[string]any{"amount": 7500, "reason": "customer_asked"}}), http.StatusCreated, "")
	got = tab()
	if got.Total != 1 || got.ToGiveBack == nil || len(got.ToGiveBack) != 0 || got.GiveBack[0].Amount != 0 {
		t.Errorf("the tab once given back: %+v", got)
	}
	if n := counted(); n != 1 {
		t.Errorf("the tab counts %d once given back", n)
	}
}

// Billing and Admins give money back; a Viewer and Staff may not, and
// nobody signed in may not; and what the service refuses is refused before
// anything is written, naming the field.
func TestWhoRefundsAPayment(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	a.member("pjones", "Pat Jones", models.RoleBilling, patPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	pat := a.signIn("pjones", patPassword, computerUA)
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam,
		body: checkBody(1000, sent.Number, 1000)}), http.StatusCreated, "")
	path := "/api/v1/admin/payments/PAY-" + time.Now().UTC().Format("2006") + "-0001/refunds"
	give := func(amount int64) map[string]any { return map[string]any{"amount": amount, "reason": "customer_asked"} }

	tests := []struct {
		name   string
		cookie any
		body   any
		status int
		code   string
		field  string
	}{
		{"a Viewer", kim, give(100), http.StatusForbidden, "forbidden", ""},
		{"Staff", lee, give(100), http.StatusForbidden, "forbidden", ""},
		{"nobody", nil, give(100), http.StatusUnauthorized, "unauthorized", ""},
		{"a body that is not a refund", pat, "all of it", http.StatusUnprocessableEntity, "validation_failed", ""},
		{"more than it paid", pat, give(1001), http.StatusUnprocessableEntity, "validation_failed", "amount"},
		{"no reason", pat, map[string]any{"amount": 100}, http.StatusUnprocessableEntity, "validation_failed", "reason"},
		{"Billing", pat, give(100), http.StatusCreated, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := request{method: http.MethodPost, path: path, body: tt.body}
			if c, ok := tt.cookie.(*http.Cookie); ok {
				req.cookie = c
			}
			rec := a.do(req)
			expect(t, rec, tt.status, tt.code)
			if tt.field != "" {
				if got := decode[errorBody](t, rec).Details["field"]; got != tt.field {
					t.Errorf("field %v, want %s", got, tt.field)
				}
			}
		})
	}
	if n := a.rows(&models.Refund{}); n != 1 {
		t.Fatalf("%d refunds, want Pat's alone", n)
	}

	// A payment nobody has is not found.
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments/PAY-1999-0042/refunds", cookie: sam,
		body: give(100)})
	expect(t, rec, http.StatusNotFound, "not_found")
}
