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
	"github.com/billcycle/billcycle/models"
)

// BilledAt are the lines of lines the run on the day on bills, before being
// the day of the run before it among the runs worked out together, "" for
// the next to be made: each line from its start (SubscriptionLine.StartsOn),
// and a line billed once only by the first run on or after its start, or by
// the next for one with none. Their order is kept.
func BilledAt(lines []models.SubscriptionLine, on, before string) []models.SubscriptionLine {
	out := make([]models.SubscriptionLine, 0, len(lines))
	for _, l := range lines {
		start := ""
		if l.StartsOn != nil {
			start = *l.StartsOn
		}
		if start > on || l.Once && before != "" && start <= before {
			continue
		}
		out = append(out, l)
	}
	return out
}

// Recurring are the lines of lines billed at each run, not once, which are
// what the subscription bills each time (Subscription.Amount), and what its
// editor shows.
func Recurring(lines []models.SubscriptionLine) []models.SubscriptionLine {
	out := make([]models.SubscriptionLine, 0, len(lines))
	for _, l := range lines {
		if !l.Once {
			out = append(out, l)
		}
	}
	return out
}

// Billing is a run to come with what it bills before tax, and of that what
// lines billed once bring, as its lines were worked out when they were kept.
type Billing struct {
	Run
	Amount, Once int64
}

// Bills are runs, the next to be made first, each with what it bills of
// lines.
func Bills(runs []Run, lines []models.SubscriptionLine) []Billing {
	out := make([]Billing, 0, len(runs))
	before := ""
	for _, r := range runs {
		b := Billing{Run: r}
		for _, l := range BilledAt(lines, r.On, before) {
			b.Amount += l.Amount
			if l.Once {
				b.Once += l.Amount
			}
		}
		out, before = append(out, b), r.On
	}
	return out
}

// lastLine is the highest number of lines, 0 for none: a line added after
// them takes the next, the numbers of lines billed once and taken off by a
// run being gone.
func lastLine(lines []models.SubscriptionLine) int {
	n := 0
	for _, l := range lines {
		n = max(n, l.LineNo)
	}
	return n
}

// startRuns is how many of a subscription's runs to come a quote's part
// billed with it is looked for among: a year of monthly runs.
const startRuns = 12

// Part is a quote's one-time part that a subscription bills with a run
// (models.QuoteOnceSubscription), while it waits for it: the day of that
// run, what the part comes to, and what the run bills besides of the lines
// billed at every run.
type Part struct {
	On           string
	Amount, With int64
}

// PartOf is the part the quote with id bills once that sub, with lines, is
// to bill; nil once its run has billed it, or when none of its runs to come
// will.
func PartOf(sub models.Subscription, lines []models.SubscriptionLine, quote uint64) *Part {
	before := ""
	for _, r := range Next(sub, startRuns) {
		p, found := Part{On: r.On}, false
		for _, l := range BilledAt(lines, r.On, before) {
			switch {
			case !l.Once:
				p.With += l.Amount
			case l.QuoteID != nil && *l.QuoteID == quote:
				p.Amount, found = p.Amount+l.Amount, true
			}
		}
		if found {
			return &p
		}
		before = r.On
	}
	return nil
}
