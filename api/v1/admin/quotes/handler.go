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

// Package quotes is admin's Quotes: the list, with its figures and the count
// the rail says; New quote, which works a quote out as it is typed and saves
// it as a draft, numbered as it is first saved; and a draft, which is changed
// or thrown away, and drawn as its PDF.
//
// A quote is addressed by its number (/admin/quotes/QUO-2026-0093), which it
// takes at its first save and never changes.
package quotes

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customfields"
	invsvc "github.com/billcycle/billcycle/services/invoices"
	qsvc "github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/services/staff"
	subsvc "github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/utils"
)

// Handler serves the quotes.
type Handler struct {
	quotes *qsvc.Service
	logos  sheet.Logos
}

// NewHandler returns the handler. logos say where the logo a quote heads
// with is served.
func NewHandler(s *qsvc.Service, logos sheet.Logos) *Handler {
	return &Handler{quotes: s, logos: logos}
}

// quoteRequest is the editor, every field each time it is saved: the
// customer's slug, "" for none yet; the addresses it goes to; what it is
// for; the day it is dated and the last day it can be approved, as
// 2026-12-31; the note printed under its lines; the ID of the member of
// staff who prepared it, 0 to keep who did, and for a new quote whoever
// saves it; and its lines. Then what approving it does: with what it bills
// once, "deposit", "invoice" or "later" (one_time_as), with the deposit as a
// whole percent of it (deposit_percent); and with what it bills every month,
// "add" to the subscription with the ID given (subscription), or start
// one of its "own" (monthly_as); and whether the customer is emailed its
// signed copy once they approve it online (signed_copy). A refusal names
// the field to fix in its details by these names.
type quoteRequest struct {
	Customer       string        `json:"customer"`
	SendTo         []string      `json:"send_to"`
	Title          string        `json:"title"`
	IssuedOn       string        `json:"issued_on"`
	ValidUntil     string        `json:"valid_until"`
	Note           string        `json:"note"`
	PreparedBy     uint64        `json:"prepared_by"`
	Lines          []lineRequest `json:"lines"`
	OneTimeAs      string        `json:"one_time_as"`
	DepositPercent int           `json:"deposit_percent"`
	MonthlyAs      string        `json:"monthly_as"`
	Subscription   uint64        `json:"subscription"`
	SignedCopy     bool          `json:"signed_copy"`
	// Fields are what the quote holds in the business's own fields on
	// quotes, by variable; a field left out keeps what it holds, and "" or
	// [] empties it.
	Fields customfields.Entered `json:"fields"`
}

// lineRequest is a line as an invoice's is, which is billed once, or every
// month when Monthly says so.
type lineRequest struct {
	sheet.LineRequest
	Monthly bool `json:"monthly"`
}

func (r quoteRequest) input() qsvc.Input {
	lines := make([]invsvc.LineInput, 0, len(r.Lines))
	for _, l := range r.Lines {
		in := l.Input()
		in.Monthly = l.Monthly
		lines = append(lines, in)
	}
	return qsvc.Input{
		Customer: r.Customer, SendTo: r.SendTo, Title: r.Title, IssuedOn: r.IssuedOn, ValidUntil: r.ValidUntil,
		Note: r.Note, PreparedBy: r.PreparedBy, Lines: lines, OneTimeAs: r.OneTimeAs, DepositPercent: r.DepositPercent,
		MonthlyAs: r.MonthlyAs, Subscription: r.Subscription, SignedCopy: r.SignedCopy, Fields: r.Fields,
	}
}

// workedResponse is a quote's totals as it stands in the editor, in minor
// units: what each line comes to, a discount's below zero; the subtotal of
// the lines billed once, a line for each tax on them, and their total; and
// what the lines billed every month come to, before tax. None, By and
// IncludingTax say how the tax was found, as an invoice's do.
type workedResponse struct {
	Lines        []int64     `json:"lines"`
	Subtotal     int64       `json:"subtotal"`
	Taxes        []sheet.Tax `json:"taxes"`
	TaxTotal     int64       `json:"tax_total"`
	Total        int64       `json:"total"`
	Monthly      int64       `json:"monthly"`
	None         string      `json:"none"`
	By           string      `json:"by"`
	IncludingTax bool        `json:"including_tax"`
}

func newWorkedResponse(w invsvc.Worked) workedResponse {
	return workedResponse{
		Lines: w.Lines, Subtotal: w.Subtotal, Taxes: sheet.Worked(w.Taxes), TaxTotal: w.TaxTotal, Total: w.Total,
		Monthly: w.Monthly, None: w.None, By: w.By, IncludingTax: w.IncludingTax,
	}
}

// customerResponse is who a quote is for, by the slug their page is at.
type customerResponse struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// personResponse is a member of staff, by their ID and their name.
type personResponse struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

// lineResponse is a line as it was saved, as an invoice's is, and whether it
// is billed every month.
type lineResponse struct {
	sheet.Line
	Monthly bool `json:"monthly"`
}

// quoteResponse is a quote as the editor opens it: what it says, its lines
// and its taxes as they were worked out when it was saved, and its totals.
// Status is where it stands, as the tabs name it.
type quoteResponse struct {
	Number string `json:"number"`
	Status string `json:"status"`
	// Today is the business's day, which Status was worked out on.
	Today      string           `json:"today"`
	Customer   customerResponse `json:"customer"`
	SendTo     []string         `json:"send_to"`
	Title      string           `json:"title"`
	IssuedOn   string           `json:"issued_on"`
	ValidUntil string           `json:"valid_until"`
	// Currency is the customer's, which the amounts are in.
	Currency     string         `json:"currency"`
	Note         string         `json:"note"`
	PreparedBy   personResponse `json:"prepared_by"`
	Lines        []lineResponse `json:"lines"`
	Taxes        []sheet.Tax    `json:"taxes"`
	Subtotal     int64          `json:"subtotal"`
	TaxTotal     int64          `json:"tax_total"`
	Total        int64          `json:"total"`
	MonthlyTotal int64          `json:"monthly_total"`
	CreatedBy    string         `json:"created_by"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	// Version is how many times it was sent, 0 for a draft. SentAt and SentBy
	// are when it was last sent and by whom, SentOn that day where the
	// business is, and SentAs what it said then of who it is from and to,
	// which it prints from then on; null and empty for a draft. ViewedAt and
	// ViewedBy are when the customer first opened it since, and who;
	// RemindedAt when they were last reminded of it since. Each is null
	// until then.
	Version    int           `json:"version"`
	SentAt     *time.Time    `json:"sent_at"`
	SentBy     string        `json:"sent_by"`
	SentOn     string        `json:"sent_on"`
	SentAs     *sheet.SentAs `json:"sent_as"`
	ViewedAt   *time.Time    `json:"viewed_at"`
	ViewedBy   string        `json:"viewed_by"`
	RemindedAt *time.Time    `json:"reminded_at"`
	// Link is the link staff copy, which opens the quote as its customer
	// reads it, and answers it, "" for a draft and for a role that may not
	// send invoices; Stands is Where it stands, the latest first. Only its
	// page is sent them.
	Link   string          `json:"link"`
	Stands []standResponse `json:"stands"`
	// OneTimeAs is what approving it does with what it bills once:
	// "deposit", "invoice" or "later"; DepositPercent and Deposit are the
	// deposit asked and what it comes to, 0 without one. MonthlyAs is what
	// it does with what it bills every month: "add" it to a subscription, or
	// start one of its "own".
	OneTimeAs      string `json:"one_time_as"`
	DepositPercent int    `json:"deposit_percent"`
	Deposit        int64  `json:"deposit"`
	MonthlyAs      string `json:"monthly_as"`
	// SignedCopy is whether its customer is emailed the signed copy once
	// they approve it online.
	SignedCopy bool `json:"signed_copy"`
	// Subscription is the subscription what it bills every month is added
	// to, null while it starts one of its own. Its page has what it is
	// called and bills, and how it is paid; the editor has its ID alone.
	// Once it is approved, it is the one the approval grew or made.
	Subscription *joinsResponse `json:"subscription"`
	// Decision is its customer's answer, and Started what the approval
	// started beside the subscription; each null until it is approved, and
	// for a quote approved before approvals were kept. Only its page is sent
	// them.
	Decision *decisionResponse `json:"decision"`
	Started  *startedResponse  `json:"started"`
	// Fields are what it holds now in the business's own fields on quotes,
	// by variable, as the editor changes them: text, or for several of a
	// list the list of its choices; a field holding nothing is left out.
	// What it held when it was last sent is in SentAs.
	Fields map[string]any `json:"fields"`
}

// approveRequest is staff's record of a yes a quote's customer gave them:
// who said it, how ("phone", "email", "in_person" or "paper"), the day they
// said it, as 2026-12-31, the version of the quote the page showed, and the
// ID of the file uploaded as its proof (POST …/proofs), 0 for none. A
// refusal names the field to fix in its details by these names.
type approveRequest struct {
	By      string `json:"by"`
	How     string `json:"how"`
	On      string `json:"on"`
	Version int    `json:"version"`
	Proof   uint64 `json:"proof"`
}

// startRequest is the run of its subscription an approved quote's start is
// moved to, by its day, as 2027-02-01.
type startRequest struct {
	On string `json:"on"`
}

// decisionResponse is a customer's answer to a quote: "approved" or
// "declined"; the version answered; who answered, and how it came, "link"
// or "portal" for an answer given online and "staff" for a yes given to
// staff, with how it was given and on which day; when it was recorded, and
// by whom, for one given to staff. StaffLink is whether one that came by a
// link came by the one staff copied from the quote's page, rather than by
// one emailed. One given online has the name an
// approval was signed with (typed_name), the reason a decline gave, and
// where it came from: the address, and the browser, system and kind of
// device, as its browser said them; each is "" when it is not known. Proof
// is the file kept as the proof of a yes given to staff, which staff
// download at /admin/files/:id; null for none.
type decisionResponse struct {
	Answer     string         `json:"answer"`
	Version    int            `json:"version"`
	By         string         `json:"by"`
	Through    string         `json:"through"`
	StaffLink  bool           `json:"staff_link"`
	GivenAs    string         `json:"given_as"`
	GivenOn    string         `json:"given_on"`
	DecidedAt  time.Time      `json:"decided_at"`
	RecordedBy string         `json:"recorded_by"`
	TypedName  string         `json:"typed_name"`
	Reason     string         `json:"reason"`
	IPAddress  string         `json:"ip_address"`
	Browser    string         `json:"browser"`
	System     string         `json:"system"`
	Device     string         `json:"device"`
	Proof      *proofResponse `json:"proof"`
}

// newDecisionResponse is the answer p's quote was given, with the file kept
// as its proof, if there is one, as the quote's page shows it. A browser that
// said nothing of itself, as staff's record of a yes has none, is no device
// at all rather than the computer ReadAgent takes it for.
func newDecisionResponse(p *qsvc.Page) *decisionResponse {
	d := p.Decision
	var agent utils.Agent
	if d.UserAgent != "" {
		agent = utils.ReadAgent(d.UserAgent)
	}
	out := &decisionResponse{
		Answer: d.Answer, Version: d.Version, By: d.ByName, Through: d.Through, StaffLink: p.StaffsAnswer,
		GivenAs: d.GivenAs, GivenOn: d.GivenOn, DecidedAt: d.DecidedAt, RecordedBy: d.RecordedBy,
		TypedName: d.TypedName, Reason: d.Reason, IPAddress: d.IPAddress, Browser: agent.Browser,
		System: agent.System, Device: agent.Device,
	}
	if p.Proof != nil {
		proof := newProofResponse(p.Proof)
		out.Proof = &proof
	}
	return out
}

// proofResponse is a file uploaded as the proof of a yes given to staff,
// kept or about to be: the ID approving the quote names it by, what it was
// called, and its type and size in bytes.
type proofResponse struct {
	ID          uint64 `json:"id"`
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	Bytes       int64  `json:"bytes"`
}

func newProofResponse(f *models.StoredFile) proofResponse {
	return proofResponse{ID: f.ID, Name: f.Name, ContentType: f.ContentType, Bytes: f.ByteCount}
}

// startedResponse is what a quote's approval started beside the
// subscription: whether it made the subscription rather than adding to one
// (made), the invoices it made, and the portal invites sent to the customer
// since, each the first first. Waiting is what it bills once, for a quote
// billing that with the subscription, until the run that bills it, which
// then lists among the invoices; null for any other. BilledFrom are the
// days its parts are billed from, which notes beside its lines say, and
// Moves the later runs its start can be moved to, the next first, none
// once a run has billed what it started.
type startedResponse struct {
	Made       bool                     `json:"made"`
	Invoices   []startedInvoiceResponse `json:"invoices"`
	Invites    []inviteResponse         `json:"invites"`
	Waiting    *partResponse            `json:"waiting"`
	BilledFrom sheet.BilledFrom         `json:"billed_from"`
	Moves      []string                 `json:"moves"`
}

// partResponse is a quote's one-time part that its subscription bills with
// a run: the day of that run, what the part comes to, and what the run bills
// besides of the lines billed every month, each in minor units.
type partResponse struct {
	On     string `json:"on"`
	Amount int64  `json:"amount"`
	With   int64  `json:"with"`
}

// startedInvoiceResponse is an invoice a quote's approval made, as it stands
// now: its ID, and its number once sent, "" before; the part of the quote it
// bills, "deposit" or "one_time"; where it stands today, its total and what
// is left to pay; the days it was issued and is due; and for a draft,
// whether a send waits for it, which one staff drafted lacks until they
// schedule it.
type startedInvoiceResponse struct {
	ID        uint64 `json:"id"`
	Number    string `json:"number"`
	Part      string `json:"part"`
	Status    string `json:"status"`
	Total     int64  `json:"total"`
	Balance   int64  `json:"balance"`
	IssuedOn  string `json:"issued_on"`
	DueOn     string `json:"due_on"`
	Scheduled bool   `json:"scheduled"`
}

// inviteResponse is a portal invite, "invited" as the customer was added, or
// a sign-in link sent them since, "link_sent": whom it went to, by name and
// address, who sent it, and when; and whether whoever has that address has
// signed in to the portal since, active, so that the row says where their
// access stands now.
type inviteResponse struct {
	Kind   string    `json:"kind"`
	To     string    `json:"to"`
	Email  string    `json:"email"`
	By     string    `json:"by"`
	SentAt time.Time `json:"sent_at"`
	Active bool      `json:"active"`
}

// joinsResponse is the subscription a quote's lines billed every month are
// added to: its ID, and on the quote's page what it is called, where it
// stands, what each invoice it makes bills before tax and its share a month,
// how autopay pays its invoices, null while each is emailed to pay, and the
// day it started, or starts.
type joinsResponse struct {
	ID       uint64           `json:"id"`
	Name     string           `json:"name"`
	Status   string           `json:"status"`
	Amount   int64            `json:"amount"`
	Monthly  int64            `json:"monthly"`
	Charges  *chargesResponse `json:"charges"`
	StartsOn string           `json:"starts_on"`
}

// chargesResponse is how autopay pays a subscription's invoices, as its own
// page says it: the customer's autopay, on or paused waiting for another
// method; the card or bank account it charges, null while it is paused; and
// the day it charges each invoice, with whether Settings › Autopay fixes it.
type chargesResponse struct {
	Status   string                 `json:"status"`
	Method   *chargedMethodResponse `json:"method"`
	ChargeOn string                 `json:"charge_on"`
	Fixed    bool                   `json:"fixed"`
}

// chargedMethodResponse is the saved card or bank account autopay charges:
// the way it pays (card or bank_account), the card's brand or the account's
// bank, and the last four digits.
type chargedMethodResponse struct {
	Method string `json:"method"`
	Brand  string `json:"brand"`
	Bank   string `json:"bank"`
	Last4  string `json:"last4"`
}

// newJoinsResponse is the subscription a quote with id joins, as its page
// shows it when one is read (sub), and by its ID alone when not.
func newJoinsResponse(id *uint64, sub *subsvc.One) *joinsResponse {
	if id == nil {
		return nil
	}
	out := &joinsResponse{ID: *id}
	if sub == nil {
		return out
	}
	s := sub.Subscription
	out.Name, out.Status, out.Amount, out.Monthly, out.StartsOn = s.Name, s.Status, s.Amount, s.Monthly, s.StartsOn
	if ch := sub.Charges; ch != nil {
		out.Charges = &chargesResponse{Status: ch.Status, ChargeOn: ch.ChargeOn, Fixed: ch.Fixed}
		if m := ch.Method; m != nil {
			out.Charges.Method = &chargedMethodResponse{Method: m.Kind, Brand: m.CardBrand, Bank: m.BankName,
				Last4: m.Last4}
		}
	}
	return out
}

// standResponse is a line of Where it stands: what was done with the quote,
// when, by whom, and what the trail kept of it.
type standResponse struct {
	OccurredAt time.Time       `json:"occurred_at"`
	ActorKind  string          `json:"actor_kind"`
	ActorName  string          `json:"actor_name"`
	Action     string          `json:"action"`
	Details    json.RawMessage `json:"details"`
}

// page answers with the quote p as its page shows it to whoever is signed
// in. The link staff copy answers the quote for whoever has it, and
// approving a quote bills its customer, as Approve for them does: so only a
// role that may send invoices is given the link.
func (h *Handler) page(c *gin.Context, p *qsvc.Page) {
	out := newPageResponse(c.Request.Context(), p, h.quotes.Today(), h.quotes.SentOn(p.Quote), h.logos)
	if who, ok := middlewares.Staff(c); ok && who.Can(staff.SendInvoices) {
		out.Link = p.StaffLink
	}
	response.OK(c, out)
}

// newPageResponse is the quote p as its page shows it on today, sent last on
// sentOn, with the logo it was sent with, which logos say where to find, but
// for the link staff copy, which is page's to give.
func newPageResponse(ctx context.Context, p *qsvc.Page, today, sentOn string, logos sheet.Logos) quoteResponse {
	out := newQuoteResponse(ctx, &p.One, today, logos)
	out.SentOn = sentOn
	out.Subscription = newJoinsResponse(p.Quote.SubscriptionID, p.Joins)
	if d := p.Decision; d != nil {
		out.Decision = newDecisionResponse(p)
		if d.Answer == models.QuoteApproved {
			out.Started = newStartedResponse(p, today)
		}
	}
	for _, a := range p.Stands {
		out.Stands = append(out.Stands, standResponse{
			OccurredAt: a.OccurredAt, ActorKind: a.ActorKind, ActorName: a.ActorName, Action: a.Action,
			Details: json.RawMessage(a.Details),
		})
	}
	return out
}

// newStartedResponse is what the approval of p's quote started beside the
// subscription, as it stands on today.
func newStartedResponse(p *qsvc.Page, today string) *startedResponse {
	out := &startedResponse{Invoices: []startedInvoiceResponse{}, Invites: []inviteResponse{}, Moves: []string{}}
	if j := p.Joins; j != nil {
		made := j.Subscription.QuoteID
		out.Made = made != nil && *made == p.Quote.ID
		if w := subsvc.PartOf(j.Subscription, j.Lines, p.Quote.ID); w != nil {
			out.Waiting = &partResponse{On: w.On, Amount: w.Amount, With: w.With}
		}
		out.BilledFrom = sheet.NewBilledFrom(qsvc.StartsOf(p.Quote, &j.Subscription, j.Lines, p.Invoices))
		if moves := subsvc.Moves(j.Subscription, j.Lines, p.Quote.ID); moves != nil {
			out.Moves = moves
		}
	}
	for _, inv := range p.Invoices {
		number := ""
		if inv.Number != nil {
			number = *inv.Number
		}
		out.Invoices = append(out.Invoices, startedInvoiceResponse{
			ID: inv.ID, Number: number, Part: inv.QuotePart, Status: inv.Standing(today), Total: inv.Total,
			Balance: inv.Balance(), IssuedOn: inv.IssuedOn, DueOn: inv.DueOn,
			Scheduled: slices.Contains(p.Scheduled, inv.ID),
		})
	}
	for _, a := range p.Invites {
		var d struct{ Contact, To string }
		_ = json.Unmarshal([]byte(a.Details), &d)
		out.Invites = append(out.Invites, inviteResponse{
			Kind: strings.TrimPrefix(a.Action, "portal."), To: d.Contact, Email: d.To, By: a.ActorName,
			SentAt: a.OccurredAt,
			Active: d.To != "" && slices.ContainsFunc(p.SignedIn, func(e string) bool { return strings.EqualFold(e, d.To) }),
		})
	}
	return out
}

func newQuoteResponse(ctx context.Context, o *qsvc.One, today string, logos sheet.Logos) quoteResponse {
	q := o.Quote
	lines := make([]lineResponse, 0, len(o.Lines))
	for _, l := range o.Lines {
		product := ""
		if l.ProductID != nil {
			product = o.Products[*l.ProductID]
		}
		lines = append(lines, lineResponse{Line: sheet.Line{
			Kind: l.Kind, Product: product, Description: l.Description, Details: l.Details, Quantity: l.Quantity,
			UnitPrice: l.UnitPrice, Taxable: l.Taxable, DiscountPercent: l.DiscountPercent,
			DiscountAmount: l.DiscountAmount, Amount: l.Amount,
		}, Monthly: l.Monthly})
	}
	ts := make([]sheet.Tax, 0, len(o.Taxes))
	for _, x := range o.Taxes {
		ts = append(ts, sheet.Tax{
			Kind: x.Kind, Region: x.Region, Town: x.Town, Name: x.Name, Rate: taxes.FormatRate(x.Rate), Base: x.Base,
			Amount: x.Amount,
		})
	}
	return quoteResponse{
		Number: q.Number, Status: q.Standing(today), Today: today,
		Customer: customerResponse{Slug: o.Customer.Slug, Name: o.Customer.Name},
		SendTo:   q.SendTo, Title: q.Title, IssuedOn: q.IssuedOn, ValidUntil: q.ValidUntil, Currency: q.Currency,
		Note: q.Note, PreparedBy: personResponse{ID: o.Preparer.ID, Name: o.Preparer.Name}, Lines: lines, Taxes: ts,
		Subtotal: q.Subtotal, TaxTotal: q.TaxTotal, Total: q.Total, MonthlyTotal: q.MonthlyTotal,
		CreatedBy: q.CreatedBy, CreatedAt: q.CreatedAt, UpdatedAt: q.UpdatedAt,
		Version: q.Version, SentAt: q.SentAt, SentBy: q.SentBy, SentAs: sentAs(ctx, q.SentAs, logos), ViewedAt: q.ViewedAt,
		ViewedBy: q.ViewedBy, RemindedAt: q.RemindedAt, Stands: []standResponse{}, OneTimeAs: q.OneTimeAs,
		DepositPercent: q.DepositPercent, Deposit: q.Deposit, MonthlyAs: q.MonthlyAs, SignedCopy: q.SignedCopy,
		Subscription: newJoinsResponse(q.SubscriptionID, nil), Fields: o.Fields,
	}
}

// sentAs is what a quote said when it was last sent, a, as the sheet is sent
// it, with the logo it was sent with, which logos say where to find; nil for
// a draft, which says nothing yet.
func sentAs(ctx context.Context, a *models.SentAs, logos sheet.Logos) *sheet.SentAs {
	if a == nil {
		return nil
	}
	out := sheet.NewSentAs(ctx, a, logos)
	return &out
}

// listedResponse is a quote as the list shows it. Status is where it stands,
// as the tabs name it: draft, pending, approved, declined or expired. Total
// is what it comes to once, with tax, and MonthlyTotal what it bills every
// month, before tax; DepositPercent is the deposit approving it invoices, 0
// when it asks for none.
type listedResponse struct {
	Number         string           `json:"number"`
	Status         string           `json:"status"`
	Title          string           `json:"title"`
	Customer       customerResponse `json:"customer"`
	IssuedOn       string           `json:"issued_on"`
	ValidUntil     string           `json:"valid_until"`
	Currency       string           `json:"currency"`
	Total          int64            `json:"total"`
	MonthlyTotal   int64            `json:"monthly_total"`
	DepositPercent int              `json:"deposit_percent"`
	// SentOn is the day it was last sent, where the business is, "" for a
	// draft; ViewedAt when the customer first opened it since, null until
	// then.
	SentOn   string     `json:"sent_on"`
	ViewedAt *time.Time `json:"viewed_at"`
}

func newListedResponse(q models.Quote, c models.Customer, today, sentOn string) listedResponse {
	return listedResponse{
		Number: q.Number, Status: q.Standing(today), Title: q.Title,
		Customer: customerResponse{Slug: c.Slug, Name: c.Name}, IssuedOn: q.IssuedOn, ValidUntil: q.ValidUntil,
		Currency: q.Currency, Total: q.Total, MonthlyTotal: q.MonthlyTotal, DepositPercent: q.DepositPercent,
		SentOn: sentOn, ViewedAt: q.ViewedAt,
	}
}

// quotesResponse is a page of the list, with the tabs' counts, the customers
// the Customer filter offers, the figures, and today, which each quote's
// standing was worked out on.
type quotesResponse struct {
	response.Page[listedResponse]
	Counts    countsResponse     `json:"counts"`
	Customers []customerResponse `json:"customers"`
	Figures   figuresResponse    `json:"figures"`
	Today     string             `json:"today"`
}

type countsResponse struct {
	All      int64 `json:"all"`
	Draft    int64 `json:"draft"`
	Pending  int64 `json:"pending"`
	Approved int64 `json:"approved"`
	Declined int64 `json:"declined"`
	Expired  int64 `json:"expired"`
	ThisYear int64 `json:"this_year"`
}

// figuresResponse are the list's figures: the quotes waiting on customers,
// those approved this year, how many of this year's were decided, and the
// drafts, with the newest of them, null when there are none.
type figuresResponse struct {
	Waiting  figureResponse  `json:"waiting"`
	Approved figureResponse  `json:"approved"`
	Decided  int64           `json:"decided"`
	Drafts   int64           `json:"drafts"`
	Newest   *listedResponse `json:"newest"`
}

// figureResponse is how many quotes, and what they come to once and every
// month in each currency, the business's first.
type figureResponse struct {
	Count   int64         `json:"count"`
	Once    []sumResponse `json:"once"`
	Monthly []sumResponse `json:"monthly"`
}

type sumResponse struct {
	Currency string `json:"currency"`
	Amount   int64  `json:"amount"`
}

func newFigureResponse(f qsvc.Figure) figureResponse {
	out := figureResponse{Count: f.Count, Once: make([]sumResponse, 0, len(f.Once)),
		Monthly: make([]sumResponse, 0, len(f.Monthly))}
	for _, s := range f.Once {
		out.Once = append(out.Once, sumResponse{Currency: s.Currency, Amount: s.Amount})
	}
	for _, s := range f.Monthly {
		out.Monthly = append(out.Monthly, sumResponse{Currency: s.Currency, Amount: s.Amount})
	}
	return out
}

// choicesResponse is what the editor offers and the sheet prints, as the
// settings stand: today, the day a new quote is dated, and how many days
// after it a new quote is good for; the number the next quote saved takes;
// the currency a quote is in until it has a customer; how tax is charged,
// and whether the sheet shows each line's rate; who quotes are from; the
// customers a quote can be for; who can be named as having prepared one;
// and the deposit a new quote asks for.
type choicesResponse struct {
	Today      string             `json:"today"`
	Days       int                `json:"days"`
	NextNumber string             `json:"next_number"`
	Currency   string             `json:"currency"`
	TaxBy      string             `json:"tax_by"`
	ShowRates  bool               `json:"show_rates"`
	Business   sheet.Business     `json:"business"`
	Customers  []customerResponse `json:"customers"`
	Preparers  []personResponse   `json:"preparers"`
	// Deposit is the deposit a new quote starts with, a whole percent of
	// its one-time total, 0 for none (Settings › Invoices & quotes).
	Deposit int `json:"deposit"`
}

// waitingResponse is how many quotes wait on their customers, which the rail
// says beside Quotes.
type waitingResponse struct {
	Count int64 `json:"count"`
}

// emailRequest is the send window: whom the email goes to, its subject, its
// message, and whether it carries the quote's PDF, null for as Settings ›
// Invoices & quotes says. ValidUntil is the new last day Extend and resend
// gives it, as 2026-12-31, "" to keep its own; Quote is the editor, when a
// quote waiting on its customer is changed as it is sent again, null to send
// it as it is kept.
type emailRequest struct {
	To         []string      `json:"to"`
	Subject    string        `json:"subject"`
	Message    string        `json:"message"`
	AttachPDF  *bool         `json:"attach_pdf"`
	ValidUntil string        `json:"valid_until"`
	Quote      *quoteRequest `json:"quote"`
}

func (r emailRequest) input() qsvc.SendInput {
	in := qsvc.SendInput{
		To: r.To, Subject: r.Subject, Message: r.Message, AttachPDF: r.AttachPDF, ValidUntil: r.ValidUntil,
	}
	if r.Quote != nil {
		q := r.Quote.input()
		in.Quote = &q
	}
	return in
}

// outgoingResponse is the email a quote would be sent with, as the send
// window opens it: whom it goes to, its subject and its message as its
// template writes them, and whether it carries the PDF, as Settings ›
// Invoices & quotes says. ValidUntil is the last day Extend and resend
// offers, as 2026-12-31.
type outgoingResponse struct {
	To         []string `json:"to"`
	Subject    string   `json:"subject"`
	Message    string   `json:"message"`
	AttachPDF  bool     `json:"attach_pdf"`
	ValidUntil string   `json:"valid_until"`
}
