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

package settings

import (
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
)

// A reminder before the due date goes one of the few days offered before
// it, and those after it are up to three days, each from 1 to 365 and later
// than the one before; none at all is allowed. Anything else is refused,
// said in words by what it is called.
func TestWhenRemindersGo(t *testing.T) {
	tests := []struct {
		name    string
		change  func(*LateFees)
		setting string // "" when it passes
		says    string
	}{
		{"as first start leaves them", func(*LateFees) {}, "", ""},
		{"a day before, and a week after", func(l *LateFees) { l.RemindBeforeDays, l.RemindAfter = 1, "7" }, "", ""},
		{"none before, as a week before is still checked", func(l *LateFees) {
			l.RemindBefore, l.RemindBeforeDays = false, 7
		}, "", ""},
		{"none after", func(l *LateFees) { l.RemindAfter = "" }, "", ""},
		{"spaces and empty boxes", func(l *LateFees) { l.RemindAfter = " 3, , 07 ,14 " }, "", ""},
		{"the last a year on", func(l *LateFees) { l.RemindAfter = "30,90,365" }, "", ""},
		{"two days before", func(l *LateFees) { l.RemindBeforeDays = 2 }, "remind_before_days",
			"The days before the due date must be one of: 1, 3, 7."},
		{"four after", func(l *LateFees) { l.RemindAfter = "3,7,14,30" }, "remind_after",
			"The days after the due date are 3 at most."},
		{"a word", func(l *LateFees) { l.RemindAfter = "3,a week" }, "remind_after",
			"The days after the due date are whole numbers of days, from 1 to 365."},
		{"the due date itself", func(l *LateFees) { l.RemindAfter = "0,7" }, "remind_after",
			"The days after the due date are whole numbers of days, from 1 to 365."},
		{"more than a year on", func(l *LateFees) { l.RemindAfter = "3,366" }, "remind_after",
			"The days after the due date are whole numbers of days, from 1 to 365."},
		{"falling", func(l *LateFees) { l.RemindAfter = "14,7" }, "remind_after",
			"The days after the due date must rise, each later than the one before."},
		{"the same day twice", func(l *LateFees) { l.RemindAfter = "7,7" }, "remind_after",
			"The days after the due date must rise, each later than the one before."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := defaults()
			tt.change(&v.LateFees)
			v = tidy(v)
			err := check(SectionLateFees, v)
			if tt.setting == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			e, ok := apierr.As(err)
			if !ok || e.Code != apierr.CodeValidation || e.Details["setting"] != tt.setting || e.Message != tt.says {
				t.Fatalf("check = %v, want %s refused saying %q", err, tt.setting, tt.says)
			}
		})
	}
}

// A first start reminds 3 days before the due date, and 3, 7 and 14 days
// after it. The days after are kept as plain whole numbers, without the
// spaces, the empty boxes or the zeros in front that a form may send.
func TestTheRemindersAsFirstStartLeavesThem(t *testing.T) {
	l := defaults().LateFees
	if !l.RemindBefore || l.RemindBeforeDays != 3 || l.RemindAfter != "3,7,14" || !slices.Equal(l.After(), []int{3, 7, 14}) {
		t.Errorf("first start = %+v", l)
	}
	s := newService(t, openDB(t), Options{})
	saved, err := s.Save(t.Context(), edit(SectionLateFees, map[string]any{
		"remind_before": false, "remind_before_days": 7, "remind_after": " 5, ,010 ,",
	}))
	if err != nil {
		t.Fatal(err)
	}
	got := saved.Values.LateFees
	if got.RemindBefore || got.RemindBeforeDays != 7 || got.RemindAfter != "5,10" || !slices.Equal(got.After(), []int{5, 10}) ||
		strings.Join(saved.Changed, ",") != "remind_before,remind_before_days,remind_after" {
		t.Errorf("saved = %+v, changed %v", got, saved.Changed)
	}
	if got := strings.Join(choices["late_fees.remind_before_days"], ","); got != "1,3,7" {
		t.Errorf("choices for the days before = %s", got)
	}
}

// After gives the days that are days, and nothing for an empty list; an
// item no check would have let through is left out alone.
func TestTheDaysAfterTheDueDate(t *testing.T) {
	for list, want := range map[string][]int{
		"":           nil,
		"3,7,14":     {3, 7, 14},
		"3,soon,14":  {3, 14},
		"0,-2,30":    {30},
		" 1 , 2 ,  ": {1, 2},
	} {
		if got := (LateFees{RemindAfter: list}).After(); !slices.Equal(got, want) {
			t.Errorf("After of %q = %v, want %v", list, got, want)
		}
	}
}

// A late fee is a percent of what is overdue, to two decimal places and 25%
// at most, and a smallest fee of 1,000.00 at most; the first comes 1 to 365
// days after the due date and the next as many after it, a dozen at most on
// one invoice. Turned on, it must come to something. Each refusal names the
// setting, said in words by what it is called.
func TestTheLateFeesRule(t *testing.T) {
	tests := []struct {
		name    string
		change  func(*LateFees)
		setting string // "" when it passes
		says    string
	}{
		{"as first start leaves it", func(*LateFees) {}, "", ""},
		{"turned on as drawn", func(l *LateFees) { l.AddFees = true }, "", ""},
		{"a percent alone", func(l *LateFees) { l.AddFees, l.FeeLeast = true, 0 }, "", ""},
		{"a smallest fee alone", func(l *LateFees) { l.AddFees, l.FeePercent = true, 0 }, "", ""},
		{"the most there may be", func(l *LateFees) {
			l.AddFees, l.FeePercent, l.FeeLeast, l.FeeAfter, l.FeeEvery, l.FeeMost = true, 25, 100_000, 365, 365, 12
		}, "", ""},
		{"nothing at all, while off", func(l *LateFees) { l.FeePercent, l.FeeLeast = 0, 0 }, "", ""},
		{"nothing at all, turned on", func(l *LateFees) { l.AddFees, l.FeePercent, l.FeeLeast = true, 0, 0 }, "fee_percent",
			"The late fee's percent or the smallest late fee must be more than nothing, or late fees turned off."},
		{"below nothing", func(l *LateFees) { l.FeePercent = -1 }, "fee_percent",
			"The late fee's percent must be from 0 to 25, to two decimal places at most."},
		{"more than a quarter", func(l *LateFees) { l.FeePercent = 25.01 }, "fee_percent",
			"The late fee's percent must be from 0 to 25, to two decimal places at most."},
		{"three places", func(l *LateFees) { l.FeePercent = 1.125 }, "fee_percent",
			"The late fee's percent must be from 0 to 25, to two decimal places at most."},
		{"a smallest fee below nothing", func(l *LateFees) { l.FeeLeast = -1 }, "fee_least",
			"The smallest late fee must be from 0 to 100000 of the currency's smallest unit."},
		{"a smallest fee past a thousand", func(l *LateFees) { l.FeeLeast = 100_001 }, "fee_least",
			"The smallest late fee must be from 0 to 100000 of the currency's smallest unit."},
		{"on the due date", func(l *LateFees) { l.FeeAfter = 0 }, "fee_after",
			"The days after the due date before a late fee must be a whole number from 1 to 365."},
		{"more than a year after", func(l *LateFees) { l.FeeAfter = 366 }, "fee_after",
			"The days after the due date before a late fee must be a whole number from 1 to 365."},
		{"every day twice", func(l *LateFees) { l.FeeEvery = 0 }, "fee_every",
			"The days between late fees must be a whole number from 1 to 365."},
		{"no fee at all", func(l *LateFees) { l.FeeMost = 0 }, "fee_most",
			"The most late fees on one invoice must be a whole number from 1 to 12."},
		{"more than a year's", func(l *LateFees) { l.FeeMost = 13 }, "fee_most",
			"The most late fees on one invoice must be a whole number from 1 to 12."},
		{"the reminders still checked first", func(l *LateFees) { l.RemindAfter, l.FeeMost = "7,3", 0 }, "remind_after",
			"The days after the due date must rise, each later than the one before."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := defaults()
			tt.change(&v.LateFees)
			err := check(SectionLateFees, tidy(v))
			if tt.setting == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			e, ok := apierr.As(err)
			if !ok || e.Code != apierr.CodeValidation || e.Details["setting"] != tt.setting || e.Message != tt.says {
				t.Fatalf("check = %v, want %s refused saying %q", err, tt.setting, tt.says)
			}
		})
	}
}

// A first start adds no late fee, and has the drawing's rule ready for when
// one is turned on: 1.5%, at least 25.00, from 14 days after the due date,
// every 30 days, 3 at most, each emailed to the customer, and none taxed.
// Reminders leave alone the invoices autopay is collecting and those with a
// bank payment clearing. A rule saved is kept as typed.
func TestTheLateFeeAsFirstStartLeavesIt(t *testing.T) {
	v := defaults()
	l := v.LateFees
	if l.AddFees || l.FeePercent != 1.5 || l.FeeLeast != 2500 || l.FeeAfter != 14 || l.FeeEvery != 30 || l.FeeMost != 3 ||
		!l.TellCustomer || !l.SkipAutopay || !l.SkipClearing || v.Taxes.LateFees {
		t.Errorf("first start = %+v, taxed %v", l, v.Taxes.LateFees)
	}
	s := newService(t, openDB(t), Options{})
	saved, err := s.Save(t.Context(), edit(SectionLateFees, map[string]any{
		"add_fees": true, "fee_percent": 2.25, "fee_least": 1000, "fee_after": 10, "fee_every": 14, "fee_most": 6,
		"tell_customer": false, "skip_clearing": false,
	}))
	if err != nil {
		t.Fatal(err)
	}
	got := saved.Values.LateFees
	if !got.AddFees || got.FeePercent != 2.25 || got.FeeLeast != 1000 || got.FeeAfter != 10 || got.FeeEvery != 14 ||
		got.FeeMost != 6 || got.TellCustomer || !got.SkipAutopay || got.SkipClearing {
		t.Errorf("saved = %+v", got)
	}
	taxed, err := s.Save(t.Context(), edit(SectionTaxes, map[string]any{"tax_late_fees": true}))
	if err != nil || !taxed.Values.Taxes.LateFees {
		t.Errorf("Save of tax on late fees = %+v, %v", taxed.Values.Taxes, err)
	}
}

// The rule an invoice sent now is sent under is the one set, its percent in
// thousandths of one, which a percent to two places always is to the unit;
// while late fees are off there is none.
func TestTheRuleAnInvoiceIsSentUnder(t *testing.T) {
	tests := []struct {
		name   string
		change func(*LateFees)
		want   *models.SentLateFee
	}{
		{"off", func(*LateFees) {}, nil},
		{"as drawn", func(l *LateFees) { l.AddFees = true },
			&models.SentLateFee{Rate: 1500, Smallest: 2500, After: 14, Every: 30, Most: 3}},
		{"a percent a float cannot hold", func(l *LateFees) { l.AddFees, l.FeePercent, l.FeeLeast = true, 2.01, 0 },
			&models.SentLateFee{Rate: 2010, After: 14, Every: 30, Most: 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := defaults().LateFees
			tt.change(&l)
			if got := l.Rule(); (got == nil) != (tt.want == nil) || (got != nil && *got != *tt.want) {
				t.Errorf("Rule = %+v, want %+v", got, tt.want)
			}
		})
	}
}
