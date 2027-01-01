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
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/settings"
)

// maxExamples is how many examples a warning names; the rest are counted.
const maxExamples = 10

// Warning is one thing worth knowing before an import, which does not stop
// it: what it is, by its code, which the page and the command each word;
// how many records it is about; what its words need besides; and up to
// maxExamples of the records, each by what its words need, with how many
// more there are.
type Warning struct {
	Code     string              `json:"code"`
	Count    int                 `json:"count"`
	Values   map[string]string   `json:"values,omitempty"`
	Examples []map[string]string `json:"examples,omitempty"`
	More     int                 `json:"more,omitempty"`
}

// The warnings an import gives, by code.
const (
	// WarnUsers are usernames not on Team, whose records come across as the
	// importing Admin's (Values: name). Each example is a username.
	WarnUsers = "users"
	// WarnOptOuts are reminder opt-outs, which come across as they are.
	WarnOptOuts = "opt_outs"
	// WarnLanguages says that the customers' languages come across, for
	// those the file gives one.
	WarnLanguages = "languages"
	// WarnOtherLanguage are customers in a language BillCycle does not write
	// in. A new one is written to in the language new customers start with,
	// and one BillCycle holds as before. Each example is a customer's name
	// and language.
	WarnOtherLanguage = "other_language"
	// WarnPersonNames are people named otherwise under another customer,
	// who keep their first name. Each example is their email, the name
	// kept and the other.
	WarnPersonNames = "person_names"
	// WarnTaxExempt are exempt customers, whose certificates' copies do not
	// come across.
	WarnTaxExempt = "tax_exempt"
	// WarnUnlinked are records that named one of a kind left out (Values:
	// link), which come across without it.
	WarnUnlinked = "unlinked"
	// WarnAutopayOff says the customers come across with autopay off, as
	// no card or account is saved for any.
	WarnAutopayOff = "autopay_off"
	// WarnTaxesKept says the invoices keep the tax they were issued with,
	// and new ones are taxed as Settings › Taxes says (Values: by).
	WarnTaxesKept = "taxes_kept"
	// WarnQuoteReminders are the quotes waiting on their customers that run
	// out within a week, whose reminder the import takes as sent.
	WarnQuoteReminders = "quote_reminders"
	// WarnQuotesUninvoiced are the approved quotes billing something once,
	// with an invoice or later, that no invoice names as the one their
	// approval made, whose pages offer to invoice it. Each example is a
	// quote's number.
	WarnQuotesUninvoiced = "quotes_uninvoiced"
	// WarnBusiness says what sent invoices and quotes show of the
	// business, as Settings › General has it now (Values: business,
	// address).
	WarnBusiness = "business"
	// WarnVoid are the void invoices. Each example is an invoice's number
	// and the reason it was voided.
	WarnVoid = "void"
	// WarnItemAmounts are items whose amount is not their quantity times
	// their price, kept as written. Each example is an invoice's number,
	// the line's place, its amount and price in minor units, its quantity
	// as the file wrote it, and the currency.
	WarnItemAmounts = "item_amounts"
	// WarnPaymentsNumbered are the payments the import numbers (Values:
	// first, last).
	WarnPaymentsNumbered = "payments_numbered"
	// WarnProviderPayments are payments by card, bank account or PayPal,
	// which BillCycle has no record of at the provider, so that a refund
	// of one is made by hand (Values: how many by each method).
	WarnProviderPayments = "provider_payments"
	// WarnNextNumber says where a count goes on from: the highest number
	// that fits, and the next (Values: kind, last, next; and misfits,
	// first_misfit, last_misfit when some do not fit). One is given for
	// each kind of number.
	WarnNextNumber = "next_number"
	// WarnNoNumberFits says no number of a kind fits the form, so the next
	// is as it was set (Values: kind, next, misfits, first_misfit,
	// last_misfit).
	WarnNoNumberFits = "no_number_fits"
	// WarnSubscriptions says how often the subscriptions run, by how many
	// run monthly, quarterly, yearly, weekly and on schedules of their own
	// (Values: monthly, quarterly, yearly, weekly, other), and how many next
	// runs had passed and run later instead (Values: moved). Each example is
	// a move: the customer's name, and the day it was and the day it is.
	WarnSubscriptions = "subscriptions"
	// WarnSubscriptionsEnded are the subscriptions whose end passed before
	// the import, which come across ended. Each example is a customer's
	// name, what it bills for, and the last day it could run on.
	WarnSubscriptionsEnded = "subscriptions_ended"
	// WarnMilestonesPassed are the milestones whose day the projects' run
	// has passed by the import with no invoice billing them, which it does
	// not draft: staff invoice them from their projects.
	WarnMilestonesPassed = "milestones_passed"
	// WarnEarlierLinks counts the invoices and the quotes that keep their
	// earlier links (Values: invoices, quotes), which go on opening them
	// for as long as the import stands (services/earlier).
	WarnEarlierLinks = "earlier_links"
	// WarnInvitations counts the people who had a login, whom the import
	// invites to the portal as it ends.
	WarnInvitations = "invitations"
)

// work is one import worked out from a batch: what each record becomes,
// checked in memory, then written in a transaction.
type work struct {
	s *Service
	// importID is the import's own, which the rows it wrote are noted
	// under.
	importID uint64
	by       audit.Actor
	v        settings.Values
	now      time.Time
	today    string
	batch    *Batch
	file     *importfile.File

	problems Problems
	warnings []*Warning

	// team is staff by username, and unknown the usernames that are not on
	// Team, in the order the file names them.
	team    map[string]member
	unknown []string

	fields        []*field
	customers     []*customer
	products      []*product
	rates         map[string]rate
	quotes        []*quote
	subscriptions []*subscription
	projects      []*project
	invoices      []*invoice
	entries       []*entry
	payments      []*payment
	creditNotes   []*creditNote
	refunds       []*refund
	// fieldByID, customerByID, quoteByID, subscriptionByID, projectByID,
	// invoiceByID, paymentByID and creditNoteByID are the records of those
	// kinds by the file's ids, which other records name them by.
	fieldByID        map[string]*field
	customerByID     map[string]*customer
	quoteByID        map[string]*quote
	subscriptionByID map[string]*subscription
	projectByID      map[string]*project
	invoiceByID      map[string]*invoice
	paymentByID      map[string]*payment
	creditNoteByID   map[string]*creditNote
	// joined is the subscription each quote's approval started or grew,
	// which the quote names once both are written, and billing the
	// subscription that still bills a quote's one-time part with its next
	// run, by a line billed once.
	joined, billing map[*quote]*subscription

	// ids are the IDs the records were written with, by kind and the
	// file's id.
	ids map[string]map[string]uint64
	// wrote are the rows the import wrote, by table, in the order written.
	wrote map[string][]written
	// before is the highest ID each table the import writes had before it.
	before map[string]uint64
	// open is what the open invoices come to once written, by currency,
	// which the dry run says matched the file's totals.
	open []Open
	// moved are the counts the import moved on, as they were and as it
	// left them, which undo puts back.
	moved []counters.Moved

	// progress, when set, is told how far the write has come: done of the
	// total records it writes, each with what is part of it.
	progress    func(Progress)
	done, total int64

	// invite is whether the people who had a login are invited to the
	// portal as the import ends, and invited and notInvited how many were,
	// and how many could not be, once it has.
	invite              bool
	invited, notInvited int

	// beside is what a CSV file's import does to the records BillCycle
	// holds: nil for an import file's.
	beside *beside
}

// newWork starts working out the import of b, by the importing Admin, at
// the service's now, as the settings stand.
func (s *Service) newWork(b *Batch, by audit.Actor) *work {
	now := s.now()
	v := s.settings.Current()
	return &work{
		s: s, by: by, v: v, now: now, today: now.In(zoneOf(v)).Format(time.DateOnly), batch: b, file: b.File,
		fieldByID: map[string]*field{}, customerByID: map[string]*customer{}, quoteByID: map[string]*quote{},
		subscriptionByID: map[string]*subscription{}, projectByID: map[string]*project{},
		invoiceByID: map[string]*invoice{}, rates: map[string]rate{},
		paymentByID: map[string]*payment{}, creditNoteByID: map[string]*creditNote{},
		billing: map[*quote]*subscription{}, ids: map[string]map[string]uint64{}, wrote: map[string][]written{},
	}
}

// zoneOf is where the business is, as Settings › General says, or UTC when
// it names no zone this server knows.
func zoneOf(v settings.Values) *time.Location {
	loc, err := time.LoadLocation(v.General.TimeZone)
	if err != nil {
		return time.UTC
	}
	return loc
}

// problem notes what is wrong with the record of kind at line, with id: in
// the import file's member that holds kind, or in the CSV file, whose
// records their lines alone tell apart.
func (w *work) problem(kind string, line int, id, format string, args ...any) {
	file := importfile.Member(kind)
	if c := w.batch.CSV; c != nil {
		file, id = c.Name, ""
	}
	w.problems.Add(Problem{File: file, Line: line, ID: id, Text: fmt.Sprintf(format, args...)})
}

// warn is the warning with code, added the first time it is asked for, in
// the order the warnings are first given.
func (w *work) warn(code string) *Warning {
	for _, x := range w.warnings {
		if x.Code == code {
			return x
		}
	}
	x := &Warning{Code: code}
	w.warnings = append(w.warnings, x)
	return x
}

// example counts one more record x is about, keeping it as an example while
// fewer than maxExamples are kept.
func (x *Warning) example(values map[string]string) {
	x.Count++
	if len(x.Examples) < maxExamples {
		x.Examples = append(x.Examples, values)
		return
	}
	x.More++
}

// check works out what each record becomes, as far as that can be done in
// memory, and notes what stops the import: everything but what needs the
// rows written, as the IDs, which write does.
func (w *work) check(ctx context.Context) error {
	if err := w.readTeam(ctx); err != nil {
		return err
	}
	if w.batch.CSV != nil {
		if err := w.readCSV(ctx); err != nil {
			return err
		}
	}
	w.checkFields()
	w.checkProducts()
	w.checkRates()
	w.checkCustomers()
	w.checkInvitations()
	w.checkQuotes()
	w.checkSubscriptions()
	w.checkProjects()
	w.checkInvoices()
	w.checkEarlierLinks()
	w.checkBilled()
	w.checkTime()
	w.checkPayments()
	w.checkCreditNotes()
	w.checkRefunds()
	w.checkGiveBack()
	w.checkPaid()
	w.checkNotesLeft()
	w.checkRefunded()
	if w.batch.CSV != nil {
		w.settleCSV()
	}
	for _, link := range slices.Sorted(maps.Keys(w.batch.Unlinked)) {
		w.warnings = append(w.warnings, &Warning{
			Code: WarnUnlinked, Count: w.batch.Unlinked[link], Values: map[string]string{"link": link},
		})
	}
	w.warnUnknown()
	return nil
}

// write writes what check worked out through tx, the import's transaction,
// in the order records name each other, and notes each row it wrote.
func (w *work) write(ctx context.Context, tx *gorm.DB) error {
	w.total = int64(len(w.fields) + len(w.products) + len(w.customers) + len(w.quotes) + len(w.subscriptions) +
		len(w.projects) + len(w.invoices) + len(w.entries) + len(w.payments) + len(w.creditNotes) + len(w.refunds))
	w.report()
	if err := w.readBefore(ctx, tx); err != nil {
		return err
	}
	if err := w.writeFields(ctx, tx); err != nil {
		return err
	}
	if err := w.writeProducts(ctx, tx); err != nil {
		return err
	}
	if err := w.writeCustomers(ctx, tx); err != nil {
		return err
	}
	if err := w.writeQuotes(ctx, tx); err != nil {
		return err
	}
	if err := w.writeSubscriptions(ctx, tx); err != nil {
		return err
	}
	if err := w.writeProjects(ctx, tx); err != nil {
		return err
	}
	if err := w.writeInvoices(ctx, tx); err != nil {
		return err
	}
	if err := w.billMilestones(ctx, tx); err != nil {
		return err
	}
	if err := w.writeTime(ctx, tx); err != nil {
		return err
	}
	if w.beside != nil {
		if err := w.numberBeside(ctx, tx); err != nil {
			return err
		}
	}
	if err := w.writePayments(ctx, tx); err != nil {
		return err
	}
	if err := w.writeCreditNotes(ctx, tx); err != nil {
		return err
	}
	if err := w.writeRefunds(ctx, tx); err != nil {
		return err
	}
	if err := w.writeEarlierLinks(ctx, tx); err != nil {
		return err
	}
	// What the records hold in the file's fields is read back by the
	// fields, once every record is written.
	if err := w.readBack(ctx, tx, "custom_values", "field_id", w.idsOf("custom_fields")); err != nil {
		return err
	}
	if w.beside != nil {
		if err := w.writeBeside(ctx, tx); err != nil {
			return err
		}
	}
	if err := w.moveCounters(ctx, tx); err != nil {
		return err
	}
	// A CSV file has no totals of its own to compare, and goes beside
	// records the totals would count.
	if w.batch.CSV == nil {
		if err := w.compareTotals(ctx, tx); err != nil {
			return err
		}
	}
	return w.keepRows(ctx, tx)
}

// written is a row the import wrote: its ID, and the id of the file's record
// it was written for, empty for a row that is part of another.
type written struct {
	id     uint64
	fileID string
}

// noteRow notes a row of table written with id for the file's record fileID.
func (w *work) noteRow(table string, id uint64, fileID string) {
	w.wrote[table] = append(w.wrote[table], written{id, fileID})
}

// setID notes the ID the record of kind with the file's id was written
// with: one more of the records the write counts done.
func (w *work) setID(kind, id string, rowID uint64) {
	if w.ids[kind] == nil {
		w.ids[kind] = map[string]uint64{}
	}
	w.ids[kind][id] = rowID
	w.done++
	w.report()
}

// report tells progress, when there is one, how far the write has come.
func (w *work) report() {
	if w.progress != nil {
		w.progress(Progress{Phase: PhaseWriting, Done: w.done, Total: w.total})
	}
}

// result is what the import came to: what stops it, what is worth knowing
// before it is imported, what the open invoices come to, and what it
// brings of each kind.
func (w *work) result() Result {
	r := Result{
		Problems: w.problems, Warnings: w.warnings, Open: w.open, Brought: w.brought(), Invited: w.invited,
		NotInvited: w.notInvited,
	}
	if b := w.beside; b != nil {
		r.Updated, r.Unchanged, r.Skipped = b.updated, b.unchanged, b.skipped
	}
	return r
}

// brought is how many records of each kind the import brings, those left
// out apart, in the order the page lists them.
func (w *work) brought() []Brought {
	var out []Brought
	for _, kind := range shown {
		if n := w.file.Len(kind); n > 0 {
			out = append(out, Brought{Kind: kind, Count: n})
		}
	}
	return out
}

// oneLine is s as a line of text is kept: its runs of spaces one, and none
// at either end.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// instant is s, an instant the reader has checked, in UTC; or, when s is
// empty, or.
func instant(s string, or time.Time) time.Time {
	if s == "" {
		return or
	}
	at, _ := importfile.Instant(s)
	return at.UTC()
}

// instantOrNil is s, an instant the reader has checked, in UTC, or nil when
// s is empty.
func instantOrNil(s string) *time.Time {
	if s == "" {
		return nil
	}
	at := instant(s, time.Time{})
	return &at
}
