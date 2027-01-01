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

package imports

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
)

// Open is what the open invoices in one currency come to once imported:
// what is outstanding, and how many there are, as the dry run says the
// totals matched.
type Open struct {
	Currency    string `json:"currency"`
	Outstanding int64  `json:"outstanding"`
	Count       int    `json:"count"`
}

// compareTotals adds up what the import wrote, through tx, as BillCycle
// adds it up, and compares it with what the file's manifest says it comes
// to, kind by kind and currency by currency: a total that differs is a
// problem. A currency the manifest leaves out is nothing at all in it, and
// a kind left out, or some of whose records are (Batch.Partly), is not
// compared. It keeps what the open invoices come to, for the dry run to
// say.
func (w *work) compareTotals(ctx context.Context, tx *gorm.DB) error {
	for _, k := range []struct {
		kind    string
		compare func(context.Context, *gorm.DB) error
	}{
		{"invoices", w.compareInvoices}, {"payments", w.comparePayments}, {"credit_notes", w.compareCreditNotes},
		{"refunds", w.compareRefunds}, {"quotes", w.compareQuotes}, {"subscriptions", w.compareSubscriptions},
		{"time_entries", w.compareTime},
	} {
		if slices.Contains(w.batch.Left, k.kind) || slices.Contains(w.batch.Partly, k.kind) {
			continue
		}
		if err := k.compare(ctx, tx); err != nil {
			return err
		}
	}
	return nil
}

// compareInvoices compares the invoices' totals: what those sent and not
// void come to, what is outstanding on the open ones, as the list of
// invoices adds it up, and how many are open.
func (w *work) compareInvoices(ctx context.Context, tx *gorm.DB) error {
	var rows []struct {
		Currency string
		Status   string
		Total    int64
	}
	if err := tx.WithContext(ctx).Model(&models.Invoice{}).Select("currency", "status", "total").
		Where("status IN ?", []string{models.InvoiceDue, models.InvoicePaid}).Find(&rows).Error; err != nil {
		return fmt.Errorf("add up the invoices imported: %w", err)
	}
	owed, err := w.s.uses.Invoices.OutstandingIn(ctx, tx)
	if err != nil {
		return err
	}
	billed, open := map[string]int64{}, map[string]int{}
	for _, r := range rows {
		billed[r.Currency] += r.Total
		if r.Status == models.InvoiceDue {
			open[r.Currency]++
		}
	}
	outstanding := map[string]int64{}
	for _, o := range owed {
		outstanding[o.Currency] = o.Total
		w.open = append(w.open, Open{Currency: o.Currency, Outstanding: o.Total, Count: open[o.Currency]})
	}
	file := w.file.Manifest.Totals.Invoices
	for _, cur := range currencies(file, billed) {
		at := "totals.invoices." + cur
		want := file[cur]
		w.compare(at+".total", want.Total, cur, billed[cur], "the invoices imported come to %s.")
		w.compare(at+".outstanding", want.Outstanding, cur, outstanding[cur],
			"the invoices imported leave %s outstanding.")
		if want.Open != open[cur] {
			w.manifestProblem("%s.open is %d, and %d of the invoices imported are open.", at, want.Open, open[cur])
		}
	}
	return nil
}

// comparePayments compares the payments' totals: what they come to, and
// what of them no invoice has taken, the customers' account credit and the
// money to give back to them.
func (w *work) comparePayments(ctx context.Context, tx *gorm.DB) error {
	var rows []struct {
		Currency  string
		Amount    int64
		Unapplied int64
	}
	if err := tx.WithContext(ctx).Model(&models.Payment{}).Select("currency", "amount", "unapplied").
		Find(&rows).Error; err != nil {
		return fmt.Errorf("add up the payments imported: %w", err)
	}
	amount, unapplied := map[string]int64{}, map[string]int64{}
	for _, r := range rows {
		amount[r.Currency] += r.Amount
		unapplied[r.Currency] += r.Unapplied
	}
	file := w.file.Manifest.Totals.Payments
	for _, cur := range currencies(file, amount) {
		at := "totals.payments." + cur
		w.compare(at+".amount", file[cur].Amount, cur, amount[cur], "the payments imported come to %s.")
		w.compare(at+".unapplied", file[cur].Unapplied, cur, unapplied[cur],
			"the payments imported leave %s unapplied.")
	}
	return nil
}

// compareCreditNotes compares the credit notes' totals: what those not
// void come to, and what of them their customers still hold.
func (w *work) compareCreditNotes(ctx context.Context, tx *gorm.DB) error {
	var rows []struct {
		Currency string
		Total    int64
		Unused   int64
	}
	if err := tx.WithContext(ctx).Model(&models.CreditNote{}).Select("currency", "total", "unused").
		Where("status <> ?", models.CreditNoteVoid).Find(&rows).Error; err != nil {
		return fmt.Errorf("add up the credit notes imported: %w", err)
	}
	total, unused := map[string]int64{}, map[string]int64{}
	for _, r := range rows {
		total[r.Currency] += r.Total
		unused[r.Currency] += r.Unused
	}
	file := w.file.Manifest.Totals.CreditNotes
	for _, cur := range currencies(file, total) {
		at := "totals.credit_notes." + cur
		w.compare(at+".total", file[cur].Total, cur, total[cur], "the credit notes imported come to %s.")
		w.compare(at+".unused", file[cur].Unused, cur, unused[cur], "the credit notes imported leave %s unused.")
	}
	return nil
}

// compareRefunds compares the refunds' totals: what they gave back of the
// payments' own money, in the currency of the payments they gave it back
// from, as the file's refunds give it, the card fee that went back with it
// left out; but for a lost dispute's money that came back, which is the
// payments' again.
func (w *work) compareRefunds(ctx context.Context, tx *gorm.DB) error {
	var rows []struct {
		Currency string
		Amount   int64
	}
	if err := tx.WithContext(ctx).Model(&models.Refund{}).
		Select("payments.currency, refunds.amount - refunds.fee AS amount").
		Joins("JOIN payments ON payments.id = refunds.payment_id").Where("refunds.reversed_on = ?", "").
		Find(&rows).Error; err != nil {
		return fmt.Errorf("add up the refunds imported: %w", err)
	}
	amount := map[string]int64{}
	for _, r := range rows {
		amount[r.Currency] += r.Amount
	}
	file := w.file.Manifest.Totals.Refunds
	for _, cur := range currencies(file, amount) {
		w.compare("totals.refunds."+cur+".amount", file[cur].Amount, cur, amount[cur],
			"the refunds imported come to %s.")
	}
	return nil
}

// compareQuotes compares the quotes' totals: what those sent come to,
// waiting on their customers or answered, as a draft was never offered.
func (w *work) compareQuotes(ctx context.Context, tx *gorm.DB) error {
	var rows []struct {
		Currency string
		Total    int64
	}
	if err := tx.WithContext(ctx).Model(&models.Quote{}).Select("currency", "total").
		Where("status <> ?", models.QuoteDraft).Find(&rows).Error; err != nil {
		return fmt.Errorf("add up the quotes imported: %w", err)
	}
	total := map[string]int64{}
	for _, r := range rows {
		total[r.Currency] += r.Total
	}
	file := w.file.Manifest.Totals.Quotes
	for _, cur := range currencies(file, total) {
		w.compare("totals.quotes."+cur+".total", file[cur].Total, cur, total[cur], "the quotes imported come to %s.")
	}
	return nil
}

// compareSubscriptions compares the subscriptions' totals: what a run of
// each bills before tax, whatever its status, as the import may end one
// whose end passed, or resume one whose pause did.
func (w *work) compareSubscriptions(ctx context.Context, tx *gorm.DB) error {
	var rows []struct {
		Currency string
		Amount   int64
	}
	if err := tx.WithContext(ctx).Model(&models.Subscription{}).Select("currency", "amount").Find(&rows).
		Error; err != nil {
		return fmt.Errorf("add up the subscriptions imported: %w", err)
	}
	amount := map[string]int64{}
	for _, r := range rows {
		amount[r.Currency] += r.Amount
	}
	file := w.file.Manifest.Totals.Subscriptions
	for _, cur := range currencies(file, amount) {
		w.compare("totals.subscriptions."+cur+".amount", file[cur].Amount, cur, amount[cur],
			"the subscriptions imported bill %s a run.")
	}
	return nil
}

// compareTime compares the time's total: its minutes, whoever's they are
// and whatever they were on, as a project adds its time up. Time on no
// project may be logged by hand before the import, so only the time it
// wrote is added up.
func (w *work) compareTime(ctx context.Context, tx *gorm.DB) error {
	var minutes int64
	if err := tx.WithContext(ctx).Model(&models.TimeEntry{}).Select("COALESCE(SUM(minutes), 0)").
		Where("id > ?", w.before["time_entries"]).Scan(&minutes).Error; err != nil {
		return fmt.Errorf("add up the time imported: %w", err)
	}
	if want := int64(w.file.Manifest.Totals.TimeEntries.Minutes); want != minutes {
		w.manifestProblem("totals.time_entries.minutes is %d, and the time imported comes to %d minutes.", want,
			minutes)
	}
	return nil
}

// compare notes a problem with the manifest's total at, want in currency,
// unless it is got, which says ends the problem's sentence.
func (w *work) compare(at string, want importfile.Money, currency string, got int64, says string) {
	// The reader has checked the manifest's totals are amounts of their
	// currencies, and one left out is nothing.
	n, _ := want.Minor(currency)
	if n != got {
		w.manifestProblem("%s is %s, and "+says, at, importfile.MoneyOf(n, currency), importfile.MoneyOf(got, currency))
	}
}

// manifestProblem notes what is wrong with the manifest: a total that is
// not what the records written come to.
func (w *work) manifestProblem(format string, args ...any) {
	w.problems.Add(Problem{File: importfile.ManifestName, Text: fmt.Sprintf(format, args...)})
}

// currencies are the currencies of the manifest's totals of a kind and of
// what was imported, in order.
func currencies[T any](file map[string]T, got map[string]int64) []string {
	all := slices.Collect(maps.Keys(file))
	for cur := range got {
		if !slices.Contains(all, cur) {
			all = append(all, cur)
		}
	}
	slices.Sort(all)
	return all
}
