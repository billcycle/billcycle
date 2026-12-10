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
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/utils"
)

// The trail's words for a customer's own answer to a quote, given online, by
// its link or in the portal: approved, or declined.
const (
	ActionApproved = "quotes.approved"
	ActionDeclined = "quotes.declined"
)

// maxReason is the most a customer says of why they decline a quote, in
// characters, as its column holds.
const maxReason = 1000

// Client is where an answer given online came from: the address of the
// browser it was given in, and what that browser says it is.
type Client struct {
	IP        string
	UserAgent string
}

// way is how an answer given online came: through the quote's link or the
// portal, one of the QuoteThrough ways, and, for one by a link, whether the
// link was staff's own (staffs), which staff copied from the quote's page to
// pass on, rather than one emailed to whoever answers.
type way struct {
	through string
	staffs  bool
}

// byLink is how an answer by the link l comes.
func byLink(l models.DocumentLink) way {
	return way{through: models.QuoteThroughLink, staffs: l.IsStaffs()}
}

// into adds how an answer came to ds, the trail's details of it, for the
// quote's page and Activity to say.
func (w way) into(ds map[string]any) {
	ds["through"] = w.through
	if w.staffs {
		ds["staff_link"] = true
	}
}

// Answer is a customer's own answer to a quote, as the page they gave it on
// sends it. Version is the quote's version the page showed (Quote.Version),
// so that a quote sent again since is not answered for what it was. An
// approval is signed with the name typed (Name), with the box ticked that
// says they approve it and accept the terms (Agreed), which are the words
// the page showed (Terms); a decline may say why (Reason).
type Answer struct {
	Version int
	Name    string
	Agreed  bool
	Terms   string
	Reason  string
	Client  Client
}

// ApproveByLink approves the quote the link token opens, for whoever holds
// the link, as they signed it in in, and starts what approving it starts, as
// Approve does for staff. The approval is the link's: given by whom it was
// sent to, by name, or else by the address it went to, and on a link sent
// to nobody, which staff copied from the quote's page, by the customer's
// contact. A link that opens nothing, or has run out, is refused as Open
// refuses it, and so is one that does not answer the quote
// (models.DocumentLink.Answers).
func (s *Service) ApproveByLink(ctx context.Context, token string, in Answer) (*Shown, error) {
	a, err := tidyAnswer(in, true)
	if err != nil {
		return nil, err
	}
	var q *models.Quote
	var signer string
	billed := false
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var l models.DocumentLink
		var c *models.Customer
		if l, q, c, err = s.lockedLink(ctx, tx, token); err != nil {
			return err
		}
		signer = signerOf(l, *c)
		billed, err = s.approveOnline(ctx, tx, answerer(l, *c), q, *c, a, byLink(l))
		return err
	})
	if err != nil {
		return nil, err
	}
	s.approved(ctx, q.Number, billed)
	return s.reshown(ctx, q.Number, signer)
}

// DeclineByLink declines the quote the link token opens, for whoever holds
// the link, as ApproveByLink approves it, with the reason in in, which may
// be none.
func (s *Service) DeclineByLink(ctx context.Context, token string, in Answer) (*Shown, error) {
	a, err := tidyAnswer(in, false)
	if err != nil {
		return nil, err
	}
	var q *models.Quote
	var signer string
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var l models.DocumentLink
		var c *models.Customer
		if l, q, c, err = s.lockedLink(ctx, tx, token); err != nil {
			return err
		}
		signer = signerOf(l, *c)
		return s.decline(ctx, tx, answerer(l, *c), q, *c, a, byLink(l))
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("quote declined", "quote", q.Number, "through", models.QuoteThroughLink)
	return s.reshown(ctx, q.Number, signer)
}

// ApproveTheirs approves the quote numbered number of the customer with id,
// as who, the person signed in to the portal, signed it in in, and starts
// what approving it starts, as Approve does for staff. A quote that is not
// theirs is not found, as Their finds it.
func (s *Service) ApproveTheirs(ctx context.Context, id uint64, number string, who audit.Actor, in Answer,
) (*Shown, error) {
	a, err := tidyAnswer(in, true)
	if err != nil {
		return nil, err
	}
	billed := false
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		q, c, err := lockedTheirs(ctx, tx, id, number)
		if err != nil {
			return err
		}
		billed, err = s.approveOnline(ctx, tx, who, q, *c, a, way{through: models.QuoteThroughPortal})
		return err
	})
	if err != nil {
		return nil, err
	}
	s.approved(ctx, number, billed)
	return s.reshown(ctx, number, who.Name)
}

// DeclineTheirs declines the quote numbered number of the customer with id,
// as who, the person signed in to the portal, with the reason in in, which
// may be none.
func (s *Service) DeclineTheirs(ctx context.Context, id uint64, number string, who audit.Actor, in Answer,
) (*Shown, error) {
	a, err := tidyAnswer(in, false)
	if err != nil {
		return nil, err
	}
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		q, c, err := lockedTheirs(ctx, tx, id, number)
		if err != nil {
			return err
		}
		return s.decline(ctx, tx, who, q, *c, a, way{through: models.QuoteThroughPortal})
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("quote declined", "quote", number, "through", models.QuoteThroughPortal)
	return s.reshown(ctx, number, who.Name)
}

// tidyAnswer checks in and returns it as it is kept, its words trimmed and
// where it came from cut to what the record holds, or says which part is
// wrong. An approval needs the name typed and the box ticked; a decline's
// reason, which may be none, is 1,000 characters at most.
func tidyAnswer(in Answer, approving bool) (Answer, error) {
	in.Name, in.Reason, in.Terms = strings.TrimSpace(in.Name), strings.TrimSpace(in.Reason), tidyWords(in.Terms)
	in.Client.IP, in.Client.UserAgent = utils.Truncate(in.Client.IP, 45), utils.Truncate(in.Client.UserAgent, 255)
	if !approving {
		if utf8.RuneCountInString(in.Reason) > maxReason {
			return Answer{}, invalid("reason", "Say why in %d characters at most.", maxReason)
		}
		return in, nil
	}
	switch {
	case in.Name == "":
		return Answer{}, invalid("name", "Type your full name to sign.")
	case len(in.Name) > 255:
		return Answer{}, invalid("name", "A name is 255 characters at most.")
	case !in.Agreed:
		return Answer{}, invalid("agreed", "Tick the box to say you approve the quote and accept the terms.")
	}
	return in, nil
}

// tidyWords are words as the page sent them, with Windows' line ends made
// plain and the space around them trimmed, as Settings keeps its own.
func tidyWords(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
}

// lockedLink is the link token names, the quote it opens and answers, its
// row locked for the rest of tx, and the quote's customer: refused as Open
// refuses a link that opens nothing or has run out, and, as a sign-in that
// does not answer quotes is, for one that opens the quote to read.
func (s *Service) lockedLink(ctx context.Context, tx *gorm.DB, token string,
) (models.DocumentLink, *models.Quote, *models.Customer, error) {
	l, q, err := s.linked(ctx, tx, token)
	if err != nil {
		return l, nil, nil, err
	}
	if !s.links.Opens(l) {
		return l, nil, nil, s.expired(l, q)
	}
	if !l.Answers {
		return l, nil, nil, apierr.Forbidden("This link opens %s to read. Sign in to the portal to approve or decline it.",
			q.Number)
	}
	locked, err := lockedQuote(ctx, tx, q.Number)
	if err != nil {
		return l, nil, nil, err
	}
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, locked.CustomerID).Error; err != nil {
		return l, nil, nil, fmt.Errorf("find the quote's customer: %w", err)
	}
	return l, locked, &c, nil
}

// lockedTheirs is the quote numbered number sent to the customer with id,
// found as theirs finds it, its row locked for the rest of tx, and the
// customer.
func lockedTheirs(ctx context.Context, tx *gorm.DB, id uint64, number string) (*models.Quote, *models.Customer,
	error,
) {
	q, err := theirs(ctx, db.LockForUpdate(tx), id, number)
	if err != nil {
		return nil, nil, err
	}
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, id).Error; err != nil {
		return nil, nil, fmt.Errorf("find the quote's customer: %w", err)
	}
	return &q, &c, nil
}

// answerer is who answers a quote of c's by the link l: whom l was sent to,
// by name, or else by the address it went to; and, for a link sent to
// nobody, which staff copied to pass on, the customer's contact, as whoever
// it was passed to answers for the customer.
func answerer(l models.DocumentLink, c models.Customer) audit.Actor {
	if l.IsStaffs() {
		return audit.Contact(c)
	}
	name := l.Name
	if name == "" {
		name = l.Email
	}
	id := c.ID
	return audit.Actor{Kind: models.ActorCustomer, ID: &id, Name: name}
}

// signerOf is the name the box to sign a quote of c's starts with on the
// link l: whom it was sent to, by name, or the contact on a link sent to
// nobody; "" for a link to an address nobody is named at.
func signerOf(l models.DocumentLink, c models.Customer) string {
	if l.IsStaffs() {
		return c.Contact
	}
	return l.Name
}

// answerable refuses an answer to q given on a page that showed its version
// version, as the customer is told: only a quote waiting on them, as it was
// last sent, is answered. Each refusal is a conflict, which the page meets
// by reading the quote again. A draft never gets here: a link to one, and a
// portal page of one, are not found.
func (s *Service) answerable(q models.Quote, version int) error {
	switch q.Standing(s.Today()) {
	case models.QuoteApproved:
		return apierr.Conflict("%s was approved already.", q.Number)
	case models.QuoteDeclined:
		return apierr.Conflict("%s was declined already.", q.Number)
	case models.QuoteExpired:
		return apierr.Conflict("%s ran out on %s, so it can no longer be answered: ask for a new quote.", q.Number,
			utils.OnFullDay(q.ValidUntil))
	}
	if version != q.Version {
		return apierr.Conflict("%s was changed and sent again since this page was opened: read it again before "+
			"you answer it.", q.Number)
	}
	return nil
}

// approveOnline approves q, its row locked through tx, for its customer c,
// as by, the customer, signed it in a, which came by from, the link or the
// portal, and starts what approving it starts. Besides what answerable
// refuses, a customer on the lists is needed, billed in the quote's
// currency (once they are billed in another, it must be sent again in
// theirs), and the terms they agreed to must be the business's as they are
// now: words that changed while the page was open are refused with the
// words as they are now (apierr.WordsChanged), so that the customer agrees
// to what is kept. It says whether the approval made an invoice to send now.
func (s *Service) approveOnline(ctx context.Context, tx *gorm.DB, by audit.Actor, q *models.Quote,
	c models.Customer, a Answer, from way,
) (bool, error) {
	if err := s.answerable(*q, a.Version); err != nil {
		return false, err
	}
	if c.ArchivedAt != nil {
		return false, apierr.Conflict("%s can no longer be approved online: ask about it.", q.Number)
	}
	if c.Currency != q.Currency {
		return false, apierr.Conflict("%s is in %s, and you are billed in %s now: ask for it to be sent again "+
			"in %s.", q.Number, q.Currency, c.Currency, c.Currency)
	}
	terms := s.termsFor(c)
	if a.Terms != terms {
		return false, apierr.WordsChanged("The terms have changed. Read them again before you approve the quote.").
			WithDetails(map[string]any{"words": terms})
	}
	now := s.now()
	d := models.QuoteDecision{
		QuoteID: q.ID, Answer: models.QuoteApproved, Version: q.Version, ByName: utils.Truncate(by.Name, 255),
		Through: from.through, GivenOn: s.local(now), DecidedAt: now, TypedName: a.Name, Terms: terms,
		IPAddress: a.Client.IP, UserAgent: a.Client.UserAgent,
	}
	ds := details(*q)
	ds["typed"], ds["version"] = a.Name, q.Version
	from.into(ds)
	billed, err := s.approveIn(ctx, tx, by, q, c, d, ActionApproved, ds)
	if err != nil {
		return false, err
	}
	if err := s.sendSignedCopy(ctx, tx, *q, c, d, from); err != nil {
		return false, err
	}
	return billed, s.tellStaff(ctx, tx, *q, c, d, ds)
}

// sendSignedCopy queues, through tx, the email that carries the signed copy
// of q, approved online by its customer c as d keeps it, which came by from,
// to each address q goes to, when q's editor asked for it (SignedCopy):
// the quote's PDF, drawn when the email goes, which prints the approval, and
// who signed it, how and when.
func (s *Service) sendSignedCopy(ctx context.Context, tx *gorm.DB, q models.Quote, c models.Customer,
	d models.QuoteDecision, from way,
) error {
	if !q.SignedCopy {
		return nil
	}
	members, err := people.Of(ctx, tx, c.ID)
	if err != nil {
		return err
	}
	at, loc := d.DecidedAt.In(s.zone()), c.Locale()
	for i, address := range q.SendTo {
		params := quoteParams(q, &c, s.settings.Current().General.DateFormat, "")
		delete(params, "link")
		params["by"], params["through"], params["typed"] = d.ByName, d.Through, d.TypedName
		params["staff_link"] = from.staffs
		params["when"] = loc.At(loc.FullDay(d.GivenOn), at)
		if err := s.outbox.Queue(ctx, tx, mailer.Message{
			Template: mailer.TemplateQuoteApproved, Language: c.Language,
			To: mail.Address{Name: c.NameAt(address, members), Address: address}, CustomerID: &c.ID, Params: params,
			Document:  &mailer.Document{Kind: models.LinkQuote, ID: q.ID, AttachPDF: true},
			DedupeKey: fmt.Sprintf("quote_approved:%d:to%d", q.ID, i),
		}); err != nil {
			return err
		}
	}
	return nil
}

// decline declines q, its row locked through tx, as by, the customer, said
// in a, which came by from, the link or the portal: the answer is kept, the
// deposit drafted with it thrown away, and the trail says so. A quote
// declined is never approved: its work is offered again in a new quote.
func (s *Service) decline(ctx context.Context, tx *gorm.DB, by audit.Actor, q *models.Quote, c models.Customer,
	a Answer, from way,
) error {
	if err := s.answerable(*q, a.Version); err != nil {
		return err
	}
	now := s.now()
	d := models.QuoteDecision{
		QuoteID: q.ID, Answer: models.QuoteDeclined, Version: q.Version, ByName: utils.Truncate(by.Name, 255),
		Through: from.through, GivenOn: s.local(now), DecidedAt: now, Reason: a.Reason, IPAddress: a.Client.IP,
		UserAgent: a.Client.UserAgent,
	}
	if err := tx.WithContext(ctx).Create(&d).Error; err != nil {
		return fmt.Errorf("keep the quote's decline: %w", err)
	}
	if err := s.bills.DropDeposit(ctx, tx, q.ID); err != nil {
		return err
	}
	q.Status, q.UpdatedAt = models.QuoteDeclined, now
	if err := tx.WithContext(ctx).Model(q).Select("status", "updated_at").Updates(q).Error; err != nil {
		return fmt.Errorf("decline the quote: %w", err)
	}
	ds := details(*q)
	ds["reason"], ds["version"] = a.Reason, q.Version
	from.into(ds)
	if err := audit.Record(ctx, tx, now, audit.Event{
		Actor: by, Action: ActionDeclined, Details: ds, About: audit.Quote(q.ID, q.CustomerID),
	}); err != nil {
		return err
	}
	return s.tellStaff(ctx, tx, *q, c, d, ds)
}

// tellStaff queues, through tx, the email that tells each Admin and each
// member of Billing that c answered q online, as d keeps the answer and ds,
// the trail's details of it, say what approving it started: who answered,
// where and when, and why a decline was given, with the quote's page in
// admin. Each is written to in their own language. One who is turned off,
// has no address, or turned the email off in their profile, is left out. An
// answer staff gave for the customer tells nobody: whoever gave it knows.
func (s *Service) tellStaff(ctx context.Context, tx *gorm.DB, q models.Quote, c models.Customer,
	d models.QuoteDecision, ds map[string]any,
) error {
	var staff []models.Staff
	if err := tx.WithContext(ctx).Where("role IN ? AND disabled = ? AND email <> ? AND quote_notices_off = ?",
		[]string{models.RoleAdmin, models.RoleBilling}, false, "", false).Order("id").Find(&staff).Error; err != nil {
		return fmt.Errorf("find the staff to tell: %w", err)
	}
	first := s.settings.Current().General.Language
	for _, a := range staff {
		loc := a.Locale(first)
		if err := s.outbox.Queue(ctx, tx, mailer.Message{
			Template: mailer.TemplateQuoteDecided, Language: loc.Language(),
			To: mail.Address{Name: a.Name, Address: a.Email}, StaffID: &a.ID, CustomerID: &c.ID,
			Params:    s.decidedParams(loc, q, c, d, ds),
			Document:  &mailer.Document{Kind: models.LinkQuote, ID: q.ID},
			DedupeKey: fmt.Sprintf("quote_decided:%d:%d", q.ID, a.ID),
		}); err != nil {
			return err
		}
	}
	return nil
}

// decidedParams are what that email, in l, says of c's answer d to q. What
// approving started is said by what it billed, as ds, the trail's details,
// have it: the deposit's or the whole invoice's amount, and the subscription
// the monthly part went to. A decline started nothing, and says none of them.
func (s *Service) decidedParams(l utils.Locale, q models.Quote, c models.Customer, d models.QuoteDecision,
	ds map[string]any,
) map[string]any {
	money := func(key string) string {
		if v, ok := ds[key].(int64); ok {
			return l.Money(v, q.Currency)
		}
		return ""
	}
	amount, monthly := "", ""
	if q.Total > 0 {
		amount = l.Money(q.Total, q.Currency)
	}
	if q.MonthlyTotal > 0 {
		monthly = l.Money(q.MonthlyTotal, q.Currency)
	}
	sub, _ := ds["subscription"].(string)
	made, _ := ds["subscription_made"].(bool)
	staffs, _ := ds["staff_link"].(bool)
	at := d.DecidedAt.In(s.zone())
	return map[string]any{
		"customer": c.Name, "number": q.Number, "title": q.Title, "approved": d.Answer == models.QuoteApproved,
		"by": d.ByName, "through": d.Through, "staff_link": staffs,
		"when":  l.At(l.LongDay(at.Format(time.DateOnly)), at),
		"typed": d.TypedName, "reason": d.Reason, "amount": amount, "monthly": monthly, "deposit": money("deposit"),
		"invoiced": money("invoiced"), "subscription": sub, "subscription_made": made,
		"link": s.admin + "/quotes/" + q.Number,
	}
}

// termsFor are the terms a customer, c, agrees to as they approve a quote
// now: the business's own, as Settings › Invoices & quotes has them, or
// BillCycle's, in c's language.
func (s *Service) termsFor(c models.Customer) string {
	if own := s.settings.Current().Invoicing.QuoteTerms; own != "" {
		return own
	}
	return s.docs.QuoteTerms(c.Language)
}
