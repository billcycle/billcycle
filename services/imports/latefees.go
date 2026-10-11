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
	"strconv"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/taxes"
)

// lateFeesOf reads the late fees of the file's invoice inv, as written,
// each as BillCycle keeps one, and returns them with what those standing
// add to the invoice's total (models.Invoice.AmountFees). It notes through m
// what BillCycle would not have kept: fees on a draft, which was never
// sent; a fee numbered other than by its place among the invoice's, from
// 1, those removed counted, as BillCycle numbers each and the next after
// them; a fee of nothing, and amounts below 0; taxes that do not come to
// its tax, and a total that is not its amount and its tax, or its amount
// alone, the tax within it, where the prices included the tax; who removed
// a fee that was not removed; more fees standing than an invoice takes,
// whose sums then say nothing; and more than the rule it was sent under
// adds (lateFeeRuleOf), which counts none removed. A fee written without
// the time it was added was added at the start of its day where the
// business is, and never before the invoice was sent.
func (w *work) lateFeesOf(inv *invoice, m *amounts) ([]models.LateFee, int64) {
	f := inv.file
	if len(f.LateFees) == 0 {
		return nil, 0
	}
	if f.Status == models.InvoiceDraft {
		m.bad("late_fees are given, and a draft was never sent, so it takes none.")
		return nil, 0
	}
	sent := inv.row.CreatedAt
	if inv.row.SentAt != nil {
		sent = *inv.row.SentAt
	}
	money := func(n int64) importfile.Money { return importfile.MoneyOf(n, f.Currency) }
	fees := make([]models.LateFee, 0, len(f.LateFees))
	var standing int
	var added int64
	for j, l := range f.LateFees {
		at := "late_fees[" + strconv.Itoa(j+1) + "]"
		// read is whether every amount of the fee was, without which its
		// sums say nothing; one left out is 0.
		read := true
		amount := func(field string, v importfile.Money) int64 {
			if v == "" {
				return 0
			}
			n, ok := m.of(at+"."+field, v)
			read = read && ok
			return n
		}
		// The reader has checked the percentage, and one left out is none.
		rate, _ := l.Rate.Thousandths()
		fee := models.LateFee{
			FeeNo: l.Number, AddedOn: l.AddedOn, AddedAt: instant(l.AddedAt, w.appliedAt(l.AddedOn, sent)),
			Base: amount("base", l.Base), Rate: rate, Smallest: amount("smallest", l.Smallest),
			Amount: amount("amount", l.Amount), Tax: amount("tax", l.Tax), Taxes: []models.LateFeeTax{},
			Total: amount("total", l.Total), RemovedAt: instantOrNil(l.RemovedAt),
		}
		if l.Number != j+1 {
			m.bad("%s.number is %d: each fee is numbered by its place among the invoice's, from 1, those removed "+
				"counted.", at, l.Number)
		}
		for _, n := range []struct {
			field string
			n     int64
		}{{"base", fee.Base}, {"smallest", fee.Smallest}, {"tax", fee.Tax}} {
			if n.n < 0 {
				m.bad("%s.%s is below 0.", at, n.field)
			}
		}
		var taxed int64
		for k, x := range l.Taxes {
			field := "taxes[" + strconv.Itoa(k+1) + "].amount"
			r := w.rates[x.TaxRate]
			n := amount(field, x.Amount)
			if n < 0 {
				m.bad("%s.%s is below 0.", at, field)
			}
			taxed += n
			fee.Taxes = append(fee.Taxes, models.LateFeeTax{Kind: taxes.KindRate, Name: r.name, Rate: r.thousandths,
				Amount: n})
		}
		switch {
		case !read:
		case fee.Amount <= 0:
			m.bad("%s.amount is %s: a late fee is above 0.", at, l.Amount)
		case taxed != fee.Tax:
			m.bad("%s.taxes come to %s, not its tax of %s.", at, money(taxed), money(fee.Tax))
		case fee.Total != fee.Amount+fee.Tax && fee.Total != fee.Amount:
			m.bad("%s.total is %s: a fee comes to its amount and its tax, or to its amount alone where the prices "+
				"included the tax.", at, l.Total)
		}
		if l.RemovedBy != "" {
			if fee.RemovedAt == nil {
				m.bad("%s.removed_by is given, and removed_at is missing: a fee removed says when.", at)
			}
			fee.RemovedBy = w.user(l.RemovedBy).name
		}
		if fee.Standing() {
			standing++
			added += fee.Total
		}
		fees = append(fees, fee)
	}
	if standing > settings.MaxLateFees {
		m.bad("it has %d late fees standing, and an invoice takes %d at most.", standing, settings.MaxLateFees)
		m.read = false
	} else if r := inv.rule; r != nil && r.Most >= 1 && standing > r.Most {
		// A rule's most below 1 is noted as such (lateFeeRuleOf).
		m.bad("it has %d late fees standing, and its rule adds %d at most.", standing, r.Most)
	}
	return fees, added
}

// lateFeeRuleOf is the late fee's rule the file's invoice inv was sent
// under, as BillCycle keeps one (models.SentAs.LateFee), nil when it was
// sent under none. It notes through m a rule Settings › Late fees would
// not have had: a percent above what they allow, or with more than two
// places; a smallest fee below 0, or above what they allow; a rule of no
// fee at all; days, or fees, out of what they allow. A draft was never
// sent under one.
func (w *work) lateFeeRuleOf(inv *invoice, m *amounts) *models.SentLateFee {
	f := inv.file
	r := f.LateFeeRule
	if r == nil {
		return nil
	}
	if f.Status == models.InvoiceDraft {
		m.bad("late_fee_rule is given, and a draft was never sent under one.")
		return nil
	}
	rule := &models.SentLateFee{After: r.After, Every: r.Every, Most: r.Most}
	// The reader has checked the percentage, and one left out is none.
	rule.Rate, _ = r.Rate.Thousandths()
	read := true
	if r.Smallest != "" {
		rule.Smallest, read = m.of("late_fee_rule.smallest", r.Smallest)
	}
	// Settings › Late fees take a percent to two places, which, kept in
	// thousandths, is a multiple of ten.
	if rule.Rate > settings.MaxLateFeePercent*1000 || rule.Rate%10 != 0 {
		m.bad("late_fee_rule.rate is %s, and a late fee's percent is from 0 to %d, to two places at most.", r.Rate,
			settings.MaxLateFeePercent)
	}
	switch {
	case !read:
	case rule.Smallest < 0 || rule.Smallest > settings.MaxLateFeeLeast:
		m.bad("late_fee_rule.smallest is %s, and the smallest late fee is from 0 to %s.", r.Smallest,
			importfile.MoneyOf(settings.MaxLateFeeLeast, f.Currency))
	case rule.Rate == 0 && rule.Smallest == 0:
		m.bad("late_fee_rule adds nothing: its rate or its smallest fee is above 0.")
	}
	for _, d := range []struct {
		field   string
		n, most int
	}{{"after", r.After, settings.MaxLateFeeDay}, {"every", r.Every, settings.MaxLateFeeDay},
		{"most", r.Most, settings.MaxLateFees}} {
		if d.n < 1 || d.n > d.most {
			m.bad("late_fee_rule.%s is %d, and it is from 1 to %d.", d.field, d.n, d.most)
		}
	}
	return rule
}
