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

package payments

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// The periods a list covers, by the day each payment came in, as the page's
// When offers them. This year is the default. Each is worked out from the
// day it is where the business is, and a year or a quarter is the
// calendar's.
const (
	WhenThisYear    = "this-year"
	WhenLast30Days  = "last-30-days"
	WhenLastQuarter = "last-quarter"
	WhenAnyTime     = "any-time"
)

// ShowPending is the list of the bank payments still clearing, as the page's
// Clearing tab has it: those the bank has yet to confirm or return.
const ShowPending = "pending"

// ByHand is the Provider a list is narrowed to for the payments staff
// recorded, which came through no payment provider.
const ByHand = "by-hand"

// collected are the states of a payment whose money came in: one that
// succeeded, one some or all of which went back again since, and one the
// card holder's bank has disputed, whose money stays where it went until the
// bank decides.
var collected = []string{
	models.PaymentSucceeded, models.PaymentPartRefunded, models.PaymentRefunded, models.PaymentDisputed,
}

// listedMethods are the methods a list can be narrowed to, in the order its
// Method filter offers them, as drawn: the ways a payment comes online, then
// those staff record.
var listedMethods = append([]string{models.MethodCard, models.MethodBankAccount, models.MethodPayPal},
	models.MethodsByHand...)

// feeMethods are the methods a customer pays a processing fee on, in the
// order the figures name them: a bank payment never has one, and nor does
// one staff record.
var feeMethods = []string{models.MethodCard, models.MethodPayPal}

// ListOptions say which payments a list is of.
type ListOptions struct {
	// Show is ShowPending for the payments still clearing, or "" for every
	// payment.
	Show string
	// Query is found in the number, the reference, the provider's IDs for a
	// payment online (Stripe's payment or charge, PayPal's order or capture)
	// or the customer's name, or is the amount when it reads as one.
	Query string
	// Method is one of listedMethods, or "" for every payment.
	Method string
	// Provider is the name of the payment provider the payments came
	// through, ByHand for those staff recorded, or "" for every payment. It
	// is one of the providers this server has, or any other BillCycle
	// knows, so that an address made on a server with Stripe and PayPal
	// lists what came through them on one with the stand-ins, which is
	// nothing, rather than being refused.
	Provider string
	// When is one of the periods; "" is WhenThisYear.
	When string
	// Customer is the address name of the customer whose payments these are,
	// as their page lists them, or "" for everybody's.
	Customer      string
	Limit, Offset int
}

// Listed is a payment as a list shows it, with who it came from, and for one
// that failed, a bank payment the bank returned, why, in the provider's words
// for it, when it gave any.
type Listed struct {
	Payment  models.Payment
	Customer models.Customer
	Failure  string
}

// List is a page of payments, the latest received first, and how many there
// are in all with the same options.
func (s *Service) List(ctx context.Context, o ListOptions) ([]Listed, int64, error) {
	q, err := s.filtered(ctx, o)
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count the payments: %w", err)
	}
	var found []models.Payment
	if err := q.Select("payments.*").Order("payments.received_on DESC").Order("payments.id DESC").
		Limit(o.Limit).Offset(o.Offset).Find(&found).Error; err != nil {
		return nil, 0, fmt.Errorf("list the payments: %w", err)
	}
	out, err := s.withCustomers(ctx, found)
	if err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// filtered is the payments a list's tab, period, method and search leave, as
// a session: each statement made from it starts from these conditions rather
// than from what another left.
func (s *Service) filtered(ctx context.Context, o ListOptions) (*gorm.DB, error) {
	q := s.db.WithContext(ctx).Model(&models.Payment{}).Joins("JOIN customers ON customers.id = payments.customer_id")
	switch o.Show {
	case "":
	case ShowPending:
		q = q.Where("payments.status = ?", models.PaymentPending)
	default:
		return nil, apierr.Validation("There is no tab %q: it is %s, or none for every payment.", o.Show,
			ShowPending).WithDetails(map[string]any{"field": "show"})
	}
	from, err := s.since(o.When)
	if err != nil {
		return nil, err
	}
	// What is still clearing is listed however long ago it started, as the
	// bank has yet to answer for any of it: the period narrows every other
	// list.
	if from[0] != "" && o.Show != ShowPending {
		q = q.Where("payments.received_on >= ?", from[0])
	}
	if from[1] != "" && o.Show != ShowPending {
		q = q.Where("payments.received_on <= ?", from[1])
	}
	if o.Method != "" {
		if !slices.Contains(listedMethods, o.Method) {
			return nil, apierr.Validation("There is no method %q: it is %s.", o.Method,
				strings.Join(listedMethods, ", ")).WithDetails(map[string]any{"field": "method"})
		}
		q = q.Where("payments.method = ?", o.Method)
	}
	switch names := s.listedProviders(); {
	case o.Provider == "":
	case o.Provider == ByHand:
		q = q.Where("payments.provider = ''")
	case slices.Contains(names, o.Provider):
		q = q.Where("payments.provider = ?", o.Provider)
	default:
		return nil, apierr.Validation("There is no provider %q: it is %s, or %s for the payments recorded by hand.",
			o.Provider, strings.Join(names, ", "), ByHand).WithDetails(map[string]any{"field": "provider"})
	}
	if o.Customer != "" {
		q = q.Where("customers.slug = ?", o.Customer)
	}
	if text := strings.TrimSpace(o.Query); text != "" {
		q = q.Where(s.matching(text, slices.Concat(referenced, []string{"customers.name"})...).
			Or("payments.id IN (?)", s.towards(text)))
	}
	return q.Session(&gorm.Session{}), nil
}

// listedProviders are the payment providers a list can be narrowed to: this
// server's, the card provider's first, then any other BillCycle knows, by
// name.
func (s *Service) listedProviders() []string {
	out := s.ProviderNames()
	for _, name := range slices.Sorted(maps.Keys(providerNames)) {
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// referenced are the columns a payment is found by what names it, as a list
// and the search box search them: its number, the reference staff wrote with
// it (a check's number, a bank's), and the provider's IDs for one paid
// online, which staff copy from Stripe's dashboard or PayPal's, or from an
// email the provider sent, to find what BillCycle made of it.
var referenced = []string{
	"payments.number", "payments.reference", "payments.provider_payment", "payments.provider_charge",
}

// towards is the payments towards an invoice whose number holds text, as the
// IDs a statement asks about, so that the number of the invoice a payment paid
// finds the payment: it is often all the person looking has to go on.
func (s *Service) towards(text string) *gorm.DB {
	return db.Search(s.db.Session(&gorm.Session{NewDB: true}).Model(&models.PaymentAllocation{}).
		Select("payment_allocations.payment_id").
		Joins("JOIN invoices ON invoices.id = payment_allocations.invoice_id"), text, "invoices.number")
}

// matching is the search for text: in the columns given (the list's are
// those a payment is referenced by and the customer's name), and, when text
// reads as an amount, an amount that much in the currency's minor units.
func (s *Service) matching(text string, columns ...string) *gorm.DB {
	// A statement of its own, so the group holds only the search, which
	// narrows the list rather than widening it.
	match := db.Search(s.db.Session(&gorm.Session{NewDB: true}), text, columns...)
	whole, cents, ok := amountOf(text)
	if !ok {
		return match
	}
	var none, some []string
	for _, c := range utils.Currencies() {
		if utils.CurrencyPlaces(c) == 0 {
			none = append(none, c)
		} else {
			some = append(some, c)
		}
	}
	match = match.Or("(payments.currency IN ? AND payments.amount = ?)", some, whole*100+cents)
	if cents == 0 {
		match = match.Or("(payments.currency IN ? AND payments.amount = ?)", none, whole)
	}
	return match
}

// typedAmount is an amount as an English reader types one: digits, with
// commas between the thousands or none, and up to two places after a point,
// after the currency's sign or not.
var typedAmount = regexp.MustCompile(`^[$€£¥]?(\d{1,3}(?:,\d{3})+|\d+)(?:\.(\d{1,2}))?$`)

// amountOf reads text as an amount: its whole units and its hundredths. An
// amount past what a payment can be is not one.
func amountOf(text string) (whole, cents int64, ok bool) {
	m := typedAmount.FindStringSubmatch(strings.ReplaceAll(text, " ", ""))
	if m == nil {
		return 0, 0, false
	}
	whole, err := strconv.ParseInt(strings.ReplaceAll(m[1], ",", ""), 10, 64)
	if err != nil || whole > maxAmount/100 {
		return 0, 0, false
	}
	if m[2] != "" {
		cents, _ = strconv.ParseInt((m[2] + "0")[:2], 10, 64)
	}
	return whole, cents, true
}

// since is the first and last day, as 2006-01-02, of the period when names;
// an empty end is open.
func (s *Service) since(when string) ([2]string, error) {
	today, _ := time.Parse(time.DateOnly, s.Today())
	y, m, _ := today.Date()
	day := func(t time.Time) string { return t.Format(time.DateOnly) }
	switch when {
	case "", WhenThisYear:
		return [2]string{day(time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC)), day(time.Date(y, 12, 31, 0, 0, 0, 0, time.UTC))}, nil
	case WhenLast30Days:
		return [2]string{day(today.AddDate(0, 0, -29)), ""}, nil
	case WhenLastQuarter:
		start := time.Date(y, m-(m-1)%3, 1, 0, 0, 0, 0, time.UTC).AddDate(0, -3, 0)
		return [2]string{day(start), day(start.AddDate(0, 3, -1))}, nil
	case WhenAnyTime:
		return [2]string{}, nil
	}
	return [2]string{}, apierr.Validation("There is no period %q: it is %s.", when,
		strings.Join([]string{WhenThisYear, WhenLast30Days, WhenLastQuarter, WhenAnyTime}, ", ")).
		WithDetails(map[string]any{"field": "when"})
}

// withCustomers is each payment with its customer, and why each that failed
// did.
func (s *Service) withCustomers(ctx context.Context, ps []models.Payment) ([]Listed, error) {
	out := make([]Listed, 0, len(ps))
	if len(ps) == 0 {
		return out, nil
	}
	ids := make([]uint64, 0, len(ps))
	for _, p := range ps {
		ids = append(ids, p.CustomerID)
	}
	var found []models.Customer
	if err := s.db.WithContext(ctx).Where("id IN ?", ids).Find(&found).Error; err != nil {
		return nil, fmt.Errorf("find the payments' customers: %w", err)
	}
	byID := make(map[uint64]models.Customer, len(found))
	for _, c := range found {
		byID[c.ID] = c
	}
	why, err := failures(ctx, s.db, ps)
	if err != nil {
		return nil, err
	}
	for _, p := range ps {
		out = append(out, Listed{Payment: p, Customer: byID[p.CustomerID], Failure: why[p.ID]})
	}
	return out, nil
}

// failures is why each payment of ps that failed did, by its ID, in the
// provider's words for it, read through tx: a bank payment the bank returned
// keeps them on the try it was paid by, as a card declined does. A payment
// that did not fail, and one whose bank gave no words, has none.
func failures(ctx context.Context, tx *gorm.DB, ps []models.Payment) (map[uint64]string, error) {
	ids := make([]uint64, 0, len(ps))
	for _, p := range ps {
		if p.Status == models.PaymentFailed {
			ids = append(ids, p.ID)
		}
	}
	out := make(map[uint64]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var tries []models.PaymentTry
	if err := tx.WithContext(ctx).Select("payment_id", "failure_message").
		Where("payment_id IN ? AND failure_message <> ''", ids).Find(&tries).Error; err != nil {
		return nil, fmt.Errorf("find why the payments failed: %w", err)
	}
	for _, t := range tries {
		out[*t.PaymentID] = t.FailureMessage
	}
	return out, nil
}

// Sum is what payments come to in one currency.
type Sum struct {
	Currency string
	Amount   int64
}

// Figures are what a list of payments says above it, whatever its filters
// but whose payments they are: how many payments came in this year and what
// they brought in, the processing fees paid on top of them and what the
// payment providers kept of them, what came in over the last 30 days, today
// among them, and in how many payments, and what is still clearing. Amounts
// are what went to invoices: a processing fee is the customer's on top, and
// never counted as collected.
//
// Money counts on the day it came in, which for a bank payment is the day it
// cleared, not the day it started, as its receipt is dated and the invoices
// it paid were paid; until then it is clearing, and counts as nothing
// collected.
type Figures struct {
	// ThisYear is how many payments were received this year, by the day each
	// started, as the list's This year has them, but for those the bank
	// returned. ThisYearAutopay is how many of them autopay made, and
	// ThisYearByHand how many staff recorded, which a customer's Payments
	// tab says under the count: all by autopay, or online and recorded.
	ThisYear        int64
	ThisYearAutopay int64
	ThisYearByHand  int64
	// Paid is what came in this year, in each currency.
	Paid []Sum
	// Fees are the processing fees customers paid on top this year, in each
	// currency, and FeesBy what they paid on each method that has one, card
	// then PayPal. Kept is what the payment providers kept of this year's
	// payments as their own fees, in the currency each kept it in, never
	// converted, and KeptBy what each provider kept: this server's, the card
	// provider's first, there even at nothing, then any other that kept
	// some, by name. Both count as Paid does, whatever went back since,
	// as a provider keeps its fee on a refund; a payment whose provider has
	// yet to say what it kept counts for nothing, and one that came through
	// no provider here, as one imported, counts for nothing in either.
	Fees      []Sum
	FeesBy    []MethodSums
	Kept      []Sum
	KeptBy    []ProviderSums
	Collected []Sum
	// CollectedCount is how many payments the 30 days' sums are of.
	CollectedCount int64
	// Clearing is what the bank payments still clearing are for, in each
	// currency, however long ago each started, and ClearingCount how many
	// there are, as the Clearing tab counts them.
	Clearing      []Sum
	ClearingCount int64
	// Refunds is how many refunds there have been of the payments, ever, and
	// how many of the payments have money marked to give back, as the
	// Refunds tab counts what it lists.
	Refunds int64
	// Failed is how many of autopay's tries the bank declined, ever, as the
	// Failed tab counts what it lists. A failed try moves no money, so it is
	// no payment, and counts in none of the rest.
	Failed int64
}

// MethodSums is what payments made with one method came to, in each
// currency.
type MethodSums struct {
	Method string
	Sums   []Sum
}

// ProviderSums is what one payment provider kept, in each currency.
type ProviderSums struct {
	Provider string
	Sums     []Sum
}

// feeRow is a fee as the figures add it up: the way its payment came, a
// method or a provider, and what it was, in its currency.
type feeRow struct {
	Way      string
	Currency string
	Amount   int64
}

// byWay is what rows come to in each currency by the way each came, and
// what they all come to.
func byWay(rows []feeRow) (map[string]map[string]int64, map[string]int64) {
	by, all := map[string]map[string]int64{}, map[string]int64{}
	for _, r := range rows {
		if by[r.Way] == nil {
			by[r.Way] = map[string]int64{}
		}
		by[r.Way][r.Currency] += r.Amount
		all[r.Currency] += r.Amount
	}
	return by, all
}

// counted is a payment as the figures add it up.
type counted struct {
	Currency string
	Amount   int64
}

// came is a payment as the figures count it: the way it came, and whether
// autopay made it.
type came struct {
	Method  string
	Autopay bool
}

// added is what rows come to in each currency.
func added(rows []counted) map[string]int64 {
	out := map[string]int64{}
	for _, r := range rows {
		out[r.Currency] += r.Amount
	}
	return out
}

// Figures works out the figures, of the customer whose address name is
// customer, as their page shows them, or of everybody's for "". Each sum is
// in that customer's own currency first, or the business's, there even at
// nothing. Each payment's currency and amount are read and added up here,
// rather than by the database, whose sums are a different type on each
// engine.
func (s *Service) Figures(ctx context.Context, customer string) (Figures, error) {
	var out Figures
	first := s.settings.Current().General.Currency
	whose := func() *gorm.DB {
		q := s.db.WithContext(ctx).Model(&models.Payment{})
		if customer != "" {
			q = q.Joins("JOIN customers ON customers.id = payments.customer_id").Where("customers.slug = ?", customer)
		}
		return q
	}
	if customer != "" {
		var theirs []string
		if err := s.db.WithContext(ctx).Model(&models.Customer{}).Where("slug = ?", customer).
			Limit(1).Pluck("currency", &theirs).Error; err != nil {
			return Figures{}, fmt.Errorf("find the customer's currency: %w", err)
		}
		if len(theirs) > 0 {
			first = theirs[0]
		}
	}
	year, _ := s.since(WhenThisYear)
	// The year's payments are read rather than counted by the database, as
	// how each came is counted too: a customer's year is a few rows, and
	// everybody's is read once a page, as what came in is below.
	var ways []came
	if err := whose().Select("payments.method", "payments.autopay").
		Where("payments.status <> ? AND payments.received_on >= ? AND payments.received_on <= ?",
			models.PaymentFailed, year[0], year[1]).Find(&ways).Error; err != nil {
		return Figures{}, fmt.Errorf("count this year's payments: %w", err)
	}
	out.ThisYear = int64(len(ways))
	for _, w := range ways {
		if w.Autopay {
			out.ThisYearAutopay++
		}
		if slices.Contains(models.MethodsByHand, w.Method) {
			out.ThisYearByHand++
		}
	}
	var rows []counted
	if err := whose().Select("payments.currency", "payments.amount").
		Where("payments.status IN ? AND "+inOn+" >= ? AND "+inOn+" <= ?", collected, year[0], year[1]).
		Find(&rows).Error; err != nil {
		return Figures{}, fmt.Errorf("find what came in this year: %w", err)
	}
	out.Paid = inOrder(added(rows), first)
	if err := s.fees(whose, year, first, &out); err != nil {
		return Figures{}, err
	}
	month, _ := s.since(WhenLast30Days)
	rows = nil
	if err := whose().Select("payments.currency", "payments.amount").
		Where("payments.status IN ? AND "+inOn+" >= ?", collected, month[0]).Find(&rows).Error; err != nil {
		return Figures{}, fmt.Errorf("find the last 30 days' payments: %w", err)
	}
	out.CollectedCount = int64(len(rows))
	out.Collected = inOrder(added(rows), first)
	rows = nil
	if err := whose().Select("payments.currency", "payments.amount").
		Where("payments.status = ?", models.PaymentPending).Find(&rows).Error; err != nil {
		return Figures{}, fmt.Errorf("find the payments clearing: %w", err)
	}
	out.ClearingCount = int64(len(rows))
	out.Clearing = inOrder(added(rows), first)
	refunds := s.db.WithContext(ctx).Model(&models.Refund{}).Joins("JOIN payments ON payments.id = refunds.payment_id").
		Scopes(standingRefunds)
	if customer != "" {
		refunds = refunds.Joins("JOIN customers ON customers.id = payments.customer_id").
			Where("customers.slug = ?", customer)
	}
	if err := refunds.Count(&out.Refunds).Error; err != nil {
		return Figures{}, fmt.Errorf("count the payments' refunds: %w", err)
	}
	var marked int64
	if err := whose().Scopes(toGiveBack).Count(&marked).Error; err != nil {
		return Figures{}, fmt.Errorf("count the money to give back: %w", err)
	}
	out.Refunds += marked
	tries := s.db.WithContext(ctx).Model(&models.PaymentTry{}).Scopes(declinedTries)
	if customer != "" {
		tries = tries.Joins("JOIN customers ON customers.id = payment_tries.customer_id").
			Where("customers.slug = ?", customer)
	}
	if err := tries.Count(&out.Failed).Error; err != nil {
		return Figures{}, fmt.Errorf("count autopay's failed tries: %w", err)
	}
	return out, nil
}

// fees works out the figures' processing fees and what the providers kept,
// of the payments whose() are, that came in over year, each sum in first
// first. A fee of nothing adds nothing, and is left out, so that a currency
// is named only where there is some. Only the payments that came through a
// provider count, as the reports count them: one imported from another
// BillCycle came through none here, and carries its fees for its own page,
// which no provider could be named beside.
func (s *Service) fees(whose func() *gorm.DB, year [2]string, first string, out *Figures) error {
	in := "payments.provider <> '' AND payments.status IN ? AND " + inOn + " >= ? AND " + inOn + " <= ?"
	var rows []feeRow
	if err := whose().Select("payments.method AS way, payments.currency AS currency, payments.fee AS amount").
		Where(in+" AND payments.method IN ? AND payments.fee <> 0", collected, year[0], year[1], feeMethods).
		Scan(&rows).Error; err != nil {
		return fmt.Errorf("find this year's processing fees: %w", err)
	}
	by, all := byWay(rows)
	out.Fees = inOrder(all, first)
	for _, m := range feeMethods {
		out.FeesBy = append(out.FeesBy, MethodSums{Method: m, Sums: inOrder(by[m], first)})
	}
	rows = nil
	if err := whose().Select("payments.provider AS way, payments.provider_fee_currency AS currency, "+
		"payments.provider_fee AS amount").Where(in+" AND payments.provider_fee <> 0", collected, year[0], year[1]).
		Scan(&rows).Error; err != nil {
		return fmt.Errorf("find what the providers kept this year: %w", err)
	}
	by, all = byWay(rows)
	out.Kept = inOrder(all, first)
	names := s.ProviderNames()
	for _, name := range slices.Sorted(maps.Keys(by)) {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	for _, name := range names {
		out.KeptBy = append(out.KeptBy, ProviderSums{Provider: name, Sums: inOrder(by[name], first)})
	}
	return nil
}

// ThroughThisYear is how many payments came through the payment provider
// named this year, counted as Figures counts ThisYear: what Settings ›
// Payments says under the provider's name once it is connected.
func (s *Service) ThroughThisYear(ctx context.Context, provider string) (int64, error) {
	year, _ := s.since(WhenThisYear)
	var n int64
	if err := s.db.WithContext(ctx).Model(&models.Payment{}).
		Where("provider = ? AND status <> ? AND received_on >= ? AND received_on <= ?",
			provider, models.PaymentFailed, year[0], year[1]).Count(&n).Error; err != nil {
		return 0, fmt.Errorf("count this year's payments through %s: %w", provider, err)
	}
	return n, nil
}

// Received is a payment's money as figures add it up by the day: the day it
// came in, which for a bank payment is the day it cleared, and what went to
// invoices, in its currency.
type Received struct {
	ReceivedOn string
	Currency   string
	Amount     int64
}

// Received is the money that came in from from to to, both days as
// 2006-01-02 and both included, a payment at a time, the earliest first: what
// admin's home adds up by month and over the last 30 days. A bank payment
// still clearing has brought nothing in yet.
func (s *Service) Received(ctx context.Context, from, to string) ([]Received, error) {
	out := []Received{}
	if err := s.db.WithContext(ctx).Model(&models.Payment{}).
		Select(inOn+" AS received_on, payments.currency, payments.amount").
		Where("payments.status IN ? AND "+inOn+" >= ? AND "+inOn+" <= ?", collected, from, to).
		Order(inOn).Order("payments.id").Scan(&out).Error; err != nil {
		return nil, fmt.Errorf("find the money received: %w", err)
	}
	return out, nil
}

// CameIn is a payment whose money came in, as the reports add it up: the
// day it came in, which for a bank payment is the day it cleared, what went
// to invoices and the processing fee on top, in its currency; whose it is;
// how it came, through which provider and with which card, and whether
// autopay charged it; what the provider kept of it as its own fee, in the
// currency it kept it in, nil until the provider says; and what it kept
// for the payment's disputes, in theirs, nil for a payment never disputed
// at a cost.
type CameIn struct {
	ID                  uint64
	CustomerID          uint64
	CameOn              string
	Currency            string
	Amount              int64
	Fee                 int64
	Method              string
	Provider            string
	CardBrand           string
	Autopay             bool
	ProviderFee         *int64
	ProviderFeeCurrency string
	DisputeFee          *int64
	DisputeFeeCurrency  string
}

// CameIn is every payment whose money came in from from to to, both days as
// 2006-01-02 and both included, the earliest first: the payments Received
// counts, with how each came, for the reports of methods and fees.
func (s *Service) CameIn(ctx context.Context, from, to string) ([]CameIn, error) {
	out := []CameIn{}
	if err := s.db.WithContext(ctx).Model(&models.Payment{}).
		Select("payments.id, payments.customer_id, "+inOn+" AS came_on, payments.currency, payments.amount, "+
			"payments.fee, payments.method, payments.provider, payments.card_brand, payments.autopay, "+
			"payments.provider_fee, payments.provider_fee_currency, payments.dispute_fee, payments.dispute_fee_currency").
		Where("payments.status IN ? AND "+inOn+" >= ? AND "+inOn+" <= ?", collected, from, to).
		Order(inOn).Order("payments.id").Scan(&out).Error; err != nil {
		return nil, fmt.Errorf("find how the money came in: %w", err)
	}
	return out, nil
}

// inOrder is sums in each currency, first's first and the rest by code.
// first is there even at nothing, so that the figure always has an amount
// to show, in the business's own currency.
func inOrder(sums map[string]int64, first string) []Sum {
	out := make([]Sum, 0, len(sums)+1)
	out = append(out, Sum{Currency: first, Amount: sums[first]})
	for _, cur := range slices.Sorted(maps.Keys(sums)) {
		if cur != first {
			out = append(out, Sum{Currency: cur, Amount: sums[cur]})
		}
	}
	return out
}
