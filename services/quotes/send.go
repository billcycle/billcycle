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
	"fmt"
	"net/mail"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/invoices"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// The trail's words for what is done with a quote once it goes to its
// customer: sent for the first time; sent again while it waits, changed or
// not; given a new last day and sent again; first opened by the customer
// since it was last sent; reminded of in its last week; and a fresh link
// sent in place of one that ran out.
const (
	ActionSent        = "quotes.sent"
	ActionSentAgain   = "quotes.sent_again"
	ActionExtended    = "quotes.extended"
	ActionViewed      = "quotes.viewed"
	ActionReminded    = "quotes.reminded"
	ActionLinkRenewed = "quotes.link_renewed"
)

// SendInput is what the send window says: whom the email goes to, its
// subject, its message, and whether it carries the quote's PDF (AttachPDF;
// nil is as Settings › Invoices & quotes says).
//
// Quote is the editor, when a quote waiting on its customer is changed as it
// is sent again (Edit and resend), which is the only way a quote sent is
// changed; nil sends it as it is kept. ValidUntil is a new last day, as
// Extend and resend gives it, as 2006-01-02; "" keeps the one it has.
//
// Bills is whether whoever sends it may bill the customer, as approving a
// quote does: every link the send makes answers the quote then, and only
// those to the customer's people who answer its quotes without it (sentBy).
type SendInput struct {
	To         []string
	Subject    string
	Message    string
	AttachPDF  *bool
	Quote      *Input
	ValidUntil string
	Bills      bool
}

// Outgoing is the email a quote would be sent with, as the send window
// offers it: the addresses it goes to, the subject and the message its
// template writes, and whether it carries the PDF, as Settings › Invoices &
// quotes says. ValidUntil is the last day Extend and resend offers: today
// and as many days after as Settings says a quote is good for.
type Outgoing struct {
	To         []string
	Subject    string
	Message    string
	AttachPDF  bool
	ValidUntil string
}

// Outgoing is the email the quote numbered number would be sent with now.
// title, when it is not nil, is what the editor says the quote is for, which
// the email names in place of what is kept: a quote waiting on its customer
// is changed only as it is sent again, so the editor's title is not saved
// before the window opens.
func (s *Service) Outgoing(ctx context.Context, number string, title *string) (Outgoing, error) {
	q, err := byNumber(ctx, s.db, number)
	if err != nil {
		return Outgoing{}, err
	}
	var c models.Customer
	if err := s.db.WithContext(ctx).Take(&c, q.CustomerID).Error; err != nil {
		return Outgoing{}, fmt.Errorf("find the quote's customer: %w", err)
	}
	if title != nil {
		q.Title = *title
	}
	v := s.settings.Current()
	params := map[string]any{"title": q.Title, "first": utils.FirstName(c.Contact), "number": q.Number}
	subject, err := s.words.Block(c.Language, mailer.TemplateQuote, "default_subject", params)
	if err != nil {
		return Outgoing{}, err
	}
	message, err := s.words.Block(c.Language, mailer.TemplateQuote, "default_message", params)
	if err != nil {
		return Outgoing{}, err
	}
	to := q.SendTo
	if len(to) == 0 {
		members, err := people.Of(ctx, s.db, c.ID)
		if err != nil {
			return Outgoing{}, err
		}
		to = c.QuotesTo(members)
	}
	return Outgoing{
		To: to, Subject: subject, Message: message, AttachPDF: v.Invoicing.AttachPDF,
		ValidUntil: s.goodUntil(v),
	}, nil
}

// goodUntil is the last day of a quote sent today, as Settings › Invoices &
// quotes says how long one is good for.
func (s *Service) goodUntil(v settings.Values) string {
	return s.now().In(s.zone()).AddDate(0, 0, v.Invoicing.QuoteDays).Format(time.DateOnly)
}

// email is a SendInput's email as it is sent. answers says which of the
// links it carries answer the quote.
type email struct {
	to               []string
	subject, message string
	attach           bool
	answers          answering
}

// answering says whether a link to a quote answers it, sent to address,
// members being the quote's customer's people.
type answering func(address string, members []models.Member) bool

// sentBy says which links of a send answer the quote. Approving one bills
// its customer, so each does when whoever sends it may do that themselves
// (bills), as they decide who answers for the customer; and otherwise only
// one to somebody the customer has answering its quotes, by their role in
// the portal. Sent to any other address, a link opens the quote to read.
func sentBy(bills bool) answering {
	return func(address string, members []models.Member) bool {
		return bills || slices.ContainsFunc(members, func(m models.Member) bool {
			return portal.Allows(m.Membership.Role, portal.AnswerQuotes) &&
				utils.FoldEmail(m.Person.Email) == utils.FoldEmail(address)
		})
	}
}

// asBefore says which fresh links to a quote answer it, a reminder's, and one
// in place of one that ran out: as the last to the same address did, among
// all, the links to the quote, the oldest first. An address sent none took
// the place of one let go, whose links are closed (people.LetGo), and answers
// only as one of the customer's people whose role does (sentBy); or a quote
// an import brought went to it without a link of BillCycle's, and answers.
func asBefore(all []models.DocumentLink) answering {
	return func(address string, members []models.Member) bool {
		letGo := false
		for _, l := range slices.Backward(all) {
			if utils.FoldEmail(l.Email) == utils.FoldEmail(address) {
				return l.Answers
			}
			letGo = letGo || l.ClosedAt != nil
		}
		return !letGo || sentBy(false)(address, members)
	}
}

// tidyEmail checks in's email and returns it as it is sent, or says which
// part is wrong: carrying the PDF as in says, or else as attach, Settings'
// choice, does.
func tidyEmail(in SendInput, attach bool) (email, error) {
	e := email{attach: attach, answers: sentBy(in.Bills)}
	if in.AttachPDF != nil {
		e.attach = *in.AttachPDF
	}
	var err error
	if e.to, err = recipients("to", in.To); err != nil {
		return email{}, err
	}
	if len(e.to) == 0 {
		return email{}, invalid("to", "Add who the quote goes to.")
	}
	if e.subject, err = invoices.CheckSubject(in.Subject); err != nil {
		return email{}, err
	}
	if e.message, err = invoices.CheckMessage(in.Message); err != nil {
		return email{}, err
	}
	return e, nil
}

// Send sends the quote numbered number to the addresses in, each emailed a
// link that opens it, with the PDF when in says: a draft for the first time,
// one waiting on its customer again, changed by in.Quote or not, and one that
// ran out with the new last day in.ValidUntil, without which it is not sent
// again. Its lines are worked out again for its customer as the rules stand,
// as an invoice's are when it is sent.
//
// Each send counts as another version of the quote, which the customer reads
// by any of its links: its number is kept, and so are the links sent before,
// which open the latest. What was said of who it is from and to, and what it
// and the customer held in the business's own fields, is kept with it as it
// is sent, and when the customer last viewed it, and was reminded of it,
// starts again. A quote without a field required of it is refused, naming
// the field. Staff get a link of their own to copy, made when there is
// none that still opens it. All of it is one transaction, so a quote is never
// sent without its emails queued, or the other way about.
//
// A quote approved or declined is not sent again: it was answered.
func (s *Service) Send(ctx context.Context, by audit.Actor, number string, in SendInput) (*One, error) {
	v := s.settings.Current()
	e, err := tidyEmail(in, v.Invoicing.AttachPDF)
	if err != nil {
		return nil, err
	}
	until := ""
	if in.ValidUntil != "" {
		d, err := day("valid_until", in.ValidUntil, "")
		if err != nil {
			return nil, err
		}
		until = d.Format(time.DateOnly)
	}
	prior, err := byNumber(ctx, s.db, number)
	if err != nil {
		return nil, err
	}
	// The editor's changes are worked out before the transaction, as saving
	// a draft's are, and kept only if the quote is still as it was read.
	var changed *ready
	if in.Quote != nil {
		r, err := s.ready(ctx, by, *in.Quote, prior.PreparedByID)
		if err != nil {
			return nil, err
		}
		changed = &r
	}
	var out *One
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		q, err := lockedQuote(ctx, tx, number)
		if err != nil {
			return err
		}
		action, err := s.sendable(q, changed, until)
		if err != nil {
			return err
		}
		c, err := quoted(ctx, tx, q.CustomerID)
		if err != nil {
			return err
		}
		// A draft may go to another customer than it was saved for, as the
		// editor has it; ready found them on the lists.
		if changed != nil && q.IsDraft() {
			c = changed.customer
		}
		// What the editor holds in the business's own fields is kept as the
		// rest of its changes are, before what is required of it is asked.
		if changed != nil {
			if _, err := customfields.Set(ctx, tx, models.FieldOnQuote, q.ID, in.Quote.Fields, s.now()); err != nil {
				return err
			}
		}
		if err := customfields.Missing(ctx, tx, models.FieldOnQuote, q.ID, *c); err != nil {
			return err
		}
		before := *q
		r, err := s.toSend(ctx, tx, q, c, changed)
		if err != nil {
			return err
		}
		if err := s.keepSent(ctx, tx, q, r, until, e, by); err != nil {
			return err
		}
		// The deposit is drafted again for a quote that ran out, which lost
		// it, and kept in step with the editor's changes.
		if err := s.bills.KeepDeposit(ctx, tx, by, *q, *c); err != nil {
			return err
		}
		ds := details(*q)
		ds["to"], ds["version"], ds["valid_until"] = e.to, q.Version, q.ValidUntil
		if q.Total != before.Total || q.MonthlyTotal != before.MonthlyTotal {
			ds["total_before"], ds["monthly_before"] = before.Total, before.MonthlyTotal
		}
		if q.ValidUntil != before.ValidUntil {
			ds["valid_before"] = before.ValidUntil
		}
		if err := audit.Record(ctx, tx, *q.SentAt, audit.Event{
			Actor: by, Action: action, Details: ds, About: audit.Quote(q.ID, q.CustomerID),
		}); err != nil {
			return err
		}
		if err := s.deliver(ctx, tx, q, c, e); err != nil {
			return err
		}
		if err := s.staffLink(ctx, tx, q.ID); err != nil {
			return err
		}
		out, err = s.read(ctx, tx, q)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("quote sent", "quote", number, "version", out.Quote.Version, "to", len(e.to), "by", by.Name)
	return out, nil
}

// sendable is the trail's word for sending q, with the editor's changes and
// a new last day when they are given (until, "" for none), or why it is not
// sent: a draft is sent; a quote waiting on its customer is sent again, or
// extended when it is given a new last day; one that ran out is extended,
// and needs the new day; and one answered, or a quote sent moved to another
// customer, is refused.
func (s *Service) sendable(q *models.Quote, changed *ready, until string) (string, error) {
	switch q.Standing(s.Today()) {
	case models.QuoteApproved:
		return "", apierr.Conflict("%s was approved, so it is not sent again.", q.Number)
	case models.QuoteDeclined:
		return "", apierr.Conflict("%s was declined, so it is not sent again: copy it into a new quote.", q.Number)
	case models.QuoteExpired:
		if until == "" && (changed == nil || changed.quote.ValidUntil == q.ValidUntil) {
			return "", invalid("valid_until", "%s ran out on %s: give it a new last day to send it again.",
				q.Number, utils.OnFullDay(q.ValidUntil))
		}
	}
	if !q.IsDraft() && changed != nil && changed.customer.ID != q.CustomerID {
		return "", invalid("customer", "A quote sent stays with its customer: copy it into a new quote for another.")
	}
	if q.IsDraft() {
		return ActionSent, nil
	}
	if until != "" {
		return ActionExtended, nil
	}
	return ActionSentAgain, nil
}

// toSend is what q, to c, is sent as: the editor's changes, when there are
// any, or else its lines worked out again for c on the day it is dated, as
// the rules stand now. A quote with no lines is not sent.
func (s *Service) toSend(ctx context.Context, tx *gorm.DB, q *models.Quote, c *models.Customer, changed *ready,
) (ready, error) {
	if changed != nil {
		return *changed, nil
	}
	o, err := s.read(ctx, tx, q)
	if err != nil {
		return ready{}, err
	}
	in := make([]invoices.LineInput, 0, len(o.Lines))
	for _, l := range o.Lines {
		product := ""
		if l.ProductID != nil {
			product = o.Products[*l.ProductID]
		}
		in = append(in, invoices.LineInput{
			Kind: l.Kind, Product: product, Description: l.Description, Details: l.Details, Quantity: l.Quantity,
			UnitPrice: l.UnitPrice, Taxable: l.Taxable, DiscountPercent: l.DiscountPercent,
			DiscountAmount: l.DiscountAmount, Monthly: l.Monthly,
		})
	}
	checked, err := s.lines.WorkLines(ctx, c, q.IssuedOn, in)
	if err != nil {
		return ready{}, err
	}
	r := ready{quote: *q, checked: checked, customer: c, preparer: o.Preparer}
	worked(&r.quote, checked)
	// The subscription it joins may have ended since it was saved, which the
	// customer is not told it joins: the editor chooses another.
	if err := s.joins(ctx, r.quote, c); err != nil {
		return ready{}, err
	}
	return r, nil
}

// keepSent writes q as it is sent as r has it, with the last day until when
// it is given, through tx: pending, one version on, sent now by by to where e
// goes, as the business and the customer stand, and neither viewed nor
// reminded of since. Its lines and taxes are written again only when they
// changed.
func (s *Service) keepSent(ctx context.Context, tx *gorm.DB, q *models.Quote, r ready, until string, e email,
	by audit.Actor,
) error {
	lines, taxes, err := partsOf(ctx, tx, q.ID)
	if err != nil {
		return err
	}
	if len(r.checked.Lines) == 0 {
		return invalid("lines", "Add a line to the quote before sending it.")
	}
	after := r.quote
	after.ID, after.Number, after.Status, after.CustomerID = q.ID, q.Number, q.Status, r.customer.ID
	after.CreatedBy, after.CreatedAt, after.UpdatedAt = q.CreatedBy, q.CreatedAt, q.UpdatedAt
	after.Version, after.SentAt, after.SentBy, after.SentAs = q.Version, q.SentAt, q.SentBy, q.SentAs
	after.ViewedAt, after.ViewedBy, after.RemindedAt = q.ViewedAt, q.ViewedBy, q.RemindedAt
	after.Currency = r.customer.Currency
	if until != "" {
		after.ValidUntil = until
	}
	switch today := s.Today(); {
	case after.ValidUntil < today:
		return invalid("valid_until", "A quote is sent valid until today or later.")
	case after.ValidUntil < after.IssuedOn:
		return invalid("valid_until", "A quote is valid until the day it is dated, or later.")
	}
	rewrite := !slices.EqualFunc(lines, linesOf(*q, r), sameLine) ||
		!slices.EqualFunc(taxes, taxesOf(*q, r), func(b, a models.QuoteTax) bool {
			b.ID = 0
			return b == a
		})
	now := s.now()
	after.Status, after.Version, after.SentAt, after.SentBy = models.QuotePending, q.Version+1, &now, by.Name
	if after.SentAs, err = SentAsFor(ctx, tx, s.settings.Current(), *r.customer, q.ID); err != nil {
		return err
	}
	after.SendTo, after.ViewedAt, after.ViewedBy, after.RemindedAt, after.UpdatedAt = e.to, nil, "", nil, now
	if err := tx.WithContext(ctx).Save(&after).Error; err != nil {
		return fmt.Errorf("keep the quote as sent: %w", err)
	}
	if rewrite {
		if err := clearParts(ctx, tx, q.ID); err != nil {
			return err
		}
		if _, err := writeParts(ctx, tx, after, r); err != nil {
			return err
		}
	}
	*q = after
	return nil
}

// SentAsFor is what the quote with id, to c, says beside its lines as it is
// sent now, read through tx: the business as v, the settings, have it, the
// customer as they stand, and what the business's own fields hold of each,
// frozen until it is sent again. Quotes an import brings are frozen as
// they come, as sent ones.
func SentAsFor(ctx context.Context, tx *gorm.DB, v settings.Values, c models.Customer, id uint64,
) (*models.SentAs, error) {
	as := &models.SentAs{Business: v.Sent(), Customer: c.Sent(), ShowRates: v.Taxes.ShowRates, Language: c.Language}
	var err error
	if as.Fields, as.CustomerFields, err = customfields.Frozen(ctx, tx, models.FieldOnQuote, id, c); err != nil {
		return nil, err
	}
	return as, nil
}

// deliver makes a link to q for each address e goes to, and queues the email
// that carries it through tx, the PDF attached when e says.
func (s *Service) deliver(ctx context.Context, tx *gorm.DB, q *models.Quote, c *models.Customer, e email) error {
	return s.mailEach(ctx, tx, q, c, e.to, e.answers, func(who mail.Address, l models.DocumentLink) mailer.Message {
		params := s.linkParams(*q, c, l)
		params["subject"], params["message"] = e.subject, e.message
		return mailer.Message{
			Template: mailer.TemplateQuote, Language: c.Language, To: who, Params: params, CustomerID: &c.ID,
			Document:  &mailer.Document{Kind: models.LinkQuote, ID: q.ID, AttachPDF: e.attach},
			DedupeKey: fmt.Sprintf("quote:%d:v%d:link:%d", q.ID, q.Version, l.ID),
		}
	})
}

// mailEach makes a link to q for each address in to, which answers q where
// answers says, and queues through tx the email write makes of it, given who
// it goes to, named when it is one of the customer's people
// (models.Customer.NameAt), and the link.
func (s *Service) mailEach(ctx context.Context, tx *gorm.DB, q *models.Quote, c *models.Customer, to []string,
	answers answering, write func(who mail.Address, l models.DocumentLink) mailer.Message,
) error {
	members, err := people.Of(ctx, tx, c.ID)
	if err != nil {
		return err
	}
	for _, address := range to {
		who := mail.Address{Name: c.NameAt(address, members), Address: address}
		var l models.DocumentLink
		if answers(address, members) {
			l, err = s.links.Make(ctx, tx, models.LinkQuote, q.ID, address, who.Name)
		} else {
			l, err = s.links.MakeToRead(ctx, tx, q.ID, address, who.Name)
		}
		if err != nil {
			return err
		}
		if err := s.outbox.Queue(ctx, tx, write(who, l)); err != nil {
			return err
		}
	}
	return nil
}

// staffLink makes staff a link of their own to the quote with id, which they
// copy from its page, when none they have still opens it.
func (s *Service) staffLink(ctx context.Context, tx *gorm.DB, id uint64) error {
	all, err := s.links.Of(ctx, tx, models.LinkQuote, id)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(all, func(l models.DocumentLink) bool { return l.IsStaffs() && s.links.Opens(l) }) {
		return nil
	}
	_, err = s.links.Make(ctx, tx, models.LinkQuote, id, "", "")
	return err
}

// linkParams are quoteParams for the email to c that carries l, a link to q,
// and whether q is answered by it: where l does not answer, or Settings ›
// Customer portal has no link answer, the email says to sign in for that, as
// the page l opens does.
func (s *Service) linkParams(q models.Quote, c *models.Customer, l models.DocumentLink) map[string]any {
	v := s.settings.Current()
	params := quoteParams(q, c, v.General.DateFormat, s.links.URL(l))
	params["answers"] = l.Answers && v.Portal.ApproveFromLink
	return params
}

// quoteParams are what the quote's emails say of q, sent to c, which link
// opens: what it comes to once and every month, and the last day it can be
// approved, as the business writes a day, as a letter does and as a subject
// does.
func quoteParams(q models.Quote, c *models.Customer, format, link string) map[string]any {
	loc := c.Locale()
	monthly, deposit := "", ""
	if q.MonthlyTotal > 0 {
		monthly = loc.Money(q.MonthlyTotal, q.Currency)
	}
	approving := ""
	switch {
	case q.OneTimeAs == models.QuoteOnceDeposit && q.Deposit > 0:
		deposit = loc.Percent(q.DepositPercent*1000) + ", " + loc.Money(q.Deposit, q.Currency)
		approving = models.QuoteOnceDeposit
	case q.OneTimeAs == models.QuoteOnceInvoice && q.Total > 0:
		approving = models.QuoteOnceInvoice
	}
	return map[string]any{
		"customer": c.Name, "first": utils.FirstName(c.Contact), "number": q.Number, "title": q.Title,
		"amount": loc.Money(q.Total, q.Currency), "monthly": monthly, "deposit": deposit,
		"valid": loc.Day(format, q.ValidUntil), "valid_long": loc.FullDay(q.ValidUntil),
		"valid_short": loc.MonthDay(q.ValidUntil), "approving": approving, "link": link,
	}
}

// quoted is the customer with id, a quote to whom is being sent, refused
// when they are archived: nobody is offered work until they are brought back.
func quoted(ctx context.Context, tx *gorm.DB, id uint64) (*models.Customer, error) {
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, id).Error; err != nil {
		return nil, fmt.Errorf("find the quote's customer: %w", err)
	}
	if c.ArchivedAt != nil {
		return nil, apierr.Conflict("%s is archived: bring them back to send them a quote.", c.Name)
	}
	return &c, nil
}

// lockedQuote is the quote numbered number, whatever it stands at, its row
// locked for the rest of tx.
func lockedQuote(ctx context.Context, tx *gorm.DB, number string) (*models.Quote, error) {
	q, err := byNumber(ctx, db.LockForUpdate(tx), number)
	if err != nil {
		return nil, err
	}
	return &q, nil
}
