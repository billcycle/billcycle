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

package creditnotes

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/invoices"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// Emailed is what the history of a credit note calls an email carrying it
// that went, its details saying to which address. It is read from the
// emails sent, not from the trail, which records only that one was queued.
const Emailed = "credit_notes.emailed"

// Confirmed is what the history of a credit note calls the payment
// provider's word that a refund of its credit went through, its details
// naming the provider and its own name for the event. It is read from the
// provider's events about the payment the refund went back through.
const Confirmed = "credit_notes.confirmed"

// One is a credit note as its page shows it: the credit note and its
// customer; the invoice it was issued for, by its number, "" for none; the
// tax on it, each rate's on a line of its own; the shares of its credit
// invoices took, and those that went back to the customer, each the first
// first; the customer's next invoice, which what is left comes off, nil when
// none is coming; the open invoice of the customer's their credit can be
// applied to now, nil when there is none or the credit note holds nothing;
// the payment what is left would go back through, refunded now, nil when
// there is none or nothing is left; and what happened to it, newest first.
type One struct {
	Note     models.CreditNote
	Customer models.Customer
	Invoice  string
	Taxes    []models.CreditNoteTax
	Applied  []Applied
	Refunds  []Refunded
	Next     *Next
	UseOn    *models.Invoice
	Back     *payments.NoteBack
	History  []Happened
}

// Happened is one thing in a credit note's history, as its History card says
// it: when, who did it, by kind and name, what (one of the actions; for
// credit an invoice took of it, payments.ActionCreditApplied; or Emailed),
// and what the words need, as a JSON object. An invoice's entry says only
// what it took of this credit note: its number (invoice), how much
// (amount), and how it came to be applied (how).
type Happened struct {
	At        time.Time
	ActorKind string
	ActorName string
	Action    string
	Details   string
}

// One is the credit note numbered number, as its page shows it.
func (s *Service) One(ctx context.Context, number string) (*One, error) {
	n, err := byNumber(ctx, s.db, number)
	if err != nil {
		return nil, err
	}
	out, err := s.one(ctx, s.db, n)
	if err != nil {
		return nil, err
	}
	if out.History, err = s.history(ctx, n, out.Refunds); err != nil {
		return nil, err
	}
	if n.Unused > 0 {
		on, err := s.needs.Credit.UseOn(ctx, []models.Customer{out.Customer})
		if err != nil {
			return nil, err
		}
		out.UseOn = on[out.Customer.ID]
		if out.Back, err = s.needs.Credit.NoteBackFor(ctx, s.db, n.CustomerID, n.Currency, n.InvoiceID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// one is credit note n as its page and its PDF show it, read through tx:
// all of One but its history, the invoice it can be applied to and the
// payment it can go back through.
func (s *Service) one(ctx context.Context, tx *gorm.DB, n models.CreditNote) (*One, error) {
	out := &One{Note: n, Taxes: []models.CreditNoteTax{}, Applied: []Applied{}, Refunds: []Refunded{}}
	if err := tx.WithContext(ctx).Take(&out.Customer, n.CustomerID).Error; err != nil {
		return nil, fmt.Errorf("find credit note %s's customer: %w", n.Number, err)
	}
	if n.InvoiceID != nil {
		numbers, err := numbersOf(ctx, tx, []uint64{*n.InvoiceID})
		if err != nil {
			return nil, err
		}
		out.Invoice = numbers[*n.InvoiceID]
	}
	if err := tx.WithContext(ctx).Where("credit_note_id = ?", n.ID).Order("id").Find(&out.Taxes).Error; err != nil {
		return nil, fmt.Errorf("find the tax on credit note %s: %w", n.Number, err)
	}
	shares, err := sharesOf(ctx, tx, []uint64{n.ID})
	if err != nil {
		return nil, err
	}
	if len(shares[n.ID]) > 0 {
		out.Applied = shares[n.ID]
	}
	back, err := refundsOf(ctx, tx, []uint64{n.ID})
	if err != nil {
		return nil, err
	}
	if len(back[n.ID]) > 0 {
		out.Refunds = back[n.ID]
	}
	if n.Unused > 0 {
		next, err := s.nextOf(ctx, tx, []models.Customer{out.Customer})
		if err != nil {
			return nil, err
		}
		if x, ok := next[out.Customer.ID]; ok {
			out.Next = &x
		}
	}
	return out, nil
}

// history is what happened to credit note n, newest first: what the trail
// says of it (issued, sent again, refunded, voided, given back a share of an
// invoice voided); each share of its credit an invoice took after it was
// issued, which the trail says of the invoice, as only what this credit note
// gave, an invoice voided since among them; each email carrying it that
// went; and the payment provider's word that each of its refunds, refunds,
// went through.
func (s *Service) history(ctx context.Context, n models.CreditNote, refunds []Refunded) ([]Happened, error) {
	var entries []models.Activity
	if err := s.db.WithContext(ctx).Where("subject_kind = ? AND subject_id = ?", models.SubjectCreditNote, n.ID).
		Find(&entries).Error; err != nil {
		return nil, fmt.Errorf("read credit note %s's history: %w", n.Number, err)
	}
	took, err := s.tookOf(ctx, n, entries)
	if err != nil {
		return nil, err
	}
	if len(took) > 0 {
		var applied []models.Activity
		if err := s.db.WithContext(ctx).Where("subject_kind = ? AND action = ? AND subject_id IN ?",
			models.SubjectInvoice, payments.ActionCreditApplied, took).Find(&applied).Error; err != nil {
			return nil, fmt.Errorf("read what invoices took of credit note %s: %w", n.Number, err)
		}
		entries = append(entries, applied...)
	}
	// In the trail's own order, as one list.
	slices.SortFunc(entries, func(a, b models.Activity) int {
		return cmp.Or(a.OccurredAt.Compare(b.OccurredAt), cmp.Compare(a.ID, b.ID))
	})
	out := []Happened{}
	for _, a := range entries {
		h := Happened{At: a.OccurredAt, ActorKind: a.ActorKind, ActorName: a.ActorName, Action: a.Action,
			Details: a.Details}
		if a.SubjectKind == models.SubjectInvoice {
			gave, ok := gaveOf(a, n.Number)
			// Applied as it was issued, it is the issue's own news.
			if !ok || gave.How == payments.CreditAtIssue {
				continue
			}
			h.Details = jsonOf(map[string]any{"invoice": gave.Invoice, "amount": gave.Amount, "how": gave.How})
		}
		out = append(out, h)
	}
	var sent []models.Email
	if err := s.db.WithContext(ctx).Where("document_kind = ? AND document_id = ? AND status = ? AND sent_at IS NOT NULL",
		models.DocumentCreditNote, n.ID, models.EmailSent).Order("id").Find(&sent).Error; err != nil {
		return nil, fmt.Errorf("find the emails that carried credit note %s: %w", n.Number, err)
	}
	for _, e := range sent {
		out = append(out, Happened{
			At: *e.SentAt, ActorKind: models.ActorSystem, ActorName: "BillCycle", Action: Emailed,
			Details: jsonOf(map[string]any{"to": e.ToAddress}),
		})
	}
	confirmed, err := s.confirmed(ctx, n, refunds)
	if err != nil {
		return nil, err
	}
	out = append(out, confirmed...)
	// Newest first; of two at one moment, the later told first, as the
	// trail's own order, and an email after what queued it.
	slices.Reverse(out)
	slices.SortStableFunc(out, func(a, b Happened) int { return b.At.Compare(a.At) })
	return out, nil
}

// tookOf are the ids of the invoices that took a share of credit note n:
// those that hold one, and those voided since, which gave theirs back, as
// n's own entries in the trail, entries, say.
func (s *Service) tookOf(ctx context.Context, n models.CreditNote, entries []models.Activity) ([]uint64, error) {
	var ids []uint64
	if err := s.db.WithContext(ctx).Model(&models.CreditNoteAllocation{}).Where("credit_note_id = ?", n.ID).
		Pluck("invoice_id", &ids).Error; err != nil {
		return nil, fmt.Errorf("find the invoices credit note %s paid: %w", n.Number, err)
	}
	for _, a := range entries {
		var d struct {
			InvoiceID uint64 `json:"invoice_id"`
		}
		if a.Action == invoices.ActionNoteGivenBack && json.Unmarshal([]byte(a.Details), &d) == nil {
			ids = append(ids, d.InvoiceID)
		}
	}
	return unique(ids), nil
}

// confirmed is the payment provider's word that each of credit note n's
// refunds made online went through: the first event it sent about the
// payment the refund went back through that tells of a refund, applied, and
// received after the refund was given, but before the next refund of that
// payment, which the provider's later word is about.
func (s *Service) confirmed(ctx context.Context, n models.CreditNote, refunds []Refunded) ([]Happened, error) {
	out := []Happened{}
	for _, r := range refunds {
		if r.Payment.Provider == "" {
			continue
		}
		var next models.Refund
		err := s.db.WithContext(ctx).Where("payment_id = ? AND created_at > ?", r.Payment.ID, r.At).
			Order("created_at").Order("id").Take(&next).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("read what went back of %s after credit note %s: %w", r.Payment.Number, n.Number, err)
		}
		q := s.db.WithContext(ctx).Where("payment_id = ? AND kind = ? AND status = ? AND received_at >= ?",
			r.Payment.ID, provider.EventRefunded, models.EventProcessed, r.At)
		if next.ID != 0 {
			q = q.Where("received_at < ?", next.CreatedAt)
		}
		var e models.PaymentEvent
		err = q.Order("received_at").Order("id").Take(&e).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			continue
		case err != nil:
			return nil, fmt.Errorf("read the payment provider's word on credit note %s's refund: %w", n.Number, err)
		}
		out = append(out, Happened{
			At: e.ReceivedAt, ActorKind: models.ActorSystem, ActorName: e.Provider, Action: Confirmed,
			Details: jsonOf(map[string]any{"provider": e.Provider, "type": e.EventType}),
		})
	}
	return out, nil
}

// jsonOf is details as a JSON object. Only strings and whole numbers are
// ever given, which encoding cannot fail on.
func jsonOf(details map[string]any) string {
	out, _ := json.Marshal(details)
	return string(out)
}

// gave is what an invoice took of a credit note, as the trail's entry about
// the invoice says it.
type gave struct {
	Invoice string
	Amount  int64
	How     string
}

// gaveOf is what the trail's entry a, about credit applied to an invoice,
// says the invoice took of the credit note numbered number; not ok when it
// took none of it.
func gaveOf(a models.Activity, number string) (gave, bool) {
	var d struct {
		Number string `json:"number"`
		How    string `json:"how"`
		From   []struct {
			Number     string `json:"number"`
			Amount     int64  `json:"amount"`
			CreditNote bool   `json:"credit_note"`
		} `json:"from"`
	}
	if json.Unmarshal([]byte(a.Details), &d) != nil {
		return gave{}, false
	}
	for _, f := range d.From {
		if f.CreditNote && f.Number == number {
			return gave{Invoice: d.Number, Amount: f.Amount, How: d.How}, true
		}
	}
	return gave{}, false
}

// howsOf is how each of rows, shares of credit notes' credit, came to be
// applied, as the trail says it, in the order of rows: the trail's entries
// about each invoice are matched to the shares it took of each credit note
// in turn, the first to the first, as each entry records one share of each
// credit note it names. A share the trail does not tell of is "".
func howsOf(ctx context.Context, tx *gorm.DB, rows []models.CreditNoteAllocation) ([]string, error) {
	notes, invs := make([]uint64, len(rows)), make([]uint64, len(rows))
	for i, r := range rows {
		notes[i], invs[i] = r.CreditNoteID, r.InvoiceID
	}
	var numbered []models.CreditNote
	if err := tx.WithContext(ctx).Select("id", "number").Where("id IN ?", unique(notes)).Find(&numbered).
		Error; err != nil {
		return nil, fmt.Errorf("find the credit notes the credit came from: %w", err)
	}
	numbers := make(map[uint64]string, len(numbered))
	for _, n := range numbered {
		numbers[n.ID] = n.Number
	}
	var entries []models.Activity
	if err := tx.WithContext(ctx).Where("subject_kind = ? AND action = ? AND subject_id IN ?", models.SubjectInvoice,
		payments.ActionCreditApplied, unique(invs)).Order("occurred_at").Order("id").Find(&entries).
		Error; err != nil {
		return nil, fmt.Errorf("read how the credit was applied: %w", err)
	}
	type key struct {
		invoice uint64
		number  string
	}
	told := map[key][]string{}
	// Each entry is about an invoice, as the query asks: it has its ID.
	for _, a := range entries {
		var d struct {
			How  string `json:"how"`
			From []struct {
				Number     string `json:"number"`
				CreditNote bool   `json:"credit_note"`
			} `json:"from"`
		}
		if json.Unmarshal([]byte(a.Details), &d) != nil {
			continue
		}
		for _, f := range d.From {
			if f.CreditNote {
				k := key{*a.SubjectID, f.Number}
				told[k] = append(told[k], d.How)
			}
		}
	}
	// The shares in the order they were applied, as the entries are.
	order := make([]int, len(rows))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		if c := rows[a].AppliedAt.Compare(rows[b].AppliedAt); c != 0 {
			return c
		}
		return cmp.Compare(rows[a].ID, rows[b].ID)
	})
	out := make([]string, len(rows))
	for _, i := range order {
		k := key{rows[i].InvoiceID, numbers[rows[i].CreditNoteID]}
		if hows := told[k]; len(hows) > 0 {
			out[i], told[k] = hows[0], hows[1:]
		}
	}
	return out, nil
}

// PDF is the credit note numbered number drawn as its PDF, as staff open it
// from its page.
func (s *Service) PDF(ctx context.Context, number string) (*documents.File, error) {
	n, err := byNumber(ctx, s.db, number)
	if err != nil {
		return nil, err
	}
	return s.drawn(ctx, s.db, n)
}

// PortalPDF is the credit note numbered number drawn as its PDF, as the
// portal offers it to customer c: only one of theirs, and not found
// otherwise, recording nothing.
func (s *Service) PortalPDF(ctx context.Context, c models.Customer, number string) (*documents.File, error) {
	n, err := byNumber(ctx, s.db, number)
	if err != nil {
		return nil, err
	}
	if n.CustomerID != c.ID {
		return nil, noCreditNote(number)
	}
	return s.drawn(ctx, s.db, n)
}

// Attachment is the PDF of the credit note with id, as the email carrying it
// attaches it when it goes (mail.Documents), drawn as PDF draws it, as the
// credit note stands then.
func (s *Service) Attachment(ctx context.Context, kind string, id uint64) (*mailer.Attachment, error) {
	if kind != models.DocumentCreditNote {
		return nil, fmt.Errorf("draw a %q: only a credit note is drawn", kind)
	}
	var n models.CreditNote
	if err := s.db.WithContext(ctx).Take(&n, id).Error; err != nil {
		return nil, fmt.Errorf("find credit note %d to draw: %w", id, err)
	}
	f, err := s.drawn(ctx, s.db, n)
	if err != nil {
		return nil, err
	}
	return &mailer.Attachment{Name: f.Name, Type: "application/pdf", Data: f.Data, Pages: f.Pages}, nil
}

// drawn is credit note n drawn as its PDF, read through tx: from the
// business and the customer as they are now and the credit note as it
// stands, with the invoices its credit went to and the customer's next
// invoice, which what is left of it comes off; on the paper, with the
// stamps and under the file name Settings › Invoices & quotes gives
// documents now.
func (s *Service) drawn(ctx context.Context, tx *gorm.DB, n models.CreditNote) (*documents.File, error) {
	o, err := s.one(ctx, tx, n)
	if err != nil {
		return nil, err
	}
	v := s.settings.Current()
	d := documents.CreditNote{
		Business: v.Sent(), Customer: o.Customer.Sent(), Language: o.Customer.Language, Note: n,
		Taxes: o.Taxes,
	}
	for _, a := range o.Applied {
		d.Applied = append(d.Applied, documents.CreditApplied{Number: a.Invoice, On: a.On, Amount: a.Amount})
	}
	for _, r := range o.Refunds {
		d.Refunds = append(d.Refunds, documents.CreditRefunded{On: r.On, Amount: r.Amount, Payment: r.Payment})
	}
	if o.Next != nil {
		d.NextOn = o.Next.On
	}
	opt, err := documents.Headed(ctx, s.needs.Logos, documents.Options{
		Paper: v.Invoicing.PaperSize, Stamps: v.Invoicing.Stamps, Name: v.Invoicing.PDFName,
	}, d.Business.Logo)
	if err != nil {
		return nil, err
	}
	return s.needs.Documents.CreditNote(d, opt)
}

// byNumber is the credit note numbered number, read through tx, and not
// found when there is none.
func byNumber(ctx context.Context, tx *gorm.DB, number string) (models.CreditNote, error) {
	var n models.CreditNote
	err := tx.WithContext(ctx).Where("number = ?", number).Take(&n).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return n, noCreditNote(number)
	case err != nil:
		return n, fmt.Errorf("find credit note %s: %w", number, err)
	}
	return n, nil
}

// noCreditNote is a credit note numbered number nobody has.
func noCreditNote(number string) error { return apierr.NotFound("There is no credit note %q.", number) }
