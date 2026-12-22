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

package exports

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/subscriptions"
)

// countries names a country by its code, as documents name them.
type countries map[string]string

func (c countries) Country(_, code string) string {
	if name, ok := c[code]; ok {
		return name
	}
	return code
}

// TaxName is a tax's own name, which is all these tests need of it.
func (countries) TaxName(_ string, x models.InvoiceTax) string { return x.Name }

// newYork is the business's time zone in these tests.
func newYork(t *testing.T) *time.Location {
	t.Helper()
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	return zone
}

// of is a pointer to v.
func of[T any](v T) *T { return &v }

// rowsOf are the rows table t writes, its head first.
func rowsOf(t table) [][]string {
	out := [][]string{t.head}
	for i := range t.n {
		out = append(out, t.row(i))
	}
	return out
}

// wantRows fails the test unless table t writes want, its head first.
func wantRows(t *testing.T, got table, want [][]string) {
	t.Helper()
	rows := rowsOf(got)
	if len(rows) != len(want) {
		t.Fatalf("%s has %d rows, want %d: %q", got.name, len(rows), len(want), rows)
	}
	for i := range rows {
		if !slices.Equal(rows[i], want[i]) {
			t.Errorf("%s row %d:\n got %q\nwant %q", got.name, i, rows[i], want[i])
		}
	}
}

// Customers are written in the list's columns and words: who they are and
// where, by the country's name; the subscription the list shows, as it
// says where it stands; their autopay by the method it charges, Paused or
// Off; how far they came into the portal, by the day where the business
// is; and what they owe, of it overdue, and their credit, in their own
// currency.
func TestCustomersTable(t *testing.T) {
	visited := time.Date(2026, 12, 2, 3, 30, 0, 0, time.UTC)
	invited := time.Date(2026, 11, 20, 15, 0, 0, 0, time.UTC)
	cancelledAt := time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)
	r := &records{
		today: "2026-12-08", zone: newYork(t),
		customers: []models.Customer{
			{ID: 11, Name: "Harbor & Pine Dental", Contact: "Dana Whitlock", Email: "office@harborpine.example",
				Phone: "+1 207 555 0118", AddressLine1: "48 Commercial Street", AddressLine2: "Suite 2", City: "Portland",
				Region: "ME", Postcode: "04101", Country: "US", Currency: "USD", TermsDays: 30, Since: "2023-04-11",
				Autopay: models.AutopayOn},
			{ID: 12, Name: "=Copperline", Country: "CA", Currency: "CAD", TermsDays: 15, Since: "2024-02-02",
				Autopay: models.AutopayPaused},
			{ID: 13, Name: "Kestrel Law", Currency: "USD", Autopay: models.AutopayOff},
			{ID: 14, Name: "Summit Peak HOA", Currency: "JPY"},
			{ID: 15, Name: "Mapleton Library", Currency: "USD"},
			{ID: 16, Name: "Highline Fitness", Currency: "USD"},
			{ID: 17, Name: "Bluebird Bakery", Currency: "USD"},
			{ID: 18, Name: "Northwind Annex", Currency: "USD"},
		},
		members: map[uint64][]models.Member{
			11: {{Membership: models.Membership{InvitedAt: &invited, VisitedAt: &visited}}},
			12: {{Membership: models.Membership{InvitedAt: &invited}}},
		},
	}
	sub := func(s models.Subscription) models.Subscription {
		s.Currency, s.EveryUnit, s.EveryCount = "USD", models.EveryMonths, 1
		return s
	}
	b := &beside{
		balances: map[uint64]customers.Balance{
			11: {Owed: []customers.Owed{{Currency: "EUR", Total: 5000}, {Currency: "USD", Total: 160410}},
				Overdue: []customers.Owed{{Currency: "USD", Total: 4000}}, Credit: 10550},
			12: {Credit: 2500},
		},
		methods: map[uint64]models.PaymentMethod{
			11: {Kind: models.MethodCard, CardBrand: "visa", Last4: "4242"},
		},
		shown: map[uint64]subscriptions.Shown{
			11: {Subscription: sub(models.Subscription{Name: "Managed IT", Amount: 95000, Status: "active"}), More: 1},
			12: {Subscription: models.Subscription{Name: "Hosting", Amount: 4500, Currency: "CAD", EveryUnit: "months",
				EveryCount: 3, Status: "active", CancelledAt: &cancelledAt, CancelEndsOn: of("2027-02-28")}},
			13: {Subscription: sub(models.Subscription{Name: "IT", Amount: 1000, Status: "scheduled",
				StartsOn: "2026-12-15"})},
			14: {Subscription: sub(models.Subscription{Name: "Site", Amount: 120, Status: "paused",
				PausedUntil: of("2027-01-01")})},
			15: {Subscription: models.Subscription{Name: "Site", Amount: 24000, Currency: "USD", EveryUnit: "years",
				EveryCount: 1, Status: "paused"}},
			16: {Subscription: sub(models.Subscription{Name: "IT", Amount: 65000, Status: "ended"}),
				EndedOn: "2026-07-08"},
			17: {Subscription: sub(models.Subscription{Name: "Web", Amount: 65000, Status: "ended"})},
		},
	}
	s := &Service{sources: Sources{Words: countries{"US": "United States", "CA": "Canada"}}}
	wantRows(t, s.customersTable(r, b), [][]string{
		{"Customer", "Contact", "Email", "Phone", "Address", "Address line 2", "City", "State or region", "Postcode",
			"Country", "Currency", "Terms (days)", "Customer since", "Subscription", "Autopay", "Portal", "Balance",
			"Overdue", "Credit"},
		{"Harbor & Pine Dental", "Dana Whitlock", "office@harborpine.example", "+1 207 555 0118", "48 Commercial Street",
			"Suite 2", "Portland", "ME", "04101", "United States", "USD", "30", "2023-04-11",
			"$950.00 a month · Managed IT · 1 more", "Visa ••4242", "Visited 2026-12-01", "1604.10", "40.00", "105.50"},
		{"=Copperline", "", "", "", "", "", "", "", "", "Canada", "CAD", "15", "2024-02-02",
			"CA$45.00 a quarter · Cancelled, ends Feb 28, 2027", "Paused", "Invited 2026-11-20", "0.00", "0.00", "25.00"},
		{"Kestrel Law", "", "", "", "", "", "", "", "", "", "USD", "0", "", "$10.00 a month · Starts Dec 15", "Off",
			"Never signed in", "0.00", "0.00", "0.00"},
		{"Summit Peak HOA", "", "", "", "", "", "", "", "", "", "JPY", "0", "",
			"$1.20 a month · Paused until Jan 1, 2027", "Off", "Never signed in", "0", "0", "0"},
		{"Mapleton Library", "", "", "", "", "", "", "", "", "", "USD", "0", "", "$240.00 a year · Paused", "Off",
			"Never signed in", "0.00", "0.00", "0.00"},
		{"Highline Fitness", "", "", "", "", "", "", "", "", "", "USD", "0", "", "$650.00 a month · Ended Jul 8", "Off",
			"Never signed in", "0.00", "0.00", "0.00"},
		{"Bluebird Bakery", "", "", "", "", "", "", "", "", "", "USD", "0", "", "$650.00 a month · Ended", "Off",
			"Never signed in", "0.00", "0.00", "0.00"},
		{"Northwind Annex", "", "", "", "", "", "", "", "", "", "USD", "0", "", "", "Off", "Never signed in", "0.00",
			"0.00", "0.00"},
	})
}

// Invoices are written as the list exports them: a draft without its
// number and due day and owing its whole total, Scheduled while it waits to
// go and a Draft once its send failed; one part paid as Part paid, unless
// it is late; one voided owing nothing, as a dash.
func TestInvoicesTable(t *testing.T) {
	r := &records{
		today: "2026-12-08", zone: newYork(t),
		customer: map[uint64]*models.Customer{1: {Name: "Kestrel Law"}},
		invoices: []models.Invoice{
			{ID: 1, CustomerID: 1, Status: models.InvoiceDraft, Title: "January", IssuedOn: "2026-12-18",
				DueOn: "2027-01-02", Currency: "USD", Total: 12000},
			{ID: 2, CustomerID: 1, Status: models.InvoiceDraft, IssuedOn: "2026-12-09", DueOn: "2026-12-24",
				Currency: "USD", Total: 5000},
			{ID: 3, CustomerID: 1, Number: of("INV-3"), Status: models.InvoiceDraft, IssuedOn: "2026-12-09",
				Currency: "USD", Total: 100},
			{ID: 4, CustomerID: 1, Number: of("INV-4"), Status: models.InvoiceDue, IssuedOn: "2026-12-01",
				DueOn: "2026-12-16", Currency: "USD", Total: 45000, AmountPaid: 10000},
			{ID: 5, CustomerID: 1, Number: of("INV-5"), Status: models.InvoiceDue, IssuedOn: "2026-11-20",
				DueOn: "2026-12-05", Currency: "USD", Total: 45000, AmountPaid: 10000},
			{ID: 6, CustomerID: 1, Number: of("INV-6"), Status: models.InvoiceVoid, IssuedOn: "2026-11-02",
				DueOn: "2026-11-17", Currency: "USD", Total: 65000},
			{ID: 7, CustomerID: 9, Number: of("INV-7"), Status: models.InvoicePaid, IssuedOn: "2026-11-01",
				DueOn: "2026-11-16", Currency: "JPY", Total: 65000, AmountPaid: 65000},
		},
		scheduled: map[uint64]bool{1: true},
	}
	r.invoice = map[uint64]*models.Invoice{}
	for i := range r.invoices {
		r.invoice[r.invoices[i].ID] = &r.invoices[i]
	}
	wantRows(t, invoicesTable(r), [][]string{
		{"Invoice", "Title", "Customer", "Issued", "Due", "Currency", "Total", "Balance", "Status"},
		{"", "January", "Kestrel Law", "2026-12-18", "", "USD", "120.00", "120.00", "Scheduled"},
		{"", "", "Kestrel Law", "2026-12-09", "", "USD", "50.00", "50.00", "Draft"},
		{"INV-3", "", "Kestrel Law", "2026-12-09", "", "USD", "1.00", "1.00", "Draft"},
		{"INV-4", "", "Kestrel Law", "2026-12-01", "2026-12-16", "USD", "450.00", "350.00", "Part paid"},
		{"INV-5", "", "Kestrel Law", "2026-11-20", "2026-12-05", "USD", "450.00", "350.00", "Overdue"},
		{"INV-6", "", "Kestrel Law", "2026-11-02", "2026-11-17", "USD", "650.00", "", "Void"},
		{"INV-7", "", "", "2026-11-01", "2026-11-16", "JPY", "65000", "0", "Paid"},
	})
}

// Payments are written as the list exports them: a receipt only once the
// money came in, how each came and by what, the fee on top, the day a bank
// payment should clear, and why one failed; and beside them what the
// provider kept of each one as its processing fee, and for its disputes,
// each in the currency it kept it in, and blank while it has said none.
func TestPaymentsTable(t *testing.T) {
	r := &records{
		today: "2026-12-08", zone: newYork(t),
		customer: map[uint64]*models.Customer{1: {Name: "Harbor & Pine Dental"}},
		payments: []models.Payment{
			{ID: 1, Number: "PAY-1", CustomerID: 1, Status: models.PaymentSucceeded, Method: models.MethodCheck,
				Reference: "3134", Currency: "USD", Amount: 95000, ReceivedOn: "2026-12-01", RecordedBy: "Sam Ortiz"},
			{ID: 2, Number: "PAY-2", CustomerID: 1, Status: models.PaymentPending, Method: models.MethodBankAccount,
				BankName: "Ledyard Bank", Last4: "3307", Currency: "USD", Amount: 160410, ReceivedOn: "2026-12-04",
				Provider: "stripe"},
			{ID: 3, Number: "PAY-3", CustomerID: 1, Status: models.PaymentFailed, Method: models.MethodBankAccount,
				Last4: "3307", Currency: "USD", Amount: 160410, ReceivedOn: "2026-11-02", Provider: "stripe",
				Autopay: true},
			{ID: 4, Number: "PAY-4", CustomerID: 1, Status: models.PaymentSucceeded, Method: models.MethodCard,
				CardBrand: "visa", Last4: "4242", Currency: "USD", Amount: 95000, Fee: 2785, ReceivedOn: "2026-11-01",
				Provider: "stripe", RecordedBy: "Alex Rivera", ProviderFee: of(int64(2867)), ProviderFeeCurrency: "USD"},
			{ID: 5, Number: "PAY-5", CustomerID: 1, Status: models.PaymentDisputed, Method: models.MethodPayPal,
				Currency: "USD", Amount: 1000, ReceivedOn: "2026-10-01", Provider: "paypal", ProviderFee: of(int64(84)),
				ProviderFeeCurrency: "USD", DisputeFee: of(int64(1500)), DisputeFeeCurrency: "USD"},
			{ID: 6, Number: "PAY-6", CustomerID: 1, Status: models.PaymentSucceeded, Method: models.MethodCard,
				Currency: "EUR", Amount: 2000, ReceivedOn: "2026-09-01", Provider: "stripe", ProviderFee: of(int64(0)),
				ProviderFeeCurrency: "GBP", DisputeFee: of(int64(0)), DisputeFeeCurrency: "JPY"},
		},
		failures: map[uint64]string{3: "The account is closed."},
	}
	wantRows(t, paymentsTable(r, r.payments), [][]string{
		{"Payment", "Receipt", "Customer", "Date", "How it came", "Method", "Currency", "Amount", "Fee", "Status",
			"Clears about", "Why it failed", "Provider's fee", "Provider's fee currency", "Dispute fee",
			"Dispute fee currency"},
		{"PAY-1", "RCT-1", "Harbor & Pine Dental", "2026-12-01", "Recorded by Sam Ortiz", "Check 3134", "USD", "950.00",
			"0.00", "Succeeded", "", "", "", "", "", ""},
		{"PAY-2", "", "Harbor & Pine Dental", "2026-12-04", "Paid online", "Ledyard Bank ••3307", "USD", "1604.10",
			"0.00", "Pending", "2026-12-10", "", "", "", "", ""},
		{"PAY-3", "", "Harbor & Pine Dental", "2026-11-02", "Autopay", "Bank account ••3307", "USD", "1604.10", "0.00",
			"Failed", "", "The account is closed.", "", "", "", ""},
		{"PAY-4", "RCT-4", "Harbor & Pine Dental", "2026-11-01", "Charged by Alex Rivera", "Visa ••4242", "USD",
			"950.00", "27.85", "Succeeded", "", "", "28.67", "USD", "", ""},
		{"PAY-5", "RCT-5", "Harbor & Pine Dental", "2026-10-01", "Paid online", "PayPal", "USD", "10.00", "0.00",
			"Disputed", "", "", "0.84", "USD", "15.00", "USD"},
		{"PAY-6", "RCT-6", "Harbor & Pine Dental", "2026-09-01", "Paid online", "Card", "EUR", "20.00", "0.00",
			"Succeeded", "", "", "0.00", "GBP", "0", "JPY"},
	})
}

// Refunds are written as the Refunds tab exports them: of the credit note
// whose credit it was, or else of the payment; back the way a payment paid
// online came, through its provider, as the payments list names it (its
// card, its bank account by its bank, or PayPal), and by hand for one that
// came through none, a card payment imported among them; in the payment's
// currency; and why, as staff wrote it, or else the reason, as the tab says
// it, one made at the payment provider and one of a credit note's credit
// among them.
func TestRefundsTable(t *testing.T) {
	r := &records{
		today: "2026-12-08", zone: newYork(t),
		customer: map[uint64]*models.Customer{1: {Name: "Bluebird Bakery"}},
		payment: map[uint64]*models.Payment{
			1: {Number: "PAY-1", CustomerID: 1, Method: models.MethodCard, Provider: "stripe", CardBrand: "visa",
				Last4: "4242", Currency: "USD"},
			2: {Number: "PAY-2", CustomerID: 1, Method: models.MethodBankAccount, Provider: "stripe",
				BankName: "Ledyard Bank", Last4: "3307", Currency: "USD"},
			3: {Number: "PAY-3", CustomerID: 1, Method: models.MethodCheck, Reference: "3134", Currency: "CAD"},
			4: {Number: "PAY-4", CustomerID: 1, Method: models.MethodPayPal, Provider: "paypal",
				PayerEmail: "maya@bluebird.example", Currency: "USD"},
			5: {Number: "PAY-5", CustomerID: 1, Method: models.MethodCard, Currency: "USD"},
		},
		creditNote: map[uint64]*models.CreditNote{7: {Number: "CN-7"}},
		refunds: []models.Refund{
			{PaymentID: 1, Amount: 65000, Reason: "billed_by_mistake", RefundedOn: "2026-11-03", RefundedBy: "Sam Ortiz"},
			{PaymentID: 2, Amount: 1000, Reason: "other", Note: "Goodwill", RefundedOn: "2026-11-04"},
			{PaymentID: 4, Amount: 2500, Reason: "customer_asked", RefundedOn: "2026-11-05", RefundedBy: "Sam Ortiz"},
			{PaymentID: 5, Amount: 3000, Reason: "customer_asked", RefundedOn: "2026-11-06", RefundedBy: "Sam Ortiz"},
			{PaymentID: 3, Amount: 12000, Reason: "credit_note", CreditNoteID: of(uint64(7)), RefundedOn: "2026-02-06"},
			{PaymentID: 3, Amount: 100, Reason: "credit_note", CreditNoteID: of(uint64(8)), RefundedOn: "2026-02-07"},
			{PaymentID: 9, Amount: 100, Reason: "customer_asked", RefundedOn: "2026-02-08"},
			{PaymentID: 1, Amount: 50000, Reason: "at_provider", RefundedOn: "2026-12-03", RefundedBy: "Stripe"},
			{PaymentID: 1, Amount: 100, Reason: "lost", RefundedOn: "2026-12-04"},
		},
	}
	wantRows(t, refundsTable(r, givenRows(r.refunds, nil)), [][]string{
		{"Refund of", "Customer", "Date", "To", "Currency", "Amount", "Why", "By"},
		{"PAY-1", "Bluebird Bakery", "2026-11-03", "Visa ••4242", "USD", "650.00", "Billed by mistake", "Sam Ortiz"},
		{"PAY-2", "Bluebird Bakery", "2026-11-04", "Ledyard Bank ••3307", "USD", "10.00", "Goodwill", ""},
		{"PAY-4", "Bluebird Bakery", "2026-11-05", "PayPal", "USD", "25.00", "Customer asked", "Sam Ortiz"},
		{"PAY-5", "Bluebird Bakery", "2026-11-06", "By hand", "USD", "30.00", "Customer asked", "Sam Ortiz"},
		{"CN-7", "Bluebird Bakery", "2026-02-06", "By hand", "CAD", "120.00", "A credit note's credit given back", ""},
		{"PAY-3", "Bluebird Bakery", "2026-02-07", "By hand", "CAD", "1.00", "A credit note's credit given back", ""},
		{"", "", "2026-02-08", "By hand", "", "1.00", "Customer asked", ""},
		{"PAY-1", "Bluebird Bakery", "2026-12-03", "Visa ••4242", "USD", "500.00", "Given back at the payment provider",
			"Stripe"},
		{"PAY-1", "Bluebird Bakery", "2026-12-04", "Visa ••4242", "USD", "1.00", "", ""},
	})
}

// A lost dispute's money that came back is in refunds.csv twice: the loss
// on the day it went, and the money coming back, below zero, on the day it
// came back, among the other lines by its day, the latest first; a period
// holds each of the two whose day is in it.
func TestRefundsTableWithALostDisputeReversed(t *testing.T) {
	r := &records{
		today: "2026-12-08", zone: newYork(t),
		customer: map[uint64]*models.Customer{1: {Name: "Bluebird Bakery"}},
		payment: map[uint64]*models.Payment{
			1: {Number: "PAY-1", CustomerID: 1, Method: models.MethodCard, Provider: "stripe", CardBrand: "visa",
				Last4: "4242", Currency: "USD"},
			2: {Number: "PAY-2", CustomerID: 1, Method: models.MethodCard, Provider: "stripe", CardBrand: "visa",
				Last4: "4242", Currency: "USD"},
		},
		// As the export reads them, the latest first.
		refunds: []models.Refund{
			{PaymentID: 2, Amount: 1000, Reason: "customer_asked", RefundedOn: "2026-12-06", RefundedBy: "Sam Ortiz"},
			{PaymentID: 2, Amount: 2000, Reason: "customer_asked", RefundedOn: "2026-11-20", RefundedBy: "Sam Ortiz"},
			{PaymentID: 1, Amount: 65000, Reason: "dispute_lost", RefundedOn: "2026-11-10", ReversedOn: "2026-12-02"},
			{PaymentID: 2, Amount: 3000, Reason: "customer_asked", RefundedOn: "2026-11-01", RefundedBy: "Sam Ortiz"},
		},
	}
	head := []string{"Refund of", "Customer", "Date", "To", "Currency", "Amount", "Why", "By"}
	line := func(of, day, amount, why, by string) []string {
		return []string{of, "Bluebird Bakery", day, "Visa ••4242", "USD", amount, why, by}
	}
	dec6 := line("PAY-2", "2026-12-06", "10.00", "Customer asked", "Sam Ortiz")
	back := line("PAY-1", "2026-12-02", "-650.00", "Lost dispute reversed: the money came back", "")
	nov20 := line("PAY-2", "2026-11-20", "20.00", "Customer asked", "Sam Ortiz")
	lost := line("PAY-1", "2026-11-10", "650.00", "Dispute lost", "")
	nov1 := line("PAY-2", "2026-11-01", "30.00", "Customer asked", "Sam Ortiz")
	between := func(from, to string) func(string) bool {
		return func(day string) bool { return day >= from && day <= to }
	}
	for _, tc := range []struct {
		name string
		in   func(string) bool
		want [][]string
	}{
		{"everything", nil, [][]string{head, dec6, back, nov20, lost, nov1}},
		{"both in the period", between("2026-11-01", "2026-12-31"), [][]string{head, dec6, back, nov20, lost, nov1}},
		{"the loss alone", between("2026-11-01", "2026-11-30"), [][]string{head, nov20, lost, nov1}},
		{"the money back alone", between("2026-12-01", "2026-12-31"), [][]string{head, dec6, back}},
		{"back after every refund", between("2026-12-01", "2026-12-05"), [][]string{head, back}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantRows(t, refundsTable(r, givenRows(r.refunds, tc.in)), tc.want)
		})
	}
}

// Two lost disputes' money that came back is among the lines by the day each
// came back, the latest first, though the losses are the other way round:
// the later loss came back first.
func TestRefundsTableWithTwoLostDisputesReversed(t *testing.T) {
	r := &records{
		today: "2026-12-08", zone: newYork(t),
		customer: map[uint64]*models.Customer{1: {Name: "Bluebird Bakery"}},
		payment: map[uint64]*models.Payment{
			1: {Number: "PAY-1", CustomerID: 1, Method: models.MethodCard, Provider: "stripe", CardBrand: "visa",
				Last4: "4242", Currency: "USD"},
			2: {Number: "PAY-2", CustomerID: 1, Method: models.MethodCard, Provider: "stripe", CardBrand: "visa",
				Last4: "4242", Currency: "USD"},
			3: {Number: "PAY-3", CustomerID: 1, Method: models.MethodCard, Provider: "stripe", CardBrand: "visa",
				Last4: "4242", Currency: "USD"},
		},
		// As the export reads them, the latest first.
		refunds: []models.Refund{
			{PaymentID: 2, Amount: 1000, Reason: "customer_asked", RefundedOn: "2026-12-06", RefundedBy: "Sam Ortiz"},
			{PaymentID: 3, Amount: 4000, Reason: "dispute_lost", RefundedOn: "2026-11-15", ReversedOn: "2026-11-25"},
			{PaymentID: 1, Amount: 65000, Reason: "dispute_lost", RefundedOn: "2026-11-10", ReversedOn: "2026-12-02"},
			{PaymentID: 2, Amount: 3000, Reason: "customer_asked", RefundedOn: "2026-11-01", RefundedBy: "Sam Ortiz"},
		},
	}
	head := []string{"Refund of", "Customer", "Date", "To", "Currency", "Amount", "Why", "By"}
	line := func(of, day, amount, why, by string) []string {
		return []string{of, "Bluebird Bakery", day, "Visa ••4242", "USD", amount, why, by}
	}
	const reversed = "Lost dispute reversed: the money came back"
	dec6 := line("PAY-2", "2026-12-06", "10.00", "Customer asked", "Sam Ortiz")
	back1 := line("PAY-1", "2026-12-02", "-650.00", reversed, "")
	back3 := line("PAY-3", "2026-11-25", "-40.00", reversed, "")
	lost3 := line("PAY-3", "2026-11-15", "40.00", "Dispute lost", "")
	lost1 := line("PAY-1", "2026-11-10", "650.00", "Dispute lost", "")
	nov1 := line("PAY-2", "2026-11-01", "30.00", "Customer asked", "Sam Ortiz")
	for _, tc := range []struct {
		name string
		in   func(string) bool
		want [][]string
	}{
		{"everything", nil, [][]string{head, dec6, back1, back3, lost3, lost1, nov1}},
		{"both back and nothing lost", func(day string) bool { return day >= "2026-11-20" },
			[][]string{head, dec6, back1, back3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantRows(t, refundsTable(r, givenRows(r.refunds, tc.in)), tc.want)
		})
	}
}

// Every reason a refund kept in BillCycle may have, which its import file
// takes each of, has words in refunds.csv, so that none is written there
// with no reason when nobody wrote a note with it.
func TestEveryRefundReasonHasWords(t *testing.T) {
	f, ok := reflect.TypeFor[importfile.Refund]().FieldByName("Reason")
	if !ok {
		t.Fatal("an import file's refund has no reason")
	}
	reasons := strings.Fields(f.Tag.Get("words"))
	if len(reasons) == 0 {
		t.Fatal("an import file's refund may have no reason")
	}
	for _, reason := range reasons {
		if (wording{}).refundReason(reason) == "" {
			t.Errorf("refunds.csv has no words for %s", reason)
		}
	}
}

// Subscriptions are written in their list's columns: one cancelled as
// Cancelled, with no next run and the day it ends; one autopay charges as
// charged; and a paused one's next run the run it resumes with.
func TestSubscriptionsTable(t *testing.T) {
	cancelledAt := time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)
	r := &records{
		today: "2026-12-08", zone: newYork(t),
		customer: map[uint64]*models.Customer{1: {Name: "Copperline Logistics"}},
		subscriptions: []models.Subscription{
			{CustomerID: 1, Name: "Fleet hosting", Status: "active", Currency: "USD", EveryCount: 2, EveryUnit: "weeks",
				StartsOn: "2024-02-15", NextRunOn: of("2026-12-15"), Amount: 145000, ChargeItself: true},
			{CustomerID: 1, Name: "IT", Status: "active", Currency: "USD", EveryCount: 1, EveryUnit: "months",
				StartsOn: "2024-02-01", NextRunOn: of("2027-01-01"), Amount: 1000, CancelledAt: &cancelledAt,
				CancelEndsOn: of("2026-12-31")},
			{CustomerID: 1, Name: "Site", Status: "paused", Currency: "USD", EveryCount: 1, EveryUnit: "months",
				OnDay: 1, StartsOn: "2023-02-01", NextRunOn: of("2026-11-01"), PausedUntil: of("2027-01-01"), Amount: 12000},
			{CustomerID: 1, Name: "Old", Status: "ended", Currency: "USD", EveryCount: 1, EveryUnit: "years",
				StartsOn: "2020-01-01", EndsOn: of("2025-12-31"), Amount: 100},
		},
	}
	wantRows(t, subscriptionsTable(r), [][]string{
		{"Customer", "Subscription", "How often", "Currency", "Amount", "Starts", "Next run", "Ends", "Autopay",
			"Status"},
		{"Copperline Logistics", "Fleet hosting", "every 2 weeks", "USD", "1450.00", "2024-02-15", "2026-12-15", "",
			"Charged by autopay", "Active"},
		{"Copperline Logistics", "IT", "a month", "USD", "10.00", "2024-02-01", "", "2026-12-31", "Emailed to pay",
			"Cancelled"},
		{"Copperline Logistics", "Site", "a month", "USD", "120.00", "2023-02-01", "2027-01-01", "", "Emailed to pay",
			"Paused"},
		{"Copperline Logistics", "Old", "a year", "USD", "1.00", "2020-01-01", "", "2025-12-31", "Emailed to pay",
			"Ended"},
	})
}

// Quotes, credit notes, products, projects and time are written in their
// lists' columns, each amount beside its currency and each day as kept.
func TestTheOtherTables(t *testing.T) {
	sent := time.Date(2026, 12, 3, 2, 0, 0, 0, time.UTC)
	archived := time.Date(2026, 11, 30, 23, 0, 0, 0, time.UTC)
	r := &records{
		today: "2026-12-08", zone: newYork(t),
		staff:    map[uint64]string{3: "Alex Rivera"},
		customer: map[uint64]*models.Customer{1: {Name: "Harbor & Pine Dental"}},
		invoice:  map[uint64]*models.Invoice{5: {Number: of("INV-5")}},
		quotes: []models.Quote{
			{Number: "QUO-1", CustomerID: 1, Status: models.QuotePending, Title: "Refresh", IssuedOn: "2026-12-02",
				ValidUntil: "2026-12-07", Currency: "USD", Total: 130820, SentAt: &sent},
			{Number: "QUO-2", CustomerID: 1, Status: models.QuoteDraft, IssuedOn: "2026-12-03", ValidUntil: "2027-01-02",
				Currency: "USD", Total: 100000, MonthlyTotal: 19500},
		},
		creditNotes: []models.CreditNote{
			{Number: "CN-1", CustomerID: 1, InvoiceID: of(uint64(5)), IssuedOn: "2026-12-04", Currency: "USD", Amount: 10000,
				TaxTotal: 550, Total: 10550, Unused: 10550, Status: "open", Reason: "-1 day of work"},
		},
		products: []models.Product{
			{Name: "Workstation", SKU: "HW-WS", Kind: "product", Unit: "each", Taxable: true, Currency: "USD",
				Price: 62000, Description: "Set up and delivered."},
			{Name: "Old service", Kind: "service", Currency: "EUR", Price: 9500, ArchivedAt: &archived},
		},
		projects: []models.Project{
			{ID: 1, Name: "Portal", CustomerID: of(uint64(1)), Billing: "hourly", Currency: "USD", Rate: 13500,
				BudgetMinutes: of(3600), StartedOn: "2026-10-05", DueOn: "2027-01-29", LeadID: of(uint64(3)),
				Status: "active"},
			{ID: 2, Name: "Billing move", Billing: "internal", Currency: "USD", StartedOn: "2026-11-23", Status: "done"},
		},
		tasks: map[uint64]string{8: "Sign-in"},
		entries: []models.TimeEntry{
			{StaffID: 3, ProjectID: of(uint64(1)), TaskID: of(uint64(8)), WorkedOn: "2026-12-04", Minutes: 90,
				Billable: true, InvoiceID: of(uint64(5)), Note: "Forms"},
			{StaffID: 4, ProjectID: of(uint64(9)), WorkedOn: "2026-12-03", Minutes: 20},
			{StaffID: 3, WorkedOn: "2026-12-02", Minutes: 600},
		},
	}
	r.project = map[uint64]*models.Project{1: &r.projects[0], 2: &r.projects[1]}
	wantRows(t, quotesTable(r), [][]string{
		{"Quote", "Title", "Customer", "Quote date", "Sent", "Valid until", "Currency", "One-time", "Monthly", "Status"},
		{"QUO-1", "Refresh", "Harbor & Pine Dental", "2026-12-02", "2026-12-02", "2026-12-07", "USD", "1308.20", "",
			"Expired"},
		{"QUO-2", "", "Harbor & Pine Dental", "2026-12-03", "", "2027-01-02", "USD", "1000.00", "195.00", "Draft"},
	})
	wantRows(t, creditNotesTable("credit-notes.csv", r, r.creditNotes), [][]string{
		{"Credit note", "Customer", "Issued", "Invoice", "Currency", "Subtotal", "Tax", "Total", "Unused", "Status",
			"Reason"},
		{"CN-1", "Harbor & Pine Dental", "2026-12-04", "INV-5", "USD", "100.00", "5.50", "105.50", "105.50", "Open",
			"-1 day of work"},
	})
	wantRows(t, productsTable(r), [][]string{
		{"Product", "SKU", "Kind", "Unit", "Taxable", "Currency", "Price", "Description", "Archived"},
		{"Workstation", "HW-WS", "Product", "each", "Yes", "USD", "620.00", "Set up and delivered.", ""},
		{"Old service", "", "Service", "", "No", "EUR", "95.00", "", "2026-11-30"},
	})
	wantRows(t, projectsTable(r), [][]string{
		{"Project", "Customer", "Billing", "Currency", "Rate", "Budget (hours)", "Started", "Due", "Lead", "Status",
			"Hours logged"},
		{"Portal", "Harbor & Pine Dental", "By the hour", "USD", "135.00", "60", "2026-10-05", "2027-01-29",
			"Alex Rivera", "Active", "1.5"},
		{"Billing move", "", "Internal, not billed", "USD", "", "", "2026-11-23", "", "", "Done", "0"},
	})
	wantRows(t, timeTable(r), [][]string{
		{"Date", "Who", "Customer", "Project", "Task", "Hours", "Billable", "Invoice", "Note"},
		{"2026-12-04", "Alex Rivera", "Harbor & Pine Dental", "Portal", "Sign-in", "1.5", "Yes", "INV-5", "Forms"},
		{"2026-12-03", "", "", "", "", "0.33", "No", "", ""},
		{"2026-12-02", "Alex Rivera", "", "", "", "10", "No", "", ""},
	})
}

// What a project holds in the custom fields on projects, which the import
// file has no place for, is kept in projects.csv instead: a column for each
// field, in the order Settings lists them, headed by its name, yes or no as
// the lists say them and the choices of a list one after another. A field
// on another kind of record has no column there.
func TestProjectsHoldTheirFields(t *testing.T) {
	r := &records{
		projects: []models.Project{
			{ID: 1, Name: "Portal", Billing: "fixed", Currency: "USD", StartedOn: "2026-10-05", Status: "active"},
			{ID: 2, Name: "Billing move", Billing: "internal", Currency: "USD", StartedOn: "2026-11-23", Status: "done"},
		},
		fields: []models.CustomField{
			{ID: 1, RecordKind: models.FieldOnProject, Name: "Site", Kind: models.FieldText},
			{ID: 2, RecordKind: models.FieldOnCustomer, Name: "PO number", Kind: models.FieldText},
			{ID: 3, RecordKind: models.FieldOnProject, Name: "Signed off", Kind: models.FieldYesNo},
			{ID: 4, RecordKind: models.FieldOnProject, Name: "Teams", Kind: models.FieldSeveralOf},
			{ID: 5, RecordKind: models.FieldOnProject, Name: "Approved", Kind: models.FieldYesNo},
		},
		values: map[held][]models.CustomValue{
			{models.FieldOnProject, 1}: {
				{FieldID: 1, Value: "Main office, 2nd floor"}, {FieldID: 3, Value: models.FieldYes},
				{FieldID: 4, Value: `["Design","Build"]`}, {FieldID: 5, Value: models.FieldNo},
			},
			{models.FieldOnCustomer, 1}: {{FieldID: 2, Value: "PO-7"}},
		},
	}
	wantRows(t, projectsTable(r), [][]string{
		{"Project", "Customer", "Billing", "Currency", "Rate", "Budget (hours)", "Started", "Due", "Lead", "Status",
			"Hours logged", "Site", "Signed off", "Teams", "Approved"},
		{"Portal", "", "Fixed price, in milestones", "USD", "", "", "2026-10-05", "", "", "Active", "0",
			"Main office, 2nd floor", "Yes", "Design, Build", "No"},
		{"Billing move", "", "Internal, not billed", "USD", "", "", "2026-11-23", "", "", "Done", "0", "", "", "", ""},
	})
}

// failing are a customers and a subscriptions service that fail at the
// question named, and may do something first.
type failing struct {
	at    string
	first func()
}

var errFailing = errors.New("failing")

func (f failing) answer(question string) error {
	if f.first != nil {
		f.first()
	}
	if f.at == question {
		return errFailing
	}
	return nil
}

func (f failing) BalancesIn(context.Context, *gorm.DB, []models.Customer) (map[uint64]customers.Balance, error) {
	return map[uint64]customers.Balance{}, f.answer("balances")
}

func (f failing) AutopayMethodsIn(context.Context, *gorm.DB, ...models.Customer,
) (map[uint64]models.PaymentMethod, error) {
	return map[uint64]models.PaymentMethod{}, f.answer("methods")
}

func (f failing) OfCustomersIn(context.Context, *gorm.DB, []uint64) (map[uint64]subscriptions.Shown, error) {
	return map[uint64]subscriptions.Shown{}, f.answer("subscriptions")
}

// What the lists show beside the customers is asked a batch of customers
// at a time, and an export that cannot ask it fails, as one does whose
// server begins to stop as it asks, before the next batch is asked.
func TestEverythingThatCannotAsk(t *testing.T) {
	for _, at := range []string{"balances", "methods", "subscriptions", "stopping"} {
		t.Run(at, func(t *testing.T) {
			s := service(t, 0)
			for i := range batch + 1 {
				c := models.Customer{
					Name: fmt.Sprintf("Customer %d", i), Slug: fmt.Sprintf("c-%d", i), NameKey: fmt.Sprintf("customer %d", i),
					EmailKey: fmt.Sprintf("c%d@northwind.example", i), Currency: "USD", Since: "2026-12-01",
					CreatedAt: clock, UpdatedAt: clock,
				}
				if err := s.db.Create(&c).Error; err != nil {
					t.Fatal(err)
				}
			}
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			f := failing{at: at}
			if at == "stopping" {
				f.first = stop
			}
			s.sources = Sources{Words: countries{}, Customers: f, Autopay: f, Subscriptions: f}
			err := s.everything(ctx, &models.Export{}, zip.NewWriter(io.Discard), &meter{s: s, id: 1})
			want := errFailing
			if at == "stopping" {
				want = context.Canceled
			}
			if !errors.Is(err, want) {
				t.Errorf("everything = %v, want %v", err, want)
			}
		})
	}
}

// A CSV file that cannot be written into the export's file says so: as its
// rows are written, as the file after it is begun, and once the server is
// stopping, before it is begun.
func TestWriteTableThatCannotWrite(t *testing.T) {
	s := service(t, 0)
	z := zip.NewWriter(&broken{})
	m := &meter{s: s, id: 1}
	// Words a hash long, which no compression makes much shorter, enough of
	// them to be written out before the file ends.
	sum := sha256.Sum256([]byte("seed"))
	words := hex.EncodeToString(sum[:])
	noisy := table{name: "noisy.csv", head: []string{"Words"}, n: 4000, row: func(i int) []string {
		next := sha256.Sum256([]byte(words + strconv.Itoa(i)))
		return []string{hex.EncodeToString(next[:])}
	}}
	if err := s.writeTable(t.Context(), z, noisy, m); !errors.Is(err, errBroken) {
		t.Errorf("writing the rows = %v", err)
	}
	if err := s.writeTable(t.Context(), z, table{name: "next.csv"}, m); !errors.Is(err, errBroken) {
		t.Errorf("beginning the next file = %v", err)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if err := s.writeTable(ctx, zip.NewWriter(io.Discard), table{name: "late.csv"}, m); !errors.Is(err, context.Canceled) {
		t.Errorf("writing once stopping = %v", err)
	}
}

// The records are looked up by their IDs: a send counts only for a draft
// still waiting to go, why a payment failed only for one that failed, and
// a late fee removed as one added, in its place among its invoice's.
func TestIndex(t *testing.T) {
	failedAt := time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)
	r := &records{
		invoices: []models.Invoice{
			{ID: 1, Status: models.InvoiceDraft}, {ID: 2, Status: models.InvoiceDraft}, {ID: 3, Status: models.InvoiceDue},
		},
		payments: []models.Payment{{ID: 7, Status: models.PaymentFailed}, {ID: 8, Status: models.PaymentSucceeded}},
	}
	r.index(&read{
		staff: []models.Staff{{ID: 3, Name: "Alex Rivera"}},
		sends: []models.ScheduledSend{
			{InvoiceID: 1}, {InvoiceID: 2, FailedAt: &failedAt}, {InvoiceID: 3}, {InvoiceID: 4},
		},
		tries: []models.PaymentTry{
			{PaymentID: of(uint64(7)), FailureMessage: "Declined"}, {PaymentID: of(uint64(8)), FailureMessage: "Late"},
			{PaymentID: of(uint64(9)), FailureMessage: "Gone"},
		},
		tasks: []models.ProjectTask{{ID: 5, Name: "Wiring"}},
		fees: []models.LateFee{
			{ID: 1, InvoiceID: 3, FeeNo: 1, RemovedAt: &failedAt}, {ID: 2, InvoiceID: 3, FeeNo: 2},
		},
	})
	if !maps.Equal(r.scheduled, map[uint64]bool{1: true}) {
		t.Errorf("scheduled = %v", r.scheduled)
	}
	if !maps.Equal(r.failures, map[uint64]string{7: "Declined"}) {
		t.Errorf("failures = %v", r.failures)
	}
	if added := r.feesAdded[3]; len(added) != 2 || added[0].ID != 1 || added[1].ID != 2 {
		t.Errorf("late fees added: %v", added)
	}
	if r.staff[3] != "Alex Rivera" || r.tasks[5] != "Wiring" || r.invoiceNumber(of(uint64(4))) != "" ||
		r.customerName(nil) != "" || r.customerName(of(uint64(1))) != "" || r.day(nil) != "" {
		t.Errorf("the records are not looked up by their IDs: %+v", r)
	}
}
