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

package quotes

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// Input is a quote as the editor sends it.
type Input struct {
	// Customer is the slug of who it is for.
	Customer string
	// SendTo is every address it goes to.
	SendTo []string
	Title  string
	// IssuedOn is the day it is dated, and ValidUntil the last day it can be
	// approved, as 2006-01-02.
	IssuedOn   string
	ValidUntil string
	Note       string
	// PreparedBy is the ID of the member of staff who prepared it; 0 keeps
	// who prepared it before, and is whoever saves a new one.
	PreparedBy uint64
	// Lines are its lines, each billed once or every month
	// (invoices.LineInput.Monthly).
	Lines []invoices.LineInput
	// OneTimeAs is what approving it does with what it bills once, one of
	// the models.QuoteOnce choices, "" for an invoice for all of it; and
	// DepositPercent the deposit asked when that is the deposit invoice, a
	// whole percent of what it comes to once.
	OneTimeAs      string
	DepositPercent int
	// MonthlyAs is what approving it does with what it bills every month,
	// one of the models.QuoteMonthly choices, "" for a subscription of its
	// own; and Subscription the ID of the customer's subscription it is
	// added to, when it is added to one.
	MonthlyAs    string
	Subscription uint64
	// SignedCopy emails the signed copy to where it was sent once the
	// customer approves it online (models.Quote.SignedCopy).
	SignedCopy bool
	// Fields are what the quote holds in the business's own fields on
	// quotes (Settings › Custom fields), by variable: a field the editor
	// leaves out keeps what it holds (customfields.Entered).
	Fields customfields.Entered
}

// maxTitle is the longest a title may be, in bytes, which is never more
// characters than its column holds on any engine.
const maxTitle = 255

// invalid is a refusal of the field named, which the editor shows under it.
func invalid(field, format string, args ...any) error {
	return apierr.Validation(format, args...).WithDetails(map[string]any{"field": field})
}

// draft is an Input as it is kept, its customer, its preparer and its lines
// still to be found and worked out.
type draft struct {
	customer string
	quote    models.Quote
}

// tidy checks in, but for its lines, which are worked out with its customer,
// and returns it as it will be kept, or says which part is wrong.
func tidy(in Input) (draft, error) {
	d := draft{customer: strings.TrimSpace(in.Customer)}
	q := &d.quote
	var err error
	if q.SendTo, err = recipients("send_to", in.SendTo); err != nil {
		return draft{}, err
	}
	q.Title = strings.Join(strings.Fields(in.Title), " ")
	switch {
	case !utf8.ValidString(q.Title):
		return draft{}, invalid("title", "That is not text.")
	case len(q.Title) > maxTitle:
		return draft{}, invalid("title", "That is too long: %d characters at most.", maxTitle)
	}
	issued, err := day("issued_on", in.IssuedOn, "The quote needs the day it is dated.")
	if err != nil {
		return draft{}, err
	}
	until, err := day("valid_until", in.ValidUntil, "Say the last day the quote can be approved.")
	if err != nil {
		return draft{}, err
	}
	if until.Before(issued) {
		return draft{}, invalid("valid_until", "A quote is valid until the day it is dated, or later.")
	}
	q.IssuedOn, q.ValidUntil = issued.Format(time.DateOnly), until.Format(time.DateOnly)
	if q.Note, err = invoices.CheckNote(in.Note); err != nil {
		return draft{}, err
	}
	q.PreparedByID, q.SignedCopy = in.PreparedBy, in.SignedCopy
	if err := approving(q, in); err != nil {
		return draft{}, err
	}
	return d, nil
}

// approving puts in's choices of what approving q does into q, or says which
// is wrong: a deposit asked is 1% to 99% of what it comes to once, and lines
// added to a subscription need the subscription. A deposit is kept only with
// its invoice, and a subscription only for lines added to it. Billing what
// it bills once with the subscription is kept as chosen, and left for the
// lines to settle (worked), as they may bill nothing every month yet.
func approving(q *models.Quote, in Input) error {
	switch in.OneTimeAs {
	case "", models.QuoteOnceInvoice:
		q.OneTimeAs = models.QuoteOnceInvoice
	case models.QuoteOnceLater, models.QuoteOnceSubscription:
		q.OneTimeAs = in.OneTimeAs
	case models.QuoteOnceDeposit:
		if in.DepositPercent < 1 || in.DepositPercent > settings.MaxDeposit {
			return invalid("deposit_percent", "A deposit is 1%% to %d%% of the one-time total.", settings.MaxDeposit)
		}
		q.OneTimeAs, q.DepositPercent = models.QuoteOnceDeposit, in.DepositPercent
	default:
		return invalid("one_time_as",
			"Approving sends a deposit invoice, invoices all of it, bills it with the subscription, or leaves it to you.")
	}
	switch in.MonthlyAs {
	case "", models.QuoteMonthlyOwn:
		q.MonthlyAs = models.QuoteMonthlyOwn
	case models.QuoteMonthlyAdd:
		if in.Subscription == 0 {
			return invalid("subscription", "Choose the subscription it is added to.")
		}
		id := in.Subscription
		q.MonthlyAs, q.SubscriptionID = models.QuoteMonthlyAdd, &id
	default:
		return invalid("monthly_as", "Approving adds it to a subscription, or starts one of its own.")
	}
	return nil
}

// recipients are the addresses a quote goes to, each once, in the order
// typed, refused under field. A draft may have none yet.
func recipients(field string, typed []string) ([]string, error) {
	out := []string{}
	for _, t := range typed {
		e := strings.TrimSpace(t)
		if e == "" {
			continue
		}
		if !utils.IsEmailAddress(e) {
			return nil, invalid(field, "%q is not an email address.", e)
		}
		if len(e) > models.MaxToAddress {
			return nil, invalid(field, "That address is too long to be delivered to.")
		}
		if !slices.ContainsFunc(out, func(o string) bool { return strings.EqualFold(o, e) }) {
			out = append(out, e)
		}
	}
	if len(out) > models.MaxSendTo {
		return nil, invalid(field, "A quote can go to %d addresses at most.", models.MaxSendTo)
	}
	return out, nil
}

// day is a date typed as 2006-01-02, refused under field: empty with needed,
// and anything else that is not a date as not one.
func day(field, typed string, needed apierr.Phrase) (time.Time, error) {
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
