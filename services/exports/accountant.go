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
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/utils"
)

// Accountant starts an export for the accountant of the days from from to
// until, both included, by by, written in l and made in the background
// (Run), unless one is being made already. A day is as a document is dated, where the business
// is (Settings › General's time zone), as are the days a payment came in
// and a refund went back.
func (s *Service) Accountant(ctx context.Context, by audit.Actor, l utils.Locale, from, until string,
) (*models.Export, error) {
	from, until, err := period(from, until)
	if err != nil {
		return nil, err
	}
	name := "billcycle-accountant-" + from + "-to-" + until + ".zip"
	return s.begin(ctx, by, models.Export{
		Kind: models.ExportAccountant, FileName: name, FromOn: from, UntilOn: until, Language: string(l),
	})
}

// period is the days from and until as they are kept, or a refusal naming
// the one to correct: each is a date, and the period ends on or after the
// day it starts.
func period(from, until string) (string, string, error) {
	days := []struct {
		field, typed string
		missing      apierr.Phrase
	}{
		{"from", from, "Choose the first day of the period."},
		{"until", until, "Choose the last day of the period."},
	}
	out := make([]string, len(days))
	for i, d := range days {
		day := strings.TrimSpace(d.typed)
		if day == "" {
			return "", "", invalid(d.field, "%s", d.missing)
		}
		if _, err := time.Parse(time.DateOnly, day); err != nil {
			return "", "", invalid(d.field, "%q is not a date, written as 2026-12-31.", day)
		}
		out[i] = day
	}
	if out[1] < out[0] {
		return "", "", invalid("until", "Until is before From: a period ends on or after the day it starts.")
	}
	return out[0], out[1], nil
}

// invalid is a refusal of what was typed in field.
func invalid(field, format string, args ...any) error {
	return apierr.Validation(format, args...).WithDetails(map[string]any{"field": field})
}

// accountant writes the export for the accountant e is into z, five CSV
// files of what its period holds, each record counted in the one period
// of the day it happened, so that a period exported again comes to the
// same figures unless something in it changed: the invoices issued in it,
// as they were issued; the late fees added to them in it, each on the day
// it was added, those removed since among them; the payments whose money
// came in in it, on the day it did, which for a bank payment is the day
// it cleared; the credit notes issued in it; and the refunds made in it,
// with the money of lost disputes that came back in it, each on its day.
// Each amount is in its own currency, with that currency beside it, and
// nothing is converted or added up across currencies. What was voided or
// removed is there, as its status says; a draft, never issued, is not, nor
// is a payment still clearing, which is counted in the period it clears
// in, or one that failed, which brought no money.
func (s *Service) accountant(ctx context.Context, e *models.Export, z *zip.Writer, m *meter) error {
	r, err := s.load(ctx, nil)
	if err != nil {
		return err
	}
	r.wording = wording{e.Locale()}
	in := func(day string) bool { return day >= e.FromOn && day <= e.UntilOn }
	invoices := slices.DeleteFunc(slices.Clone(r.invoices), func(inv models.Invoice) bool {
		return inv.Status == models.InvoiceDraft || !in(inv.IssuedOn)
	})
	var fees []models.LateFee
	for _, inv := range r.invoices {
		for _, fee := range r.feesAdded[inv.ID] {
			if in(fee.AddedOn) {
				fees = append(fees, fee)
			}
		}
	}
	slices.SortFunc(fees, func(a, b models.LateFee) int {
		return cmp.Or(strings.Compare(b.AddedOn, a.AddedOn), cmp.Compare(b.ID, a.ID))
	})
	payments := slices.DeleteFunc(slices.Clone(r.payments), func(p models.Payment) bool {
		return !paymentCarried(p.Status) || !in(p.CameInOn())
	})
	for i := range payments {
		// Each is dated as it is counted: by the day its money came in.
		payments[i].ReceivedOn = payments[i].CameInOn()
	}
	slices.SortStableFunc(payments, func(a, b models.Payment) int {
		return cmp.Or(strings.Compare(b.ReceivedOn, a.ReceivedOn), cmp.Compare(b.ID, a.ID))
	})
	notes := slices.DeleteFunc(slices.Clone(r.creditNotes), func(n models.CreditNote) bool { return !in(n.IssuedOn) })
	refunds := givenRows(r.refunds, in)
	tables := []table{
		issuedTable(r, invoices), lateFeesTable(r, fees), paymentsTable(r, payments),
		creditNotesTable("credit-notes.csv", r, notes), refundsTable(r, refunds),
	}
	for _, t := range tables {
		m.plan(int64(t.n))
	}
	for _, t := range tables {
		if err := s.writeTable(ctx, z, t, m); err != nil {
			return err
		}
	}
	return nil
}

// issuedTable is invoices.csv of the invoices issued in a period, in the
// list of invoices' columns, with what each billed as it was issued: before
// tax, its tax and its total. The late fees added to it since are not in
// them, as late-fees.csv counts each in the period it was added
// (lateFeesTable), and the deposit a later invoice took off is left out of
// what that one billed; what is left to pay of it, and where it stands, are
// as they are on the day of the export.
func issuedTable(r *records, invoices []models.Invoice) table {
	return table{
		name: "invoices.csv",
		head: []string{
			r.say("invoices.csv.number"), r.say("invoices.csv.title"), r.say("invoices.csv.customer"),
			r.say("invoices.csv.issued"), r.say("invoices.csv.due"), r.say("invoices.csv.currency"),
			r.say("exports.csv.invoices.subtotal"), r.say("exports.csv.invoices.tax"), r.say("invoices.csv.total"),
			r.say("invoices.csv.balance"), r.say("invoices.csv.status"),
		},
		n: len(invoices),
		row: func(i int) []string {
			inv := &invoices[i]
			total := inv.Total - inv.AmountFees
			return []string{
				r.invoiceNumber(&inv.ID), inv.Title, r.customerName(&inv.CustomerID), inv.IssuedOn, dueOf(inv),
				inv.Currency, money(total-inv.TaxTotal, inv.Currency), money(inv.TaxTotal, inv.Currency),
				money(total, inv.Currency), owed(inv), r.standing(inv),
			}
		},
	}
}

// lateFeesTable is late-fees.csv of the late fees added in a period, the
// latest first: the invoice each was added to, whose it is, the day it was
// added, in the invoice's currency what it added before tax, its tax and
// its total, as the invoices' columns say theirs, and where it stands
// (feeStatus). A fee is in the period it was added whatever became of it
// since, so that the period exported again has the same rows, only their
// status changed: what late fees brought in is what the fees charged come
// to, as nobody owes one removed, or one whose invoice was voided.
func lateFeesTable(r *records, fees []models.LateFee) table {
	return table{
		name: "late-fees.csv",
		head: []string{
			r.say("invoices.csv.number"), r.say("invoices.csv.customer"), r.say("exports.csv.lateFees.added"),
			r.say("invoices.csv.currency"), r.say("exports.csv.lateFees.fee"), r.say("exports.csv.invoices.tax"),
			r.say("invoices.csv.total"), r.say("invoices.csv.status"),
		},
		n: len(fees),
		row: func(i int) []string {
			// Each fee is one of the invoices read with it.
			fee := &fees[i]
			inv := r.invoice[fee.InvoiceID]
			return []string{
				r.invoiceNumber(&fee.InvoiceID), r.customerName(&inv.CustomerID), fee.AddedOn, inv.Currency,
				money(fee.Total-fee.Tax, inv.Currency), money(fee.Tax, inv.Currency), money(fee.Total, inv.Currency),
				feeStatus(r, fee, inv),
			}
		},
	}
}

// feeStatus is where late fee fee, added to inv, stands, as late-fees.csv
// says it: removed, on the day staff removed it, where the business is;
// void, as its invoice is; or charged, on an invoice that still asks for
// it, paid or not. A fee removed before its invoice was voided stays
// removed, on the day it was.
func feeStatus(r *records, fee *models.LateFee, inv *models.Invoice) string {
	switch {
	case !fee.Standing():
		return r.say("exports.csv.lateFees.removed", "day", r.day(fee.RemovedAt))
	case inv.Status == models.InvoiceVoid:
		return r.status("invoices.statuses", models.InvoiceVoid)
	}
	return r.say("exports.csv.lateFees.charged")
}
