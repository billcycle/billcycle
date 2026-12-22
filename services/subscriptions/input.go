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

package subscriptions

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
)

// How a subscription ends, as the editor's Ends offers it.
const (
	// EndsNever runs it until it is ended.
	EndsNever = "never"
	// EndsOn makes no run after a day.
	EndsOn = "on"
	// EndsAfter makes so many invoices in all.
	EndsAfter = "after"
)

// Input is a subscription as the editor sends it.
type Input struct {
	// Customer is the slug of who it bills.
	Customer string
	Name     string
	Lines    []invoices.LineInput
	// Kept is, for each of Lines, the ID of the subscription's line it was
	// as the editor opened it, 0 for a line added: a line kept keeps what
	// the editor does not show of it, the quote that added it. It may be
	// shorter than Lines, or empty, for none kept.
	Kept []uint64
	// EveryCount and EveryUnit are how often it runs, and OnDay the day of
	// the month it runs on, for a schedule in months or years.
	EveryCount int
	EveryUnit  string
	OnDay      int
	// StartsOn is the day of its first run, as 2006-01-02. It is kept only
	// while the subscription has made no invoice.
	StartsOn  string
	TermsDays int
	// Ends is one of EndsNever, EndsOn, with the day in EndsOnDay, and
	// EndsAfter, with how many invoices in EndsAfterRuns; empty is
	// EndsNever.
	Ends          string
	EndsOnDay     string
	EndsAfterRuns int
	SendItself    bool
	// ChargeItself has autopay charge each invoice, which it can only
	// while the customer's autopay is on.
	ChargeItself bool
	// Note is printed under the lines of each invoice it makes.
	Note string
	// Made is, for working out only, how many invoices the subscription has
	// made already, which one that ends after so many counts down from.
	// Saving reads it from the subscription kept.
	Made int
}

// The longest and largest each part may be.
const (
	// maxName is a column's worth, as an invoice's title is.
	maxName = 255
	// maxCount is how many units apart its runs may be: far more than
	// anybody bills every so often by.
	maxCount = 99
	// maxTermsDays is a year, as an invoice's.
	maxTermsDays = 365
	// maxRuns is how many invoices it may be set to make in all.
	maxRuns = 999
)

// invalid is a refusal of the field named, which the editor shows under it.
func invalid(field, format string, args ...any) error {
	return apierr.Validation(format, args...).WithDetails(map[string]any{"field": field})
}

// plan is an Input as it is kept, its customer still to be found and its
// lines still to be checked.
type plan struct {
	customer string
	sub      models.Subscription
	lines    []invoices.LineInput
	kept     []uint64
}

// tidy checks in and returns it as it will be kept, or says which part is
// wrong. What it needs before it is saved, a customer, a name and a line, it
// leaves to ready: the editor works a subscription out as it is typed, before
// it has them.
func tidy(in Input) (plan, error) {
	p := plan{customer: strings.TrimSpace(in.Customer), lines: in.Lines, kept: in.Kept}
	sub := &p.sub
	sub.Name = strings.Join(strings.Fields(in.Name), " ")
	switch {
	case !utf8.ValidString(sub.Name):
		return plan{}, invalid("name", "That is not text.")
	case len(sub.Name) > maxName:
		return plan{}, invalid("name", "That is too long: %d characters at most.", maxName)
	}
	switch in.EveryUnit {
	case models.EveryDays, models.EveryWeeks:
	case models.EveryMonths, models.EveryYears:
		if in.OnDay < 1 || in.OnDay > 31 {
			return plan{}, invalid("on_day", "A day of the month is 1 to 31.")
		}
		sub.OnDay = in.OnDay
	default:
		return plan{}, invalid("every_unit", "A subscription runs every so many days, weeks, months or years.")
	}
	if in.EveryCount < 1 || in.EveryCount > maxCount {
		return plan{}, invalid("every_count", "A subscription runs every 1 to %d days, weeks, months or years.", maxCount)
	}
	sub.EveryCount, sub.EveryUnit = in.EveryCount, in.EveryUnit
	starts, err := date("starts_on", in.StartsOn, "Say when its first invoice is made.")
	if err != nil {
		return plan{}, err
	}
	sub.StartsOn = starts.Format(time.DateOnly)
	if in.TermsDays < 0 || in.TermsDays > maxTermsDays {
		return plan{}, invalid("terms_days", "Terms are 0 to %d days.", maxTermsDays)
	}
	sub.TermsDays = in.TermsDays
	switch in.Ends {
	case "", EndsNever:
	case EndsOn:
		ends, err := date("ends_on", in.EndsOnDay, "Say the last day it runs on.")
		if err != nil {
			return plan{}, err
		}
		if ends.Before(starts) {
			return plan{}, invalid("ends_on", "It cannot end before it starts.")
		}
		on := ends.Format(time.DateOnly)
		sub.EndsOn = &on
	case EndsAfter:
		if in.EndsAfterRuns < 1 || in.EndsAfterRuns > maxRuns {
			return plan{}, invalid("ends_after", "It ends after 1 to %d invoices.", maxRuns)
		}
		n := in.EndsAfterRuns
		sub.EndsAfter = &n
	default:
		return plan{}, invalid("ends", "A subscription ends never, on a day, or after so many invoices.")
	}
	sub.SendItself, sub.ChargeItself = in.SendItself, in.ChargeItself
	// Its note is each invoice's, and is checked as an invoice's is.
	if sub.Note, err = invoices.CheckNote(in.Note); err != nil {
		return plan{}, err
	}
	return p, nil
}

// date is a day typed as 2006-01-02; empty is refused with needed.
func date(field, typed string, needed apierr.Phrase) (time.Time, error) {
	t := strings.TrimSpace(typed)
	if t == "" {
		return time.Time{}, invalid(field, "%s", needed)
	}
	d, err := time.Parse(time.DateOnly, t)
	if err != nil {
		return time.Time{}, invalid(field, "%q is not a date, written as 2026-12-31.", t)
	}
	return d, nil
}

// endOf is where sub's schedule stops, with made invoices made already.
func endOf(sub models.Subscription, made int) End {
	end := Never
	if sub.EndsOn != nil {
		end.On = day(*sub.EndsOn)
	}
	if sub.EndsAfter != nil {
		end.Left = max(*sub.EndsAfter-made, 0)
	}
	return end
}
