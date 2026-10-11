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
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/products"
	"github.com/billcycle/billcycle/services/projects"
)

// The import file leaves out what its import would refuse and BillCycle
// would not have kept, rather than the record holding it: what a payment,
// a credit note or a refund paid of an invoice the file does not carry, a
// refund of a payment it does not carry, and an answer that is not the
// one its quote stands on. What the history does not say is said as it
// can be: a subscription paused with no pause kept was paused once it
// started, and one ended with no end kept ended when it last changed. A
// late fee is the invoice's own, not a line of it, and names the rate its
// tax was charged at as the invoice's taxes do, whose subtotal and tax are
// their own: one whose price included its tax adds its price alone. The
// rule the invoice was sent under says no smallest fee where it had none.
func TestCarryingWhatIsOdd(t *testing.T) {
	s := service(t, 0)
	s.sources.Words = countries{}
	at := time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)
	r := &records{
		zone:      newYork(t),
		customers: []models.Customer{{ID: 1, Name: "Bluebird Bakery", Contact: "Rosa Bell", Currency: "USD"}},
		quotes: []models.Quote{
			{ID: 10, CustomerID: 1, Status: models.QuoteApproved, Currency: "USD"},
			{ID: 11, CustomerID: 1, Status: models.QuoteDeclined, Currency: "USD"},
		},
		subscriptions: []models.Subscription{
			{ID: 20, CustomerID: 1, Status: models.SubscriptionPaused, StartsOn: "2025-03-01", Currency: "USD"},
			{ID: 21, CustomerID: 1, Status: models.SubscriptionEnded, StartsOn: "2024-01-01", Currency: "USD", UpdatedAt: at},
		},
		invoices: []models.Invoice{
			// Its prices include the tax: 106.00, of which 6.00 is tax, and
			// a late fee of 25.00, of which 1.42 is.
			{ID: 30, CustomerID: 1, Status: models.InvoiceDue, Number: of("INV-1"), Currency: "USD", Subtotal: 10000,
				TaxTotal: 600, Total: 10600 + 2500, AmountFees: 2500, SentAs: &models.SentAs{
					LateFee: &models.SentLateFee{Rate: 2000, After: 30, Every: 30, Most: 12},
				}},
			{ID: 31, CustomerID: 1, Status: models.InvoiceDraft, QuoteID: of(uint64(10)),
				QuotePart: models.QuotePartDeposit, Currency: "USD"},
		},
		payments: []models.Payment{
			{ID: 40, CustomerID: 1, Status: models.PaymentSucceeded, Amount: 5000, Currency: "USD"},
			{ID: 41, CustomerID: 1, Status: models.PaymentFailed, Amount: 3000, Currency: "USD"},
		},
		refunds: []models.Refund{{ID: 50, PaymentID: 41, Amount: 1000}, {ID: 51, PaymentID: 40, Amount: 1000}},
		creditNotes: []models.CreditNote{{
			ID: 60, CustomerID: 1, InvoiceID: of(uint64(31)), Status: models.CreditNoteOpen, Currency: "USD",
			Amount: 2000, Total: 2000,
		}},
	}
	vermont := models.InvoiceTax{InvoiceID: 30, Kind: "state", Region: "VT", Name: "Vermont sales tax", Rate: 6000}
	r.index(&read{
		decisions: []models.QuoteDecision{{QuoteID: 11, Answer: models.QuoteApproved}},
		lines: []models.InvoiceLine{{
			InvoiceID: 30, LineNo: 1, Kind: models.LineItem, Quantity: 1000, UnitPrice: 10600, Amount: 10600,
			Taxable: true,
		}},
		taxes: []models.InvoiceTax{func() models.InvoiceTax { x := vermont; x.Base, x.Amount = 10000, 600; return x }()},
		fees: []models.LateFee{{
			InvoiceID: 30, FeeNo: 1, AddedOn: "2026-11-30", AddedAt: at, Amount: 2500, Tax: 142, Total: 2500,
			Taxes: []models.LateFeeTax{{Kind: "state", Region: "VT", Name: "Vermont sales tax", Rate: 6000, Amount: 142}},
		}},
		allocations: []models.PaymentAllocation{
			{PaymentID: 40, InvoiceID: 31, Amount: 1000}, {PaymentID: 40, InvoiceID: 30, Amount: 2000},
		},
		refundOffs: []models.RefundAllocation{
			{RefundID: 51, InvoiceID: 31, Amount: 500}, {RefundID: 51, InvoiceID: 30, Amount: 500},
		},
		noteShares: []models.CreditNoteAllocation{
			{CreditNoteID: 60, InvoiceID: 31, Amount: 700}, {CreditNoteID: 60, InvoiceID: 30, Amount: 1000},
		},
	})
	f := s.importFile(r, "test")

	t.Run("answers", func(t *testing.T) {
		for _, q := range f.Quotes {
			if q.Decision != nil {
				t.Errorf("%s stands on %+v", q.ID, q.Decision)
			}
		}
	})
	t.Run("history", func(t *testing.T) {
		if paused, ended := f.Subscriptions[0], f.Subscriptions[1]; paused.PausedOn != "2025-03-01" ||
			ended.EndedOn != "2026-12-01" {
			t.Errorf("paused on %q, ended on %q", paused.PausedOn, ended.EndedOn)
		}
	})
	t.Run("a late fee that included its tax, under a rule of a percent alone", func(t *testing.T) {
		if len(f.Invoices) != 1 {
			t.Fatalf("%d invoices carried", len(f.Invoices))
		}
		inv := f.Invoices[0]
		var bases []string
		for _, x := range inv.Taxes {
			bases = append(bases, x.TaxRate+" "+string(x.Base)+" "+string(x.Amount))
		}
		if !slices.Equal(bases, []string{"tax-1 100.00 6.00"}) || inv.Subtotal != "100.00" || inv.Tax != "6.00" ||
			inv.Total != "131.00" || len(inv.Lines) != 1 || len(f.TaxRates) != 1 {
			t.Errorf("INV-1 is %+v", inv)
		}
		want := []importfile.LateFee{{
			Number: 1, AddedOn: "2026-11-30", AddedAt: "2026-12-01T10:00:00-05:00", Amount: "25.00", Tax: "1.42",
			Taxes: []importfile.LateFeeTax{{TaxRate: "tax-1", Amount: "1.42"}}, Total: "25.00",
		}}
		if !reflect.DeepEqual(inv.LateFees, want) {
			t.Errorf("its late fees are %+v", inv.LateFees)
		}
		rule := importfile.LateFeeRule{Rate: "2", After: 30, Every: 30, Most: 12}
		if inv.LateFeeRule == nil || *inv.LateFeeRule != rule {
			t.Errorf("its rule is %+v", inv.LateFeeRule)
		}
	})
	t.Run("what paid what is not carried", func(t *testing.T) {
		if len(f.Payments) != 1 || len(f.Payments[0].Allocations) != 1 ||
			f.Payments[0].Allocations[0].Invoice != "invoice-30" {
			t.Errorf("payments: %+v", f.Payments)
		}
		if len(f.Refunds) != 1 || f.Refunds[0].ID != "refund-51" || len(f.Refunds[0].Allocations) != 1 ||
			f.Refunds[0].Allocations[0].Invoice != "invoice-30" {
			t.Errorf("refunds: %+v", f.Refunds)
		}
		if n := f.CreditNotes[0]; n.Invoice != "" || len(n.Allocations) != 1 || n.Allocations[0].Invoice != "invoice-30" {
			t.Errorf("credit notes: %+v", f.CreditNotes)
		}
	})
	t.Run("what it comes to", func(t *testing.T) {
		// INV-1 asks 131.00, of which 20.00 was paid, 5.00 of that
		// refunded, and 10.00 credited: 106.00 is left. Of the payment's
		// 50.00, 20.00 paid INV-1, and 5.00 of what was left refunded:
		// 25.00 is left. 10.00 of the credit note is.
		totals := f.Manifest.Totals
		if got := totals.Invoices["USD"]; got.Total != "131.00" || got.Outstanding != "106.00" || got.Open != 1 {
			t.Errorf("invoices: %+v", got)
		}
		if got := totals.Payments["USD"]; got.Amount != "50.00" || got.Unapplied != "25.00" {
			t.Errorf("payments: %+v", got)
		}
		if got := totals.CreditNotes["USD"]; got.Total != "20.00" || got.Unused != "10.00" {
			t.Errorf("credit notes: %+v", got)
		}
	})
}

// What of a payment's money that went to no invoice staff marked to give
// back is carried as what is left of it once refunds took theirs: 0.00
// once they took it all, as the payment's receipt still says it was to be
// given back. Money kept as account credit carries none.
func TestCarryingMoneyToGiveBack(t *testing.T) {
	s := service(t, 0)
	s.sources.Words = countries{}
	r := &records{
		zone:      newYork(t),
		customers: []models.Customer{{ID: 1, Name: "Bluebird Bakery", Contact: "Rosa Bell", Currency: "USD"}},
		payments: []models.Payment{
			{ID: 40, CustomerID: 1, Status: models.PaymentSucceeded, Amount: 5000, Unapplied: 5000, GiveBack: 5000,
				LeftOver: models.LeftGiveBack, Currency: "USD"},
			{ID: 41, CustomerID: 1, Status: models.PaymentRefunded, Amount: 3000, LeftOver: models.LeftGiveBack,
				Currency: "USD"},
			{ID: 42, CustomerID: 1, Status: models.PaymentSucceeded, Amount: 2000, Unapplied: 2000,
				LeftOver: models.LeftCredit, Currency: "USD"},
		},
		refunds: []models.Refund{{ID: 50, PaymentID: 41, Amount: 3000}},
	}
	r.index(&read{})
	f := s.importFile(r, "test")
	var got []string
	for _, p := range f.Payments {
		got = append(got, p.ID+" "+string(p.GiveBack))
	}
	if want := []string{"payment-40 50.00", "payment-41 0.00", "payment-42 "}; !slices.Equal(got, want) {
		t.Errorf("given back: %q, want %q", got, want)
	}
}

// A custom field on projects is not carried, as the file has no place for
// what projects hold in it. A field required only while a customer's
// yes-or-no field says yes names that field; one whose condition names no
// such field, which BillCycle then asks for on no record, comes as not
// required rather than required on every record.
func TestCarryingFields(t *testing.T) {
	s := service(t, 0)
	r := &records{zone: newYork(t), fields: []models.CustomField{
		{ID: 1, RecordKind: models.FieldOnCustomer, Name: "PO required", Kind: models.FieldYesNo},
		{ID: 2, RecordKind: models.FieldOnInvoice, Name: "PO number", Kind: models.FieldText, Required: true,
			RequiredWhenID: of(uint64(1))},
		{ID: 3, RecordKind: models.FieldOnProject, Name: "Site", Kind: models.FieldText},
		{ID: 4, RecordKind: models.FieldOnInvoice, Name: "Cost centre", Kind: models.FieldText, Required: true,
			RequiredWhenID: of(uint64(99))},
		{ID: 5, RecordKind: models.FieldOnQuote, Name: "Reference", Kind: models.FieldText, Required: true,
			RequiredWhenID: of(uint64(3))},
		{ID: 6, RecordKind: models.FieldOnPayment, Name: "Slip", Kind: models.FieldText, Required: true},
	}}
	r.index(&read{values: []models.CustomValue{{FieldID: 3, RecordID: 1, Value: "Main office"}}})
	type carried struct {
		id, when string
		required bool
	}
	var got []carried
	for _, f := range s.importFile(r, "test").CustomFields {
		got = append(got, carried{f.ID, f.RequiredWhen, f.Required})
	}
	if want := []carried{
		{"field-1", "", false}, {"field-2", "field-1", true}, {"field-4", "", false}, {"field-5", "", false},
		{"field-6", "", true},
	}; !slices.Equal(got, want) {
		t.Errorf("carried %+v, want %+v", got, want)
	}
}

// An import file that cannot be written into the export's file says so:
// once the server is stopping, before it is begun; as it is begun, the
// file before it held back; and as it is written.
func TestWriteImportFileThatCannotWrite(t *testing.T) {
	s := service(t, 0)
	m := &meter{s: s, id: 1}
	// Customers named by hashes, which no compression makes much shorter,
	// enough of them to be written out before the file ends.
	f := &importfile.File{}
	sum := sha256.Sum256([]byte("seed"))
	for range 400 {
		sum = sha256.Sum256(sum[:])
		f.Customers = append(f.Customers, importfile.Customer{Name: hex.EncodeToString(sum[:])})
	}

	ctx, stop := context.WithCancel(t.Context())
	stop()
	if err := s.writeImportFile(ctx, zip.NewWriter(io.Discard), f, m); !errors.Is(err, context.Canceled) {
		t.Errorf("writing once stopping = %v", err)
	}

	z := zip.NewWriter(&broken{})
	before, err := z.CreateHeader(&zip.FileHeader{Name: "before.csv", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := before.Write(make([]byte, 8<<10)); !errors.Is(err, errBroken) {
		t.Fatalf("writing the file before = %v", err)
	}
	if err := s.writeImportFile(t.Context(), z, f, m); !errors.Is(err, errBroken) {
		t.Errorf("beginning it = %v", err)
	}

	if err := s.writeImportFile(t.Context(), zip.NewWriter(&broken{}), f, m); !errors.Is(err, errBroken) {
		t.Errorf("writing it = %v", err)
	}
}

// Each value BillCycle keeps in what the import file writes as one of a
// list is one its import takes, as the export writes it: the same, or
// mapped to another on purpose, or left out with its record, each as
// listed here. A field the file has, of one of a list, that is not listed
// here fails, as does a value the models hold whose export the import
// would refuse.
func TestEveryValueKeptIsOneTheImportTakes(t *testing.T) {
	// as is a value written as it is kept.
	as := func(v string) []string { return []string{v} }
	tests := []struct {
		// field is the file's type and its field, as importfile names them.
		field string
		// kept are the values the models hold there.
		kept []string
		// written are what the export writes of a value kept: none when the
		// record holding it is left out.
		written func(kept string) []string
	}{
		{"Person.Role", []string{models.MemberOwner, models.MemberPays, models.MemberQuotes, models.MemberEmail}, as},
		{"Product.Kind", products.Kinds(), as},
		// A field on projects has no place in the file, which has none for
		// what projects hold in it: projects.csv keeps those.
		{"CustomField.Record", customfields.Records(), func(v string) []string {
			if !fieldCarried(v) {
				return nil
			}
			return as(v)
		}},
		{"CustomField.Kind", customfields.Kinds(), as},
		{"Invoice.Status", []string{models.InvoiceDraft, models.InvoiceDue, models.InvoicePaid, models.InvoiceVoid}, as},
		{"Line.Kind", []string{models.LineItem, models.LineDiscount}, as},
		{"Payment.Method", append(slices.Clone(models.MethodsByHand), models.MethodCard, models.MethodBankAccount,
			models.MethodPayPal), as},
		// A payment still clearing, or one that failed, brought no money and
		// is left out; any other stands as its refunds leave it, a disputed
		// one too: none, some or all of it given back, and its card fee
		// with it, or kept.
		{"Payment.Status", []string{
			models.PaymentPending, models.PaymentSucceeded, models.PaymentFailed, models.PaymentRefunded,
			models.PaymentPartRefunded, models.PaymentDisputed,
		}, func(v string) []string {
			if !paymentCarried(v) {
				return nil
			}
			return []string{
				paymentStatus(10000, 300, 0, 0), paymentStatus(10000, 300, 2500, 75),
				paymentStatus(10000, 300, 10000, 0), paymentStatus(10000, 300, 10000, 300),
			}
		}},
		{"CreditNote.Status", []string{
			models.CreditNoteOpen, models.CreditNoteApplied, models.CreditNoteRefunded, models.CreditNoteVoid,
		}, as},
		// A quote past its day is kept pending: expired is how it is shown,
		// worked out from the day it is valid until, and never kept.
		{"Quote.Status", []string{models.QuoteDraft, models.QuotePending, models.QuoteApproved, models.QuoteDeclined}, as},
		// A deposit asked for has no place in the file: the quote bills its
		// one-time lines whole.
		{"Quote.OneTimeAs", []string{
			models.QuoteOnceDeposit, models.QuoteOnceInvoice, models.QuoteOnceLater, models.QuoteOnceSubscription,
		}, func(v string) []string { return as(oneTimeAs(v)) }},
		{"Quote.MonthlyAs", []string{models.QuoteMonthlyAdd, models.QuoteMonthlyOwn}, as},
		{"Decision.CameThrough", []string{models.QuoteThroughLink, models.QuoteThroughPortal, models.QuoteThroughStaff}, as},
		// An answer through a link or the portal was given as neither.
		{"Decision.GivenAs", []string{
			"", models.QuoteGivenPhone, models.QuoteGivenEmail, models.QuoteGivenInPerson, models.QuoteGivenPaper,
		}, as},
		{"Subscription.Status", []string{
			models.SubscriptionScheduled, models.SubscriptionActive, models.SubscriptionPaused, models.SubscriptionEnded,
		}, as},
		{"Subscription.EveryUnit", []string{models.EveryDays, models.EveryWeeks, models.EveryMonths, models.EveryYears}, as},
		// Staff choose among the reasons; a refund made in the payment
		// provider's dashboard, and one of a credit note's credit, are
		// kept with their own.
		{"Refund.Reason", append(slices.Clone(models.RefundReasons), models.RefundAtProvider, models.RefundCreditNote), as},
		{"Project.Billing", projects.Billings(), as},
		{"Project.Status", []string{models.ProjectActive, models.ProjectDone}, as},
	}
	lists := oneOfs(reflect.TypeFor[importfile.File]())
	listed := map[string]bool{}
	for _, tt := range tests {
		listed[tt.field] = true
		t.Run(tt.field, func(t *testing.T) {
			list, ok := lists[tt.field]
			if !ok {
				t.Fatalf("the file has no %s of one of a list", tt.field)
			}
			for _, kept := range tt.kept {
				for _, v := range tt.written(kept) {
					if !slices.Contains(list.words, v) && (v != "" || list.required) {
						t.Errorf("%q kept is written %q, which the import refuses: it takes %q", kept, v, list.words)
					}
				}
			}
		})
	}
	for field := range lists {
		if !listed[field] {
			t.Errorf("%s is one of a list, and what BillCycle keeps there is not listed here", field)
		}
	}
}

// oneOf is a field of the import file that holds one of a list: the words
// it takes, and whether it must be given.
type oneOf struct {
	words    []string
	required bool
}

// oneOfs are the fields of one of a list in the struct t and in every
// struct it holds, by their type and name: "Quote.OneTimeAs".
func oneOfs(t reflect.Type) map[string]oneOf {
	out := map[string]oneOf{}
	seen := map[reflect.Type]bool{}
	var walk func(reflect.Type)
	walk = func(t reflect.Type) {
		for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Map {
			t = t.Elem()
		}
		if t.Kind() != reflect.Struct || seen[t] {
			return
		}
		seen[t] = true
		for f := range t.Fields() {
			if words, ok := f.Tag.Lookup("words"); ok {
				out[t.Name()+"."+f.Name] = oneOf{
					words: strings.Fields(words), required: strings.HasSuffix(f.Tag.Get("import"), ",required"),
				}
			}
			walk(f.Type)
		}
	}
	walk(t)
	return out
}
