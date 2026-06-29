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

package documents

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
)

// receipt is Copperline Logistics' check to the studio, shared between two
// invoices as the drawing's Record a payment shares one: the first paid in
// full, half of the second.
func receipt() Receipt {
	return Receipt{
		Business: models.SentBusiness{
			Name: "Larkspur Studio", Address: "12 Church Street, Suite 4\nBurlington, VT 05401", Email: "accounts@larkspur.example",
			Phone: "(802) 555-0142", DateFormat: "month_day_year",
		},
		Customer: models.SentCustomer{Name: "Copperline Logistics", Contact: "Marcus Bell", City: "Rutland", Region: "VT", Email: "ap@copperline.example"},
		Language: "en",
		Payment: models.Payment{
			Number: "PAY-2026-0415", Status: models.PaymentSucceeded, Method: models.MethodCheck, Reference: "10482",
			Amount: 292500, Currency: "USD", ReceivedOn: "2026-12-06", CreatedAt: time.Date(2026, 12, 6, 16, 20, 0, 0, time.UTC),
		},
		Lines: []ReceiptLine{
			{Number: "INV-2026-0358", Title: "Fleet dashboard hosting", Total: 147500, Paid: 147500},
			{Number: "INV-2026-0402", Title: "Route planning, November", Total: 290000, Paid: 145000, Left: 145000},
		},
	}
}

// receiptPages is r laid out on its pages, as Receipt draws them.
func receiptPages(t *testing.T, r Receipt, opt Options) []page {
	t.Helper()
	sh, pp := service(t).receiptLayout(r, opt)
	return sh.paginate(pp)
}

func TestReceipt(t *testing.T) {
	f, err := service(t).Receipt(receipt(), stamped)
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "RCT-2026-0415 Copperline Logistics.pdf" || f.Pages != 1 || !bytes.HasPrefix(f.Data, []byte("%PDF-")) ||
		!bytes.Contains(f.Data, []byte("/Title <"+pdfString("Receipt RCT-2026-0415")+">")) {
		t.Errorf("the receipt is %q, %d pages", f.Name, f.Pages)
	}

	pages := receiptPages(t, receipt(), stamped)
	got := saidOn(pages)
	for _, want := range [][]string{
		{"Receipt", "Receipt", "RCT-2026-0415", "Date", "Dec 6, 2026", "Payment", "PAY-2026-0415"},
		{"Received from", "Copperline Logistics", "Marcus Bell", "Rutland, VT", "ap@copperline.example"},
		{"Paid with", "Check 10482", "Received Dec 6, 2026"},
		{"Invoice", "Invoice total", "Paid now", "Left to pay"},
		// Each invoice with what it was for, its total, what this paid of
		// it, and what was left on it.
		{"INV-2026-0358", "Fleet dashboard hosting", "$1,475.00", "$1,475.00", "$0.00"},
		{"INV-2026-0402", "Route planning, November", "$2,900.00", "$1,450.00", "$1,450.00"},
		{"Paid to invoices", "$2,925.00", "Fee", "None", "Total paid", "$2,925.00"},
		// The check's number is said with the check, and not again.
		{"Payment", "Paid by check on December 6, 2026.", "Questions", "accounts@larkspur.example · (802) 555-0142"},
		{"Larkspur Studio · Receipt RCT-2026-0415 · Page 1 of 1"},
	} {
		if !follows(got, want...) {
			t.Errorf("the receipt does not say %q in\n%q", want, got)
		}
	}
	if slices.Contains(got, "Reference") {
		t.Errorf("a check's receipt names its number twice: %q", got)
	}
	paid, _ := stampFiles.ReadFile("stamps/paid.png")
	if s := pages[0].stamps; len(s) != 1 || s[0].word != "PAID" || !bytes.Equal(s[0].art, paid) {
		t.Errorf("the receipt is stamped %+v", s)
	}
}

// A payment that came to more than its invoices took says what of it was
// kept as account credit, among the totals and in a note of its own, and one
// that went to no invoice at all has no table of invoices, nor a line of what
// went to them, and says all of it was.
func TestReceiptsOfAccountCredit(t *testing.T) {
	r := receipt()
	r.Payment.Amount = 300000
	got := saidOn(receiptPages(t, r, stamped))
	for _, want := range [][]string{
		{"Paid to invoices", "$2,925.00", "Kept as account credit", "$75.00", "Fee", "None", "Total paid", "$3,000.00"},
		// The note's two lines, as the column it is in breaks it.
		{"Payment", "Paid by check on December 6, 2026.", "Account credit",
			"$75.00 of this payment is kept as credit on your", "account, and comes off your next invoice on its own.",
			"Questions"},
	} {
		if !follows(got, want...) {
			t.Errorf("the receipt does not say %q in\n%q", want, got)
		}
	}

	r.Payment.Amount, r.Lines = 50000, nil
	got = saidOn(receiptPages(t, r, stamped))
	for _, want := range [][]string{
		{"Paid with", "Check 10482", "Received Dec 6, 2026", "Kept as account credit", "$500.00", "Fee", "None",
			"Total paid", "$500.00"},
		{"Account credit", "All of this payment is kept as credit on your account,",
			"and comes off your next invoice on its own."},
	} {
		if !follows(got, want...) {
			t.Errorf("the receipt of no invoice does not say %q in\n%q", want, got)
		}
	}
	if slices.Contains(got, "Paid to invoices") || slices.Contains(got, "Invoice total") {
		t.Errorf("the receipt of no invoice has a table of them: %q", got)
	}
}

// What of a payment staff marked to give back as they recorded it is said
// as that, in the totals and the note, in place of account credit; and so is
// all of a payment that went to no invoice.
func TestReceiptsOfMoneyToGiveBack(t *testing.T) {
	r := receipt()
	r.Payment.Amount, r.Payment.LeftOver = 300000, models.LeftGiveBack
	got := saidOn(receiptPages(t, r, stamped))
	for _, want := range [][]string{
		{"Paid to invoices", "$2,925.00", "To be given back", "$75.00", "Fee", "None", "Total paid", "$3,000.00"},
		{"Payment", "Paid by check on December 6, 2026.", "Refund", "$75.00 of this payment is more than was owed, and is",
			"to be given back to you.", "Questions"},
	} {
		if !follows(got, want...) {
			t.Errorf("the receipt does not say %q in\n%q", want, got)
		}
	}
	if slices.Contains(got, "Kept as account credit") || slices.Contains(got, "Account credit") {
		t.Errorf("the receipt of money to give back says it is credit: %q", got)
	}

	r.Payment.Amount, r.Lines = 50000, nil
	got = saidOn(receiptPages(t, r, stamped))
	for _, want := range [][]string{
		{"Paid with", "Check 10482", "Received Dec 6, 2026", "To be given back", "$500.00", "Fee", "None",
			"Total paid", "$500.00"},
		{"Refund", "All of this payment is to be given back to you.", "Questions"},
	} {
		if !follows(got, want...) {
			t.Errorf("the receipt of no invoice does not say %q in\n%q", want, got)
		}
	}
}

// Each way a payment comes by hand says itself, and what staff wrote with it
// when its name does not say that already.
func TestReceiptsOfEachWay(t *testing.T) {
	tests := []struct {
		method, reference string
		want              []string
		reference2        bool
	}{
		{models.MethodTransfer, "From Newport Bank", []string{"Paid with", "Bank transfer", "Received Dec 6, 2026"}, true},
		{models.MethodCash, "", []string{"Paid with", "Cash", "Received Dec 6, 2026"}, false},
		{models.MethodOther, "Wise", []string{"Paid with", "Wise", "Received Dec 6, 2026"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.method, func(t *testing.T) {
			r := receipt()
			r.Payment.Method, r.Payment.Reference = tt.method, tt.reference
			got := saidOn(receiptPages(t, r, stamped))
			if !follows(got, tt.want...) {
				t.Errorf("the receipt does not say %q in\n%q", tt.want, got)
			}
			note := map[string]string{
				models.MethodTransfer: "Paid by bank transfer on December 6, 2026.",
				models.MethodCash:     "Paid in cash on December 6, 2026.",
				models.MethodOther:    "Paid on December 6, 2026.",
			}[tt.method]
			if !follows(got, "Payment", note) {
				t.Errorf("the receipt's payment note is not %q in\n%q", note, got)
			}
			if has := follows(got, "Reference", tt.reference); has != tt.reference2 {
				t.Errorf("the receipt's reference is said: %v, want %v, in\n%q", has, tt.reference2, got)
			}
		})
	}
}

// A card's receipt says the card, that it was paid online, and the day it
// was charged, the fee on a line of its own named by the terms it was charged
// by, what was charged in all, and the payment provider's reference for it,
// as the drawing's doc-receipt:card does.
func TestCardReceipt(t *testing.T) {
	card := func(rate int, fixed, fee int64, provider string) Receipt {
		r := receipt()
		r.Payment.Method, r.Payment.Reference, r.Payment.CardBrand, r.Payment.Last4 = models.MethodCard, "", "visa", "4242"
		r.Payment.Fee, r.Payment.FeeRate, r.Payment.FeeFixed = fee, rate, fixed
		r.Payment.Provider, r.Payment.ProviderPayment = provider, "pi_3Qd1h7o4cp7304"
		return r
	}
	tests := []struct {
		name string
		r    Receipt
		want [][]string
	}{
		{"a fee of a percent", card(3000, 0, 8775, "stripe"), [][]string{
			{"Paid with", "Visa ••4242", "Paid online", "Charged Dec 6, 2026", "Invoice"},
			{"Paid to invoices", "$2,925.00", "Card processing fee, 3%", "$87.75", "Total charged", "$3,012.75"},
			{"Payment", "Paid with Visa ••4242 on December 6, 2026.", "Reference", "Stripe payment pi_3Qd1h7o4cp7304"},
		}},
		{"a fee of a percent and a fixed part", card(2900, 30, 8513, "stripe"), [][]string{
			// The sums' column is narrow, and the longer name wraps in it.
			{"Card processing fee, 2.9% +", "$0.30", "$85.13", "Total charged", "$3,010.13"},
		}},
		{"a fee of a fixed part", card(0, 50, 50, "stripe"), [][]string{
			{"Card processing fee, $0.50", "$0.50", "Total charged", "$2,925.50"},
		}},
		{"a fee whose terms were not kept", card(0, 0, 100, "stripe"), [][]string{
			{"Card processing fee", "$1.00", "Total charged", "$2,926.00"},
		}},
		{"no fee", card(0, 0, 0, "stripe"), [][]string{
			{"Paid to invoices", "$2,925.00", "Fee", "None", "Total charged", "$2,925.00"},
		}},
		{"the development stand-in", card(3000, 0, 8775, "dev"), [][]string{
			{"Reference", "Test payment pi_3Qd1h7o4cp7304"},
		}},
		{"a provider with no words of its own", card(3000, 0, 8775, "acme"), [][]string{
			{"Reference", "Payment pi_3Qd1h7o4cp7304"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.r.Payment.Amount = 292500
			got := saidOn(receiptPages(t, tt.r, stamped))
			for _, want := range tt.want {
				if !follows(got, want...) {
					t.Errorf("the receipt does not say %q in\n%q", want, got)
				}
			}
		})
	}
}

// A PayPal payment's receipt names PayPal and the account it came from, and
// the day it was paid online; its fee is PayPal's, on a line of its own, and
// its reference is PayPal's capture, as the drawing's doc-receipt:paypal has
// them. One whose account PayPal never named says PayPal alone.
func TestPayPalReceipt(t *testing.T) {
	paypal := func(payer, provider string, fee int64) Receipt {
		r := receipt()
		r.Payment.Method, r.Payment.Reference, r.Payment.PayerEmail = models.MethodPayPal, "", payer
		r.Payment.Fee, r.Payment.FeeRate = fee, 3500
		r.Payment.Provider, r.Payment.ProviderPayment, r.Payment.ProviderCharge = provider, "5O190127TN364715T",
			"7KX40912TB3385519"
		return r
	}
	tests := []struct {
		name string
		r    Receipt
		want [][]string
	}{
		{"PayPal's", paypal("ap@copperline.example", "paypal", 10238), [][]string{
			{"Paid with", "PayPal", "ap@copperline.example", "Paid online on Dec 6, 2026", "Invoice"},
			{"Paid to invoices", "$2,925.00", "PayPal processing fee, 3.5%", "$102.38", "Total charged", "$3,027.38"},
			// The note is long, and wraps.
			{"Payment", "Paid with PayPal on December 6, 2026, from the", "PayPal account ap@copperline.example.",
				"Reference", "PayPal capture 7KX40912TB3385519"},
		}},
		{"no account named, and no fee", paypal("", "paypal", 0), [][]string{
			{"Paid with", "PayPal", "Paid online on Dec 6, 2026", "Invoice"},
			{"Fee", "None", "Total charged", "$2,925.00"},
			{"Payment", "Paid with PayPal on December 6, 2026.", "Reference", "PayPal capture 7KX40912TB3385519"},
		}},
		{"a fee whose terms were not kept", func() Receipt {
			r := paypal("ap@copperline.example", "paypal", 100)
			r.Payment.FeeRate = 0
			return r
		}(), [][]string{{"PayPal processing fee", "$1.00", "Total charged", "$2,926.00"}}},
		{"the development stand-in", paypal("ap@copperline.example", "dev_paypal", 0), [][]string{
			{"Reference", "Test PayPal capture 7KX40912TB3385519"},
		}},
		{"no capture kept", func() Receipt {
			r := paypal("ap@copperline.example", "paypal", 0)
			r.Payment.ProviderCharge = ""
			return r
		}(), [][]string{{"Reference", "PayPal capture 5O190127TN364715T"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.r.Payment.Amount = 292500
			got := saidOn(receiptPages(t, tt.r, stamped))
			for _, want := range tt.want {
				if !follows(got, want...) {
					t.Errorf("the receipt does not say %q in\n%q", want, got)
				}
			}
			if slices.Contains(got, "Paid online") {
				t.Errorf("the receipt says it was paid online twice, in\n%q", got)
			}
		})
	}
}

// A bank account's receipt names the bank, says it was paid online, the day
// it started and the day it cleared, which is the receipt's date, and that
// bank payments carry no fee, as the drawing's doc-receipt:bank does. One
// drawn before it cleared, which BillCycle never gives, would say only the
// day it started.
func TestBankAccountReceipt(t *testing.T) {
	bank := func(cleared string) Receipt {
		r := receipt()
		r.Payment.Method, r.Payment.Reference, r.Payment.BankName, r.Payment.Last4 = models.MethodBankAccount, "",
			"Ledyard Bank", "3307"
		r.Payment.Provider, r.Payment.ProviderPayment = "stripe", "pi_3Q1yxw7eeqkmyj"
		r.Payment.ReceivedOn, r.Payment.ClearedOn = "2026-12-02", cleared
		return r
	}
	got := saidOn(receiptPages(t, bank("2026-12-06"), stamped))
	for _, want := range [][]string{
		{"Receipt", "RCT-2026-0415", "Date", "Dec 6, 2026", "Payment", "PAY-2026-0415"},
		{"Paid with", "Ledyard Bank ••3307", "Paid online", "Started Dec 2, 2026", "Cleared Dec 6, 2026", "Invoice"},
		{"Paid to invoices", "$2,925.00", "Fee", "None on bank payments", "Total paid", "$2,925.00"},
		{"Reference", "Stripe payment pi_3Q1yxw7eeqkmyj"},
	} {
		if !follows(got, want...) {
			t.Errorf("the receipt does not say %q in\n%q", want, got)
		}
	}
	if all := strings.Join(got, " "); !strings.Contains(all, "Payment Paid from Ledyard Bank ••3307 on December 2, "+
		"2026, and cleared by your bank on December 6, 2026. Bank payments carry no fee. Reference") {
		t.Errorf("the receipt's note is not in %q", all)
	}

	got = saidOn(receiptPages(t, bank(""), stamped))
	for _, want := range [][]string{
		{"Date", "Dec 2, 2026"},
		{"Paid with", "Ledyard Bank ••3307", "Paid online", "Started Dec 2, 2026", "Invoice"},
	} {
		if !follows(got, want...) {
			t.Errorf("the receipt before it cleared does not say %q in\n%q", want, got)
		}
	}
	if all := strings.Join(got, " "); !strings.Contains(all, "Paid from Ledyard Bank ••3307 on December 2, 2026. "+
		"Reference") {
		t.Errorf("the note before it cleared is not in %q", all)
	}
}

// A receipt of a customer whose processing fees are waived says nothing of a
// fee the payment did not carry, whichever way it was paid: no fee of none,
// and nothing of bank payments carrying none. A fee a payment carried from
// before the waiver is said as it was charged.
func TestReceiptOfAWaivedCustomer(t *testing.T) {
	waived := func(method string, fee int64, cleared string) Receipt {
		r := receipt()
		r.FeesOff = true
		r.Payment.Method, r.Payment.Fee, r.Payment.ClearedOn = method, fee, cleared
		if method == models.MethodBankAccount {
			r.Payment.Reference, r.Payment.BankName, r.Payment.Last4 = "", "Ledyard Bank", "3307"
			r.Payment.Provider, r.Payment.ProviderPayment, r.Payment.ReceivedOn = "stripe", "pi_3Q1yxw7eeqkmyj", "2026-12-02"
		}
		return r
	}
	tests := []struct {
		name string
		r    Receipt
		want []string
		fee  bool
	}{
		{"by card", waived(models.MethodCard, 0, ""), []string{"Paid to invoices", "$2,925.00", "Total charged", "$2,925.00"},
			false},
		{"with PayPal", waived(models.MethodPayPal, 0, ""), []string{"Paid to invoices", "$2,925.00", "Total charged"}, false},
		{"by check", waived(models.MethodCheck, 0, ""), []string{"Paid to invoices", "$2,925.00", "Total paid"}, false},
		{"from a bank account", waived(models.MethodBankAccount, 0, "2026-12-06"),
			[]string{"Paid to invoices", "$2,925.00", "Total paid", "$2,925.00"}, false},
		{"by card before the waiver", waived(models.MethodCard, 8775, ""),
			[]string{"Paid to invoices", "$2,925.00", "Card processing fee", "$87.75", "Total charged", "$3,012.75"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.r.Payment.Amount = 292500
			got := saidOn(receiptPages(t, tt.r, stamped))
			if !follows(got, tt.want...) {
				t.Errorf("the receipt does not say %q in\n%q", tt.want, got)
			}
			all := strings.Join(got, " ")
			if strings.Contains(all, "Fee") || strings.Contains(all, "no fee") ||
				strings.Contains(all, "processing fee") != tt.fee {
				t.Errorf("the receipt speaks of a fee: %q", all)
			}
		})
	}
	got := strings.Join(saidOn(receiptPages(t, waived(models.MethodBankAccount, 0, "2026-12-06"), stamped)), " ")
	if !strings.Contains(got, "Payment Paid from Ledyard Bank ••3307 on December 2, 2026, and cleared by your bank on "+
		"December 6, 2026. Reference") {
		t.Errorf("the bank payment's note is not in %q", got)
	}
}

// A receipt in a language with no catalog is in English; one on paper
// Settings does not know is on Letter; one Settings does not stamp has no
// stamp; and an invoice with nothing it was for says its number alone.
func TestReceiptAsSettingsHaveIt(t *testing.T) {
	r := receipt()
	r.Language, r.Payment.Number = "fr", "P-0007"
	r.Lines = r.Lines[:1]
	r.Lines[0].Title = ""
	pages := receiptPages(t, r, Options{Paper: "legal"})
	got := saidOn(pages)
	for _, want := range [][]string{
		{"Receipt", "Receipt", "RCT-P-0007", "Date", "Dec 6, 2026", "Payment", "P-0007"},
		{"Left to pay", "INV-2026-0358", "$1,475.00"},
	} {
		if !follows(got, want...) {
			t.Errorf("the receipt does not say %q in\n%q", want, got)
		}
	}
	if len(pages[0].stamps) != 0 {
		t.Errorf("an unstamped receipt has %d stamps", len(pages[0].stamps))
	}
	if left := at(t, pages[0], "Larkspur Studio · Receipt RCT-P-0007 · Page 1 of 1"); left.x != sheetLeft {
		t.Errorf("on paper Settings does not know, the foot starts at %v", left.x)
	}
	f, err := service(t).Receipt(r, Options{})
	if err != nil || f.Name != "RCT-P-0007.pdf" {
		t.Errorf("Receipt = %v, %v", f, err)
	}
}

// A receipt whose PDF cannot be written says which.
func TestReceiptThatCannotBeDrawn(t *testing.T) {
	s, err := newService(fontFiles, wordFiles, cutStamp(t, "paid"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Receipt(receipt(), stamped); err == nil || !strings.Contains(err.Error(), "draw receipt RCT-2026-0415") {
		t.Errorf("Receipt = %v", err)
	}
}
