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
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/invoices"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/services/staff"
	"github.com/billcycle/billcycle/services/subscriptions"
)

// One is a quote as it is kept: the quote, its lines and its taxes, in
// order, who it is for, who prepared it, the slugs of the products its
// lines were filled in from, by their IDs, and what it holds now in the
// business's own fields on quotes, as the editor shows it
// (customfields.Form), which a quote sent keeps as it held them then
// (models.SentAs).
type One struct {
	Quote    models.Quote
	Lines    []models.QuoteLine
	Taxes    []models.QuoteTax
	Customer models.Customer
	Preparer Person
	Products map[uint64]string
	Fields   map[string]any
}

// Person is a member of staff, by their ID and their name.
type Person struct {
	ID   uint64
	Name string
}

// WorkOut works out a quote's totals as it is typed, without saving it: the
// lines billed once with the customer's tax on the day it is dated, and
// those billed every month apart. A quote without a customer yet has its
// totals without tax. It reads only what the totals need, the customer, the
// day and the lines, so that the editor need not send the rest each time
// something is typed; the rest is checked as the quote is saved.
func (s *Service) WorkOut(ctx context.Context, in Input) (invoices.Worked, error) {
	issued, err := day("issued_on", in.IssuedOn, "The quote needs the day it is dated.")
	if err != nil {
		return invoices.Worked{}, err
	}
	var c *models.Customer
	if slug := strings.TrimSpace(in.Customer); slug != "" {
		if c, err = customerOf(ctx, s.db, slug, false); err != nil {
			return invoices.Worked{}, err
		}
	}
	checked, err := s.lines.WorkLines(ctx, c, issued.Format(time.DateOnly), in.Lines)
	if err != nil {
		return invoices.Worked{}, err
	}
	return checked.Worked, nil
}

// Create saves a new quote for a customer on the lists, in their currency,
// as a draft numbered from the quotes' count in the same transaction: the
// number is the quote's from its first save, and one thrown away leaves a
// gap. The deposit it asks for is drafted with it (invoices.KeepDeposit),
// and what it holds in the business's own fields kept with it; a field
// required of it is asked for when it is sent, not before.
func (s *Service) Create(ctx context.Context, by audit.Actor, in Input) (*One, error) {
	r, err := s.ready(ctx, by, in, 0)
	if err != nil {
		return nil, err
	}
	now := s.now()
	q := r.quote
	q.CustomerID, q.Status, q.Currency = r.customer.ID, models.QuoteDraft, r.customer.Currency
	q.CreatedBy, q.CreatedAt, q.UpdatedAt = by.Name, now, now
	var out *One
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		created := q
		n, err := s.counters.Issue(ctx, tx, models.CounterQuote)
		if err != nil {
			return err
		}
		created.Number = n.Text
		if err := tx.WithContext(ctx).Create(&created).Error; err != nil {
			return fmt.Errorf("make the quote: %w", err)
		}
		if out, err = writeParts(ctx, tx, created, r); err != nil {
			return err
		}
		if _, err := customfields.Set(ctx, tx, models.FieldOnQuote, created.ID, in.Fields, now); err != nil {
			return err
		}
		if out.Fields, err = fieldsOf(ctx, tx, created.ID); err != nil {
			return err
		}
		if err := s.bills.KeepDeposit(ctx, tx, by, created, *r.customer); err != nil {
			return err
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionDraftMade, Details: details(created), About: audit.Quote(created.ID, created.CustomerID),
		})
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("quote made", "quote", out.Quote.Number, "customer", r.customer.Slug, "by", by.Name)
	return out, nil
}

// Change saves the editor over the draft numbered number, with what it holds
// in the business's own fields, and its deposit's draft with it. Nothing is
// written when nothing changed; a quote that is not a draft any more is
// refused.
func (s *Service) Change(ctx context.Context, by audit.Actor, number string, in Input) (*One, error) {
	prior, err := byNumber(ctx, s.db, number)
	if err != nil {
		return nil, err
	}
	// Said before what is wrong with the editor: a sent quote is not
	// changed, however it is filled in.
	if !prior.IsDraft() {
		return nil, kept()
	}
	r, err := s.ready(ctx, by, in, prior.PreparedByID)
	if err != nil {
		return nil, err
	}
	var out *One
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		// Locked, so that two saves of one draft at once each replace all of
		// its lines in turn, rather than leaving some of each.
		before, err := lockedDraft(ctx, tx, number)
		if err != nil {
			return err
		}
		beforeLines, beforeTaxes, err := partsOf(ctx, tx, before.ID)
		if err != nil {
			return err
		}
		q := r.quote
		q.ID, q.Number, q.Status, q.CustomerID, q.Currency = before.ID, before.Number, before.Status,
			r.customer.ID, r.customer.Currency
		q.CreatedBy, q.CreatedAt, q.UpdatedAt = before.CreatedBy, before.CreatedAt, before.UpdatedAt
		now := s.now()
		own, err := customfields.Set(ctx, tx, models.FieldOnQuote, q.ID, in.Fields, now)
		if err != nil {
			return err
		}
		if len(own) == 0 && same(*before, beforeLines, beforeTaxes, q, r) {
			out, err = s.read(ctx, tx, before)
			return err
		}
		q.UpdatedAt = now
		if err := tx.WithContext(ctx).Save(&q).Error; err != nil {
			return fmt.Errorf("save the quote: %w", err)
		}
		if err := clearParts(ctx, tx, q.ID); err != nil {
			return err
		}
		if out, err = writeParts(ctx, tx, q, r); err != nil {
			return err
		}
		if out.Fields, err = fieldsOf(ctx, tx, q.ID); err != nil {
			return err
		}
		if err := s.bills.KeepDeposit(ctx, tx, by, q, *r.customer); err != nil {
			return err
		}
		ds := details(q)
		if q.Total != before.Total || q.MonthlyTotal != before.MonthlyTotal {
			ds["total_before"], ds["monthly_before"] = before.Total, before.MonthlyTotal
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionDraftChanged, Details: ds, About: audit.Quote(q.ID, q.CustomerID),
		})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Delete throws away the draft numbered number, its lines and its taxes, and
// the draft of the deposit it asks for. Its number is not given again. A quote that is not a draft any more is
// refused: once sent, it is kept.
func (s *Service) Delete(ctx context.Context, by audit.Actor, number string) error {
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		q, err := lockedDraft(ctx, tx, number)
		if err != nil {
			return err
		}
		if err := s.bills.DropDeposit(ctx, tx, q.ID); err != nil {
			return err
		}
		if err := clearParts(ctx, tx, q.ID); err != nil {
			return err
		}
		if err := customfields.Forget(ctx, tx, models.FieldOnQuote, q.ID); err != nil {
			return err
		}
		if err := tx.WithContext(ctx).Delete(&models.Quote{}, q.ID).Error; err != nil {
			return fmt.Errorf("delete the quote: %w", err)
		}
		return audit.Record(ctx, tx, s.now(), audit.Event{
			Actor: by, Action: ActionDraftDeleted, Details: details(*q), About: audit.Quote(q.ID, q.CustomerID),
		})
	})
	if err != nil {
		return err
	}
	s.log.Info("draft quote deleted", "quote", number, "by", by.Name)
	return nil
}

// Get is the quote numbered number.
func (s *Service) Get(ctx context.Context, number string) (*One, error) {
	q, err := byNumber(ctx, s.db, number)
	if err != nil {
		return nil, err
	}
	return s.read(ctx, s.db, &q)
}

// PDF is the quote numbered number drawn as its PDF (drawn).
func (s *Service) PDF(ctx context.Context, number string) (*documents.File, error) {
	q, err := byNumber(ctx, s.db, number)
	if err != nil {
		return nil, err
	}
	return s.pdf(ctx, s.db, &q)
}

// pdf is q, read through tx with the answer it was given and what
// approving it started, drawn as its PDF (drawn). A draft is drawn with what
// it and its customer hold in the business's own fields now, as sending it
// now would keep them; a quote sent, with what it kept.
func (s *Service) pdf(ctx context.Context, tx *gorm.DB, q *models.Quote) (*documents.File, error) {
	o, err := s.read(ctx, tx, q)
	if err != nil {
		return nil, err
	}
	d, err := answerOf(ctx, tx, *q)
	if err != nil {
		return nil, err
	}
	staffs, err := byStaffsLink(ctx, tx, *q, d)
	if err != nil {
		return nil, err
	}
	st, err := startedBy(ctx, tx, *q)
	if err != nil {
		return nil, err
	}
	var own, theirs []models.SentField
	if q.SentAs == nil {
		if own, theirs, err = customfields.Frozen(ctx, tx, models.FieldOnQuote, q.ID, o.Customer); err != nil {
			return nil, err
		}
	}
	return s.drawn(ctx, o, d, staffs, st, own, theirs)
}

// startedBy is what approving q started, read through tx, as its PDF says
// it: the invoices it made, and the subscription its monthly lines went to,
// made for it or grown; nil for a quote not approved.
func startedBy(ctx context.Context, tx *gorm.DB, q models.Quote) (*documents.QuoteStarted, error) {
	if q.Status != models.QuoteApproved {
		return nil, nil
	}
	out := &documents.QuoteStarted{}
	if err := tx.WithContext(ctx).Where("quote_id = ?", q.ID).Order("id").Find(&out.Invoices).Error; err != nil {
		return nil, fmt.Errorf("read the invoices the quote started: %w", err)
	}
	if id := q.SubscriptionID; id != nil {
		var sub models.Subscription
		if err := tx.WithContext(ctx).Take(&sub, *id).Error; err != nil {
			return nil, fmt.Errorf("read the subscription the quote started: %w", err)
		}
		out.Subscription, out.From = sub.Name, sub.StartsOn
		out.Made = sub.QuoteID != nil && *sub.QuoteID == q.ID
		var lines []models.SubscriptionLine
		if err := tx.WithContext(ctx).Where("subscription_id = ? AND quote_id = ?", sub.ID, q.ID).
			Order("line_no").Find(&lines).Error; err != nil {
			return nil, fmt.Errorf("read the lines the quote added to the subscription: %w", err)
		}
		st := StartsOf(q, &sub, lines, out.Invoices)
		out.MonthlyFrom, out.OnceOn = st.Monthly, st.Once
	}
	return out, nil
}

// Attachment is the PDF of the quote with id, as the email carrying it
// attaches it when it goes (mail.Documents), drawn as PDF draws it, as the
// quote stands then.
func (s *Service) Attachment(ctx context.Context, kind string, id uint64) (*mailer.Attachment, error) {
	if kind != models.LinkQuote {
		return nil, fmt.Errorf("draw a %q: only a quote is drawn", kind)
	}
	var q models.Quote
	if err := s.db.WithContext(ctx).Take(&q, id).Error; err != nil {
		return nil, fmt.Errorf("find quote %d to draw: %w", id, err)
	}
	f, err := s.pdf(ctx, s.db, &q)
	if err != nil {
		return nil, err
	}
	return &mailer.Attachment{Name: f.Name, Type: "application/pdf", Data: f.Data, Pages: f.Pages}, nil
}

// drawn is the quote o drawn as its PDF, stamped with where it stands today:
// a draft from the business and the customer as they are now, with own and
// theirs, what it and the customer hold in the business's own fields, and a
// quote sent as they were when it was last sent, as its customer read it; on
// the paper, with the stamps and under the file name Settings gives
// documents now, headed with the logo it was sent with or a draft would be.
// d is the answer it was given, which its notes say, or nil, with whether
// that came by staff's own link (staffs), and st what approving it started,
// or nil.
func (s *Service) drawn(ctx context.Context, o *One, d *models.QuoteDecision, staffs bool,
	st *documents.QuoteStarted, own, theirs []models.SentField,
) (*documents.File, error) {
	v := s.settings.Current()
	q := documents.Quote{
		Business: v.Sent(), Customer: o.Customer.Sent(), Language: o.Customer.Language, Quote: o.Quote,
		Lines: o.Lines, Taxes: o.Taxes, ShowRates: v.Taxes.ShowRates, Standing: o.Quote.Standing(s.Today()),
		LinkReads: !v.Portal.ApproveFromLink, StaffLink: staffs, Started: st, Fields: own, CustomerFields: theirs,
	}
	if v.Portal.Approve {
		q.Site = s.site
	}
	// The answer is printed at the time it was given where the business is,
	// as its day is kept.
	if d != nil {
		local := *d
		local.DecidedAt = d.DecidedAt.In(s.zone())
		q.Decision = &local
	}
	if as := o.Quote.SentAs; as != nil {
		q.Business, q.Customer, q.Language, q.ShowRates = as.Business, as.Customer, as.Language, as.ShowRates
		q.Fields, q.CustomerFields = as.Fields, as.CustomerFields
	}
	opt, err := documents.Headed(ctx, s.logos, documents.Options{
		Paper: v.Invoicing.PaperSize, Stamps: v.Invoicing.Stamps, Name: v.Invoicing.PDFName,
	}, q.Business.Logo)
	if err != nil {
		return nil, err
	}
	return s.docs.Quote(q, opt)
}

// ready is what a quote will be kept as: the quote, its lines worked out for
// its customer, who must be on the lists, on the day it is dated, and who
// prepared it. prepared is who prepared it before, whom it may keep though
// they could not be chosen now; 0 for a new quote.
type ready struct {
	quote    models.Quote
	checked  invoices.Checked
	customer *models.Customer
	preparer Person
}

func (s *Service) ready(ctx context.Context, by audit.Actor, in Input, prepared uint64) (ready, error) {
	d, err := tidy(in)
	if err != nil {
		return ready{}, err
	}
	if d.customer == "" {
		return ready{}, invalid("customer", "Choose who the quote is for.")
	}
	c, err := customerOf(ctx, s.db, d.customer, true)
	if err != nil {
		return ready{}, err
	}
	p, err := preparerOf(ctx, s.db, by, d.quote.PreparedByID, prepared)
	if err != nil {
		return ready{}, err
	}
	checked, err := s.lines.WorkLines(ctx, c, d.quote.IssuedOn, in.Lines)
	if err != nil {
		return ready{}, err
	}
	q := d.quote
	q.PreparedByID = p.ID
	worked(&q, checked)
	if err := s.joins(ctx, q, c); err != nil {
		return ready{}, err
	}
	return ready{quote: q, checked: checked, customer: c, preparer: p}, nil
}

// worked puts what checked's lines come to into q: its totals, and the
// deposit asked, a share of what it comes to once. Without a line billed
// every month there is nothing to add to a subscription, and q is kept as
// starting one of its own, which it never does; nor a subscription to bill
// what it bills once with, which is invoiced all at once in its place.
func worked(q *models.Quote, checked invoices.Checked) {
	w := checked.Worked
	q.Subtotal, q.TaxTotal, q.Total, q.MonthlyTotal = w.Subtotal, w.TaxTotal, w.Total, w.Monthly
	q.Deposit = models.DepositOf(q.Total, q.DepositPercent)
	if !slices.Contains(checked.Monthly, true) {
		q.MonthlyAs, q.SubscriptionID = models.QuoteMonthlyOwn, nil
		if q.OneTimeAs == models.QuoteOnceSubscription {
			q.OneTimeAs = models.QuoteOnceInvoice
		}
	}
}

// joins checks the subscription q's lines billed every month are added to,
// when they are added to one: one of c's, which can take them in c's
// currency, the one q is in as it is kept and sent.
func (s *Service) joins(ctx context.Context, q models.Quote, c *models.Customer) error {
	if q.SubscriptionID == nil {
		return nil
	}
	one, err := s.subs.Get(ctx, *q.SubscriptionID)
	if err != nil {
		if e, ok := apierr.As(err); ok && e.Code == apierr.CodeNotFound {
			return invalid("subscription", "There is no subscription %d.", *q.SubscriptionID)
		}
		return err
	}
	if one.Subscription.CustomerID != c.ID {
		return invalid("subscription", "%s is not a subscription of %s's.", one.Subscription.Name, c.Name)
	}
	return s.subs.CannotTake(one.Subscription, c.Currency)
}

// preparerOf is the member of staff with id, who prepared a quote: one who
// may write quotes, and whose account is on, or the one who prepared it
// before (prepared), whoever they are now. An id of 0 keeps who prepared it
// before, and names whoever saves a new quote.
func preparerOf(ctx context.Context, tx *gorm.DB, by audit.Actor, id, prepared uint64) (Person, error) {
	if id == 0 {
		id = prepared
	}
	if id == 0 {
		if by.ID == nil || by.Kind != models.ActorStaff {
			return Person{}, invalid("prepared_by", "Choose who prepared the quote.")
		}
		id = *by.ID
	}
	var m models.Staff
	if err := tx.WithContext(ctx).Select("id", "name", "role", "disabled").Take(&m, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Person{}, invalid("prepared_by", "There is no member of staff %d.", id)
		}
		return Person{}, fmt.Errorf("find who prepared the quote: %w", err)
	}
	if id != prepared && (m.Disabled || !slices.Contains(staff.RolePermissions(m.Role), staff.WriteDocuments)) {
		return Person{}, invalid("prepared_by", "%s does not write quotes.", m.Name)
	}
	return Person{ID: m.ID, Name: m.Name}, nil
}

// details are what the trail keeps of a quote: its number, which a quote
// thrown away is still named by, what it is for, and what it comes to.
// Which quote it is, the entry is about.
func details(q models.Quote) map[string]any {
	return map[string]any{
		"number": q.Number, "title": q.Title, "total": q.Total, "monthly": q.MonthlyTotal, "currency": q.Currency,
	}
}

// noQuote is the refusal of a number that names no quote.
func noQuote(number string) error {
	return apierr.NotFound("There is no quote %s.", number)
}

// byNumber is the quote numbered number, read through tx.
func byNumber(ctx context.Context, tx *gorm.DB, number string) (models.Quote, error) {
	var q models.Quote
	err := tx.WithContext(ctx).Where("number = ?", number).Take(&q).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return q, noQuote(number)
	case err != nil:
		return q, fmt.Errorf("find quote %s: %w", number, err)
	}
	return q, nil
}

// lockedDraft is the draft numbered number, its row locked for the rest of
// tx.
func lockedDraft(ctx context.Context, tx *gorm.DB, number string) (*models.Quote, error) {
	var q models.Quote
	err := db.LockForUpdate(tx.WithContext(ctx)).Where("number = ?", number).Take(&q).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, noQuote(number)
	case err != nil:
		return nil, fmt.Errorf("find quote %s: %w", number, err)
	}
	if !q.IsDraft() {
		return nil, kept()
	}
	return &q, nil
}

// kept is the refusal of a change to a quote that is a draft no more.
func kept() error {
	return apierr.Conflict("This quote was sent, and is kept as it was sent.")
}

// customerOf is the customer whose slug it is. onLists refuses an archived
// one, to whom nobody offers work until they are brought back.
func customerOf(ctx context.Context, tx *gorm.DB, slug string, onLists bool) (*models.Customer, error) {
	var c models.Customer
	if err := tx.WithContext(ctx).Where("slug = ?", slug).Take(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, invalid("customer", "There is no customer %q.", slug)
		}
		return nil, fmt.Errorf("find the customer: %w", err)
	}
	if onLists && c.ArchivedAt != nil {
		return nil, invalid("customer", "%s is archived: bring them back to offer them work.", c.Name)
	}
	return &c, nil
}

// partsOf are the lines and the taxes of the quote with id, each in order.
func partsOf(ctx context.Context, tx *gorm.DB, id uint64) ([]models.QuoteLine, []models.QuoteTax, error) {
	var lines []models.QuoteLine
	if err := tx.WithContext(ctx).Where("quote_id = ?", id).Order("line_no").Find(&lines).Error; err != nil {
		return nil, nil, fmt.Errorf("read the quote's lines: %w", err)
	}
	var taxes []models.QuoteTax
	if err := tx.WithContext(ctx).Where("quote_id = ?", id).Order("line_no").Find(&taxes).Error; err != nil {
		return nil, nil, fmt.Errorf("read the quote's taxes: %w", err)
	}
	return lines, taxes, nil
}

// clearParts deletes the lines and taxes of the quote with id.
func clearParts(ctx context.Context, tx *gorm.DB, id uint64) error {
	if err := tx.WithContext(ctx).Where("quote_id = ?", id).Delete(&models.QuoteLine{}).Error; err != nil {
		return fmt.Errorf("clear the quote's lines: %w", err)
	}
	if err := tx.WithContext(ctx).Where("quote_id = ?", id).Delete(&models.QuoteTax{}).Error; err != nil {
		return fmt.Errorf("clear the quote's taxes: %w", err)
	}
	return nil
}

// linesOf are r's lines as quote q keeps them, and taxesOf its taxes.
func linesOf(q models.Quote, r ready) []models.QuoteLine {
	out := make([]models.QuoteLine, 0, len(r.checked.Lines))
	for i, l := range r.checked.Lines {
		out = append(out, models.QuoteLine{
			QuoteID: q.ID, LineNo: l.LineNo, Kind: l.Kind, ProductID: l.ProductID, Description: l.Description,
			Details: l.Details, Quantity: l.Quantity, UnitPrice: l.UnitPrice, Taxable: l.Taxable,
			DiscountPercent: l.DiscountPercent, DiscountAmount: l.DiscountAmount, Amount: l.Amount,
			Monthly: r.checked.Monthly[i],
		})
	}
	return out
}

func taxesOf(q models.Quote, r ready) []models.QuoteTax {
	out := make([]models.QuoteTax, 0, len(r.checked.Worked.Taxes))
	for i, t := range r.checked.Worked.Taxes {
		out = append(out, models.QuoteTax{
			QuoteID: q.ID, LineNo: i + 1, Kind: t.Kind, Region: t.Region, Town: t.Town, Name: t.Name, Rate: t.Rate,
			Base: t.Base, Amount: t.Amount, Registration: t.Registration,
		})
	}
	return out
}

// writeParts writes the lines and taxes of q as r has them, and returns it
// as One.
func writeParts(ctx context.Context, tx *gorm.DB, q models.Quote, r ready) (*One, error) {
	out := &One{
		Quote: q, Lines: linesOf(q, r), Taxes: taxesOf(q, r), Customer: *r.customer, Preparer: r.preparer,
		Products: map[uint64]string{},
	}
	for i, l := range r.checked.Lines {
		if l.ProductID != nil {
			out.Products[*l.ProductID] = r.checked.Products[i]
		}
	}
	if len(out.Lines) > 0 {
		if err := tx.WithContext(ctx).Create(&out.Lines).Error; err != nil {
			return nil, fmt.Errorf("write the quote's lines: %w", err)
		}
	}
	if len(out.Taxes) > 0 {
		if err := tx.WithContext(ctx).Create(&out.Taxes).Error; err != nil {
			return nil, fmt.Errorf("write the quote's taxes: %w", err)
		}
	}
	return out, nil
}

// fieldsOf is what the quote with id holds in the business's own fields, as
// the editor shows it.
func fieldsOf(ctx context.Context, tx *gorm.DB, id uint64) (map[string]any, error) {
	held, err := customfields.Holding(ctx, tx, models.FieldOnQuote, id)
	if err != nil {
		return nil, err
	}
	return customfields.Form(held), nil
}

// read is q with its lines, its taxes, its customer, who prepared it, its
// products and what it holds in the business's own fields.
func (s *Service) read(ctx context.Context, tx *gorm.DB, q *models.Quote) (*One, error) {
	out := &One{Quote: *q, Products: map[uint64]string{}}
	var err error
	if out.Lines, out.Taxes, err = partsOf(ctx, tx, q.ID); err != nil {
		return nil, err
	}
	if out.Fields, err = fieldsOf(ctx, tx, q.ID); err != nil {
		return nil, err
	}
	if err := tx.WithContext(ctx).Take(&out.Customer, q.CustomerID).Error; err != nil {
		return nil, fmt.Errorf("find the quote's customer: %w", err)
	}
	var m models.Staff
	if err := tx.WithContext(ctx).Select("id", "name").Take(&m, q.PreparedByID).Error; err != nil {
		return nil, fmt.Errorf("find who prepared the quote: %w", err)
	}
	out.Preparer = Person{ID: m.ID, Name: m.Name}
	var ids []uint64
	for _, l := range out.Lines {
		if l.ProductID != nil && !slices.Contains(ids, *l.ProductID) {
			ids = append(ids, *l.ProductID)
		}
	}
	if len(ids) > 0 {
		var found []models.Product
		if err := tx.WithContext(ctx).Select("id", "slug").Where("id IN ?", ids).Find(&found).Error; err != nil {
			return nil, fmt.Errorf("find the quote's products: %w", err)
		}
		for _, p := range found {
			out.Products[p.ID] = p.Slug
		}
	}
	return out, nil
}

// same reports whether a quote saved as after, with r's lines and taxes,
// would be as it is (before, with beforeLines and beforeTaxes), which is then
// left alone. The taxes are compared as well as the totals: a customer who
// moved to a town with the same rate pays it to another place.
func same(before models.Quote, beforeLines []models.QuoteLine, beforeTaxes []models.QuoteTax, after models.Quote,
	r ready,
) bool {
	if before.CustomerID != after.CustomerID || before.Title != after.Title || before.IssuedOn != after.IssuedOn ||
		before.ValidUntil != after.ValidUntil || before.Currency != after.Currency ||
		!slices.Equal(before.SendTo, after.SendTo) || before.Note != after.Note ||
		before.PreparedByID != after.PreparedByID || before.Subtotal != after.Subtotal ||
		before.Total != after.Total || before.TaxTotal != after.TaxTotal || before.MonthlyTotal != after.MonthlyTotal ||
		before.OneTimeAs != after.OneTimeAs || before.DepositPercent != after.DepositPercent ||
		before.Deposit != after.Deposit || before.MonthlyAs != after.MonthlyAs ||
		idOf(before.SubscriptionID) != idOf(after.SubscriptionID) || before.SignedCopy != after.SignedCopy {
		return false
	}
	return slices.EqualFunc(beforeLines, linesOf(before, r), sameLine) &&
		slices.EqualFunc(beforeTaxes, taxesOf(before, r), func(b, a models.QuoteTax) bool {
			b.ID = 0
			return b == a
		})
}

// sameLine reports whether line b, as it is kept, is line a, as it would be
// kept, by what they say rather than where they are: their IDs aside, and
// their products by ID rather than by pointer.
func sameLine(b, a models.QuoteLine) bool {
	bp, ap := b.ProductID, a.ProductID
	b.ID, b.ProductID, a.ProductID = 0, nil, nil
	return b == a && idOf(bp) == idOf(ap)
}

// idOf is the ID p points to; 0, which no row has, for none.
func idOf(p *uint64) uint64 {
	if p == nil {
		return 0
	}
	return *p
}

// standsActions are what Where it stands lists of the entries about a quote:
// when it was written, each time it was sent, viewed and reminded of.
var standsActions = []string{
	ActionDraftMade, ActionSent, ActionSentAgain, ActionExtended, ActionViewed, ActionReminded,
}

// Page is a quote as its page in admin shows it: the quote, the link staff
// copy, which is "" for a draft or while none opens it, and Where it stands,
// what was done with it since it was written, the latest first. Joins is the
// subscription what it bills every month is added to, as it stands, nil
// while it starts one of its own; once it is approved, the one its approval
// grew or made.
//
// Once it is answered, Decision is the answer: the approval or the decline;
// and StaffsAnswer whether it came by the link staff copy, from whoever they
// passed it on to, rather than by one emailed. Once it is approved, Proof is
// the file kept as the proof of a yes given to staff, without its bytes, nil
// for none; and Invoices and Invites are what it started beside the
// subscription: the invoices it made, each as it stands now, and the portal
// invites and sign-in links sent to its customer's contact since, the first
// first, with SignedIn, once there are any, the addresses of the customer's
// people who have signed in to the portal, whose invite has done its work. A
// quote approved before approvals were kept has none of them.
// Scheduled are the drafts among Invoices that a send waits for, by ID: the
// deposit, and what the approval or a run sends, until it goes; a draft
// staff made, as the rest is, waits for them unless they schedule it.
type Page struct {
	One
	StaffLink    string
	Stands       []models.Activity
	Joins        *subscriptions.One
	Decision     *models.QuoteDecision
	StaffsAnswer bool
	Proof        *models.StoredFile
	Invoices     []models.Invoice
	Invites      []models.Activity
	SignedIn     []string
	Scheduled    []uint64
}

// Page is the quote numbered number as its page shows it.
func (s *Service) Page(ctx context.Context, number string) (*Page, error) {
	q, err := byNumber(ctx, s.db, number)
	if err != nil {
		return nil, err
	}
	o, err := s.read(ctx, s.db, &q)
	if err != nil {
		return nil, err
	}
	out := &Page{One: *o, Stands: []models.Activity{}}
	ls, err := s.links.Of(ctx, s.db, models.LinkQuote, q.ID)
	if err != nil {
		return nil, err
	}
	for _, l := range slices.Backward(ls) {
		if l.IsStaffs() && s.links.Opens(l) {
			out.StaffLink = s.links.URL(l)
			break
		}
	}
	if err := s.db.WithContext(ctx).Where("subject_kind = ? AND subject_id = ? AND action IN ?",
		models.SubjectQuote, q.ID, standsActions).Order("id DESC").Find(&out.Stands).Error; err != nil {
		return nil, fmt.Errorf("read what happened to the quote: %w", err)
	}
	if id := q.SubscriptionID; id != nil {
		if out.Joins, err = s.subs.Get(ctx, *id); err != nil {
			return nil, err
		}
	}
	if q.Status == models.QuoteApproved || q.Status == models.QuoteDeclined {
		if err := s.started(ctx, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// started fills in p's answer, and for an approval, what it started beside
// the subscription: the invoices it made, and the portal invites and sign-in
// links sent to the customer's contact since, which the approval is often
// what calls for.
func (s *Service) started(ctx context.Context, p *Page) error {
	var d models.QuoteDecision
	err := s.db.WithContext(ctx).Where("quote_id = ?", p.Quote.ID).Take(&d).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the quote's answer: %w", err)
	}
	p.Decision = &d
	if p.StaffsAnswer, err = byStaffsLink(ctx, s.db, p.Quote, &d); err != nil {
		return err
	}
	if p.Quote.Status != models.QuoteApproved {
		return nil
	}
	if id := d.ProofFileID; id != nil {
		if p.Proof, err = s.files.Info(ctx, *id); err != nil {
			return err
		}
	}
	p.Invoices, p.Invites, p.Scheduled = []models.Invoice{}, []models.Activity{}, []uint64{}
	if err := s.db.WithContext(ctx).Where("quote_id = ?", p.Quote.ID).Order("id").Find(&p.Invoices).Error; err != nil {
		return fmt.Errorf("read the invoices the quote started: %w", err)
	}
	var drafts []uint64
	for _, inv := range p.Invoices {
		if inv.IsDraft() {
			drafts = append(drafts, inv.ID)
		}
	}
	if len(drafts) > 0 {
		if err := s.db.WithContext(ctx).Model(&models.ScheduledSend{}).Where("invoice_id IN ?", drafts).
			Pluck("invoice_id", &p.Scheduled).Error; err != nil {
			return fmt.Errorf("read the sends the quote's drafts wait for: %w", err)
		}
	}
	if err := s.db.WithContext(ctx).Where("subject_kind = ? AND subject_id = ? AND action IN ? AND occurred_at >= ?",
		models.SubjectCustomer, p.Quote.CustomerID, []string{portal.ActionInvited, portal.ActionLinkSent},
		d.DecidedAt).Order("id").Find(&p.Invites).Error; err != nil {
		return fmt.Errorf("read the portal invites since the quote was approved: %w", err)
	}
	if len(p.Invites) == 0 {
		return nil
	}
	// Where each invite stands now, as the drawing badges it: once the
	// person it went to has signed in, it has done its work.
	members, err := people.Of(ctx, s.db, p.Quote.CustomerID)
	if err != nil {
		return err
	}
	for _, m := range members {
		if m.Membership.VisitedAt != nil && m.Person.Email != "" {
			p.SignedIn = append(p.SignedIn, m.Person.Email)
		}
	}
	return nil
}
