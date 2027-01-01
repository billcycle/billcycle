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
	"fmt"
	"net/mail"
	"slices"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customfields"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// counterName is the count invoices are numbered from.
const counterName = "invoice"

// The longest an email's parts may be, in bytes.
const (
	maxSubject = 255
	maxMessage = 5000
)

// SendInput is what the send window says: whom the email goes to, its
// subject, its message, and whether it carries the invoice's PDF (AttachPDF;
// nil is as Settings › Invoices & quotes says).
//
// Number is, for a draft, the number the email was written for: the one the
// window said sending would give. It is a guess until the draft is sent,
// since another invoice may take it first, or the count be raised past it, and
// an email that names a number the invoice does not have would send the
// customer looking for another's. So a draft whose number has changed is not
// sent, and the refusal says the number it would have now (numberChanged).
// Empty, the email goes as it is written. Sending again ignores it, as the
// invoice has its number already.
type SendInput struct {
	To        []string
	Subject   string
	Message   string
	Number    string
	AttachPDF *bool
}

// Outgoing is the email an invoice would be sent with, as the send window and
// Preview offer it: the addresses the invoice goes to, the subject and the
// message its template writes, the number it has, or for a draft the one
// sending would give it, whether it carries the PDF, as Settings › Invoices
// & quotes says, and the ways its button lets the invoice be paid online
// (payable), none while it only shows it. For a draft, Credit is what of the
// customer's account credit comes off it as it is sent, as things stand,
// which the email says, and which can leave nothing to pay online.
type Outgoing struct {
	To        []string
	Subject   string
	Message   string
	Number    string
	AttachPDF bool
	Paying    []string
	Credit    int64
}

// Outgoing is the email the draft with id would be sent with now: for a
// draft scheduled to be sent, the email it was scheduled with, written for the
// number it would be given now.
func (s *Service) Outgoing(ctx context.Context, id uint64) (Outgoing, error) {
	d, err := s.Get(ctx, id)
	if err != nil {
		return Outgoing{}, err
	}
	number, err := s.sending.Counters.NextNumber(ctx, counterName)
	if err != nil {
		return Outgoing{}, err
	}
	credit, err := s.creditFor(ctx, d.Invoice, d.Customer)
	if err != nil {
		return Outgoing{}, err
	}
	sent := sentWith(d.Invoice, credit)
	if send := d.Schedule; send != nil {
		e := email{to: send.SendTo, subject: send.Subject, message: send.Message}.renumbered(send.WrittenFor, number)
		return Outgoing{
			To: e.to, Subject: e.subject, Message: e.message, Number: number, AttachPDF: send.AttachPDF,
			Paying: s.payingWays(sent, d.Customer), Credit: credit,
		}, nil
	}
	out, err := s.outgoing(sent, d.Customer, number)
	out.Credit = credit
	return out, err
}

// OutgoingSent is the email the sent invoice numbered number would be sent
// again with.
func (s *Service) OutgoingSent(ctx context.Context, number string) (Outgoing, error) {
	sent, err := s.Sent(ctx, number)
	if err != nil {
		return Outgoing{}, err
	}
	return s.outgoing(sent.Invoice, sent.Customer, number)
}

func (s *Service) outgoing(inv models.Invoice, c models.Customer, number string) (Outgoing, error) {
	params := map[string]any{"title": inv.Title, "first": utils.FirstName(c.Contact), "number": number}
	subject, err := s.sending.Words.Block(c.Language, mailer.TemplateInvoice, "default_subject", params)
	if err != nil {
		return Outgoing{}, err
	}
	message, err := s.sending.Words.Block(c.Language, mailer.TemplateInvoice, "default_message", params)
	if err != nil {
		return Outgoing{}, err
	}
	return Outgoing{
		To: inv.SendTo, Subject: subject, Message: message, Number: number, AttachPDF: s.settings.Current().Invoicing.AttachPDF,
		Paying: s.payingWays(inv, c),
	}, nil
}

// email is a SendInput as it is sent.
type email struct {
	to               []string
	subject, message string
	attach           bool
}

// tidyEmail checks in and returns it as it is sent, or says which part is
// wrong: carrying the PDF as in says, or else as attach, Settings' choice,
// does.
func tidyEmail(in SendInput, attach bool) (email, error) {
	e := email{attach: attach}
	if in.AttachPDF != nil {
		e.attach = *in.AttachPDF
	}
	var err error
	if e.to, err = recipients("to", "An invoice", in.To); err != nil {
		return email{}, err
	}
	if len(e.to) == 0 {
		return email{}, invalid("to", "Add who the invoice goes to.")
	}
	if e.subject, err = CheckSubject(in.Subject); err != nil {
		return email{}, err
	}
	if e.message, err = CheckMessage(in.Message); err != nil {
		return email{}, err
	}
	return e, nil
}

// CheckSubject is the subject a send window gives an email, as it is sent:
// on one line, and refused under subject when there is none, or it is too
// long. A quote's email is checked as an invoice's is.
func CheckSubject(typed string) (string, error) {
	subject, err := oneLine("subject", typed, maxSubject)
	if err == nil && subject == "" {
		err = invalid("subject", "Give the email a subject.")
	}
	return subject, err
}

// CheckMessage is the message a send window gives an email, as it is sent:
// its paragraphs as typed, and refused under message when there is none, or
// it is too long.
func CheckMessage(typed string) (string, error) {
	message, err := paragraphsOf("message", typed, maxMessage)
	if err == nil && message == "" {
		err = invalid("message", "Write what the email says.")
	}
	return message, err
}

// Send sends the draft with id: it is worked out again by the rules as they
// stand, given the next number, and kept as it is sent, with what it says of
// the business and the customer and what it and the customer hold in the
// business's own fields; and each address in is emailed a link that opens
// it. A draft without a field required of it is refused, naming the field.
// Staff get a link of their own to copy. All of it is one transaction, so an
// invoice is never numbered without its email queued, or the other way
// about.
func (s *Service) Send(ctx context.Context, by audit.Actor, id uint64, in SendInput) (*Sent, error) {
	e, err := tidyEmail(in, s.settings.Current().Invoicing.AttachPDF)
	if err != nil {
		return nil, err
	}
	out, err := s.send(ctx, id, sendJob{by: by, sentBy: by.Name, write: func(number string) (email, error) {
		if in.Number != "" && in.Number != number {
			return email{}, numberChanged(in.Number, number)
		}
		return e, nil
	}})
	if err != nil {
		return nil, err
	}
	s.log.Info("invoice sent", "invoice", out.Invoice.ID, "number", *out.Invoice.Number, "to", len(e.to), "by", by.Name)
	return out, nil
}

// sendJob is a draft being sent: who the trail says sent it, and who the
// invoice says did; the email it goes with, given the number it is given;
// and, for a send scheduled earlier, that send, which must still be the one
// to make.
type sendJob struct {
	by     audit.Actor
	sentBy string
	write  func(number string) (email, error)
	// scheduled is nil for a send made now.
	scheduled *models.ScheduledSend
}

// send sends the draft with id as job says, which is Send, made now or later:
// see Send. A scheduled send of the draft, waiting or one that could not be
// made, goes with it, as there is nothing left to send.
func (s *Service) send(ctx context.Context, id uint64, job sendJob) (*Sent, error) {
	var out *Sent
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		if job.scheduled != nil {
			if err := stillDue(ctx, tx, job.scheduled, s.now()); err != nil {
				return err
			}
		}
		inv, err := lockedDraft(ctx, tx, id)
		if err != nil {
			return err
		}
		c, err := billed(ctx, tx, inv.CustomerID)
		if err != nil {
			return err
		}
		if err := customfields.Missing(ctx, tx, models.FieldOnInvoice, inv.ID, c); err != nil {
			return err
		}
		if err := s.workAgain(ctx, tx, inv, c); err != nil {
			return err
		}
		n, err := s.sending.Counters.Issue(ctx, tx, counterName)
		if err != nil {
			return err
		}
		e, err := job.write(n.Text)
		if err != nil {
			return err
		}
		now := s.now()
		inv.Number, inv.Status, inv.SendTo = &n.Text, models.InvoiceDue, e.to
		inv.SentAt, inv.SentBy, inv.UpdatedAt = &now, job.sentBy, now
		if inv.SentAs, err = s.SentAsFor(ctx, tx, c, *inv); err != nil {
			return err
		}
		s.underRule(s.settings.Current(), inv, c)
		if err := s.onAutopay(ctx, tx, inv, c); err != nil {
			return err
		}
		if err := tx.WithContext(ctx).Save(inv).Error; err != nil {
			return fmt.Errorf("keep the invoice as sent: %w", err)
		}
		if err := tx.WithContext(ctx).Where("invoice_id = ?", inv.ID).Delete(&models.ScheduledSend{}).Error; err != nil {
			return fmt.Errorf("clear the invoice's scheduled send: %w", err)
		}
		ds := details(*inv)
		ds["number"], ds["to"] = n.Text, e.to
		// A run's invoice, sent as its subscription made it, was scheduled
		// by nobody (scheduleRun), and its trail says only that it was sent.
		if job.scheduled != nil && job.scheduled.ScheduledBy != "" {
			ds["scheduled_by"] = job.scheduled.ScheduledBy
		}
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: job.by, Action: ActionSent, Details: ds, About: audit.Invoice(inv.ID, c.ID),
		}); err != nil {
			return err
		}
		// The customer's account credit comes off it once it is sent, which
		// its history says after the send, and before its email is written,
		// which says what is left to pay.
		if err := s.creditSent(ctx, tx, job.by, inv, c); err != nil {
			return err
		}
		if _, err := s.deliver(ctx, tx, inv, c, e); err != nil {
			return err
		}
		if _, err := s.sending.Links.Make(ctx, tx, models.LinkInvoice, inv.ID, "", ""); err != nil {
			return err
		}
		out, err = s.sent(ctx, tx, inv)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// onAutopay puts inv, being sent to c, on autopay while c's autopay charges a
// method of theirs (autopayCharges): when a subscription that charges itself
// made it, or staff ticked it on the draft, as c agreed
// (models.Invoice.AutopayAgreed). Autopay charges it on the day it is issued
// or on its due date, as c chose or Settings › Autopay fixes for everyone, and
// never before the day it is sent, as a run kept as a draft may be sent days
// after its run. An invoice made by hand and not ticked, a run of a
// subscription staff took off autopay, one that does not take the way that
// method pays (models.Invoice.Takes), and one sent while c's autopay is off
// or paused, waiting for another method, are paid by hand.
func (s *Service) onAutopay(ctx context.Context, tx *gorm.DB, inv *models.Invoice, c models.Customer) error {
	if !inv.AutopayAgreed && inv.SubscriptionID == nil {
		return nil
	}
	if m, err := s.autopayCharges(ctx, tx, c); err != nil || m == nil || !inv.Takes(m.Kind) {
		return err
	}
	if !inv.AutopayAgreed {
		var sub models.Subscription
		if err := tx.WithContext(ctx).Select("id", "charge_itself").Take(&sub, *inv.SubscriptionID).Error; err != nil {
			return fmt.Errorf("find the subscription that made the invoice: %w", err)
		}
		if !sub.ChargeItself {
			return nil
		}
	}
	on := max(inv.IssuedOn, s.Today())
	if day, _ := c.AutopayDay(s.settings.Current().Autopay.ChargeOn); day == models.ChargeOnDue {
		on = max(inv.DueOn, s.Today())
	}
	inv.AutopayOn, inv.AutopayState = on, models.AutopayWaiting
	return nil
}

// creditSent applies what it can of c's account credit to inv, just sent,
// through tx, as by sent it, and reads inv again when any was.
func (s *Service) creditSent(ctx context.Context, tx *gorm.DB, by audit.Actor, inv *models.Invoice, c models.Customer) error {
	if s.credit == nil {
		return nil
	}
	applied, err := s.credit.CreditSent(ctx, tx, by, *inv, c)
	if err != nil || applied == 0 {
		return err
	}
	if err := tx.WithContext(ctx).Take(inv, inv.ID).Error; err != nil {
		return fmt.Errorf("read the invoice again once credit paid some: %w", err)
	}
	return nil
}

// creditFor is what of c's account credit would come off draft inv if it
// were sent now: as much as it comes to, when it is in the currency c is
// billed in.
func (s *Service) creditFor(ctx context.Context, inv models.Invoice, c models.Customer) (int64, error) {
	if s.credit == nil || inv.Currency != c.Currency {
		return 0, nil
	}
	have, err := s.credit.Spendable(ctx, c)
	if err != nil {
		return 0, err
	}
	return min(have, inv.Total), nil
}

// sentWith is draft inv as it would be once sent with credit of its
// customer's account credit come off it: due, or paid when that is all of
// it. Nothing is kept.
func sentWith(inv models.Invoice, credit int64) models.Invoice {
	inv.Status, inv.AmountPaid, inv.AmountCredit = models.InvoiceDue, credit, credit
	if credit > 0 && credit >= inv.Total {
		inv.Status = models.InvoicePaid
	}
	return inv
}

// SendAgain emails the invoice numbered number again, to the addresses in,
// each with a fresh link. A void invoice is not sent again.
func (s *Service) SendAgain(ctx context.Context, by audit.Actor, number string, in SendInput) (*Sent, error) {
	e, err := tidyEmail(in, s.settings.Current().Invoicing.AttachPDF)
	if err != nil {
		return nil, err
	}
	var out *Sent
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		inv, err := lockedSent(ctx, tx, number)
		if err != nil {
			return err
		}
		switch inv.Status {
		case models.InvoiceVoid:
			return apierr.Conflict("%s is void, so it is not sent again.", number)
		case models.InvoicePaid:
			return apierr.Conflict("%s is paid, so it is not sent again.", number)
		}
		var c models.Customer
		if err := tx.WithContext(ctx).Take(&c, inv.CustomerID).Error; err != nil {
			return fmt.Errorf("find the invoice's customer: %w", err)
		}
		if _, err := s.deliver(ctx, tx, inv, c, e); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, s.now(), audit.Event{
			Actor: by, Action: ActionSentAgain, Details: map[string]any{"number": number, "to": e.to},
			About: audit.Invoice(inv.ID, c.ID),
		}); err != nil {
			return err
		}
		out, err = s.sent(ctx, tx, inv)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("invoice sent again", "invoice", out.Invoice.ID, "number", number, "to", len(e.to), "by", by.Name)
	return out, nil
}

// numberChanged refuses an email written for the number was when sending
// gives the draft now. The refusal ends the transaction that issued now, so
// now goes back to the count, to be given by the send that names it.
func numberChanged(was, now string) error {
	return apierr.NumberChanged("The next invoice number is %s now, not %s: check what the email says, then send it again.",
		now, was).WithDetails(map[string]any{"number": now, "was": was})
}

// billed is the customer with id, refused when they are archived: nobody is
// sent an invoice until they are brought back.
func billed(ctx context.Context, tx *gorm.DB, id uint64) (models.Customer, error) {
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, id).Error; err != nil {
		return models.Customer{}, fmt.Errorf("find the draft's customer: %w", err)
	}
	if c.ArchivedAt != nil {
		return models.Customer{}, apierr.Conflict("%s is archived: bring them back to send them an invoice.", c.Name)
	}
	return c, nil
}

// workAgain works inv's totals out again from its lines as the rules stand,
// and writes them over what was kept when they differ: a rate changed, or the
// customer moved, since the draft was saved. A draft with no lines is not
// sent.
func (s *Service) workAgain(ctx context.Context, tx *gorm.DB, inv *models.Invoice, c models.Customer) error {
	rows, err := linesOf(ctx, tx, inv.ID)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return invalid("lines", "Add a line to the invoice before sending it.")
	}
	kept, err := taxesOf(ctx, tx, inv.ID)
	if err != nil {
		return err
	}
	ls := make([]line, len(rows))
	for i, r := range rows {
		ls[i] = line{InvoiceLine: r}
		ls[i].ID = 0
	}
	worked, err := s.work(ctx, &c, inv.IssuedOn, ls)
	if err != nil {
		return err
	}
	after := *inv
	totals(&after, worked)
	if err := covered(after); err != nil {
		return err
	}
	if same(*inv, rows, kept, after, ls, worked.Taxes) {
		return nil
	}
	*inv = after
	if err := clearParts(ctx, tx, inv.ID); err != nil {
		return err
	}
	_, err = writeParts(ctx, tx, *inv, draft{lines: ls}, worked, &c)
	return err
}

// deliver makes a link for each address e goes to, and queues the email that
// carries it, through tx. It says the key each email was queued under, in
// the order of the addresses.
func (s *Service) deliver(ctx context.Context, tx *gorm.DB, inv *models.Invoice, c models.Customer, e email) ([]string, error) {
	format := s.settings.Current().General.DateFormat
	return s.mailEach(ctx, tx, inv, c, e.to, func(_ int, who mail.Address, l models.DocumentLink) mailer.Message {
		params := s.emailParams(*inv, c, format, s.sending.Links.URL(l))
		params["subject"], params["message"] = e.subject, e.message
		return invoiceMessage(*inv, c, who, params, l.ID, e.attach)
	})
}

// mailEach makes a link to inv for each address in to, and queues through tx
// the email write makes of it, given the address's place among them, who it
// goes to (named, when it is one of the customer's people), and the link. It
// says the key each email was queued under, in the order of the addresses.
func (s *Service) mailEach(ctx context.Context, tx *gorm.DB, inv *models.Invoice, c models.Customer, to []string,
	write func(at int, who mail.Address, l models.DocumentLink) mailer.Message,
) ([]string, error) {
	members, err := people.Of(ctx, tx, c.ID)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(to))
	for i, address := range to {
		who := addressed(address, c, members)
		l, err := s.sending.Links.Make(ctx, tx, models.LinkInvoice, inv.ID, address, who.Name)
		if err != nil {
			return nil, err
		}
		m := write(i, who, l)
		if err := s.sending.Outbox.Queue(ctx, tx, m); err != nil {
			return nil, err
		}
		keys = append(keys, m.DedupeKey)
	}
	return keys, nil
}

// addressed is address as an email to c goes to it: by the name of the one
// of c's people, members, who has it (models.Customer.NameAt), and by the
// address alone otherwise.
func addressed(address string, c models.Customer, members []models.Member) mail.Address {
	return mail.Address{Name: c.NameAt(address, members), Address: address}
}

// addressedFirst is the first address in to as an email to c goes to it
// (addressed), with c's people read through q: who Coming up shows an email
// going to.
func addressedFirst(ctx context.Context, q *gorm.DB, to []string, c models.Customer) (mail.Address, error) {
	members, err := people.Of(ctx, q, c.ID)
	if err != nil {
		return mail.Address{}, err
	}
	return addressed(to[0], c, members), nil
}

// invoiceMessage is the email that carries inv, sent to c, to who with the
// link numbered link and the params it is written with, and the invoice's
// PDF when attach says: about the customer and the invoice, for Emails, and
// queued once for each link.
func invoiceMessage(inv models.Invoice, c models.Customer, who mail.Address, params map[string]any, link uint64,
	attach bool,
) mailer.Message {
	return mailer.Message{
		Template: mailer.TemplateInvoice, Language: c.Language, To: who, Params: params,
		CustomerID: &c.ID, Document: &mailer.Document{Kind: models.LinkInvoice, ID: inv.ID, AttachPDF: attach},
		DedupeKey: fmt.Sprintf("invoice:%d:link:%d", inv.ID, link),
	}
}

// emailParams are what the invoice email, and the reminders after it, say of
// inv, sent to c, which link opens. The amount is what is left to pay of it:
// its total, until a payment has paid some. Credit is what account credit
// paid of it, said under that, when any did; when it paid all of it, as it
// can as the invoice is sent, by_credit says so, and the amount is what the
// invoice came to. While it can be paid online (payable), paying says how
// (payingParams), and the button offers to pay it; an email queued before it
// could be has no paying, and only shows it.
func (s *Service) emailParams(inv models.Invoice, c models.Customer, format, link string) map[string]any {
	number := ""
	if inv.Number != nil {
		number = *inv.Number
	}
	loc := c.Locale()
	params := map[string]any{
		"customer": c.Name, "first": utils.FirstName(c.Contact), "number": number, "title": inv.Title,
		"issued": loc.Day(format, inv.IssuedOn), "due": loc.Day(format, inv.DueOn),
		"due_long": loc.LongDay(inv.DueOn), "amount": loc.Money(inv.Total-inv.AmountPaid, inv.Currency), "link": link,
	}
	if inv.AmountCredit > 0 {
		params["credit"] = loc.Money(inv.AmountCredit, inv.Currency)
		if inv.AmountCredit >= inv.Total {
			params["amount"], params["by_credit"] = loc.Money(inv.Total, inv.Currency), true
		}
	}
	if p := s.payable(inv, c); p != nil {
		params["paying"] = payingParams(loc, p, inv.Currency)
	}
	return params
}

// sentAs is what inv, to c, says beside its lines when it is sent, as the
// settings v stand, and how it can be paid online now, by the ways it takes,
// with no fee while c's fees are waived: an invoice sent before they were
// keeps the fee it was sent with.
func (s *Service) sentAs(v settings.Values, c models.Customer, inv models.Invoice) *models.SentAs {
	return &models.SentAs{
		Business: v.Sent(), Customer: c.Sent(), ShowRates: v.Taxes.ShowRates, TaxHeading: v.Taxes.Heading,
		FootNote: v.Invoicing.InvoiceNote, Language: c.Language, Paying: s.payingOn(inv, c),
	}
}

// SentAsFor is what inv, to c, says beside its lines as it is sent now, read
// through tx: sentAs, as the settings stand, with its custom fields and c's
// frozen. An invoice an import brings is frozen so too, as it was sent before
// BillCycle held it.
func (s *Service) SentAsFor(ctx context.Context, tx *gorm.DB, c models.Customer, inv models.Invoice,
) (*models.SentAs, error) {
	as := s.sentAs(s.settings.Current(), c, inv)
	var err error
	if as.Fields, as.CustomerFields, err = customfields.Frozen(ctx, tx, models.FieldOnInvoice, inv.ID, c); err != nil {
		return nil, err
	}
	return as, nil
}

// payingNow is how an invoice in currency can be paid online now, as
// Settings › Payments has it, nil while it cannot be.
func (s *Service) payingNow(currency string) *models.SentPaying {
	if s.paying == nil {
		return nil
	}
	return s.paying.Paying(currency)
}

// payingOn is how inv, to c, can be paid online now, by the ways it takes (the
// payments' PayingOn), nil while it cannot be.
func (s *Service) payingOn(inv models.Invoice, c models.Customer) *models.SentPaying {
	if s.paying == nil {
		return nil
	}
	return s.paying.PayingOn(inv, c)
}

// leavesAWay reports whether inv, a draft to c, still takes some way to pay:
// a check or a bank transfer, or one of the ways offered online for it now.
// While nothing is offered online there is nothing to choose, and an invoice
// says how to pay by check whatever it has turned off.
func (s *Service) leavesAWay(inv models.Invoice, c models.Customer) bool {
	if inv.Takes(models.WayByHand) {
		return true
	}
	offered := s.payingOn(models.Invoice{Currency: c.Currency}, c)
	return offered == nil || slices.ContainsFunc(offered.Methods, inv.Takes)
}

// payable is how inv, to c, can be paid online now, as its emails offer it,
// nil while it cannot be: while no way it takes is offered online (payingOn),
// or while nothing of it is owed. A draft's email is written for the draft as it
// will be once it is sent (sentWith), owed what account credit leaves of it;
// a paid or a void invoice is owed nothing. It is what the page its link
// opens offers now that counts, not what the invoice said when it was sent
// (SentAs.Paying), as the button leads there.
func (s *Service) payable(inv models.Invoice, c models.Customer) *models.SentPaying {
	if inv.Balance() <= 0 {
		return nil
	}
	return s.payingOn(inv, c)
}

// payingWays are the ways an email's button lets inv, to c, be paid online
// (payable), as the send window names them; nil while it only shows it.
func (s *Service) payingWays(inv models.Invoice, c models.Customer) []string {
	if p := s.payable(inv, c); p != nil {
		return p.Methods
	}
	return nil
}

// payingParams are what an email in l says of paying online as p offers it:
// whether by card, whether with PayPal, whether from a bank account, and the
// fee a card adds and the one PayPal adds, in currency, as the email writes
// them ("3%", "2.9% + $0.30", "$0.50"), "" for none. Each is there, whatever
// it holds, as a template reads every one; an email queued before PayPal was
// named has no paypal and no paypal_fee, which the template reads as none.
func payingParams(l utils.Locale, p *models.SentPaying, currency string) map[string]any {
	return map[string]any{
		"card":       slices.Contains(p.Methods, models.MethodCard),
		"paypal":     slices.Contains(p.Methods, models.MethodPayPal),
		"bank":       slices.Contains(p.Methods, models.MethodBankAccount),
		"fee":        feeSaid(l, p.FeeRate, p.FeeFixed, currency),
		"paypal_fee": feeSaid(l, p.PayPalFeeRate, p.PayPalFeeFixed, currency),
	}
}

// feeSaid is a processing fee of rate, in thousandths of a percent, and fixed,
// in minor units of currency, as an email in l writes it: "3%", "2.9% +
// $0.30", "$0.50"; "" for none.
func feeSaid(l utils.Locale, rate int, fixed int64, currency string) string {
	switch {
	case rate > 0 && fixed > 0:
		return l.Percent(rate) + " + " + l.Money(fixed, currency)
	case rate > 0:
		return l.Percent(rate)
	case fixed > 0:
		return l.Money(fixed, currency)
	}
	return ""
}
