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

// Package customers is admin's customers: the list, each customer's page and
// form, the notes staff keep about them, and what happened with them.
//
// A customer is addressed by its slug, the name it goes by in admin's
// addresses (/admin/customers/harbor-pine-dental), which never changes once
// given.
package customers

import (
	"context"
	"encoding/json"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
	custsvc "github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/customfields"
	invsvc "github.com/billcycle/billcycle/services/invoices"
	paysvc "github.com/billcycle/billcycle/services/payments"
	portalsvc "github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/services/staff"
	subsvc "github.com/billcycle/billcycle/services/subscriptions"
	taxsvc "github.com/billcycle/billcycle/services/taxes"
)

// Handler serves the customers, and draws each one's statement from their
// invoices. The list, and where each customer stands, show the customer's
// subscription, from the subscriptions. The form says what a contact invited
// could save in the portal, from the payments. It writes the cookie of
// staff's view of the portal, which admin beside the portal shares with it, or
// gives a ticket for the view where admin has an address of its own.
type Handler struct {
	customers     *custsvc.Service
	taxes         *taxsvc.Service
	invoices      *invsvc.Service
	portal        *portalsvc.Service
	subscriptions *subsvc.Service
	payments      *paysvc.Service
	// cookies are the portal's.
	cookies middlewares.Cookies
	// apart is whether admin has an address of its own.
	apart bool
}

// NewHandler returns the handler. cookies are the portal's, and apart is
// whether admin has an address of its own, from which they cannot be set.
func NewHandler(s *custsvc.Service, t *taxsvc.Service, i *invsvc.Service, p *portalsvc.Service,
	subs *subsvc.Service, pays *paysvc.Service, cookies middlewares.Cookies, apart bool) *Handler {
	return &Handler{
		customers: s, taxes: t, invoices: i, portal: p, subscriptions: subs, payments: pays, cookies: cookies,
		apart: apart,
	}
}

// who is the member of staff changing a customer, as the service weighs what
// their role lets them give the customer's people, and end of its billing.
func who(c *gin.Context) custsvc.Who {
	p, _ := middlewares.Staff(c)
	return custsvc.Who{Actor: p.Actor(), SignIns: p.Can(staff.GiveSignIns), Bills: p.Can(staff.SendInvoices)}
}

// customerRequest is the customer form, every field each time it is sent: a
// field left out is emptied, but for the terms, the currency and the
// language, which a customer keeps (and a new one takes the business's) when
// they are left out. The field names are those a refusal names in its
// details, for the form to say what is wrong under the field.
type customerRequest struct {
	Name    string `json:"name"`
	Contact string `json:"contact"`
	Email   string `json:"email"`
	// SendTo are the addresses invoices go to; none means the email alone.
	SendTo       []string `json:"send_to"`
	Phone        string   `json:"phone"`
	TaxID        string   `json:"tax_id"`
	AddressLine1 string   `json:"address_line1"`
	AddressLine2 string   `json:"address_line2"`
	City         string   `json:"city"`
	Region       string   `json:"region"`
	Postcode     string   `json:"postcode"`
	// Country is a two-letter code, such as US.
	Country   string `json:"country"`
	TermsDays *int   `json:"terms_days"`
	Currency  string `json:"currency"`
	Language  string `json:"language"`
	// TaxExempt is a customer who pays no tax, with their certificate's
	// number and the last day it holds, as 2006-01-02 or empty.
	TaxExempt            bool   `json:"tax_exempt"`
	ExemptionCertificate string `json:"exemption_certificate"`
	ExemptionExpires     string `json:"exemption_expires"`
	// Reminders keeps the customer's invoices in reminders, or leaves them
	// out; left out of the body, a customer's stays as it is and a new one
	// is reminded.
	Reminders *bool `json:"reminders"`
	// LateFees keeps the customer's invoices under the late fee's rule, or
	// leaves them out of late fees; left out of the body, a customer's
	// stays as it is and a new one takes them.
	LateFees *bool `json:"late_fees"`
	// Fees adds the processing fees Settings › Payments sets to the
	// customer's payments online, by card or from a PayPal account, or
	// waives them; left out of the body, a customer's stays as it is and a
	// new one pays them.
	Fees *bool `json:"fees"`
	// Invite emails a new customer's contact a link to sign in to the
	// portal, as the form's switch asks; left out, nobody is emailed. A
	// change ignores it.
	Invite bool `json:"invite"`
	// Fields are what they hold in the business's own fields, by variable:
	// text, or for several of a list a list of its choices. A field left
	// out keeps what it holds, and a refusal names one as fields.<var>.
	Fields customfields.Entered `json:"fields"`
	// ExemptionCopy is the file uploaded as a copy of an exempt customer's
	// certificate (POST /customers/exemption-copies), by its ID: the one
	// they have, a new one, or 0 for none.
	ExemptionCopy uint64 `json:"exemption_copy"`
}

func (r customerRequest) input() custsvc.Input {
	return custsvc.Input{
		Name: r.Name, Contact: r.Contact, Email: r.Email, SendTo: r.SendTo, Phone: r.Phone, TaxID: r.TaxID,
		Address: custsvc.Address{
			Line1: r.AddressLine1, Line2: r.AddressLine2, City: r.City, Region: r.Region, Postcode: r.Postcode,
			Country: r.Country,
		},
		TermsDays: r.TermsDays, Currency: r.Currency, Language: r.Language,
		Exempt: r.TaxExempt, Certificate: r.ExemptionCertificate, Expires: r.ExemptionExpires,
		Copy: r.ExemptionCopy, Reminders: r.Reminders, LateFees: r.LateFees, Fees: r.Fees, Invite: r.Invite,
		Fields: r.Fields,
	}
}

// customerResponse is a customer as admin shows them, on the list and on
// their own page.
type customerResponse struct {
	Slug    string   `json:"slug"`
	Name    string   `json:"name"`
	Contact string   `json:"contact"`
	Email   string   `json:"email"`
	SendTo  []string `json:"send_to"`
	// QuotesTo is where a new quote to them goes, to start with: where their
	// invoices go, with the address of each of their people as that person's
	// Quotes switch in the portal says (models.Customer.QuotesTo).
	QuotesTo     []string `json:"quotes_to"`
	Phone        string   `json:"phone"`
	TaxID        string   `json:"tax_id"`
	AddressLine1 string   `json:"address_line1"`
	AddressLine2 string   `json:"address_line2"`
	City         string   `json:"city"`
	Region       string   `json:"region"`
	Postcode     string   `json:"postcode"`
	Country      string   `json:"country"`
	TermsDays    int      `json:"terms_days"`
	Currency     string   `json:"currency"`
	Language     string   `json:"language"`
	// TaxExempt is a customer who pays no tax, with the certificate that
	// says so, each part empty when not given.
	TaxExempt            bool   `json:"tax_exempt"`
	ExemptionCertificate string `json:"exemption_certificate"`
	ExemptionExpires     string `json:"exemption_expires"`
	// Reminders is whether their invoices are reminded of, as Settings ›
	// Late fees sets the days; false when they have been left out. LateFees
	// is whether invoices sent to them take late fees, by the rule they are
	// sent under; false when they have been left out.
	Reminders bool `json:"reminders"`
	LateFees  bool `json:"late_fees"`
	// Fees is whether their payments online by card or from a PayPal
	// account take the processing fees Settings › Payments sets; false once
	// the fees are waived for them.
	Fees bool `json:"fees"`
	// Portal is how far their people have come into the portal, and how
	// their contact gets into it.
	Portal portalResponse `json:"portal"`
	// Tax is what they pay today, on their own page only: left out of a
	// list, and of the answer to a change, which the page reads again.
	Tax *taxResponse `json:"tax,omitempty"`
	// Fixed is what fixes the currency they are billed in, invoices or
	// payments (customers.Fixed), on their own page only, as Tax is; left
	// out too while nothing does.
	Fixed string `json:"fixed,omitempty"`
	// ContactHeld is whether their contact's email is changed only by a
	// role that gives a customer's people a sign-in (customers.ContactHeld),
	// on their own page only, as Tax is.
	ContactHeld *bool `json:"contact_held,omitempty"`
	// AddsFees is whether Settings › Late fees adds late fees now, on their
	// own page only, as Tax is, which says LateFees only while it does.
	AddsFees *bool `json:"adds_fees,omitempty"`
	// ProcessingFees is whether Settings › Payments adds a processing fee to
	// a payment online now, on their own page only, as AddsFees is, which
	// says Fees only while it does.
	ProcessingFees *bool `json:"processing_fees,omitempty"`
	// Fields are what they hold in the business's own fields, by variable,
	// on their own page only, as Tax is: text, or for several of a list a
	// list of its choices. A field holding nothing is left out.
	Fields map[string]any `json:"fields,omitempty"`
	// ExemptionCopy is the file kept as a copy of their certificate, which
	// staff download at /admin/files/:id, on their own page only, as Tax
	// is; left out while there is none.
	ExemptionCopy *copyResponse `json:"exemption_copy,omitempty"`
	// Since is the day they became a customer, as 2006-01-02, in the
	// business's time zone.
	Since   string `json:"since"`
	AddedBy string `json:"added_by"`
	// ArchivedAt is when they were taken off the lists; null while they are
	// on them.
	ArchivedAt *time.Time `json:"archived_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// portalResponse is how far a customer's people have come into the portal:
// visited, invited or never (the models.Portal standings), since At (the
// latest visit of any of them, or the latest way in staff sent any of them;
// null for never), as admin's lists show and find customers
// (models.PortalStanding). Contact is the same of the contact alone, as the
// form says it under their name: once others sign in for the customer, a
// bookkeeper's visit is not the contact's. People is how many people the
// customer has, which the People tab counts, and Signers how many of them
// can sign in: View as customer is offered only while there is somebody to
// see the portal as.
type portalResponse struct {
	Standing string          `json:"standing"`
	At       *time.Time      `json:"at"`
	Contact  contactResponse `json:"contact"`
	People   int             `json:"people"`
	Signers  int             `json:"signers"`
}

// contactResponse is how far a customer's contact has come into the portal,
// as portalResponse says it of everybody, and whether they have a password
// beside the emailed links, which always work. A customer without a contact
// has never.
type contactResponse struct {
	Standing string     `json:"standing"`
	At       *time.Time `json:"at"`
	Password bool       `json:"password"`
}

func newPortalResponse(members []models.Member) portalResponse {
	standing, at := models.PortalStanding(members)
	out := portalResponse{Standing: standing, At: at, Contact: contactResponse{Standing: models.PortalNever},
		People: len(members)}
	for _, m := range members {
		if portalsvc.CanSignIn(m.Membership.Role) {
			out.Signers++
		}
		if m.Membership.Contact {
			out.Contact.Standing, out.Contact.At = models.PortalStanding([]models.Member{m})
			out.Contact.Password = m.Person.PasswordHash != ""
		}
	}
	return out
}

// customerOf is customer c as admin shows them, with their people read for
// what the answer says of them.
func (h *Handler) customerOf(ctx context.Context, c *models.Customer) (customerResponse, error) {
	members, err := h.customers.Members(ctx, c.ID)
	if err != nil {
		return customerResponse{}, err
	}
	return newCustomerResponse(c, members[c.ID]), nil
}

func newCustomerResponse(c *models.Customer, members []models.Member) customerResponse {
	return customerResponse{
		Slug: c.Slug, Name: c.Name, Contact: c.Contact, Email: c.Email, SendTo: c.SendTo, QuotesTo: c.QuotesTo(members),
		Phone: c.Phone, TaxID: c.TaxID, AddressLine1: c.AddressLine1, AddressLine2: c.AddressLine2, City: c.City,
		Region: c.Region, Postcode: c.Postcode, Country: c.Country, TermsDays: c.TermsDays, Currency: c.Currency,
		Language: c.Language, TaxExempt: c.TaxExempt, ExemptionCertificate: c.ExemptionCertificate,
		ExemptionExpires: c.ExemptionExpires, Reminders: !c.RemindersOff, LateFees: !c.LateFeesOff, Fees: !c.FeesOff,
		Portal: newPortalResponse(members),
		Since:  c.Since, AddedBy: c.AddedBy, ArchivedAt: c.ArchivedAt, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

// taxResponse is what a customer pays today: how tax is charged (location or
// one_rate), the rates their taxable lines take, the state's before its
// town's, and when there are none, why (taxsvc's None words).
type taxResponse struct {
	By    string            `json:"by"`
	Rates []appliedResponse `json:"rates"`
	None  string            `json:"none"`
	// BadNumber is a customer in the European Union charged its VAT because
	// their Tax ID is not one of their country's.
	BadNumber bool `json:"bad_number"`
}

// appliedResponse is one rate a customer pays: a state's (kind state, with
// the state's code), a town's (kind local, with the town), or the one-rate
// way's (kind rate, with its name). The rate is the percentage written out.
type appliedResponse struct {
	Kind   string `json:"kind"`
	Region string `json:"region"`
	Town   string `json:"town"`
	Name   string `json:"name"`
	Rate   string `json:"rate"`
}

// taxOf is what the customer pays today.
func (h *Handler) taxOf(ctx context.Context, c *models.Customer) (*taxResponse, error) {
	place := taxsvc.Place{Country: c.Country, Region: c.Region, City: c.City, TaxID: c.TaxID}
	r, err := h.taxes.For(ctx, place, c.TaxExempt, h.taxes.Today())
	if err != nil {
		return nil, err
	}
	out := &taxResponse{By: r.By, Rates: make([]appliedResponse, 0, len(r.Rates)), None: r.None, BadNumber: r.BadNumber}
	for _, a := range r.Rates {
		out.Rates = append(out.Rates, appliedResponse{
			Kind: a.Kind, Region: a.Region, Town: a.Town, Name: a.Name, Rate: taxsvc.FormatRate(a.Rate),
		})
	}
	return out, nil
}

// invitationsRequest is the list's Invite them to the portal: its tab, its
// search and its filters, by the names the list's own address gives them,
// and how many customers it showed, which must be how many it holds.
type invitationsRequest struct {
	Status  string `json:"status"`
	Q       string `json:"q"`
	Portal  string `json:"portal"`
	Autopay string `json:"autopay"`
	Count   int64  `json:"count"`
}

// invitationsResponse is how many customers were invited.
type invitationsResponse struct {
	Invited int `json:"invited"`
}

// customersResponse is a page of customers, how many each tab holds,
// whatever the search, and what they owe (owedTotalsResponse).
type customersResponse struct {
	response.Page[listedResponse]
	Counts countsResponse     `json:"counts"`
	Owed   owedTotalsResponse `json:"owed"`
}

// listedResponse is a customer as the list shows them, with what they owe
// in each currency they owe it in, their own first, and how much of that is
// overdue, each empty when there is none; the account credit they have, in
// their own currency, in minor units; the subscription the list shows for
// them, null when they have none; and their autopay.
type listedResponse struct {
	customerResponse
	Owed         []owedResponse              `json:"owed"`
	Overdue      []owedResponse              `json:"overdue"`
	Credit       int64                       `json:"credit"`
	Subscription *listedSubscriptionResponse `json:"subscription"`
	Autopay      listedAutopayResponse       `json:"autopay"`
}

// listedSubscriptionResponse is the subscription the list shows for a
// customer (subsvc.OfCustomers): what it bills for, where it stands, what
// each invoice bills before tax, in minor units of Currency, and how often;
// the day a scheduled one starts, the day a paused one runs again from, the
// day a cancelled one runs to, and the day an ended one ended, each null
// when it says nothing; and More, how many other subscriptions of theirs
// have not ended.
type listedSubscriptionResponse struct {
	ID          uint64              `json:"id"`
	Name        string              `json:"name"`
	Status      string              `json:"status"`
	Currency    string              `json:"currency"`
	Amount      int64               `json:"amount"`
	EveryCount  int                 `json:"every_count"`
	EveryUnit   string              `json:"every_unit"`
	OnDay       int                 `json:"on_day"`
	StartsOn    string              `json:"starts_on"`
	PausedUntil *string             `json:"paused_until"`
	Cancelled   *listedEndsResponse `json:"cancelled"`
	EndedOn     *string             `json:"ended_on"`
	More        int                 `json:"more"`
}

// listedEndsResponse is a cancellation by the customer, as far as the list
// says it: the day the subscription runs to.
type listedEndsResponse struct {
	EndsOn string `json:"ends_on"`
}

func newListedSubscriptionResponse(shown subsvc.Shown) *listedSubscriptionResponse {
	sub := shown.Subscription
	out := &listedSubscriptionResponse{
		ID: sub.ID, Name: sub.Name, Status: sub.Status, Currency: sub.Currency, Amount: sub.Amount,
		EveryCount: sub.EveryCount, EveryUnit: sub.EveryUnit, OnDay: sub.OnDay, StartsOn: sub.StartsOn,
		PausedUntil: sub.PausedUntil, More: shown.More,
	}
	if sub.CancelledAt != nil && sub.CancelEndsOn != nil {
		out.Cancelled = &listedEndsResponse{EndsOn: *sub.CancelEndsOn}
	}
	if shown.EndedOn != "" {
		out.EndedOn = &shown.EndedOn
	}
	return out
}

// listedAutopayResponse is a customer's autopay, as the list shows it:
// whether it charges now (on, paused waiting for another method, or off;
// models.Customer.AutopayStatus); the saved method it charges, null unless it
// is on; and the invoice of theirs it is retrying, null while it is retrying
// none.
type listedAutopayResponse struct {
	Status  string                 `json:"status"`
	Method  *listedMethodResponse  `json:"method"`
	Failing *listedFailingResponse `json:"failing"`
}

// listedFailingResponse is an invoice autopay is retrying for a customer, as
// the list says it under the card it charges: how many of its tries the
// bank declined, and the day of the next, "" when none is left.
type listedFailingResponse struct {
	Tries int    `json:"tries"`
	Next  string `json:"next"`
}

// listedMethodResponse is a saved card or bank account, as a page names it:
// the way it pays (card or bank_account), the card's brand or the account's
// bank, "" when the payment provider did not say, and the last four digits;
// and how many months after this one a card runs out in, 0 for this month
// and 1 for the next, which the list warns of, and null for any later and
// for a bank account.
type listedMethodResponse struct {
	Method    string `json:"method"`
	Brand     string `json:"brand"`
	Bank      string `json:"bank"`
	Last4     string `json:"last4"`
	ExpiresIn *int   `json:"expires_in"`
}

// newListedAutopayResponse is customer c's autopay, charging m, nil while it
// charges them nothing, and retrying r, nil when it retries none, on today,
// the business's day, which a card's months left are counted from.
func newListedAutopayResponse(c *models.Customer, m *models.PaymentMethod, r *custsvc.Retrying,
	today string) listedAutopayResponse {
	out := listedAutopayResponse{Status: c.AutopayStatus(m != nil)}
	if r != nil {
		out.Failing = &listedFailingResponse{Tries: r.Tries, Next: r.Next}
	}
	if m != nil {
		out.Method = &listedMethodResponse{
			Method: m.Kind, Brand: m.CardBrand, Bank: m.BankName, Last4: m.Last4, ExpiresIn: monthsLeft(*m, today),
		}
	}
	return out
}

// monthsLeft is how many months after today's a card runs out in, while that
// is this month or the next, which the list warns of; nil for any later, a
// bank account, and a card whose expiry is not known.
func monthsLeft(m models.PaymentMethod, today string) *int {
	d, err := time.Parse(time.DateOnly, today)
	if err != nil || m.Kind != models.MethodCard || m.ExpYear == 0 || m.ExpMonth == 0 {
		return nil
	}
	left := (m.ExpYear-d.Year())*12 + m.ExpMonth - int(d.Month())
	if left < 0 || left > 1 {
		return nil
	}
	return &left
}

func newListedResponse(c *models.Customer, b custsvc.Balance, members []models.Member) listedResponse {
	return listedResponse{
		customerResponse: newCustomerResponse(c, members), Owed: owedOf(b.Owed), Overdue: owedOf(b.Overdue), Credit: b.Credit,
		Autopay: listedAutopayResponse{Status: models.AutopayOff},
	}
}

// countsResponse is how many customers are on the lists, the All tab's; how
// many of them owe and are late, the Owing and Overdue tabs'; how many of
// them autopay charges, the On autopay tab's; and how many are archived.
type countsResponse struct {
	All      int64 `json:"all"`
	Owing    int64 `json:"owing"`
	Overdue  int64 `json:"overdue"`
	Autopay  int64 `json:"autopay"`
	Archived int64 `json:"archived"`
}

// owedTotalsResponse is what customers owe, in each currency, the
// business's first: All, those on the lists, which the page says under its
// title; Listed, those the list holds, every page of it, which its foot says.
type owedTotalsResponse struct {
	All    []owedResponse `json:"all"`
	Listed []owedResponse `json:"listed"`
}

// owedResponse is what invoices come to in one currency, in its minor units.
type owedResponse struct {
	Currency string `json:"currency"`
	Total    int64  `json:"total"`
}

func owedOf(sums []custsvc.Owed) []owedResponse {
	out := make([]owedResponse, 0, len(sums))
	for _, o := range sums {
		out = append(out, owedResponse{Currency: o.Currency, Total: o.Total})
	}
	return out
}

func invoicesOwed(sums []invsvc.Owed) []owedResponse {
	out := make([]owedResponse, 0, len(sums))
	for _, o := range sums {
		out = append(out, owedResponse{Currency: o.Currency, Total: o.Total})
	}
	return out
}

// statementEmailResponse is the email the customer's statement would be sent
// with now, as the window it is sent from opens: the addresses their invoices
// go to, its subject and its message as its template writes them, and the
// days the statement covers, from From, until another is chosen, to Today,
// each as 2026-12-31.
type statementEmailResponse struct {
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Message string   `json:"message"`
	From    string   `json:"from"`
	Today   string   `json:"today"`
}

// statementRequest is that window as it is sent: whom the statement goes to,
// its email's subject and message, and the day it starts, as 2026-12-31, or
// the start of last month when it is left out. A refusal names these fields
// in its details.
type statementRequest struct {
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Message string   `json:"message"`
	From    string   `json:"from"`
}

// sentStatementResponse is a statement as it was sent: the ID its PDF is
// kept under, the addresses it went to, and the first and the last day it
// covers.
type sentStatementResponse struct {
	ID    uint64   `json:"id"`
	To    []string `json:"to"`
	From  string   `json:"from"`
	Until string   `json:"until"`
}

// statementsOfferedResponse is what the window that sends several customers
// their statements opens with: those who owe anything in Currency, the most
// overdue first, and the days their statements would cover, from From, until
// another is chosen, to Today, each as 2026-12-31.
type statementsOfferedResponse struct {
	Currency  string                     `json:"currency"`
	From      string                     `json:"from"`
	Today     string                     `json:"today"`
	Customers []statementOfferedResponse `json:"customers"`
}

// statementOfferedResponse is one of them: what they owe and what of it is
// overdue, in minor units; the addresses their statement would go to; and
// whether they are archived, or were sent a statement today, who are passed
// over.
type statementOfferedResponse struct {
	Slug      string   `json:"slug"`
	Name      string   `json:"name"`
	Total     int64    `json:"total"`
	Overdue   int64    `json:"overdue"`
	To        []string `json:"to"`
	Archived  bool     `json:"archived"`
	SentToday bool     `json:"sent_today"`
}

func newStatementsOfferedResponse(o invsvc.StatementsOffered) statementsOfferedResponse {
	out := statementsOfferedResponse{
		Currency: o.Currency, From: o.From, Today: o.Today,
		Customers: make([]statementOfferedResponse, 0, len(o.Customers)),
	}
	for _, c := range o.Customers {
		out.Customers = append(out.Customers, statementOfferedResponse{
			Slug: c.Slug, Name: c.Name, Total: c.Total, Overdue: c.Overdue, To: c.To, Archived: c.Archived,
			SentToday: c.SentToday,
		})
	}
	return out
}

// statementsRequest is that window as it is sent: the customers chosen, by
// their address names, and the day their statements start, as 2026-12-31, or
// the start of last month when it is left out. A refusal names these fields
// in its details.
type statementsRequest struct {
	Customers []string `json:"customers"`
	From      string   `json:"from"`
}

// statementsSentResponse is what sending them came to: how many customers
// were sent their statement, and how many were passed over, having been sent
// one today already.
type statementsSentResponse struct {
	Sent  int `json:"sent"`
	Today int `json:"today"`
}

// accountResponse is where a customer stands, for their page: today where
// the business is, which says what is late; their own currency, which the
// balance is written in when nothing is owed; what they owe, what of it is
// late and what they were billed this year (each empty when there is
// none); the invoices open, the soonest due first; the next due day ("" when
// none is to come) and how many are late; the balance over the last year;
// and the subscription the customers list shows for them, null when they
// have none, which their form's side card says as the list does, so that
// the two agree.
type accountResponse struct {
	Today        string                      `json:"today"`
	Currency     string                      `json:"currency"`
	Owed         []owedResponse              `json:"owed"`
	Late         []owedResponse              `json:"late"`
	Billed       []owedResponse              `json:"billed"`
	Open         []openResponse              `json:"open"`
	NextDue      string                      `json:"next_due"`
	Overdue      int                         `json:"overdue"`
	History      historyResponse             `json:"history"`
	Subscription *listedSubscriptionResponse `json:"subscription"`
}

// openResponse is an open invoice as the customer's page lists it: due, or
// overdue once its due day has gone by; what it came to; what is still owed
// of it once payments have paid some, which its Balance shows; and what of
// that bank payments still clearing bring, as the portal's overview has it.
type openResponse struct {
	Number   string `json:"number"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	IssuedOn string `json:"issued_on"`
	DueOn    string `json:"due_on"`
	Currency string `json:"currency"`
	Total    int64  `json:"total"`
	Balance  int64  `json:"balance"`
	Clearing int64  `json:"clearing"`
}

// historyResponse is the balance over the last year, in the customer's own
// currency: what it was as the year began, and each day it moved since.
type historyResponse struct {
	From    string         `json:"from"`
	To      string         `json:"to"`
	Opening int64          `json:"opening"`
	Steps   []stepResponse `json:"steps"`
}

// stepResponse is the balance at the end of a day it moved.
type stepResponse struct {
	On      string `json:"on"`
	Balance int64  `json:"balance"`
}

// newAccountResponse maps where a customer stands. Every open invoice was
// sent, so has its number.
func newAccountResponse(a *invsvc.Account) accountResponse {
	out := accountResponse{
		Today: a.Today, Currency: a.Currency, Owed: invoicesOwed(a.Owed), Late: invoicesOwed(a.Late),
		Billed: invoicesOwed(a.Billed),
		Open:   make([]openResponse, 0, len(a.Open)), NextDue: a.NextDue, Overdue: a.Overdue,
		History: historyResponse{
			From: a.History.From, To: a.History.To, Opening: a.History.Opening,
			Steps: make([]stepResponse, 0, len(a.History.Steps)),
		},
	}
	for _, inv := range a.Open {
		status := invsvc.StatusDue
		if inv.DueOn < a.Today {
			status = invsvc.StatusOverdue
		}
		out.Open = append(out.Open, openResponse{
			Number: *inv.Number, Title: inv.Title, Status: status, IssuedOn: inv.IssuedOn, DueOn: inv.DueOn,
			Currency: inv.Currency, Total: inv.Total, Balance: inv.Balance(), Clearing: inv.AmountClearing,
		})
	}
	for _, st := range a.History.Steps {
		out.History.Steps = append(out.History.Steps, stepResponse{On: st.On, Balance: st.Balance})
	}
	return out
}

// choicesResponse is what the customer form offers: what each field may be,
// and what a new customer starts with.
type choicesResponse struct {
	// Currencies are those a customer may be billed in: the business's one,
	// or those offered when customers choose (Settings › General). Choose
	// says which.
	Currencies []string `json:"currencies"`
	Choose     bool     `json:"choose"`
	// Currency and Language are what a new customer starts in.
	Currency  string   `json:"currency"`
	Languages []string `json:"languages"`
	Language  string   `json:"language"`
	// Terms are the payment terms the form offers, in days, and TermsDays a
	// new customer's. A customer brought in with other terms keeps them.
	Terms     []int `json:"terms"`
	TermsDays int   `json:"terms_days"`
	// Countries are the two-letter codes an address may have, and
	// Regions, by country, the postal codes an address's state or province is
	// kept as: the United States' and Canada's.
	Countries []string            `json:"countries"`
	Regions   map[string][]string `json:"regions"`
	// AskCertificate is whether an exempt customer needs their
	// certificate's number (Settings › Taxes).
	AskCertificate bool `json:"ask_certificate"`
	// Reminders are when reminders go, as Settings › Late fees sets them,
	// which the form says beside the switch that leaves a customer out; and
	// LateFee the late fee's rule, which it says beside the one that leaves
	// a customer out of late fees, null while they are off, when that
	// switch is not offered.
	Reminders remindersResponse  `json:"reminders"`
	LateFee   *sheet.LateFeeRule `json:"late_fee"`
	// CardFee and PayPalFee are the processing fees Settings › Payments
	// adds to a payment online by card and from a PayPal account, which the
	// form says beside the switch that waives them for a customer; each
	// null while that way is not offered or costs nothing more, and while
	// both are, the switch is not offered.
	CardFee   *feeResponse `json:"card_fee"`
	PayPalFee *feeResponse `json:"paypal_fee"`
	// Invite is where the form's "Invite the contact to the portal when
	// saved" starts for a new customer (Settings › Customer portal).
	Invite bool `json:"invite"`
	// Saving is, for each of Currencies, what the contact of a customer
	// billed in it could save in the portal now, which the switch's help
	// says. Whether Settings › Customer portal lets them save one, and turn
	// autopay on, the page has from the business's facts.
	Saving map[string]savingResponse `json:"saving"`
}

// savingResponse is what a contact could save in the portal in one currency
// (payments.Saves): the ways, card, paypal and bank_account in that order,
// and those of them autopay charges.
type savingResponse struct {
	Ways    []string `json:"ways"`
	Autopay []string `json:"autopay"`
}

// feeResponse is a processing fee: a percent of what is paid, and a fixed
// part more, in minor units of the customer's currency.
type feeResponse struct {
	Percent float64 `json:"percent"`
	Fixed   int64   `json:"fixed"`
}

// newFeeResponse is fee as the form reads it, or null for none.
func newFeeResponse(fee *custsvc.Fee) *feeResponse {
	if fee == nil {
		return nil
	}
	return &feeResponse{Percent: fee.Percent, Fixed: fee.Fixed}
}

// personRequest is a person as Add a person and Edit send them
// (custsvc.PersonInput): their name, address, title and firm; what they can
// do, one of the models.Member roles; and what they get by email. The
// address is read only when they are added.
type personRequest struct {
	Name      string `json:"name"`
	Email     string `json:"email"`
	Title     string `json:"title"`
	Firm      string `json:"firm"`
	Role      string `json:"role"`
	Invoices  bool   `json:"invoices"`
	Receipts  bool   `json:"receipts"`
	Quotes    bool   `json:"quotes"`
	Reminders bool   `json:"reminders"`
}

func (r personRequest) input() custsvc.PersonInput {
	return custsvc.PersonInput{
		Name: r.Name, Email: r.Email, Title: r.Title, Firm: r.Firm, Role: r.Role,
		Invoices: r.Invoices, Receipts: r.Receipts, Quotes: r.Quotes, Reminders: r.Reminders,
	}
}

// personResponse is one of a customer's people as its People tab lists
// them, by the ID of the person, which the tab's actions name: their name,
// empty for one known only by their address; their address, firm and title
// there; what they can do, whether they are the contact, and whether they
// can sign in at all; what they get by email; their last visit, null for
// none; and every other customer they sign in for with the same sign-in, by
// name, with what they can do there.
type personResponse struct {
	ID        uint64         `json:"id"`
	Name      string         `json:"name"`
	Email     string         `json:"email"`
	Firm      string         `json:"firm"`
	Title     string         `json:"title"`
	Role      string         `json:"role"`
	Contact   bool           `json:"contact"`
	SignsIn   bool           `json:"signs_in"`
	Invoices  bool           `json:"invoices"`
	Receipts  bool           `json:"receipts"`
	Quotes    bool           `json:"quotes"`
	Reminders bool           `json:"reminders"`
	VisitedAt *time.Time     `json:"visited_at"`
	Also      []alsoResponse `json:"also"`
}

// alsoResponse is another customer one of a customer's people signs in for:
// its address name and name, and what they can do there.
type alsoResponse struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	Role string `json:"role"`
}

func newPersonResponse(p custsvc.Person) personResponse {
	m := p.Membership
	out := personResponse{
		ID: p.Person.ID, Name: p.Person.Named(), Email: p.Person.Email, Firm: p.Person.Firm, Title: m.Title,
		Role: m.Role, Contact: m.Contact, SignsIn: portalsvc.CanSignIn(m.Role), Invoices: p.Invoices,
		Receipts: !m.ReceiptsOff, Quotes: !m.QuotesOff, Reminders: !m.RemindersOff, VisitedAt: m.VisitedAt,
		Also: make([]alsoResponse, 0, len(p.Also)),
	}
	for _, a := range p.Also {
		out.Also = append(out.Also, alsoResponse{Slug: a.Customer.Slug, Name: a.Customer.Name, Role: a.Membership.Role})
	}
	return out
}

// viewRequest is whom staff view the portal as: one of the customer's
// people, by their ID, or 0, as no body says, for its contact.
type viewRequest struct {
	Person uint64 `json:"person"`
}

// viewResponse is staff's view of the portal, started: when it ends, as
// use never moves it; and where admin has an address of its own, the ticket
// the portal opens it with, once, within a minute, which is "" where admin is
// beside the portal and has set the view's cookie itself.
type viewResponse struct {
	EndsAt time.Time `json:"ends_at"`
	Ticket string    `json:"ticket"`
}

// remindersResponse is when reminders go: before the due date or not, and
// the days after it, in order.
type remindersResponse struct {
	Before bool  `json:"before"`
	After  []int `json:"after"`
}

// checkRequest asks who already has a name or an email, as the form is
// filled in. Except is the slug of the customer being changed, who is no
// clash with themselves; empty for a new one.
type checkRequest struct {
	Name   string `json:"name"`
	Email  string `json:"email"`
	Except string `json:"except"`
}

// checksResponse is who has the name or the email asked about: none, one, or
// one for each.
type checksResponse struct {
	Clashes []clashResponse `json:"clashes"`
}

// clashResponse is a customer who has a name or an email already, with who
// added them and when, for the notice above the form. A refusal to add or
// change a customer that clashes carries the same in its details.
type clashResponse struct {
	// Field is "name" or "email".
	Field   string    `json:"field"`
	Slug    string    `json:"slug"`
	Name    string    `json:"name"`
	AddedBy string    `json:"added_by"`
	AddedAt time.Time `json:"added_at"`
}

// noteRequest is a note written down, or a note pinned or let go of.
type noteRequest struct {
	Body string `json:"body"`
}

type pinRequest struct {
	Pinned *bool `json:"pinned"`
}

// noteResponse is a note staff wrote about a customer, which the customer
// never sees.
type noteResponse struct {
	ID         uint64    `json:"id"`
	AuthorName string    `json:"author_name"`
	Body       string    `json:"body"`
	Pinned     bool      `json:"pinned"`
	CreatedAt  time.Time `json:"created_at"`
}

func newNoteResponse(n *models.CustomerNote) noteResponse {
	return noteResponse{ID: n.ID, AuthorName: n.AuthorName, Body: n.Body, Pinned: n.Pinned, CreatedAt: n.CreatedAt}
}

// entryResponse is one thing that happened with a customer, as the Activity
// cards on their page say it: who did what, and when. Details are what the
// action's words need, by the names the action gave them.
type entryResponse struct {
	ID         uint64          `json:"id"`
	OccurredAt time.Time       `json:"occurred_at"`
	ActorKind  string          `json:"actor_kind"`
	ActorName  string          `json:"actor_name"`
	Action     string          `json:"action"`
	Details    json.RawMessage `json:"details"`
}

func newEntryResponse(a *models.Activity) entryResponse {
	// The details are written as a JSON object (services/audit), and sent
	// as they are; an entry whose details are not one has none to give.
	details := json.RawMessage(a.Details)
	if !json.Valid(details) {
		details = json.RawMessage("{}")
	}
	return entryResponse{
		ID: a.ID, OccurredAt: a.OccurredAt, ActorKind: a.ActorKind, ActorName: a.ActorName, Action: a.Action,
		Details: details,
	}
}

// copyResponse is a file uploaded as a copy of a customer's certificate,
// kept or about to be: the ID the customer is saved naming it by, what it
// was called, and its type and size in bytes.
type copyResponse struct {
	ID          uint64 `json:"id"`
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	Bytes       int64  `json:"bytes"`
}

func newCopyResponse(f *models.StoredFile) *copyResponse {
	return &copyResponse{ID: f.ID, Name: f.Name, ContentType: f.ContentType, Bytes: f.ByteCount}
}
