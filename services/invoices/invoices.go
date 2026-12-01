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
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customfields"
)

// Draft is a draft as it is kept: the invoice, its lines and its taxes, in
// order, who it is to, and the slugs of the products its lines were filled
// in from, by their IDs.
type Draft struct {
	Invoice  models.Invoice
	Lines    []models.InvoiceLine
	Taxes    []models.InvoiceTax
	Customer models.Customer
	Products map[uint64]string
	// Schedule is the draft's scheduled send, waiting or one that could not
	// be made, and nil when it has none.
	Schedule *models.ScheduledSend
	// HeldBy is the number of the quote holding the draft, the deposit it
	// asks for, which is changed and sent with the quote (KeepDeposit); ""
	// for a draft no quote holds.
	HeldBy string
	// DepositNumber is the number of the deposit invoice whose deposit it
	// takes off, as it bills the rest of a quote (depositTaken); "" when it
	// takes none, or the deposit has no number yet.
	DepositNumber string
	// Fields are what a draft holds in the business's own fields on
	// invoices, as the editor shows it (customfields.Form); a sent invoice
	// keeps what it held when it was sent (models.SentAs) and has none.
	Fields map[string]any
	// Project is the project whose work the draft bills, nil for none; Time
	// is the minutes of its time each line bills, by the line's reference
	// (models.InvoiceLine.TimeRef), and LoggedBy who logged that time, by
	// name.
	Project  *models.Project
	Time     map[string]int
	LoggedBy []string
}

// WorkOut works out a draft's totals as it is typed, without saving it. A
// draft without a customer yet has its totals without tax.
func (s *Service) WorkOut(ctx context.Context, in Input) (Worked, error) {
	d, err := tidy(in)
	if err != nil {
		return Worked{}, err
	}
	var c *models.Customer
	if d.customer != "" {
		if c, err = customerOf(ctx, s.db, d.customer, false); err != nil {
			return Worked{}, err
		}
	}
	return s.work(ctx, c, d.invoice.IssuedOn, d.lines)
}

// Create saves a new draft to a customer on the lists, in their currency,
// with what it holds in the business's own fields. A field required of it is
// asked for when it is sent, not before.
func (s *Service) Create(ctx context.Context, by audit.Actor, in Input) (*Draft, error) {
	d, worked, c, err := s.ready(ctx, in)
	if err != nil {
		return nil, err
	}
	// A new draft bills no time yet: a project's comes onto a draft by Time
	// from a project, or from the project's page.
	if _, err := refsKept(nil, d.lines); err != nil {
		return nil, err
	}
	now := s.now()
	inv := d.invoice
	inv.CustomerID, inv.Status, inv.Currency = c.ID, models.InvoiceDraft, c.Currency
	inv.CreatedBy, inv.CreatedAt, inv.UpdatedAt = by.Name, now, now
	totals(&inv, worked)
	var out *Draft
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		created := inv
		if err := tx.WithContext(ctx).Create(&created).Error; err != nil {
			return fmt.Errorf("make the draft: %w", err)
		}
		var err error
		if out, err = writeParts(ctx, tx, created, d, worked, c); err != nil {
			return err
		}
		if out.Fields, err = keepFields(ctx, tx, created.ID, in.Fields, now); err != nil {
			return err
		}
		// A new draft bills no project's work: that comes onto it after.
		out.Time, out.LoggedBy = map[string]int{}, []string{}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionDraftMade, Details: details(created), About: audit.Invoice(created.ID, c.ID),
		})
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("draft invoice made", "invoice", out.Invoice.ID, "customer", c.Slug, "by", by.Name)
	return out, nil
}

// Change saves the editor over the draft with id, with what it holds in the
// business's own fields. Nothing is written when nothing changed; an invoice
// that is not a draft any more is refused.
func (s *Service) Change(ctx context.Context, by audit.Actor, id uint64, in Input) (*Draft, error) {
	d, worked, c, err := s.ready(ctx, in)
	if err != nil {
		return nil, err
	}
	var out *Draft
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		// Locked, so that two saves of one draft at once each replace all of
		// its lines in turn, rather than leaving some of each.
		before, err := lockedDraft(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := unscheduled(ctx, tx, id); err != nil {
			return err
		}
		beforeLines, err := linesOf(ctx, tx, id)
		if err != nil {
			return err
		}
		beforeTaxes, err := taxesOf(ctx, tx, id)
		if err != nil {
			return err
		}
		freed, err := refsKept(beforeLines, d.lines)
		if err != nil {
			return err
		}
		inv := d.invoice
		inv.ID, inv.CustomerID, inv.Status, inv.Currency = before.ID, c.ID, before.Status, c.Currency
		inv.CreatedBy, inv.CreatedAt, inv.UpdatedAt = before.CreatedBy, before.CreatedAt, before.UpdatedAt
		inv.Number, inv.QuoteID, inv.QuotePart, inv.Deposit = before.Number, before.QuoteID, before.QuotePart,
			before.Deposit
		// A run's draft stays its subscription's, as the editor knows nothing
		// of runs: its subscription's pages count it, cancelling the
		// subscription reaches it, and sent it goes on autopay as the
		// subscription charges itself.
		inv.SubscriptionID, inv.RunOn = before.SubscriptionID, before.RunOn
		// A project's draft stays its project's while it bills any of its
		// work: the project's page counts it, and lists it with the
		// invoices that bill the project.
		inv.ProjectID = before.ProjectID
		if len(freed) > 0 && !billsWork(d.lines) {
			inv.ProjectID = nil
		}
		// The deposit taken off was billed to the quote's customer, so the
		// rest stays theirs, and bills no less than it takes off.
		if inv.Deposit > 0 && inv.CustomerID != before.CustomerID {
			return invalid("customer", "This invoice takes off a deposit billed to its customer, so it stays "+
				"theirs.")
		}
		// A run bills its subscription's customer, whose autopay it may
		// charge, so its draft is never moved to another.
		if inv.SubscriptionID != nil && inv.CustomerID != before.CustomerID {
			return invalid("customer", "This invoice bills its customer's subscription, so it stays theirs.")
		}
		// Nor is a project's work billed to anybody but its customer.
		if inv.ProjectID != nil && inv.CustomerID != before.CustomerID {
			return invalid("customer", "This invoice bills a project of its customer's, so it stays theirs.")
		}
		if in.Reminders == nil {
			inv.RemindersOff = before.RemindersOff
		}
		if in.Autopay == nil {
			inv.AutopayAgreed = before.AutopayAgreed
		}
		if in.LateFees == nil {
			inv.LateFeesOff = before.LateFeesOff
		}
		if in.WaysOff == nil {
			inv.WaysOff = before.WaysOff
		}
		if in.Parts == nil {
			inv.PartsOff = before.PartsOff
		}
		totals(&inv, worked)
		if err := covered(inv); err != nil {
			return err
		}
		now := s.now()
		own, err := customfields.Set(ctx, tx, models.FieldOnInvoice, id, in.Fields, now)
		if err != nil {
			return err
		}
		if len(own) == 0 && same(*before, beforeLines, beforeTaxes, inv, d.lines, worked.Taxes) {
			out, err = s.read(ctx, tx, before)
			return err
		}
		inv.UpdatedAt = now
		if err := tx.WithContext(ctx).Save(&inv).Error; err != nil {
			return fmt.Errorf("save the draft: %w", err)
		}
		if err := clearParts(ctx, tx, id); err != nil {
			return err
		}
		// What a line taken off billed is free to be invoiced again; a
		// quantity changed by hand keeps the time its line bills.
		if err := freeRefs(ctx, tx, id, freed); err != nil {
			return err
		}
		if out, err = writeParts(ctx, tx, inv, d, worked, c); err != nil {
			return err
		}
		if out.Fields, err = draftFields(ctx, tx, id); err != nil {
			return err
		}
		if err := projectWork(ctx, tx, out); err != nil {
			return err
		}
		ds := details(inv)
		if inv.Total != before.Total {
			ds["total_before"] = before.Total
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionDraftChanged, Details: ds, About: audit.Invoice(inv.ID, c.ID),
		})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Delete throws away the draft with id, its lines and its taxes. An invoice
// that is not a draft any more is refused: a sent one is voided instead.
func (s *Service) Delete(ctx context.Context, by audit.Actor, id uint64) error {
	var inv *models.Invoice
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var err error
		if inv, err = lockedDraft(ctx, tx, id); err != nil {
			return err
		}
		if err := unscheduled(ctx, tx, id); err != nil {
			return err
		}
		// A send that could not be made goes with its draft.
		if err := tx.WithContext(ctx).Where("invoice_id = ?", id).Delete(&models.ScheduledSend{}).Error; err != nil {
			return fmt.Errorf("clear the draft's scheduled send: %w", err)
		}
		if err := clearParts(ctx, tx, id); err != nil {
			return err
		}
		// The time and the milestones it billed may be invoiced again.
		if err := freeWork(ctx, tx, id); err != nil {
			return err
		}
		if err := customfields.Forget(ctx, tx, models.FieldOnInvoice, id); err != nil {
			return err
		}
		if err := tx.WithContext(ctx).Delete(&models.Invoice{}, id).Error; err != nil {
			return fmt.Errorf("delete the draft: %w", err)
		}
		return audit.Record(ctx, tx, s.now(), audit.Event{
			Actor: by, Action: ActionDraftDeleted, Details: details(*inv), About: audit.Invoice(inv.ID, inv.CustomerID),
		})
	})
	if err != nil {
		return err
	}
	s.log.Info("draft invoice deleted", "invoice", id, "by", by.Name)
	return nil
}

// Get is the draft with id.
func (s *Service) Get(ctx context.Context, id uint64) (*Draft, error) {
	var inv models.Invoice
	if err := s.db.WithContext(ctx).Where("status = ?", models.InvoiceDraft).Take(&inv, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, noDraft(id)
		}
		return nil, fmt.Errorf("find the draft: %w", err)
	}
	return s.read(ctx, s.db, &inv)
}

// ready is a draft as it will be kept, its totals, and its customer, who
// must be on the lists; the products its lines name are found too.
func (s *Service) ready(ctx context.Context, in Input) (draft, Worked, *models.Customer, error) {
	d, err := tidy(in)
	if err != nil {
		return draft{}, Worked{}, nil, err
	}
	if d.customer == "" {
		return draft{}, Worked{}, nil, invalid("customer", "Choose who the invoice is to.")
	}
	c, err := customerOf(ctx, s.db, d.customer, true)
	if err != nil {
		return draft{}, Worked{}, nil, err
	}
	// Only the customer's agreement lets autopay charge them, so a draft is
	// charged once sent only while their autopay is on, or paused waiting
	// for the method they choose next, as a subscription charges itself.
	if d.invoice.AutopayAgreed && !c.AutopayCharges() {
		return draft{}, Worked{}, nil, apierr.AutopayOff(
			"Autopay is off for %s: they pay this invoice from the email or the portal.", c.Name).
			WithDetails(map[string]any{"field": "autopay"})
	}
	if !s.leavesAWay(d.invoice, *c) {
		return draft{}, Worked{}, nil, invalid("ways_off", "Leave at least one way to pay on.")
	}
	if err := productsOf(ctx, s.db, d.lines); err != nil {
		return draft{}, Worked{}, nil, err
	}
	worked, err := s.work(ctx, c, d.invoice.IssuedOn, d.lines)
	if err != nil {
		return draft{}, Worked{}, nil, err
	}
	return d, worked, c, nil
}

// totals sets inv's totals from worked, its total less the deposit it takes
// off, when it bills the rest of a quote (models.Invoice.Deposit).
func totals(inv *models.Invoice, worked Worked) {
	inv.Subtotal, inv.TaxTotal, inv.Total = worked.Subtotal, worked.TaxTotal, worked.Total-inv.Deposit
}

// details are what the trail keeps of a draft: what it is for and what it
// comes to. Which draft it is, the entry is about.
func details(inv models.Invoice) map[string]any {
	return map[string]any{"title": inv.Title, "total": inv.Total, "currency": inv.Currency}
}

// billsWork reports whether any of lines bills a project's time or a
// milestone.
func billsWork(lines []line) bool {
	return slices.ContainsFunc(lines, func(l line) bool { return l.TimeRef != "" })
}

// noDraft is the refusal of an id that names no draft.
func noDraft(id uint64) error {
	return apierr.NotFound("There is no draft invoice %d.", id)
}

// customerOf is the customer whose slug it is. onLists refuses an archived
// one, whom nobody bills until they are brought back.
func customerOf(ctx context.Context, tx *gorm.DB, slug string, onLists bool) (*models.Customer, error) {
	var c models.Customer
	if err := tx.WithContext(ctx).Where("slug = ?", slug).Take(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, invalid("customer", "There is no customer %q.", slug)
		}
		return nil, fmt.Errorf("find the customer: %w", err)
	}
	if onLists && c.ArchivedAt != nil {
		return nil, invalid("customer", "%s is archived: bring them back to bill them.", c.Name)
	}
	return &c, nil
}

// productsOf sets each line's ProductID from the product its slug names.
// An archived product still names its lines: a draft written before it was
// archived keeps them.
func productsOf(ctx context.Context, tx *gorm.DB, lines []line) error {
	var slugs []string
	for _, l := range lines {
		if l.product != "" && !slices.Contains(slugs, l.product) {
			slugs = append(slugs, l.product)
		}
	}
	if len(slugs) == 0 {
		return nil
	}
	var found []models.Product
	if err := tx.WithContext(ctx).Select("id", "slug").Where("slug IN ?", slugs).Find(&found).Error; err != nil {
		return fmt.Errorf("find the products: %w", err)
	}
	ids := make(map[string]uint64, len(found))
	for _, p := range found {
		ids[p.Slug] = p.ID
	}
	for i := range lines {
		if lines[i].product == "" {
			continue
		}
		id, ok := ids[lines[i].product]
		if !ok {
			return invalid(fmt.Sprintf("lines.%d.product", i), "There is no product %q.", lines[i].product)
		}
		lines[i].ProductID = &id
	}
	return nil
}

// lockedDraft is the draft with id, its row locked for the rest of tx. The
// deposit a quote holds is refused, as it changes with the quote (held).
func lockedDraft(ctx context.Context, tx *gorm.DB, id uint64) (*models.Invoice, error) {
	var inv models.Invoice
	if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&inv, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, noDraft(id)
		}
		return nil, fmt.Errorf("find the draft: %w", err)
	}
	if !inv.IsDraft() {
		return nil, apierr.Conflict("This invoice was sent, and is kept as it was sent.")
	}
	if err := held(ctx, tx, &inv); err != nil {
		return nil, err
	}
	return &inv, nil
}

// linesOf are the lines of the invoice with id, in order.
func linesOf(ctx context.Context, tx *gorm.DB, id uint64) ([]models.InvoiceLine, error) {
	var out []models.InvoiceLine
	if err := tx.WithContext(ctx).Where("invoice_id = ?", id).Order("line_no").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("read the invoice's lines: %w", err)
	}
	return out, nil
}

// taxesOf are the taxes of the invoice with id, in order.
func taxesOf(ctx context.Context, tx *gorm.DB, id uint64) ([]models.InvoiceTax, error) {
	var out []models.InvoiceTax
	if err := tx.WithContext(ctx).Where("invoice_id = ?", id).Order("line_no").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("read the invoice's taxes: %w", err)
	}
	return out, nil
}

// clearParts deletes the lines and taxes of the invoice with id.
func clearParts(ctx context.Context, tx *gorm.DB, id uint64) error {
	if err := tx.WithContext(ctx).Where("invoice_id = ?", id).Delete(&models.InvoiceLine{}).Error; err != nil {
		return fmt.Errorf("clear the draft's lines: %w", err)
	}
	if err := tx.WithContext(ctx).Where("invoice_id = ?", id).Delete(&models.InvoiceTax{}).Error; err != nil {
		return fmt.Errorf("clear the draft's taxes: %w", err)
	}
	return nil
}

// keepFields keeps entered as what the new draft with id holds in the
// business's own fields, through tx, at now, and says what it holds then.
func keepFields(ctx context.Context, tx *gorm.DB, id uint64, entered customfields.Entered, now time.Time,
) (map[string]any, error) {
	if _, err := customfields.Set(ctx, tx, models.FieldOnInvoice, id, entered, now); err != nil {
		return nil, err
	}
	return draftFields(ctx, tx, id)
}

// draftFields is what the draft with id holds in the business's own fields,
// as the editor shows it.
func draftFields(ctx context.Context, tx *gorm.DB, id uint64) (map[string]any, error) {
	held, err := customfields.Holding(ctx, tx, models.FieldOnInvoice, id)
	if err != nil {
		return nil, err
	}
	return customfields.Form(held), nil
}

// writeParts writes the lines and taxes of inv, and returns it as a Draft.
func writeParts(ctx context.Context, tx *gorm.DB, inv models.Invoice, d draft, worked Worked, c *models.Customer) (*Draft, error) {
	out := &Draft{Invoice: inv, Customer: *c, Products: map[uint64]string{}}
	for _, l := range d.lines {
		kept := l.InvoiceLine
		kept.InvoiceID = inv.ID
		out.Lines = append(out.Lines, kept)
		if kept.ProductID != nil {
			out.Products[*kept.ProductID] = l.product
		}
	}
	out.Taxes = taxRows(inv.ID, worked)
	if len(out.Lines) > 0 {
		if err := tx.WithContext(ctx).Create(&out.Lines).Error; err != nil {
			return nil, fmt.Errorf("write the draft's lines: %w", err)
		}
	}
	if len(out.Taxes) > 0 {
		if err := tx.WithContext(ctx).Create(&out.Taxes).Error; err != nil {
			return nil, fmt.Errorf("write the draft's taxes: %w", err)
		}
	}
	return out, nil
}

// taxRows are the rates worked found, as the invoice with id keeps them, a
// line each under its subtotal; none when there are none.
func taxRows(id uint64, worked Worked) []models.InvoiceTax {
	var out []models.InvoiceTax
	for i, t := range worked.Taxes {
		out = append(out, models.InvoiceTax{
			InvoiceID: id, LineNo: i + 1, Kind: t.Kind, Region: t.Region, Town: t.Town, Name: t.Name,
			Rate: t.Rate, Base: t.Base, Amount: t.Amount, Registration: t.Registration,
		})
	}
	return out
}

// read is inv with its lines, its taxes, its customer and its products, and
// for a draft, its scheduled send, the quote holding it and what it holds in
// the business's own fields.
func (s *Service) read(ctx context.Context, tx *gorm.DB, inv *models.Invoice) (*Draft, error) {
	out := &Draft{Invoice: *inv, Products: map[uint64]string{}}
	var err error
	if out.Lines, err = linesOf(ctx, tx, inv.ID); err != nil {
		return nil, err
	}
	if out.Taxes, err = taxesOf(ctx, tx, inv.ID); err != nil {
		return nil, err
	}
	if err := tx.WithContext(ctx).Take(&out.Customer, inv.CustomerID).Error; err != nil {
		return nil, fmt.Errorf("find the invoice's customer: %w", err)
	}
	if out.DepositNumber, err = depositTaken(ctx, tx, *inv); err != nil {
		return nil, err
	}
	if inv.IsDraft() {
		if out.Schedule, err = scheduleOf(ctx, tx, inv.ID); err != nil {
			return nil, err
		}
		if out.HeldBy, err = holder(ctx, tx, inv); err != nil {
			return nil, err
		}
		if out.Fields, err = draftFields(ctx, tx, inv.ID); err != nil {
			return nil, err
		}
		if err := projectWork(ctx, tx, out); err != nil {
			return nil, err
		}
	}
	var ids []uint64
	for _, l := range out.Lines {
		if l.ProductID != nil && !slices.Contains(ids, *l.ProductID) {
			ids = append(ids, *l.ProductID)
		}
	}
	if len(ids) > 0 {
		var found []models.Product
		if err := tx.WithContext(ctx).Select("id", "slug").Where("id IN ?", ids).Find(&found).Error; err != nil {
			return nil, fmt.Errorf("find the invoice's products: %w", err)
		}
		for _, p := range found {
			out.Products[p.ID] = p.Slug
		}
	}
	return out, nil
}

// same reports whether a draft saved as after, with lines and taxes, would
// be as it is (before, with beforeLines and beforeTaxes), which is then left
// alone. The taxes are compared as well as the totals: a customer who moved
// to a town with the same rate pays it to another place.
func same(before models.Invoice, beforeLines []models.InvoiceLine, beforeTaxes []models.InvoiceTax,
	after models.Invoice, lines []line, taxes []Tax,
) bool {
	if before.CustomerID != after.CustomerID || before.Title != after.Title || before.IssuedOn != after.IssuedOn ||
		before.TermsDays != after.TermsDays || before.DueOn != after.DueOn || before.Currency != after.Currency ||
		!slices.Equal(before.SendTo, after.SendTo) || before.Note != after.Note || before.TermsText != after.TermsText ||
		before.RemindersOff != after.RemindersOff || before.AutopayAgreed != after.AutopayAgreed ||
		before.LateFeesOff != after.LateFeesOff || before.WaysOff != after.WaysOff || before.PartsOff != after.PartsOff ||
		before.Total != after.Total || before.TaxTotal != after.TaxTotal ||
		len(beforeLines) != len(lines) || len(beforeTaxes) != len(taxes) {
		return false
	}
	for i, l := range lines {
		b, a := beforeLines[i], l.InvoiceLine
		if (b.ProductID == nil) != (a.ProductID == nil) || (b.ProductID != nil && *b.ProductID != *a.ProductID) {
			return false
		}
		b.ID, b.InvoiceID, b.ProductID, a.InvoiceID, a.ProductID = 0, 0, nil, 0, nil
		if b != a {
			return false
		}
	}
	for i, t := range taxes {
		b := beforeTaxes[i]
		if (Tax{b.Kind, b.Region, b.Town, b.Name, b.Rate, b.Base, b.Amount, b.Registration}) != t {
			return false
		}
	}
	return true
}
