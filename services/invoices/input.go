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

package invoices

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/products"
	"github.com/billcycle/billcycle/utils"
)

// Input is a draft as the editor sends it.
type Input struct {
	// Customer is the slug of who it is to.
	Customer string
	// SendTo is every address it goes to.
	SendTo []string
	Title  string
	// IssuedOn is the day it is dated, and DueOn the day it is due, as
	// 2006-01-02; an empty DueOn is TermsDays after IssuedOn.
	IssuedOn  string
	TermsDays int
	DueOn     string
	Note      string
	TermsText string
	Lines     []LineInput
	// Reminders keeps the invoice in reminders, or leaves it out. Nil leaves
	// a draft's as it is, and puts a new one in.
	Reminders *bool
	// Autopay has autopay charge the invoice once it is sent, as its
	// customer agreed (models.Invoice.AutopayAgreed). Nil leaves a draft's
	// as it is, and leaves a new one to be paid by hand.
	Autopay *bool
	// LateFees keeps the invoice in late fees, or leaves it out. Nil leaves
	// a draft's as it is, and puts a new one in.
	LateFees *bool
	// WaysOff are the ways to pay the invoice does not take, some of
	// models.InvoiceWays, of which one that is offered stays on
	// (models.Invoice.WaysOff). Nil leaves a draft's as they are, and has a
	// new one take every way.
	WaysOff []string
	// Parts lets the invoice be paid online in parts while Settings ›
	// Payments does, or has it paid all at once. Nil leaves a draft's as it
	// is, and lets a new one's.
	Parts *bool
	// Fields are what the draft holds in the business's own fields on
	// invoices (Settings › Custom fields), by variable: a field the editor
	// leaves out keeps what it holds (customfields.Entered).
	Fields customfields.Entered
}

// LineInput is one line as the editor sends it.
type LineInput struct {
	// Kind is models.LineItem or models.LineDiscount; empty is an item.
	Kind string
	// Product is the slug of the product the line was filled in from, or "".
	Product     string
	Description string
	Details     string
	// Quantity is in thousandths, UnitPrice in minor units.
	Quantity  int64
	UnitPrice int64
	Taxable   bool
	// DiscountPercent is in thousandths of a percent; a discount takes it or
	// DiscountAmount, in minor units, and not both.
	DiscountPercent int
	DiscountAmount  int64
	// Monthly marks an item billed every month, as a quote's can be; every
	// other line is billed once. An invoice bills each of its lines once,
	// and a discount comes off the lines billed once.
	Monthly bool
	// TimeRef is the reference of the time or the milestone an item of a
	// draft bills, as the draft gave it (models.InvoiceLine.TimeRef), and ""
	// on any other line.
	TimeRef string
}

// The longest and largest each part may be. Lengths are in bytes, which is
// never more characters than a column holds on any engine; amounts keep a
// line's worth, quantity times price, well within int64.
const (
	maxTitle       = 255
	maxDescription = 255
	maxDetails     = 2000
	maxNote        = 1000
	// maxTermsDays is a year, the longest terms anybody gives.
	maxTermsDays = 365
	// maxLines is far more than an invoice anybody reads has.
	maxLines = 200
	// maxQuantity is a million, in thousandths.
	maxQuantity int64 = 1_000_000_000
	// maxPrice is what a product may cost (products.MaxPrice), so that any
	// product fills in a line.
	maxPrice = products.MaxPrice
	// wholePercent is 100%, in thousandths of a percent.
	wholePercent = 100_000
)

// invalid is a refusal of the field named, which the editor shows under it.
func invalid(field, format string, args ...any) error {
	return apierr.Validation(format, args...).WithDetails(map[string]any{"field": field})
}

// draft is an Input as it is kept, its customer still to be found.
type draft struct {
	customer string
	invoice  models.Invoice
	lines    []line
}

// line is a line as it is kept, its product still to be found, and whether
// it is billed every month (LineInput.Monthly).
type line struct {
	product string
	monthly bool
	// typed is the line's place among the lines as they were typed, which
	// those with nothing typed on them, left out, no longer match.
	typed int
	models.InvoiceLine
}

// tidy checks in and returns it as it will be kept, or says which part is
// wrong. Lines with nothing typed on them are left out, as the editor starts
// a new invoice with an empty one.
func tidy(in Input) (draft, error) {
	var d draft
	d.customer = strings.TrimSpace(in.Customer)
	inv := &d.invoice
	var err error
	if inv.SendTo, err = recipients("send_to", "An invoice", in.SendTo); err != nil {
		return draft{}, err
	}
	if inv.Title, err = oneLine("title", in.Title, maxTitle); err != nil {
		return draft{}, err
	}
	issued, err := day("issued_on", in.IssuedOn, "The invoice needs the day it is dated.")
	if err != nil {
		return draft{}, err
	}
	inv.IssuedOn = issued.Format(time.DateOnly)
	if in.TermsDays < 0 || in.TermsDays > maxTermsDays {
		return draft{}, invalid("terms_days", "Terms are 0 to %d days.", maxTermsDays)
	}
	inv.TermsDays = in.TermsDays
	inv.DueOn = issued.AddDate(0, 0, in.TermsDays).Format(time.DateOnly)
	if strings.TrimSpace(in.DueOn) != "" {
		due, err := day("due_on", in.DueOn, "")
		if err != nil {
			return draft{}, err
		}
		if due.Before(issued) {
			return draft{}, invalid("due_on", "An invoice cannot be due before the day it is dated.")
		}
		inv.DueOn = due.Format(time.DateOnly)
	}
	if inv.Note, err = paragraphs("note", in.Note); err != nil {
		return draft{}, err
	}
	if inv.TermsText, err = paragraphs("terms_text", in.TermsText); err != nil {
		return draft{}, err
	}
	if in.Reminders != nil {
		inv.RemindersOff = !*in.Reminders
	}
	if in.Autopay != nil {
		inv.AutopayAgreed = *in.Autopay
	}
	if in.LateFees != nil {
		inv.LateFeesOff = !*in.LateFees
	}
	for _, way := range in.WaysOff {
		if !slices.Contains(models.InvoiceWays, way) {
			return draft{}, invalid("ways_off", "There is no way to pay %q.", way)
		}
	}
	inv.TurnOff(in.WaysOff)
	if in.Parts != nil {
		inv.PartsOff = !*in.Parts
	}
	if d.lines, err = tidyLines(in.Lines, false); err != nil {
		return draft{}, err
	}
	return d, nil
}

// tidyLines checks the lines typed and returns them as they will be kept,
// numbered from 1, leaving out those with nothing typed on them. monthly
// lets an item be billed every month, as a quote's can be; without it, as
// on an invoice, a line marked so is refused.
func tidyLines(in []LineInput, monthly bool) ([]line, error) {
	if len(in) > maxLines {
		return nil, invalid("lines", "An invoice can have %d lines at most.", maxLines)
	}
	var out []line
	for i, typed := range in {
		l, keep, err := tidyLine(i+1, typed, monthly)
		if err != nil {
			return nil, err
		}
		if keep {
			l.LineNo, l.typed = len(out)+1, i
			out = append(out, l)
		}
	}
	return out, nil
}

// tidyLine is the nth line typed as it will be kept, or false when nothing
// was typed on it. monthly is whether an item may be billed every month.
func tidyLine(n int, in LineInput, monthly bool) (line, bool, error) {
	field := func(part string) string { return fmt.Sprintf("lines.%d.%s", n-1, part) }
	l := line{product: strings.TrimSpace(in.Product), monthly: in.Monthly}
	l.Kind = in.Kind
	if l.Kind == "" {
		l.Kind = models.LineItem
	}
	var err error
	if l.Description, err = oneLine(field("description"), in.Description, maxDescription); err != nil {
		return line{}, false, err
	}
	if l.Details, err = paragraphsOf(field("details"), in.Details, maxDetails); err != nil {
		return line{}, false, err
	}
	switch l.Kind {
	case models.LineItem:
		if l.Description == "" && l.Details == "" && in.UnitPrice == 0 && l.product == "" {
			return line{}, false, nil
		}
		if l.Description == "" {
			return line{}, false, invalid(field("description"), "Say what line %d is for.", n)
		}
		if in.Quantity <= 0 || in.Quantity > maxQuantity {
			return line{}, false, invalid(field("quantity"), "A quantity is above 0, and a million at most.")
		}
		if in.UnitPrice < 0 {
			return line{}, false, invalid(field("unit_price"), "A price is never below 0: take money off with a discount.")
		}
		if in.UnitPrice > maxPrice {
			return line{}, false, invalid(field("unit_price"), "That price is too large.")
		}
		if in.Monthly && !monthly {
			return line{}, false, invalid(field("monthly"), "An invoice bills each of its lines once.")
		}
		l.Quantity, l.UnitPrice, l.Taxable, l.TimeRef = in.Quantity, in.UnitPrice, in.Taxable, in.TimeRef
	case models.LineDiscount:
		// A discount takes its share of the lines above it billed once: what
		// is billed every month is billed later, by invoices of its own.
		if in.Monthly {
			return line{}, false, invalid(field("monthly"), "A discount comes off what is billed once.")
		}
		switch {
		case in.DiscountPercent != 0 && in.DiscountAmount != 0:
			return line{}, false, invalid(field("discount"), "A discount is a percent or an amount, not both.")
		case in.DiscountPercent < 0 || in.DiscountPercent > wholePercent:
			return line{}, false, invalid(field("discount"), "A discount is more than 0%%, and 100%% at most.")
		case in.DiscountAmount < 0:
			return line{}, false, invalid(field("discount"), "A discount is an amount above 0.")
		case in.DiscountAmount > maxPrice:
			return line{}, false, invalid(field("discount"), "That discount is too large.")
		case in.DiscountPercent == 0 && in.DiscountAmount == 0:
			return line{}, false, invalid(field("discount"), "Say how much the discount takes off.")
		}
		l.DiscountPercent, l.DiscountAmount = in.DiscountPercent, in.DiscountAmount
	default:
		return line{}, false, invalid(field("kind"), "There is no kind of line %q.", in.Kind)
	}
	return l, true, nil
}

// recipients are the addresses what goes to ("An invoice"), each once, in the
// order typed, refused under field. A draft may have none yet.
func recipients(field string, what apierr.Phrase, typed []string) ([]string, error) {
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
		return nil, invalid(field, "%s can go to %d addresses at most.", what, models.MaxSendTo)
	}
	return out, nil
}

// day is a date typed as 2006-01-02. Empty is refused with needed, or, when
// needed is empty, as not a date.
func day(field, typed string, needed apierr.Phrase) (time.Time, error) {
	t := strings.TrimSpace(typed)
	if t == "" && needed != "" {
		return time.Time{}, invalid(field, "%s", needed)
	}
	d, err := time.Parse(time.DateOnly, t)
	if err != nil {
		return time.Time{}, invalid(field, "%q is not a date, written as 2026-12-31.", t)
	}
	return d, nil
}

// oneLine is a line of text as it is kept: trimmed, with its runs of spaces
// made one.
func oneLine(field, typed string, limit int) (string, error) {
	t := strings.Join(strings.Fields(typed), " ")
	switch {
	case !utf8.ValidString(t):
		return "", invalid(field, "That is not text.")
	case len(t) > limit:
		return "", invalid(field, "That is too long: %d characters at most.", limit)
	}
	return t, nil
}

// paragraphs is a note of at most maxNote bytes as it is kept.
func paragraphs(field, typed string) (string, error) {
	return paragraphsOf(field, typed, maxNote)
}

// CheckNote is a note to the customer as an invoice keeps it, refused under
// note as saving a draft with it would be: a subscription keeps the note
// each invoice it makes is given.
func CheckNote(typed string) (string, error) {
	return paragraphs("note", typed)
}

// paragraphsOf is text of more than one line as it is kept: each line
// without the spaces at its end, and the whole without spaces or blank lines
// at either end. The blank lines between paragraphs are kept, as they are
// printed.
func paragraphsOf(field, typed string, limit int) (string, error) {
	lines := strings.Split(strings.ReplaceAll(typed, "\r\n", "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRightFunc(l, unicode.IsSpace)
	}
	t := strings.TrimSpace(strings.Join(lines, "\n"))
	switch {
	case !utf8.ValidString(t):
		return "", invalid(field, "That is not text.")
	case len(t) > limit:
		return "", invalid(field, "That is too long: %d characters at most.", limit)
	}
	return t, nil
}
