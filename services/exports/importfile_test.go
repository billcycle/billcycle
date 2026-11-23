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

package exports_test

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/imports"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/testsupport"
)

// What records hold that an export never carries: what people sign in
// with, a payment provider's ID for a customer, a saved card, sessions and
// mail. Each is written into the database before an export, which no file
// of it may then hold, as may none of the IDs the payment provider gave
// the payments made through it.
const (
	passwordHash     = "$argon2id$v=19$m=65536,t=3,p=4$c2VjcmV0LXNhbHQ$aGFzaC1vZi1hLXBhc3N3b3Jk"
	providerCustomer = "cus_SecretCustomer0042"
	providerMethod   = "pm_SecretMethod0042"
	staffToken       = "staff-session-token-hash-0042"
	portalToken      = "portal-session-token-hash-0042"
	mailSubject      = "A secret email's subject"
)

// unsaid are all of them.
var unsaid = []string{passwordHash, providerCustomer, providerMethod, staffToken, portalToken, mailSubject}

// made is what odd made through BillCycle's services, as it then stood.
type made struct {
	// kitchen asked for a deposit, which was invoiced (deposit) and paid,
	// and its rest invoiced after; menus waits for its answer, its deposit
	// a draft held for it; signs was declined through the portal, for the
	// reason given.
	kitchen, menus, signs models.Quote
	deposit, rest         models.Invoice
	reason                string
	// feeBack was paid by card, its fee on top, and all of it given back in
	// three refunds: one with a share of the fee, one without, and one of
	// the fee left alone. atProvider was paid by card and part refunded in
	// the payment provider's dashboard; disputed was paid by card after a
	// bank payment, returned, failed to pay the same invoice, and its card
	// holder disputed it. cleared came from a bank account and cleared
	// three days after it started, and clearing still is. The provider
	// kept a fee of feeBack in euros, and of atProvider and cleared in
	// dollars. giveBack is a check that paid nothing, all of which staff
	// marked to give back, and partBack another, 30.00 of which has gone
	// back since.
	feeBack, atProvider, returned, disputed, cleared, clearing, giveBack, partBack models.Payment
}

// odd adds to w's records, once the sample is imported, what the sample
// lacks and an export of everything takes care with. Where BillCycle's own
// services make it, they do (desk): a quote that asked for a deposit,
// whose deposit was invoiced and paid and whose rest takes it off, another
// whose deposit is still a draft held for it, and one declined for a
// reason of a thousand characters, accented; payments by card with a fee
// on top, given back with and without it, at the payment provider, and
// disputed, and what the provider kept of them as its own fee, as the
// development stand-in keeps none, in a currency of its own too; bank
// payments cleared days after they started, returned, and
// still clearing; checks that paid nothing, marked to give back, part of
// one given back; a custom field on projects, and one required only while
// a customer's own says yes. Then, as BillCycle would have kept them: a
// late fee standing on an invoice; a credit note voided; a choice taken
// off a custom field's list that a customer still holds; a subscription
// its customer cancelled; and the secrets.
func (w *world) odd(t *testing.T) made {
	t.Helper()
	at := time.Date(2026, 11, 20, 15, 0, 0, 0, time.UTC)
	id := func(table, where string, args ...any) uint64 {
		t.Helper()
		var ids []uint64
		if err := w.db.Table(table).Where(where, args...).Pluck("id", &ids).Error; err != nil || len(ids) != 1 {
			t.Fatalf("%s where %s %v: %v (%v)", table, where, args, ids, err)
		}
		return ids[0]
	}
	update := func(table string, row uint64, values map[string]any) {
		t.Helper()
		if err := w.db.Table(table).Where("id = ?", row).Updates(values).Error; err != nil {
			t.Fatal(err)
		}
	}
	create := func(rows ...any) {
		t.Helper()
		for _, row := range rows {
			if err := w.db.Create(row).Error; err != nil {
				t.Fatalf("create %T: %v", row, err)
			}
		}
	}
	var out made
	d := w.desk(t)
	alexID := *d.alex.ID

	// Bluebird Bakery's kitchen display, 1000.00 with 50.00 off, asked for
	// a deposit of a quarter. Rosa Bell said yes by email, kept as the
	// proof; the deposit was paid by transfer the next day, and the rest
	// invoiced the day after.
	d.on("2026-11-20")
	bluebird := d.customer("Bluebird Bakery")
	out.kitchen = d.quote(quotes.Input{
		Customer: bluebird.Slug, SendTo: bluebird.SendTo, Title: "Kitchen display", IssuedOn: "2026-11-20",
		ValidUntil: "2026-12-20", PreparedBy: alexID, OneTimeAs: models.QuoteOnceDeposit, DepositPercent: 25,
		MonthlyAs: models.QuoteMonthlyOwn, Lines: []invoices.LineInput{
			{Kind: models.LineItem, Description: "Kitchen display install", Quantity: 1000, UnitPrice: 100000},
			{Kind: models.LineDiscount, Description: "Opening offer", DiscountAmount: 5000},
		},
	})
	d.on("2026-11-22")
	proof, err := d.quotes.Proof(ctx, d.alex, out.kitchen.Number, "Rosa's yes.eml",
		[]byte("From: Rosa Bell <rosa@bluebird.example>\r\nSubject: Kitchen display\r\n\r\nYes, go ahead.\r\n"))
	d.ok(err)
	_, err = d.quotes.Approve(ctx, d.alex, out.kitchen.Number, quotes.Approval{
		By: "Rosa Bell", How: models.QuoteGivenEmail, On: "2026-11-22", Version: out.kitchen.Version, Proof: proof.ID,
	})
	d.ok(err)
	out.deposit = d.quotePart(out.kitchen.ID, models.QuotePartDeposit)
	d.on("2026-11-23")
	_, err = d.payments.Record(ctx, d.sam, payments.Input{
		Customer: bluebird.Slug, Amount: out.deposit.Total, ReceivedOn: "2026-11-23", Method: models.MethodTransfer,
		Invoices: []payments.Apply{{Number: *out.deposit.Number, Amount: out.deposit.Total}},
	})
	d.ok(err)
	d.on("2026-11-24")
	_, err = d.quotes.InvoiceRest(ctx, d.alex, out.kitchen.Number)
	d.ok(err)
	out.rest = d.send(d.quotePart(out.kitchen.ID, models.QuotePartOneTime))
	out.deposit = d.invoice(*out.deposit.Number)

	// Juniper Ridge Veterinary paid INV-2026-0016 by card, its fee on top,
	// and all of it went back the day after: 200.00 with a share of the
	// fee, the rest of what it paid without, and then the fee left.
	d.on("2026-11-30")
	juniper := d.customer("Juniper Ridge Veterinary")
	out.feeBack = d.pay(juniper, models.MethodCard, byCard, "INV-2026-0016")

	// Kestrel Law paid INV-2026-0012 by card; Copperline Logistics started
	// paying what INV-2026-0009 still owes from its bank account, as did
	// Harbor & Pine Dental INV-2026-0013.
	d.on("2026-12-01")
	harbor, copperline := d.customer("Harbor & Pine Dental"), d.customer("Copperline Logistics")
	out.atProvider = d.pay(d.customer("Kestrel Law"), models.MethodCard, byCard, "INV-2026-0012")
	out.cleared = d.pay(copperline, models.MethodBankAccount, byBank, "INV-2026-0009")
	out.returned = d.pay(harbor, models.MethodBankAccount, byBank, "INV-2026-0013")

	// Bluebird's menu boards wait for an answer, their deposit a draft;
	// Summit Peak HOA had a quote for signs, which it declined.
	out.menus = d.quote(quotes.Input{
		Customer: bluebird.Slug, SendTo: bluebird.SendTo, Title: "Menu boards", IssuedOn: "2026-12-01",
		ValidUntil: "2026-12-31", PreparedBy: alexID, OneTimeAs: models.QuoteOnceDeposit, DepositPercent: 25,
		MonthlyAs: models.QuoteMonthlyOwn, Lines: []invoices.LineInput{
			{Kind: models.LineItem, Description: "Menu boards", Quantity: 1000, UnitPrice: 40000},
		},
	})
	summit := d.customer("Summit Peak HOA")
	out.signs = d.quote(quotes.Input{
		Customer: summit.Slug, SendTo: summit.SendTo, Title: "Signs", IssuedOn: "2026-12-01",
		ValidUntil: "2026-12-31", PreparedBy: alexID, OneTimeAs: models.QuoteOnceInvoice,
		MonthlyAs: models.QuoteMonthlyOwn, Lines: []invoices.LineInput{
			{Kind: models.LineItem, Description: "Window signs", Quantity: 2000, UnitPrice: 12500},
		},
	})

	d.on("2026-12-02")
	found := d.refund(out.feeBack.Number, 20000, true)
	amount, _ := found.Left()
	found = d.refund(out.feeBack.Number, amount, false)
	_, fee := found.Left()
	d.refund(out.feeBack.Number, fee, true)

	// Kestrel was given 500.00 back in the payment provider's dashboard.
	// Harbor's bank returned its payment for want of money, and Harbor
	// paid by card instead.
	d.on("2026-12-03")
	d.provider(devpay.SimulateRefund, out.atProvider, 50000)
	d.provider(devpay.SimulateReturn, out.returned, 0)
	out.disputed = d.pay(harbor, models.MethodCard, byCard, "INV-2026-0013")

	// Copperline's bank payment cleared; Harbor's card holder disputed
	// the card payment.
	d.on("2026-12-04")
	d.provider(devpay.SimulateClear, out.cleared, 0)
	d.provider(devpay.SimulateDispute, out.disputed, 0)

	// Summit Peak declined the signs, saying why at length, in French.
	d.on("2026-12-05")
	out.reason = string([]rune(strings.Repeat("Trop cher pour cet été, désolée ; à l'année prochaine. ", 20))[:999]) +
		"é"
	_, err = d.quotes.DeclineTheirs(ctx, summit.ID, out.signs.Number, audit.Contact(summit), quotes.Answer{
		Version: out.signs.Version, Reason: out.reason,
	})
	d.ok(err)

	// Copperline started paying INV-2026-0017 from its bank account, which
	// is clearing still. The projects have a field of their own, the
	// patient portal a site; and a PO number is required on the invoices
	// of a customer whose PO required says yes.
	d.on("2026-12-07")
	out.clearing = d.pay(copperline, models.MethodBankAccount, byBank, "INV-2026-0017")
	site := d.field(customfields.Input{On: models.FieldOnProject, Kind: models.FieldText, Name: "Site"})
	d.hold(models.FieldOnProject, id("projects", "name = ?", "Patient portal integration"), site,
		"Main office, 2nd floor")
	var po, poRequired models.CustomField
	if err := w.db.Where("name = ?", "PO number").Take(&po).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Where("name = ?", "PO required").Take(&poRequired).Error; err != nil {
		t.Fatal(err)
	}
	_, err = d.fields.Change(ctx, d.alex, po.ID, customfields.Input{
		On: po.RecordKind, Kind: po.Kind, Name: po.Name, Choices: po.Choices, OnPDF: po.OnPDF, InPortal: po.InPortal,
		InEmails: po.InEmails, CustomerEdits: po.CustomerEdits, Required: true, RequiredWhen: poRequired.VarName,
	})
	d.ok(err)

	// Summit Peak sent a check for 100.00 that paid nothing it owed, and
	// Sam marked all of it to give back; Mapleton Library Foundation sent
	// one for 80.00, marked so too, of which 30.00 has gone back.
	d.on("2026-12-08")
	recorded, err := d.payments.Record(ctx, d.sam, payments.Input{
		Customer: summit.Slug, Amount: 10000, ReceivedOn: "2026-12-08", Method: models.MethodCheck,
		Reference: "4410", LeftOver: payments.LeftGiveBack,
	})
	d.ok(err)
	out.giveBack = recorded.Payment
	recorded, err = d.payments.Record(ctx, d.sam, payments.Input{
		Customer: d.customer("Mapleton Library Foundation").Slug, Amount: 8000, ReceivedOn: "2026-12-08",
		Method: models.MethodCheck, Reference: "2231", LeftOver: payments.LeftGiveBack,
	})
	d.ok(err)
	out.partBack = recorded.Payment
	d.refund(out.partBack.Number, 3000, false)
	// Stripe keeps its fee in the currency it pays the business out in.
	update("payments", out.feeBack.ID, map[string]any{"provider_fee": 1820, "provider_fee_currency": "EUR"})
	update("payments", out.atProvider.ID, map[string]any{"provider_fee": 3220, "provider_fee_currency": "USD"})
	update("payments", out.cleared.ID, map[string]any{"provider_fee": 500, "provider_fee_currency": "USD"})
	for _, p := range []*models.Payment{
		&out.feeBack, &out.atProvider, &out.returned, &out.disputed, &out.cleared, &out.clearing, &out.giveBack,
		&out.partBack,
	} {
		if err := w.db.Take(p, p.ID).Error; err != nil {
			t.Fatal(err)
		}
	}

	// A late fee of 25.00, taxed 1.50, on INV-2026-0010.
	late := id("invoices", "number = ?", "INV-2026-0010")
	create(&models.LateFee{
		InvoiceID: late, FeeNo: 1, AddedOn: "2026-12-03", AddedAt: at, Base: 114230, Rate: 1500, Smallest: 2500,
		Amount: 2500, Tax: 150, Taxes: []models.LateFeeTax{{Kind: "state", Region: "VT", Rate: 6000, Amount: 150}},
		Total: 2650,
	})
	update("invoices", late, map[string]any{"total": 114230 + 2650, "amount_fees": 2650})
	// It is not paid by card, nor said to be paid by check, and is paid all
	// at once.
	update("invoices", late, map[string]any{"ways_off": "card,by_hand", "parts_off": true})

	// A credit note issued twice by mistake, and voided the next day.
	create(&models.CreditNote{
		CustomerID: bluebird.ID, Number: "CN-2026-0101", Status: models.CreditNoteVoid, Reason: "Goodwill",
		IssuedOn: "2026-11-24", Currency: "USD", Amount: 5000, Total: 5000, IssuedBy: "Sam Ortiz", IssuedAt: at,
		UpdatedAt: at, VoidedOn: "2026-11-25", VoidedAt: &at, VoidedBy: "Sam Ortiz",
	})

	// The portal Harbor & Pine Dental is having built, billed by the hour,
	// started from QUO-2026-0007, which waits for its answer; time Sam
	// Ortiz put down for Alex Rivera; and a subscription to end after two
	// years of runs.
	update("projects", id("projects", "name = ?", "Patient portal integration"), map[string]any{
		"quote_id": id("quotes", "number = ?", "QUO-2026-0007"),
	})
	update("time_entries", id("time_entries", "worked_on = ? AND minutes = ? AND staff_id = ?", "2026-11-30", 180,
		alexID), map[string]any{"created_by_id": *d.sam.ID})
	update("subscriptions", id("subscriptions", "name = ?", "Managed IT, per seat"), map[string]any{"ends_after": 24})

	// Alex Rivera is no longer a choice of the account manager, and
	// Copperline Logistics still has him.
	update("custom_fields", id("custom_fields", "name = ?", "Account manager"), map[string]any{
		"choices": `["Sam Ortiz","Priya Nair"]`,
	})

	// Kestrel Law cancelled its managed IT, which runs to the end of the
	// month.
	kestrel := id("subscriptions", "name = ? AND customer_id = ?", "Managed IT", id("customers", "name = ?",
		"Kestrel Law"))
	cancelled := now.Add(-24 * time.Hour)
	update("subscriptions", kestrel, map[string]any{
		"cancelled_at": cancelled, "cancelled_by": "Dana Whitlock", "cancel_reason": "Moving to an in-house team",
		"cancel_ends_on": "2026-12-31", "next_run_on": nil,
	})

	// The secrets.
	someone := id("people", "email = (SELECT email FROM customers WHERE id = ?)", copperline.ID)
	update("people", someone, map[string]any{"password_hash": passwordHash, "password_at": at})
	update("customers", copperline.ID, map[string]any{
		"payment_provider": "stripe", "provider_customer": providerCustomer,
	})
	create(&models.PaymentMethod{
		CustomerID: copperline.ID, Provider: "stripe", ProviderMethod: providerMethod,
		ProviderCustomer: providerCustomer, Kind: "card", CardBrand: "visa", Last4: "4242", ExpMonth: 12,
		ExpYear: 2029, SavedBy: "Alex Rivera", CreatedAt: at,
	}, &models.StaffSession{
		StaffID: alexID, TokenHash: staffToken, CreatedAt: at, LastSeenAt: at, ExpiresAt: now.Add(time.Hour),
		RecentAuthAt: at,
	}, &models.PortalSession{
		CustomerID: copperline.ID, TokenHash: portalToken, CreatedAt: at, LastSeenAt: at,
		ExpiresAt: now.Add(time.Hour), PersonID: someone,
	}, &models.Email{
		Template: "invoice", Language: "en", ToName: "Copperline", ToAddress: "ap@copperline.example",
		Subject: mailSubject, Status: "sent", CreatedAt: at, UpdatedAt: at,
	})
	return out
}

// of is v's address, for the fields that hold one.
func of[T any](v T) *T { return &v }

// samePtr reports whether a and b are both nil, or both hold the same.
func samePtr[T comparable](a, b *T) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

// shown is what p holds, "none" for nothing, as a failure says it.
func shown[T any](p *T) any {
	if p == nil {
		return "none"
	}
	return *p
}

// An export of everything holds the import file of everything, which
// imports into a fresh BillCycle whole, with no problem found: every
// record it carries is written, the import finds that what they come to is
// what its manifest says, and what the file has no place for of its own
// comes as BillCycle would have it. What anyone signs in with, the payment
// providers' IDs, saved cards, sessions and mail are in no file of the
// export.
func TestTheImportFileImportsWhole(t *testing.T) {
	w := newWorld(t, 0)
	w.imported(t)
	odd := w.odd(t)
	files := w.everything(t)
	data, ok := files[imports.SampleName]
	if !ok {
		t.Fatalf("the export holds no %s", imports.SampleName)
	}
	f, problems := importfile.Read(data)
	if problems.Count() > 0 {
		t.Fatalf("the import file has problems: %+v", problems.List)
	}
	if f.Manifest.WrittenBy != "BillCycle test" || f.Manifest.WrittenAt != "2026-12-08T15:00:00-05:00" {
		t.Errorf("the manifest says %q wrote it at %s", f.Manifest.WrittenBy, f.Manifest.WrittenAt)
	}

	// What there was is read before the fresh BillCycle is made: on
	// PostgreSQL, MySQL and MariaDB it is the same database, emptied.
	taxed := invoiceIn(t, w, "INV-2026-0010").TaxTotal
	tables := []string{
		"customers", "people", "customer_people", "customer_notes", "products", "custom_fields", "custom_values",
		"quotes", "quote_lines", "quote_taxes", "quote_decisions", "subscriptions", "subscription_lines",
		"invoices", "invoice_lines", "invoice_taxes", "late_fees", "projects", "project_tasks", "project_milestones",
		"time_entries", "payments", "payment_allocations", "credit_notes", "credit_note_taxes",
		"credit_note_allocations", "refunds", "refund_allocations", "earlier_links",
	}
	had := make(map[string]int64, len(tables))
	for _, table := range tables {
		var n int64
		if err := w.db.Table(table).Count(&n).Error; err != nil {
			t.Fatal(err)
		}
		had[table] = n
	}
	stood := standing(t, w)
	// The payment provider's IDs for the payments made through it, their
	// charges and their refunds, which no file may hold either.
	secrets := slices.Clone(unsaid)
	for _, q := range []struct {
		model  any
		column string
	}{
		{&models.Payment{}, "provider_payment"}, {&models.Payment{}, "provider_charge"},
		{&models.Refund{}, "provider_refund"},
	} {
		var ids []string
		if err := w.db.Model(q.model).Where(q.column+" <> ?", "").Pluck(q.column, &ids).Error; err != nil ||
			len(ids) == 0 {
			t.Fatalf("no %s kept (%v)", q.column, err)
		}
		secrets = append(secrets, ids...)
	}

	fresh := newWorld(t, 0)
	run := fresh.importFile(t, data, false)
	if n := run.Result.Problems.Count(); n > 0 {
		t.Fatalf("%d problems importing it: %+v", n, run.Result.Problems.List)
	}

	t.Run("customers, invoices and payments stand as they did", func(t *testing.T) {
		if !strings.Contains(stood["customer Summit Peak HOA"], "to give back map[USD:10000]") ||
			!strings.Contains(stood["customer Mapleton Library Foundation"], "to give back map[USD:5000]") {
			t.Fatalf("made no money to give back: %q", stood)
		}
		stands := standing(t, fresh)
		for _, k := range slices.Sorted(maps.Keys(stood)) {
			if now, ok := stands[k]; !ok || now != stood[k] {
				t.Errorf("%s was %s, and is %s", k, stood[k], now)
			}
		}
		for _, k := range slices.Sorted(maps.Keys(stands)) {
			if _, ok := stood[k]; !ok {
				t.Errorf("%s was not there, and is %s", k, stands[k])
			}
		}
	})

	t.Run("carries every record", func(t *testing.T) {
		// Left out are the draft deposit held for its quote, with its
		// line; the payments still clearing and returned, with what each
		// was to pay; and the field on projects, with what a project holds
		// in it. The deposit taken off is a line of the invoice that takes
		// it off.
		less := map[string]int64{"invoices": -1, "invoice_lines": -1 + 1, "payments": -2, "payment_allocations": -2,
			"custom_fields": -1, "custom_values": -1}
		for _, table := range tables {
			var got int64
			if err := fresh.db.Table(table).Count(&got).Error; err != nil {
				t.Fatal(err)
			}
			if got != had[table]+less[table] {
				t.Errorf("%s: %d imported, of %d", table, got, had[table]+less[table])
			}
		}
	})

	t.Run("a late fee is the invoice's own", func(t *testing.T) {
		inv := invoiceIn(t, fresh, "INV-2026-0010")
		lines := linesOf(t, fresh, inv.ID)
		var fees []models.LateFee
		if err := fresh.db.Where("invoice_id = ?", inv.ID).Find(&fees).Error; err != nil {
			t.Fatal(err)
		}
		if inv.Total != 116880 || inv.AmountFees != 2650 || inv.TaxTotal != taxed || len(lines) != 2 {
			t.Errorf("INV-2026-0010 is %+v, its lines %+v", inv, lines)
		}
		if len(fees) != 1 || fees[0].FeeNo != 1 || fees[0].AddedOn != "2026-12-03" || fees[0].Amount != 2500 ||
			fees[0].Tax != 150 || fees[0].Total != 2650 || len(fees[0].Taxes) != 1 || fees[0].Taxes[0].Amount != 150 {
			t.Errorf("its late fees are %+v", fees)
		}
	})

	t.Run("a deposit taken off is a discount", func(t *testing.T) {
		inv := invoiceIn(t, fresh, *odd.rest.Number)
		lines := linesOf(t, fresh, inv.ID)
		type line struct {
			kind, description string
			off, amount       int64
		}
		var got []line
		for _, l := range lines {
			got = append(got, line{l.Kind, l.Description, l.DiscountAmount, l.Amount})
		}
		want := []line{
			{models.LineItem, "Kitchen display install", 0, 100000},
			{models.LineDiscount, "Opening offer", 5000, -5000},
			{models.LineDiscount, "Deposit, " + *odd.deposit.Number, 23750, -23750},
		}
		if inv.Total != 71250 || inv.Subtotal != 71250 || inv.QuoteID == nil || !slices.Equal(got, want) {
			t.Errorf("%s is %+v, its lines %+v", *odd.rest.Number, inv, got)
		}
		if d := invoiceIn(t, fresh, *odd.deposit.Number); d.QuoteID != nil || d.Status != models.InvoicePaid ||
			d.Total != 23750 {
			t.Errorf("the deposit comes as %+v", d)
		}
	})

	t.Run("a quote that asked for a deposit bills its one-time lines whole", func(t *testing.T) {
		for number, status := range map[string]string{
			odd.kitchen.Number: models.QuoteApproved, odd.menus.Number: models.QuotePending,
		} {
			var got models.Quote
			if err := fresh.db.Where("number = ?", number).Take(&got).Error; err != nil {
				t.Fatal(err)
			}
			if got.OneTimeAs != models.QuoteOnceInvoice || got.DepositPercent != 0 || got.Deposit != 0 ||
				got.Status != status {
				t.Errorf("%s comes as %+v", number, got)
			}
			var held int64
			if err := fresh.db.Model(&models.Invoice{}).Where("quote_id = ? AND quote_part = ?", got.ID,
				models.QuotePartDeposit).Count(&held).Error; err != nil || held != 0 {
				t.Errorf("%s holds %d deposits (%v)", number, held, err)
			}
		}
	})

	t.Run("a decline's reason, whole", func(t *testing.T) {
		var d models.QuoteDecision
		if err := fresh.db.Joins("JOIN quotes ON quotes.id = quote_decisions.quote_id").
			Where("quotes.number = ?", odd.signs.Number).Take(&d).Error; err != nil {
			t.Fatal(err)
		}
		if d.Answer != models.QuoteDeclined || d.Reason != odd.reason || d.Through != models.QuoteThroughPortal {
			t.Errorf("the answer comes as %+v", d)
		}
	})

	t.Run("a card fee comes, and what refunds gave back of it", func(t *testing.T) {
		paid := func(number string) (models.Payment, []models.Refund) {
			t.Helper()
			var p models.Payment
			if err := fresh.db.Where("number = ?", number).Take(&p).Error; err != nil {
				t.Fatal(err)
			}
			var rs []models.Refund
			if err := fresh.db.Where("payment_id = ?", p.ID).Order("refunded_on, id").Find(&rs).Error; err != nil {
				t.Fatal(err)
			}
			return p, rs
		}
		// All of it went back, its fee too, the last of which alone.
		p, rs := paid(odd.feeBack.Number)
		var back, fees int64
		for _, r := range rs {
			back, fees = back+r.Amount, fees+r.Fee
		}
		if p.Amount != odd.feeBack.Amount || p.Fee != odd.feeBack.Fee || p.FeeRate != 3000 || p.FeeFixed != 30 ||
			p.Status != models.PaymentRefunded || len(rs) != 3 || back != p.Gross() || fees != p.Fee ||
			rs[0].Fee == 0 || rs[1].Fee != 0 || rs[2].Amount != rs[2].Fee {
			t.Errorf("the payment given back with its fee comes as %+v, its refunds %+v", p, rs)
		}
		// 500.00 went back at the provider, a share of the fee in it.
		p, rs = paid(odd.atProvider.Number)
		if p.Fee != odd.atProvider.Fee || p.Status != models.PaymentPartRefunded || len(rs) != 1 ||
			rs[0].Reason != models.RefundAtProvider || rs[0].Amount != 50000 || rs[0].Fee == 0 ||
			rs[0].Fee >= odd.atProvider.Fee {
			t.Errorf("the payment refunded at the provider comes as %+v, its refunds %+v", p, rs)
		}
	})

	t.Run("what the provider kept comes with each payment", func(t *testing.T) {
		for _, was := range []models.Payment{odd.feeBack, odd.atProvider, odd.cleared, odd.giveBack} {
			var p models.Payment
			if err := fresh.db.Where("number = ?", was.Number).Take(&p).Error; err != nil {
				t.Fatal(err)
			}
			if !samePtr(p.ProviderFee, was.ProviderFee) || p.ProviderFeeCurrency != was.ProviderFeeCurrency {
				t.Errorf("%s kept %v %s of it, and comes keeping %v %s", was.Number, shown(was.ProviderFee),
					was.ProviderFeeCurrency, shown(p.ProviderFee), p.ProviderFeeCurrency)
			}
		}
		if odd.feeBack.ProviderFee == nil || odd.feeBack.ProviderFeeCurrency != "EUR" || odd.giveBack.ProviderFee != nil {
			t.Errorf("made %v %s and %v", odd.feeBack.ProviderFee, odd.feeBack.ProviderFeeCurrency,
				odd.giveBack.ProviderFee)
		}
	})

	t.Run("a field on projects stays in projects.csv", func(t *testing.T) {
		var n int64
		if err := fresh.db.Model(&models.CustomField{}).Where("record_kind = ?", models.FieldOnProject).Count(&n).
			Error; err != nil || n != 0 {
			t.Errorf("%d fields on projects imported (%v)", n, err)
		}
		got := rows(t, files["projects.csv"])
		at := slices.Index(got[0], "Site")
		if at < 0 {
			t.Fatalf("projects.csv has no Site: %q", got[0])
		}
		for _, row := range got[1:] {
			if want := map[bool]string{true: "Main office, 2nd floor"}[row[0] == "Patient portal integration"]; row[at] !=
				want {
				t.Errorf("%s's site is %q, want %q", row[0], row[at], want)
			}
		}
	})

	t.Run("a field required while a customer's says yes", func(t *testing.T) {
		var po, when models.CustomField
		if err := fresh.db.Where("name = ?", "PO number").Take(&po).Error; err != nil {
			t.Fatal(err)
		}
		if err := fresh.db.Where("name = ?", "PO required").Take(&when).Error; err != nil {
			t.Fatal(err)
		}
		if !po.Required || po.RequiredWhenID == nil || *po.RequiredWhenID != when.ID {
			t.Errorf("PO number comes as %+v, required when %d", po, when.ID)
		}
	})

	t.Run("a credit note voided", func(t *testing.T) {
		var n models.CreditNote
		if err := fresh.db.Where("number = ?", "CN-2026-0101").Take(&n).Error; err != nil {
			t.Fatal(err)
		}
		if n.Status != models.CreditNoteVoid || n.VoidedOn != "2026-11-25" || n.VoidedBy != "Sam Ortiz" {
			t.Errorf("it comes as %+v", n)
		}
	})

	t.Run("a project from a quote, time put down for another, runs that end", func(t *testing.T) {
		var p models.Project
		if err := fresh.db.Where("name = ?", "Patient portal integration").Take(&p).Error; err != nil {
			t.Fatal(err)
		}
		var quote models.Quote
		if err := fresh.db.Where("number = ?", "QUO-2026-0007").Take(&quote).Error; err != nil {
			t.Fatal(err)
		}
		if p.QuoteID == nil || *p.QuoteID != quote.ID {
			t.Errorf("the project comes from %v, not %d", p.QuoteID, quote.ID)
		}
		var e models.TimeEntry
		var sam, alex models.Staff
		if err := fresh.db.Where("username = ?", "sortiz").Take(&sam).Error; err != nil {
			t.Fatal(err)
		}
		if err := fresh.db.Where("username = ?", "alex").Take(&alex).Error; err != nil {
			t.Fatal(err)
		}
		if err := fresh.db.Where("worked_on = ? AND minutes = ? AND staff_id = ?", "2026-11-30", 180, alex.ID).
			Take(&e).Error; err != nil || e.CreatedByID != sam.ID {
			t.Errorf("the time comes as %+v (%v)", e, err)
		}
		var sub models.Subscription
		if err := fresh.db.Where("name = ?", "Managed IT, per seat").Take(&sub).Error; err != nil ||
			sub.EndsAfter == nil || *sub.EndsAfter != 24 {
			t.Errorf("the subscription comes as %+v (%v)", sub, err)
		}
	})

	t.Run("money that came, and no other", func(t *testing.T) {
		if odd.clearing.Status != models.PaymentPending || odd.returned.Status != models.PaymentFailed ||
			odd.disputed.Status != models.PaymentDisputed || odd.cleared.ClearedOn != "2026-12-04" {
			t.Fatalf("made %+v, %+v, %+v and %+v", odd.clearing, odd.returned, odd.disputed, odd.cleared)
		}
		var numbers []string
		if err := fresh.db.Model(&models.Payment{}).Where("number IN ?", []string{
			odd.clearing.Number, odd.returned.Number,
		}).Pluck("number", &numbers).Error; err != nil || len(numbers) != 0 {
			t.Errorf("imported %v (%v)", numbers, err)
		}
		var disputed, cleared models.Payment
		if err := fresh.db.Where("number = ?", odd.disputed.Number).Take(&disputed).Error; err != nil ||
			disputed.Status != models.PaymentSucceeded || disputed.Amount != odd.disputed.Amount {
			t.Errorf("the disputed payment comes as %+v (%v)", disputed, err)
		}
		// A bank payment came in the day it cleared, three days after it
		// started, at the moment it did.
		if err := fresh.db.Where("number = ?", odd.cleared.Number).Take(&cleared).Error; err != nil ||
			cleared.Status != models.PaymentSucceeded || cleared.ReceivedOn != "2026-12-01" ||
			cleared.ClearedOn != "2026-12-04" || odd.cleared.ReceivedOn != "2026-12-01" ||
			cleared.ClearedAt == nil || odd.cleared.ClearedAt == nil || !cleared.ClearedAt.Equal(*odd.cleared.ClearedAt) {
			t.Errorf("the bank payment comes as %+v (%v)", cleared, err)
		}
	})

	t.Run("a choice taken off the list", func(t *testing.T) {
		var field models.CustomField
		if err := fresh.db.Where("name = ?", "Account manager").Take(&field).Error; err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(field.Choices, []string{"Sam Ortiz", "Priya Nair", "Alex Rivera"}) {
			t.Errorf("the choices are %v", field.Choices)
		}
		var values []string
		if err := fresh.db.Model(&models.CustomValue{}).Where("field_id = ?", field.ID).Order("value").
			Pluck("value", &values).Error; err != nil || !slices.Contains(values, "Alex Rivera") {
			t.Errorf("the values are %v (%v)", values, err)
		}
	})

	t.Run("a subscription cancelled", func(t *testing.T) {
		var sub models.Subscription
		if err := fresh.db.Where("name = ? AND cancelled_by = ?", "Managed IT", "Dana Whitlock").Take(&sub).
			Error; err != nil {
			t.Fatal(err)
		}
		if sub.NextRunOn != nil || sub.CancelEndsOn == nil || *sub.CancelEndsOn != "2026-12-31" ||
			sub.Status != models.SubscriptionActive {
			t.Errorf("it comes as %+v", sub)
		}
	})

	t.Run("no secrets", func(t *testing.T) {
		texts := map[string][]byte{}
		for name, data := range files {
			if strings.HasSuffix(name, ".csv") {
				texts[name] = data
			}
		}
		for name, data := range unzip(t, data) {
			texts[imports.SampleName+"/"+name] = data
		}
		for name, data := range texts {
			for _, secret := range secrets {
				if bytes.Contains(data, []byte(secret)) {
					t.Errorf("%s holds %q", name, secret)
				}
			}
		}
	})
}

// standing is where w's customers, invoices and payments stand, as
// BillCycle shows them, by what each is: what each customer owes, of that
// what is overdue, the account credit they hold, and the money to give
// back to them, as the list of customers and Payments' Refunds tab say
// them; each sent invoice's status, total, what was paid of it and what
// account credit paid, and the day it was paid; and each payment whose
// money came, what it came to, the card fee on top and its terms, the day
// it came, or started and cleared, what of it went to no invoice and is
// left, what of that is to go back, the account credit it leaves, what
// staff said becomes of what it left, and what each of its refunds gave
// back, of the fee too, on which day, and whether its money came back.
func standing(t *testing.T, w *world) map[string]string {
	t.Helper()
	log := testsupport.Logger()
	var cs []models.Customer
	if err := w.db.Order("name").Find(&cs).Error; err != nil {
		t.Fatal(err)
	}
	balances, err := customers.New(w.db, w.rules, customers.Options{Now: clock}, log).Balances(ctx, cs)
	if err != nil {
		t.Fatal(err)
	}
	counts := counters.New(w.db, w.rules, counters.Options{Now: clock}, log)
	refunds, err := payments.New(w.db, w.rules, counts, payments.Receipts{}, payments.Options{Now: clock}, log).
		Refunds(ctx, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	back := map[uint64]map[string]int64{}
	for _, l := range refunds.ToGiveBack {
		if back[l.Customer.ID] == nil {
			back[l.Customer.ID] = map[string]int64{}
		}
		back[l.Customer.ID][l.Payment.Currency] += l.Payment.GiveBack
	}
	out := map[string]string{}
	for _, c := range cs {
		b := balances[c.ID]
		out["customer "+c.Name] = fmt.Sprintf("owes %v, overdue %v, credit %d, to give back %v", b.Owed,
			b.Overdue, b.Credit, back[c.ID])
	}
	var invs []models.Invoice
	if err := w.db.Where("status <> ?", models.InvoiceDraft).Find(&invs).Error; err != nil {
		t.Fatal(err)
	}
	for _, inv := range invs {
		out["invoice "+*inv.Number] = fmt.Sprintf("%s, total %d, paid %d, by credit %d, paid on %q, not by %q, "+
			"all at once %v", inv.Status, inv.Total, inv.AmountPaid, inv.AmountCredit, inv.PaidOn, inv.WaysOff,
			inv.PartsOff)
	}
	var rs []models.Refund
	if err := w.db.Order("refunded_on, id").Find(&rs).Error; err != nil {
		t.Fatal(err)
	}
	given := map[uint64][]string{}
	for _, r := range rs {
		given[r.PaymentID] = append(given[r.PaymentID], fmt.Sprintf("%d of which fee %d on %s, back on %q", r.Amount,
			r.Fee, r.RefundedOn, r.ReversedOn))
	}
	var ps []models.Payment
	if err := w.db.Where("status NOT IN ?", []string{models.PaymentPending, models.PaymentFailed}).Find(&ps).
		Error; err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		out["payment "+p.Number] = fmt.Sprintf("amount %d, fee %d at %d and %d, on %s, cleared %q, unapplied %d, "+
			"to give back %d, credit %d, left over %q, refunds %q", p.Amount, p.Fee, p.FeeRate, p.FeeFixed,
			p.ReceivedOn, p.ClearedOn, p.Unapplied, p.GiveBack, p.Credit(), p.LeftOver, given[p.ID])
	}
	return out
}

// invoiceIn is w's invoice with number.
func invoiceIn(t *testing.T, w *world, number string) models.Invoice {
	t.Helper()
	var inv models.Invoice
	if err := w.db.Where("number = ?", number).Take(&inv).Error; err != nil {
		t.Fatalf("%s: %v", number, err)
	}
	return inv
}

// linesOf are the lines of w's invoice with id, in their order.
func linesOf(t *testing.T, w *world, id uint64) []models.InvoiceLine {
	t.Helper()
	var lines []models.InvoiceLine
	if err := w.db.Where("invoice_id = ?", id).Order("line_no").Find(&lines).Error; err != nil {
		t.Fatal(err)
	}
	return lines
}

// A payment whose dispute was lost and then won back late is carried with
// its loss, kept, its card fee in it, and the day the money came back:
// imported into a fresh BillCycle, the refund stands reversed on that day,
// off no invoice, the payment, its invoice and every customer stand as
// they did, as though the money had never gone, and the refunds' totals,
// which count it for nothing, agree.
func TestALostDisputeReversedImportsWhole(t *testing.T) {
	w := newWorld(t, 0)
	w.imported(t)
	d := w.desk(t)
	d.on("2026-12-02")
	p := d.pay(d.customer("Kestrel Law"), models.MethodCard, byCard, "INV-2026-0012")
	d.on("2026-12-03")
	d.provider(devpay.SimulateDispute, p, 0)
	d.on("2026-12-04")
	d.provider(devpay.SimulateDisputeLost, p, 0)
	d.on("2026-12-06")
	d.provider(devpay.SimulateDisputeReversed, p, 0)
	kept := func(w *world) (models.Payment, []models.Refund, int64) {
		t.Helper()
		var got models.Payment
		if err := w.db.Where("number = ?", p.Number).Take(&got).Error; err != nil {
			t.Fatal(err)
		}
		var rs []models.Refund
		if err := w.db.Where("payment_id = ?", got.ID).Find(&rs).Error; err != nil {
			t.Fatal(err)
		}
		var offs int64
		if err := w.db.Model(&models.RefundAllocation{}).Joins("JOIN refunds ON refunds.id = refund_allocations.refund_id").
			Where("refunds.payment_id = ?", got.ID).Count(&offs).Error; err != nil {
			t.Fatal(err)
		}
		return got, rs, offs
	}
	before, rs, _ := kept(w)
	if before.Status != models.PaymentSucceeded || len(rs) != 1 || rs[0].ReversedOn != "2026-12-06" ||
		before.DisputeFee == nil || *before.DisputeFee != 1500 || before.DisputeFeeCurrency != "USD" {
		t.Fatalf("the payment is %s, keeping %v %s for its dispute, its refunds %+v", before.Status, before.DisputeFee,
			before.DisputeFeeCurrency, rs)
	}
	stood := standing(t, w)
	data, ok := w.everything(t)[imports.SampleName]
	if !ok {
		t.Fatalf("the export holds no %s", imports.SampleName)
	}

	fresh := newWorld(t, 0)
	run := fresh.importFile(t, data, false)
	if n := run.Result.Problems.Count(); n > 0 {
		t.Fatalf("%d problems importing it: %+v", n, run.Result.Problems.List)
	}
	after, got, offs := kept(fresh)
	// What the provider kept for the dispute comes across with the payment.
	if after.DisputeFee == nil || *after.DisputeFee != 1500 || after.DisputeFeeCurrency != "USD" {
		t.Errorf("imported, the payment keeps %v %s for its dispute", after.DisputeFee, after.DisputeFeeCurrency)
	}
	if after.Status != models.PaymentSucceeded || after.Amount != before.Amount || after.Unapplied != 0 ||
		len(got) != 1 || got[0].Reason != models.RefundDisputeLost || got[0].Amount != before.Gross() ||
		got[0].Fee != before.Fee || before.Fee == 0 || rs[0].Amount != before.Gross() ||
		got[0].RefundedOn != "2026-12-04" || got[0].ReversedOn != "2026-12-06" || got[0].ReversedAt == nil ||
		!got[0].ReversedAt.Equal(*rs[0].ReversedAt) || offs != 0 {
		t.Errorf("imported, the payment is %+v, its refunds %+v, off %d invoices", after, got, offs)
	}
	if inv := invoiceIn(t, fresh, "INV-2026-0012"); inv.Status != models.InvoicePaid {
		t.Errorf("imported, INV-2026-0012 is %s", inv.Status)
	}
	stands := standing(t, fresh)
	for _, k := range slices.Sorted(maps.Keys(stood)) {
		if stands[k] != stood[k] {
			t.Errorf("%s was %s, and is %s", k, stood[k], stands[k])
		}
	}
}
