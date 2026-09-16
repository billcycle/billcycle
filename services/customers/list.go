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

package customers

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// The lists of customers there are besides those on the lists.
const (
	// StatusArchived is the archived customers, and only them.
	StatusArchived = "archived"
	// StatusOwing is the customers on the lists who owe: who have an
	// invoice sent and not void, until payments come.
	StatusOwing = "owing"
	// StatusOverdue is the customers on the lists with an invoice overdue
	// where the business is today.
	StatusOverdue = "overdue"
	// StatusAutopay is the customers on the lists whose autopay charges
	// their subscriptions' invoices: on, or paused waiting for another
	// method (models.Customer.AutopayCharges).
	StatusAutopay = "autopay"
)

// What a list's Autopay filter can choose, as it offers them: the customers
// whose autopay charges (on, or paused waiting for another method), or those
// whose autopay is off. A list without either is of both.
const (
	AutopayOn  = "on"
	AutopayOff = "off"
)

// The orders a list of customers comes in.
const (
	// SortName is by name, A to Z, whatever the case.
	SortName = "name"
	// SortBalance is what they owe, the most first, and of those who owe
	// the same, by name. Amounts are compared as numbers whatever their
	// currency, as nothing is converted.
	SortBalance = "balance"
	// SortNewest is the customers added last first.
	SortNewest = "newest"
)

// owed is what a customer owes, for the database to order by: what is left
// to pay of their open invoices, nothing when they have none. It is only
// ordered by, never read, as its type is a different one on each engine.
const owed = "(SELECT COALESCE(SUM(invoices.total - invoices.amount_paid), 0) FROM invoices " +
	"WHERE invoices.customer_id = customers.id AND invoices.status = '" + models.InvoiceDue + "')"

// leftToPay is what an open invoice is owed, as the column it is read into:
// its total, less what payments have paid of it.
const leftToPay = "total - amount_paid AS total"

// ListOptions say which customers a list is of, and in what order.
type ListOptions struct {
	// Status is StatusArchived for the archived customers, StatusOwing or
	// StatusOverdue for those on the lists who owe or are late, or "" for
	// every customer on the lists.
	Status string
	// Query is found in the name, the contact, the email or the phone.
	Query string
	// Portal is how far their people have come into the portal: one of
	// the models.Portal standings, or "" for any.
	Portal string
	// Autopay is AutopayOn or AutopayOff, or "" for either.
	Autopay string
	// Sort is SortName, SortBalance or SortNewest; "" is by balance on the
	// Owing and Overdue tabs, which are for chasing what is owed, and by
	// name on the others.
	Sort          string
	Limit, Offset int
}

// listed is the customers a list with options o holds, whatever its page,
// read through from (the database, or a transaction), and the order they
// come in.
func (s *Service) listed(from *gorm.DB, o ListOptions) (*gorm.DB, string, error) {
	q, err := s.ofStatus(from.Model(&models.Customer{}), o.Status)
	if err != nil {
		return nil, "", err
	}
	q = searching(q, strings.TrimSpace(o.Query))
	// How far a customer has come into the portal is how far their people
	// have (models.PortalStanding): any of them having visited, or else any
	// having been sent a way in.
	const (
		visited = "EXISTS (SELECT 1 FROM customer_people WHERE customer_people.customer_id = customers.id " +
			"AND customer_people.visited_at IS NOT NULL)"
		invited = "EXISTS (SELECT 1 FROM customer_people WHERE customer_people.customer_id = customers.id " +
			"AND customer_people.invited_at IS NOT NULL)"
	)
	switch o.Portal {
	case "":
	case models.PortalVisited:
		q = q.Where(visited)
	case models.PortalInvited:
		q = q.Where("NOT " + visited + " AND " + invited)
	case models.PortalNever:
		q = q.Where("NOT " + visited + " AND NOT " + invited)
	default:
		return nil, "", apierr.Validation("There is no portal use %q: it is visited, invited or never, or left out for any.", o.Portal)
	}
	switch o.Autopay {
	case "":
	case AutopayOn:
		q = q.Where("autopay IN ?", charging)
	case AutopayOff:
		q = q.Where("autopay NOT IN ?", charging)
	default:
		return nil, "", apierr.Validation("There is no autopay filter %q: it is %s or %s, or left out for either.",
			o.Autopay, AutopayOn, AutopayOff)
	}
	sort := o.Sort
	switch sort {
	case "":
		sort = SortName
		if o.Status == StatusOwing || o.Status == StatusOverdue {
			sort = SortBalance
		}
	case SortName, SortBalance, SortNewest:
	default:
		return nil, "", apierr.Validation("Customers are sorted by name, by balance or newest first, not %q.", o.Sort)
	}
	// A session from here, so that each read starts from the conditions
	// rather than from what another left.
	return q.Session(&gorm.Session{}), sort, nil
}

// ofStatus narrows q to the customers of a tab of the list.
func (s *Service) ofStatus(q *gorm.DB, status string) (*gorm.DB, error) {
	const open = "EXISTS (SELECT 1 FROM invoices WHERE invoices.customer_id = customers.id AND invoices.status = ?"
	switch status {
	case "":
		return q.Where("archived_at IS NULL"), nil
	case StatusArchived:
		return q.Where("archived_at IS NOT NULL"), nil
	case StatusOwing:
		return q.Where("archived_at IS NULL").Where(open+")", models.InvoiceDue), nil
	case StatusOverdue:
		return q.Where("archived_at IS NULL").Where(open+" AND invoices.due_on < ?)", models.InvoiceDue, s.today(s.now())), nil
	case StatusAutopay:
		return q.Where("archived_at IS NULL").Where("autopay IN ?", charging), nil
	}
	return nil, apierr.Validation("There is no status %q: it is owing, overdue, autopay or archived, or left out "+
		"for the customers on the lists.", status)
}

// charging are the states of a customer's autopay in which it charges their
// subscriptions' invoices, as models.Customer.AutopayCharges has them.
var charging = []string{models.AutopayOn, models.AutopayPaused}

// List is a page of customers, and how many there are in all with the same
// options.
func (s *Service) List(ctx context.Context, o ListOptions) ([]models.Customer, int64, error) {
	q, sort, err := s.listed(s.db.WithContext(ctx), o)
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count the customers: %w", err)
	}
	switch sort {
	case SortNewest:
		q = q.Order("created_at DESC").Order("id DESC")
	case SortBalance:
		q = q.Order(owed + " DESC").Order("name_key").Order("id")
	default:
		q = q.Order("name_key").Order("id")
	}
	var out []models.Customer
	if err := q.Limit(o.Limit).Offset(o.Offset).Find(&out).Error; err != nil {
		return nil, 0, fmt.Errorf("list the customers: %w", err)
	}
	return out, total, nil
}

// Counts are how many customers each tab of the list holds.
type Counts struct {
	// All are the customers on the lists; Owing and Overdue those of them
	// who owe and who are late; Autopay those whose autopay charges;
	// Archived those off the lists.
	All, Owing, Overdue, Autopay, Archived int64
}

// Counts counts the customers for the tabs of the list.
func (s *Service) Counts(ctx context.Context) (Counts, error) {
	var c Counts
	for _, tab := range []struct {
		status, who string
		n           *int64
	}{
		{"", "customers", &c.All}, {StatusOwing, "customers who owe", &c.Owing},
		{StatusOverdue, "customers overdue", &c.Overdue}, {StatusAutopay, "customers on autopay", &c.Autopay},
		{StatusArchived, "archived customers", &c.Archived},
	} {
		q, _ := s.ofStatus(s.db.WithContext(ctx).Model(&models.Customer{}), tab.status)
		if err := q.Count(tab.n).Error; err != nil {
			return Counts{}, fmt.Errorf("count the %s: %w", tab.who, err)
		}
	}
	return c, nil
}

// Total is how many customers BillCycle holds, on the lists or archived.
// Until there is one, Home's first day asks for them to be brought in.
func (s *Service) Total(ctx context.Context) (int64, error) {
	var n int64
	if err := s.db.WithContext(ctx).Model(&models.Customer{}).Count(&n).Error; err != nil {
		return 0, fmt.Errorf("count the customers: %w", err)
	}
	return n, nil
}

// PortalUse is how far into the portal the customers on the lists have
// come, counted per customer from its people (models.PortalStanding):
// Visited, any of them having signed in; Invited, none having signed in but
// any having been sent a way in; Never, neither. An archived customer, who
// cannot sign in, is in none.
type PortalUse struct {
	Visited, Invited, Never int64
}

// PortalUse counts the customers on the lists by how far into the portal
// they have come, which Settings › Customer portal says under Signing in:
// each count is the list's own, as its filter by portal use has it, so that
// See customers finds as many.
func (s *Service) PortalUse(ctx context.Context) (PortalUse, error) {
	var u PortalUse
	for _, by := range []struct {
		standing, who string
		n             *int64
	}{
		{models.PortalVisited, "who signed in to the portal", &u.Visited},
		{models.PortalInvited, "invited to the portal", &u.Invited},
		{models.PortalNever, "never invited to the portal", &u.Never},
	} {
		q, _, _ := s.listed(s.db.WithContext(ctx), ListOptions{Portal: by.standing})
		if err := q.Count(by.n).Error; err != nil {
			return PortalUse{}, fmt.Errorf("count the customers %s: %w", by.who, err)
		}
	}
	return u, nil
}

// Owed is what invoices come to in one currency, in its minor units.
type Owed struct {
	Currency string
	Total    int64
}

// Balance is what a customer owes, in each currency they owe it in, their
// own first, and how much of that is overdue; and Credit, the account credit
// they have in their own currency, which comes off their next invoice. A
// customer is billed in one currency, but one who chooses may have changed
// theirs since an invoice was sent, and nothing is converted.
type Balance struct {
	Owed, Overdue []Owed
	Credit        int64
}

// Balances reads what each customer of cs owes, and the account credit each
// has. One who owes nothing and has no credit is not in the answer. Each
// open invoice, and each payment holding credit, is read and added up here,
// rather than by the database, whose sums are a different type on each
// engine; a page of customers never owes on so many that it matters.
func (s *Service) Balances(ctx context.Context, cs []models.Customer) (map[uint64]Balance, error) {
	return s.BalancesIn(ctx, s.db, cs)
}

// BalancesIn is Balances read through q: an export of everything's
// transaction, which reads every record as one moment had them, so that
// what a customer owes agrees with the invoices read beside it.
func (s *Service) BalancesIn(ctx context.Context, q *gorm.DB, cs []models.Customer) (map[uint64]Balance, error) {
	out := map[uint64]Balance{}
	if len(cs) == 0 {
		return out, nil
	}
	own := make(map[uint64]string, len(cs))
	for _, c := range cs {
		own[c.ID] = c.Currency
	}
	var rows []struct {
		CustomerID uint64
		Currency   string
		Total      int64
		DueOn      string
	}
	ids := slices.Collect(maps.Keys(own))
	if err := q.WithContext(ctx).Model(&models.Invoice{}).Select("customer_id", "currency", leftToPay, "due_on").
		Where("status = ? AND customer_id IN ?", models.InvoiceDue, ids).
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("find what the customers owe: %w", err)
	}
	today := s.today(s.now())
	owing, late := map[uint64]map[string]int64{}, map[uint64]map[string]int64{}
	for _, r := range rows {
		add(owing, r.CustomerID, r.Currency, r.Total)
		if r.DueOn < today {
			add(late, r.CustomerID, r.Currency, r.Total)
		}
	}
	for id, sums := range owing {
		out[id] = Balance{Owed: inOrder(sums, own[id]), Overdue: inOrder(late[id], own[id])}
	}
	// What of a payment is marked to give back is not credit: it waits for a
	// refund to take it. What of a credit note no invoice has taken yet is
	// credit too.
	type holding struct {
		CustomerID uint64
		Currency   string
		Credit     int64
	}
	var held, notes []holding
	if err := q.WithContext(ctx).Model(&models.Payment{}).
		Select("customer_id", "currency", "unapplied - give_back AS credit").
		Where("customer_id IN ? AND status IN ? AND unapplied > give_back", ids, models.HoldingCredit).
		Scan(&held).Error; err != nil {
		return nil, fmt.Errorf("find the customers' account credit: %w", err)
	}
	if err := q.WithContext(ctx).Model(&models.CreditNote{}).Select("customer_id", "currency", "unused AS credit").
		Where("customer_id IN ? AND status = ? AND unused > 0", ids, models.CreditNoteOpen).
		Scan(&notes).Error; err != nil {
		return nil, fmt.Errorf("find the customers' credit notes: %w", err)
	}
	for _, h := range append(held, notes...) {
		// Credit in a currency the customer is no longer billed in comes
		// off none of their invoices, as nothing is converted.
		if h.Currency != own[h.CustomerID] {
			continue
		}
		b, ok := out[h.CustomerID]
		if !ok {
			b = Balance{Owed: []Owed{}, Overdue: []Owed{}}
		}
		b.Credit += h.Credit
		out[h.CustomerID] = b
	}
	return out, nil
}

// AutopayMethods are the saved cards and bank accounts the autopay of each of
// cs charges, by the customer's ID, as the list shows them: only customers
// whose autopay charges and has a method to charge are among them, one
// paused waiting for another method having none.
func (s *Service) AutopayMethods(ctx context.Context, cs []models.Customer) (map[uint64]models.PaymentMethod, error) {
	return s.AutopayMethodsIn(ctx, s.db, cs)
}

// AutopayMethodsIn is AutopayMethods read through q, as BalancesIn is.
func (s *Service) AutopayMethodsIn(ctx context.Context, q *gorm.DB, cs []models.Customer,
) (map[uint64]models.PaymentMethod, error) {
	whose := map[uint64]uint64{}
	for _, c := range cs {
		if c.AutopayCharges() && c.AutopayMethodID != nil {
			whose[*c.AutopayMethodID] = c.ID
		}
	}
	out := map[uint64]models.PaymentMethod{}
	if len(whose) == 0 {
		return out, nil
	}
	var found []models.PaymentMethod
	if err := q.WithContext(ctx).Where("id IN ?", slices.Sorted(maps.Keys(whose))).Find(&found).Error; err != nil {
		return nil, fmt.Errorf("read the methods autopay charges: %w", err)
	}
	for _, m := range found {
		out[whose[m.ID]] = m
	}
	return out, nil
}

// Retrying is the invoice autopay is retrying for a customer, as the list
// says it under the card it charges: how many of autopay's tries the bank
// declined, and the day of the next, "" when the retry days Settings ›
// Autopay & retries sets now leave none.
type Retrying struct {
	Tries int
	Next  string
}

// AutopayRetrying are the invoices autopay is retrying for those of cs whose
// autopay charges, by the customer's ID. Should it be retrying two of one
// customer's, it is the one it tries next, which is the one the list's line
// speaks of; one with no try left comes after one with a day.
func (s *Service) AutopayRetrying(ctx context.Context, cs []models.Customer) (map[uint64]Retrying, error) {
	var ids []uint64
	for _, c := range cs {
		if c.AutopayCharges() {
			ids = append(ids, c.ID)
		}
	}
	out := map[uint64]Retrying{}
	if len(ids) == 0 {
		return out, nil
	}
	var invs []models.Invoice
	if err := s.db.WithContext(ctx).Where("customer_id IN ? AND status = ? AND autopay_state = ?", ids,
		models.InvoiceDue, models.AutopayRetrying).Order("id").Find(&invs).Error; err != nil {
		return nil, fmt.Errorf("read the invoices autopay is retrying: %w", err)
	}
	retries := s.settings.Current().Autopay.Retries()
	for _, inv := range invs {
		r := Retrying{Tries: inv.AutopayTries}
		r.Next, _ = inv.NextAutopayTry(retries)
		if had, ok := out[inv.CustomerID]; !ok || r.Next != "" && (had.Next == "" || r.Next < had.Next) {
			out[inv.CustomerID] = r
		}
	}
	return out, nil
}

// add adds total in currency to what id owes in sums.
func add(sums map[uint64]map[string]int64, id uint64, currency string, total int64) {
	if sums[id] == nil {
		sums[id] = map[string]int64{}
	}
	sums[id][currency] += total
}

// inOrder is sums, first's currency first and the rest by their codes; empty,
// not nil, when there are none.
func inOrder(sums map[string]int64, first string) []Owed {
	out := make([]Owed, 0, len(sums))
	if total, ok := sums[first]; ok {
		out = append(out, Owed{Currency: first, Total: total})
	}
	for _, cur := range slices.Sorted(maps.Keys(sums)) {
		if cur != first {
			out = append(out, Owed{Currency: cur, Total: sums[cur]})
		}
	}
	return out
}

// Owed is what the customers a list with options o holds owe, every page of
// it, in each currency, the business's first: with no options, what the
// customers on the lists owe.
func (s *Service) Owed(ctx context.Context, o ListOptions) ([]Owed, error) {
	q, _, err := s.listed(s.db.WithContext(ctx), o)
	if err != nil {
		return nil, err
	}
	var rows []Owed
	if err := s.db.WithContext(ctx).Model(&models.Invoice{}).Select("currency", leftToPay).
		Where("status = ? AND customer_id IN (?)", models.InvoiceDue, q.Select("id")).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("find what the customers owe: %w", err)
	}
	sums := map[string]int64{}
	for _, r := range rows {
		sums[r.Currency] += r.Total
	}
	return inOrder(sums, s.settings.Current().General.Currency), nil
}

// InUse is how many customers on the lists are billed in each currency and
// written to in each language, for Settings › General to say beside each,
// and how many are on each payment terms, by their days, for Settings ›
// Invoices & quotes to say beside the terms new customers start with.
type InUse struct {
	Currencies map[string]int64
	Languages  map[string]int64
	Terms      map[int]int64
}

// InUse counts the customers on the lists by currency, by language and by
// terms.
func (s *Service) InUse(ctx context.Context) (InUse, error) {
	out := InUse{Currencies: map[string]int64{}, Languages: map[string]int64{}, Terms: map[int]int64{}}
	for _, by := range []struct {
		column string
		into   map[string]int64
	}{{"currency", out.Currencies}, {"language", out.Languages}} {
		var rows []struct {
			Code string
			N    int64
		}
		if err := s.db.WithContext(ctx).Model(&models.Customer{}).Select(by.column + " AS code, COUNT(*) AS n").
			Where("archived_at IS NULL").Group(by.column).Scan(&rows).Error; err != nil {
			return InUse{}, fmt.Errorf("count the customers by %s: %w", by.column, err)
		}
		for _, r := range rows {
			by.into[r.Code] = r.N
		}
	}
	var terms []struct {
		Days int
		N    int64
	}
	if err := s.db.WithContext(ctx).Model(&models.Customer{}).Select("terms_days AS days, COUNT(*) AS n").
		Where("archived_at IS NULL").Group("terms_days").Scan(&terms).Error; err != nil {
		return InUse{}, fmt.Errorf("count the customers by terms: %w", err)
	}
	for _, r := range terms {
		out.Terms[r.Days] = r.N
	}
	return out, nil
}

// Choices are what the customer form offers, as the settings stand.
type Choices struct {
	// Currencies are those a customer may be billed in: the business's
	// one, or those offered when customers choose (Choose), as Settings ›
	// General has it.
	Currencies []string
	Choose     bool
	// Currency, Language and TermsDays are what a new customer starts with.
	Currency  string
	Languages []string
	Language  string
	Terms     []int
	TermsDays int
	// Countries are the codes an address may have, and USRegions those a
	// US address's state is kept as.
	Countries []string
	USRegions []string
	// AskCertificate is whether an exempt customer's certificate number is
	// needed (Settings › Taxes).
	AskCertificate bool
	// RemindBefore and RemindAfter are when reminders go, as Settings › Late
	// fees sets them, which the form says beside the switch that leaves a
	// customer out of them: before the due date or not, and the days after
	// it, which are never nil.
	RemindBefore bool
	RemindAfter  []int
	// LateFee is the late fee's rule, which the form says beside the switch
	// that leaves a customer out of late fees; nil while they are off, when
	// the switch is not offered (Settings › Late fees).
	LateFee *models.SentLateFee
	// CardFee and PayPalFee are the processing fees Settings › Payments adds
	// to a payment online by card and from a PayPal account, which the form
	// says beside the switch that waives them for a customer: each nil while
	// that way is not offered online or costs nothing more, and while both
	// are, the switch is not offered.
	CardFee   *Fee
	PayPalFee *Fee
	// Invite is where the form's "Invite the contact to the portal when
	// saved" starts for a new customer (Settings › Customer portal).
	Invite bool
}

// Fee is a processing fee as the customer form says it: a percent of what is
// paid, and a fixed part more, in minor units of the customer's currency.
type Fee struct {
	Percent float64
	Fixed   int64
}

// AddsFees is whether Settings › Late fees adds late fees now: while it does
// not, whether a customer is left out of them changes nothing, and their page
// does not say it.
func (s *Service) AddsFees() bool { return s.settings.Current().LateFees.AddFees }

// AddsProcessingFees is whether Settings › Payments adds a processing fee to
// a payment online now, by card or from a PayPal account: while it does not,
// whether a customer's fees are waived changes nothing, and their page does
// not say it, as with late fees.
func (s *Service) AddsProcessingFees() bool {
	card, paypal := processingFees(s.settings.Current().Payments)
	return card != nil || paypal != nil
}

// processingFees are the processing fees p adds to a payment online by card
// and from a PayPal account (Choices.CardFee and PayPalFee): each while the
// way is offered and its fee is on, as paying online works it out.
func processingFees(p settings.Payments) (card, paypal *Fee) {
	if p.OfferCards && p.CardFee && (p.CardFeePercent > 0 || p.CardFeeFixed > 0) {
		card = &Fee{Percent: p.CardFeePercent, Fixed: int64(p.CardFeeFixed)}
	}
	if p.OfferPayPal && p.PayPalFee && (p.PayPalFeePercent > 0 || p.PayPalFeeFixed > 0) {
		paypal = &Fee{Percent: p.PayPalFeePercent, Fixed: int64(p.PayPalFeeFixed)}
	}
	return card, paypal
}

// Choices says what the customer form offers.
func (s *Service) Choices() Choices {
	v := s.settings.Current()
	g := v.General
	currencies := []string{g.Currency}
	if g.CustomersChoose {
		currencies = g.Offered()
	}
	card, paypal := processingFees(v.Payments)
	return Choices{
		Currencies: currencies, Choose: g.CustomersChoose, Currency: g.Currency,
		Languages: slices.Clone(settings.Languages), Language: g.Language,
		Terms: TermsOffered(), TermsDays: v.Invoicing.PaymentTerms,
		Countries: utils.Countries(), USRegions: utils.USRegions(),
		AskCertificate: v.Taxes.AskCertificate,
		RemindBefore:   v.LateFees.RemindBefore, RemindAfter: append([]int{}, v.LateFees.After()...),
		LateFee: v.LateFees.Rule(), CardFee: card, PayPalFee: paypal, Invite: v.Portal.Invite,
	}
}
