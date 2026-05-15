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
	"strconv"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// LateFeeTerms are the terms an invoice sent under the late fee's rule r
// prints at its foot, in lang (English when there is no catalog for it), its
// amounts in currency: its terms, days, in words, and the rule's sentence.
// "Payment is due within 15 days. A late fee of 1.5% a month, at least
// $25.00, is added from 14 days after the due date." They are written once,
// when it is sent, and kept with it as its terms, so that what it said stays
// said whatever the rule comes to.
func (s *Service) LateFeeTerms(lang string, days int, r models.SentLateFee, currency string) string {
	w, ok := s.words[lang]
	if !ok {
		w = s.words[fallback]
	}
	return w.lateFeeTerms(days, r, currency)
}

// lateFeeTerms are LateFeeTerms in w's words. A rule of no percent is a
// fixed fee, said as its smallest; one of no smallest fee says none.
func (w words) lateFeeTerms(days int, r models.SentLateFee, currency string) string {
	due := w.t("lateFee.dueNow")
	switch {
	case days == 1:
		due = w.t("lateFee.dueOne")
	case days > 1:
		due = w.t("lateFee.dueMany", "n", strconv.Itoa(days))
	}
	least := utils.Money(r.Smallest, currency)
	fee, key := percent(r.Rate), "lateFee.terms"
	switch {
	case r.Rate == 0:
		fee = least
	case r.Smallest > 0:
		key = "lateFee.termsLeast"
	}
	after := w.t("lateFee.afterMany", "n", strconv.Itoa(r.After))
	if r.After == 1 {
		after = w.t("lateFee.afterOne")
	}
	return due + " " + w.t(key, "rule", w.lateFeeEvery(fee, r), "least", least, "after", after)
}

// lateFeeRule is the rule r as a statement says it under a fee it added, in
// the words of the terms: how much each fee is and how often, "1.5% a month,
// at least $25.00". A rule of no percent is a fixed fee, said as its
// smallest; one of no smallest fee says none.
func (w words) lateFeeRule(r models.SentLateFee, currency string) string {
	least := utils.Money(r.Smallest, currency)
	switch {
	case r.Rate == 0:
		return w.lateFeeEvery(least, r)
	case r.Smallest > 0:
		return w.t("lateFee.ruleLeast", "rule", w.lateFeeEvery(percent(r.Rate), r), "least", least)
	}
	return w.lateFeeEvery(percent(r.Rate), r)
}

// lateFeeEvery is fee, a percent or an amount, with how often the rule adds
// it: "1.5% a month" while it is every 30 days, as a month is near enough,
// and "1.5% every 14 days" otherwise. A rule of one fee at most adds it once,
// which is the fee alone.
func (w words) lateFeeEvery(fee string, r models.SentLateFee) string {
	switch {
	case r.Most == 1:
		return fee
	case r.Every == 30:
		return w.t("lateFee.month", "fee", fee)
	case r.Every == 1:
		return w.t("lateFee.daily", "fee", fee)
	}
	return w.t("lateFee.every", "fee", fee, "n", strconv.Itoa(r.Every))
}

// feeRows are the late fees standing on the sheet's invoice, each a line of
// its totals with the day it was added, between the taxes and the total
// they are part of, and the tax on one that was taxed on a line under it.
// Each fee's lines come to what it added to the total: with prices that
// include the tax, the fee less its tax, and the tax.
func (s *sheet) feeRows() []totalRow {
	var rows []totalRow
	for _, f := range s.inv.Fees {
		rows = append(rows, s.mutedRow(s.w.t("lateFee.line", "date", utils.MonthDay(f.AddedOn)), s.amount(f.Amount)))
		if f.Tax != 0 {
			rows = append(rows, s.mutedRow(s.w.t("lateFee.tax"), s.amount(f.Tax)))
		}
	}
	return rows
}
