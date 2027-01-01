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

package reports

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/utils"
)

// Taxes are Settings › Taxes as it stands (taxes.Service): the places tax is
// charged in, with their taxes' rates today and their towns', and the named
// rates.
type Taxes interface {
	Page(ctx context.Context) (taxes.Page, error)
}

// Tax is the tax collected over a period, in one currency.
//
// An invoice's tax counts when it is paid, or when it is issued, as Settings ›
// Taxes says (Counts). Paid, it is collected once the invoice is paid in full,
// on the day the last of it came in, and until then it is still to collect,
// however much of it was paid; the tax on a late fee standing on it counts
// with the invoice's own. Issued, it counts on the day the invoice is dated,
// paid or not, and a late fee's on the day it was added, a void invoice
// having none. Either way a credit note gives back the tax on what it
// credits, so the tax of each issued in the period, void ones aside, comes
// off what was collected in it.
type Tax struct {
	Of
	// By is how Settings › Taxes charges tax now: "location", the rates
	// where each customer is, or "one_rate", the same everywhere.
	By string
	// Counts is when an invoice's tax counts now, one of settings.TaxCounts.
	Counts string
	// Collected is the tax of the invoices that count in the period, less
	// the credit notes'; Taxable is what it was on, and Sales what those
	// invoices billed before tax, less what the credit notes credited.
	// Counted is how many invoices there were, and Invoices how many of
	// them were taxed.
	Collected int64
	Taxable   int64
	Sales     int64
	Invoices  int
	Counted   int
	// ToCollect is the tax on the invoices owed now, whenever they are
	// dated.
	ToCollect int64
	// Rates are what was collected, and what is still to collect, at each
	// rate the invoices' own tax lines name. By location, each tax charged
	// now is listed, the places in the order Settings › Taxes lists them,
	// though nothing was collected there, a state's followed by its towns
	// that collected any, by name; then any other place's, then the named
	// rates'. With one rate everywhere, the default rate, the one charged
	// now, is listed likewise.
	Rates []Rate
	// Quarters are what each quarter of the period collected, by the day
	// the invoices counted and the credit notes were issued, the first
	// first.
	Quarters []Quarter
	// Regions and Named are how tax is worked out now, as Settings › Taxes
	// says: the places listed, with their taxes' rates today and their
	// towns', and the named rates, the default first.
	Regions []Region
	Named   []Named
	// EU is VAT in the European Union as it is charged now, nil when it is
	// not.
	EU *EU
	// Reversed are the customers who account for a tax themselves, by the
	// reverse charge, by place and by name. The rates count nothing of what
	// they were billed, as no tax was due on it; it is reported by itself,
	// with their numbers, which the European Union asks for in a list of its
	// own.
	Reversed []Reversed
	// Exempt are the customers billed in the currency who are marked exempt,
	// archived ones aside, by name, with what they were billed in the
	// period.
	Exempt []Exempt
}

// Rate is the tax at one rate, as an invoice's tax lines name it (Kind,
// Region, Town, Name, as models.InvoiceTax), its rate in thousandths of a
// percent: how many of the invoices that count in the period were taxed at it,
// what it was on, what it collected, and what it is still to collect. A tax
// of a listed place comes with the registration Settings › Taxes keeps for it,
// and VAT in the European Union with the number it is all charged under.
type Rate struct {
	Kind         string
	Region       string
	Town         string
	Name         string
	Rate         int
	Registration string
	Invoices     int
	Taxable      int64
	Collected    int64
	ToCollect    int64
}

// Quarter is what the invoices that count in one quarter, as 2006-Q1, and the
// credit notes issued in it come to: how many invoices there were, what they
// billed before tax, what of it was taxable, and the tax.
type Quarter struct {
	Quarter  string
	Invoices int
	Sales    int64
	Taxable  int64
	Tax      int64
}

// Region is a place tax is charged in: a US state, a region of another
// country, or a whole country (Region empty); each of its taxes by its name,
// which a state's has none of, at its rate today; and a state's towns' rates,
// in the order they were given, all in thousandths of a percent.
type Region struct {
	Country string
	Region  string
	Taxes   []Charge
	Locals  []Local
}

// EU is VAT in the European Union: the country whose VAT every customer there
// pays, at its rate today, or "" while each pays their own country's.
type EU struct {
	Country string
	Rate    int
}

// Charge is a tax of a place, at its rate today.
type Charge struct {
	Name string
	Rate int
}

// Local is a town's rate.
type Local struct {
	Town string
	Rate int
}

// Named is a named rate, of one rate everywhere.
type Named struct {
	Name    string
	Rate    int
	Default bool
}

// Reversed is a customer who accounts for a tax themselves, the one that a tax
// line of their invoices names (Region, and Tax its name), with the Tax ID
// that the invoices said they were under: how many of those that count in the
// period left it to them, and what it would have been charged on, less the
// credit notes issued in the period.
type Reversed struct {
	Slug     string
	Name     string
	TaxID    string
	Region   string
	Tax      string
	Invoices int
	Billed   int64
}

// Exempt is a customer marked exempt, with the number of their certificate
// as far as it was given, and how many invoices they were sent in the
// period and what those came to.
type Exempt struct {
	Slug        string
	Name        string
	Certificate string
	Invoices    int
	Billed      int64
}

// taxKey is a rate as the tax lines name it.
type taxKey struct {
	Kind, Region, Town, Name string
	Rate                     int
}

// taxLine is a tax line of an invoice or a credit note, Doc being its ID.
type taxLine struct {
	Doc                      uint64
	Kind, Region, Town, Name string
	Rate                     int
	Base, Amount             int64
}

// key is the rate l is at.
func (l taxLine) key() taxKey { return taxKey{l.Kind, l.Region, l.Town, l.Name, l.Rate} }

// leftTo is a tax left to a customer, and what it would have been charged on:
// by the invoice named, or by a late fee counted apart from it, which is no
// invoice more (invoices); or what a credit note of the customer named took
// off that.
type leftTo struct {
	invoice, customer uint64
	invoices          int
	region, tax       string
	base              int64
}

// sums is the tax added up for a period in a currency, before it is put in
// order for the page.
type sums struct {
	Tax
	rates    map[taxKey]*Rate
	quarters map[string]*Quarter
	left     []leftTo
}

// rate is what was collected at k, made when there is none.
func (s *sums) rate(k taxKey) *Rate {
	r := s.rates[k]
	if r == nil {
		r = &Rate{Kind: k.Kind, Region: k.Region, Town: k.Town, Name: k.Name, Rate: k.Rate}
		s.rates[k] = r
	}
	return r
}

// quarter is what was collected in the quarter day, as 2006-01-02, is in,
// made when there is none; what says the day is named, should it not read
// as one.
func (s *sums) quarter(day, what string) (*Quarter, error) {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return nil, fmt.Errorf("read the day %s: %w", what, err)
	}
	q := s.quarters[quarterOf(t)]
	if q == nil {
		q = &Quarter{Quarter: quarterOf(t)}
		s.quarters[q.Quarter] = q
	}
	return q, nil
}

// charged reports whether the state, the tax of a place or the named rate
// that k is a rate of charged anything, at that rate or another.
func (s *sums) charged(k taxKey) bool {
	for r := range s.rates {
		if r.Kind == k.Kind && r.Region == k.Region && r.Name == k.Name {
			return true
		}
	}
	return false
}

// Tax adds up the tax over the period named, in currency, as the Tax
// collected tab shows it.
func (s *Service) Tax(ctx context.Context, name, currency string) (Tax, error) {
	of, err := s.of(ctx, name, currency)
	if err != nil {
		return Tax{}, err
	}
	c, err := s.collect(ctx, of)
	if err != nil {
		return Tax{}, err
	}
	page, err := s.taxes.Page(ctx)
	if err != nil {
		return Tax{}, err
	}
	out := c.Tax
	out.Of, out.By, out.Counts = of, s.settings.Current().Taxes.By, s.settings.Current().Taxes.Counts
	out.Rates, out.Quarters, out.Regions, out.Named = []Rate{}, []Quarter{}, []Region{}, []Named{}
	for _, q := range of.Period.Quarters {
		at := Quarter{Quarter: q}
		if c.quarters[q] != nil {
			at = *c.quarters[q]
		}
		out.Quarters = append(out.Quarters, at)
	}

	// The way tax is charged now lists each rate it charges, though nothing
	// was collected at it, so that a place the business is registered in is
	// not missing from what it reports there.
	byLocation := out.By == "location"
	numbers := map[taxKey]string{}
	for _, r := range page.Regions {
		region := Region{Country: r.Country, Region: r.Region, Taxes: []Charge{}, Locals: []Local{}}
		for _, x := range r.Taxes {
			region.Taxes = append(region.Taxes, Charge{Name: x.Name, Rate: x.Rate})
			k := taxKey{Kind: taxes.KindState, Region: r.Region}
			if r.Country != "US" {
				k = taxKey{Kind: taxes.KindPlace, Region: taxes.PlaceCode(r.Country, r.Region), Name: x.Name}
			}
			numbers[k] = x.Registration
			k.Rate = x.Rate
			if byLocation && x.Rate > 0 && !c.charged(k) {
				c.rate(k)
			}
		}
		for _, l := range r.Locals {
			region.Locals = append(region.Locals, Local{Town: l.Town, Rate: l.Rate})
		}
		out.Regions = append(out.Regions, region)
	}
	charge := s.settings.Current().Taxes
	if charge.ChargesEUVAT() {
		out.EU = &EU{}
		// The country the business files its own VAT in is listed too, as
		// the places are.
		if home := page.EU.Country(charge.EUHome()); home != nil {
			k := taxKey{Kind: taxes.KindPlace, Region: home.Country, Name: taxes.VAT, Rate: home.Rate}
			if home.Rate > 0 && !c.charged(k) {
				c.rate(k)
			}
			if charge.EUCountryFor("") == home.Country {
				out.EU = &EU{Country: home.Country, Rate: home.Rate}
			}
		}
	}
	for _, n := range page.Rates {
		out.Named = append(out.Named, Named{Name: n.Name, Rate: n.Rate, Default: n.IsDefault})
		k := taxKey{Kind: taxes.KindRate, Name: n.Name, Rate: n.Rate}
		if !byLocation && n.IsDefault && n.Rate > 0 && !c.charged(k) {
			c.rate(k)
		}
	}

	// The places as Settings › Taxes lists them, a state followed by its
	// towns, then any other place's, then the named rates.
	listed := func(r *Rate) int {
		kind := r.Kind
		if kind == taxes.KindLocal {
			kind = taxes.KindState
		}
		if i := slices.IndexFunc(page.Regions, func(p taxes.Region) bool { return p.TaxedAs(kind, r.Region) }); i >= 0 {
			return i
		}
		return len(page.Regions)
	}
	named := func(r *Rate) int {
		if r.Kind == taxes.KindRate {
			return 1
		}
		return 0
	}
	kinds := []string{taxes.KindState, taxes.KindLocal, taxes.KindPlace}
	for _, r := range slices.SortedFunc(maps.Values(c.rates), func(a, b *Rate) int {
		return cmp.Or(cmp.Compare(named(a), named(b)), cmp.Compare(listed(a), listed(b)),
			cmp.Compare(a.Region, b.Region), cmp.Compare(slices.Index(kinds, a.Kind), slices.Index(kinds, b.Kind)),
			cmp.Compare(a.Town, b.Town), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Rate, b.Rate))
	}) {
		r.Registration = numbers[taxKey{Kind: r.Kind, Region: r.Region, Town: r.Town, Name: r.Name}]
		if charge.ChargesEUVAT() && r.Kind == taxes.KindPlace && page.EU.Country(r.Region) != nil {
			r.Registration = charge.EUNumber
		}
		out.Rates = append(out.Rates, *r)
	}

	if out.Reversed, err = s.reversed(ctx, c.left); err != nil {
		return Tax{}, err
	}
	if out.Exempt, err = s.exempt(ctx, of); err != nil {
		return Tax{}, err
	}
	return out, nil
}

// atOnce is how many rows are asked for by their IDs in one statement, which
// every engine takes.
const atOnce = 500

// reversed adds up, by customer, by the Tax ID they were billed under and by
// tax, what left says was left to them.
func (s *Service) reversed(ctx context.Context, left []leftTo) ([]Reversed, error) {
	invoices, who := map[uint64]models.Invoice{}, map[uint64]models.Customer{}
	for _, l := range left {
		if l.invoice != 0 {
			invoices[l.invoice] = models.Invoice{}
			continue
		}
		who[l.customer] = models.Customer{}
	}
	for ids := range slices.Chunk(slices.Collect(maps.Keys(invoices)), atOnce) {
		var found []models.Invoice
		if err := s.db.WithContext(ctx).Select("id", "customer_id", "sent_as").Where("id IN ?", ids).Find(&found).
			Error; err != nil {
			return nil, fmt.Errorf("find the Tax IDs the invoices said: %w", err)
		}
		for _, i := range found {
			invoices[i.ID], who[i.CustomerID] = i, models.Customer{}
		}
	}
	for ids := range slices.Chunk(slices.Collect(maps.Keys(who)), atOnce) {
		var found []models.Customer
		if err := s.db.WithContext(ctx).Select("id", "slug", "name", "tax_id").Where("id IN ?", ids).Find(&found).
			Error; err != nil {
			return nil, fmt.Errorf("find the customers who account for their tax: %w", err)
		}
		for _, c := range found {
			who[c.ID] = c
		}
	}
	type key struct {
		customer           uint64
		taxID, region, tax string
	}
	by := map[key]*Reversed{}
	for _, l := range left {
		// A credit note says the customer's Tax ID as it is now.
		c, taxID := who[l.customer], ""
		if i, ok := invoices[l.invoice]; ok {
			c = who[i.CustomerID]
			if i.SentAs != nil {
				taxID = i.SentAs.Customer.TaxID
			}
		}
		taxID = cmp.Or(taxID, c.TaxID)
		k := key{c.ID, taxID, l.region, l.tax}
		if by[k] == nil {
			by[k] = &Reversed{Slug: c.Slug, Name: c.Name, TaxID: taxID, Region: l.region, Tax: l.tax}
		}
		by[k].Invoices += l.invoices
		by[k].Billed += l.base
	}
	out := make([]Reversed, 0, len(by))
	for _, r := range slices.SortedFunc(maps.Values(by), func(a, b *Reversed) int {
		return cmp.Or(cmp.Compare(a.Region, b.Region), cmp.Compare(utils.FoldName(a.Name), utils.FoldName(b.Name)),
			cmp.Compare(a.Slug, b.Slug), cmp.Compare(a.TaxID, b.TaxID), cmp.Compare(a.Tax, b.Tax))
	}) {
		out = append(out, *r)
	}
	return out, nil
}

// count adds what was billed on day: an invoice (one invoice more), by its ID,
// for sales before tax, with its own tax lines and the late fees that count
// with it; or the fees that count by themselves on that day, with none.
func (s *sums) count(day string, invoice uint64, more int, sales int64, lines []taxLine, fees []models.LateFee) error {
	on := map[taxKey]*taxLine{}
	add := func(k taxKey, base, amount int64) {
		if on[k] == nil {
			on[k] = &taxLine{}
		}
		on[k].Base += base
		on[k].Amount += amount
	}
	for _, l := range lines {
		add(l.key(), l.Base, l.Amount)
	}
	for _, f := range fees {
		// A fee's own tax is on what it adds before its tax, which is what
		// it adds to what the invoice billed.
		net := f.Total - f.Tax
		sales += net
		for _, t := range f.Taxes {
			add(taxKey{t.Kind, t.Region, t.Town, t.Name, t.Rate}, net, t.Amount)
		}
	}
	var taxable, tax int64
	for k, t := range on {
		if t.Base == 0 && t.Amount == 0 {
			continue
		}
		if k.Kind == taxes.KindReverse {
			s.left = append(s.left, leftTo{invoice: invoice, invoices: more, region: k.Region, tax: k.Name, base: t.Base})
			continue
		}
		r := s.rate(k)
		r.Invoices += more
		r.Taxable += t.Base
		r.Collected += t.Amount
		// A state's rate and its town's are on the same lines, so what was
		// taxable is what the most was on, not what all were on.
		taxable = max(taxable, t.Base)
		tax += t.Amount
	}
	q, err := s.quarter(day, "an invoice counts")
	if err != nil {
		return err
	}
	q.Invoices += more
	s.Counted += more
	if taxable != 0 || tax != 0 {
		s.Invoices += more
	}
	q.Sales, q.Taxable, q.Tax = q.Sales+sales, q.Taxable+taxable, q.Tax+tax
	s.Sales, s.Taxable, s.Collected = s.Sales+sales, s.Taxable+taxable, s.Collected+tax
	return nil
}

// collect adds up the tax collected over of's period, in its currency, and
// the tax still to collect now.
func (s *Service) collect(ctx context.Context, of Of) (*sums, error) {
	p, cur := of.Period, of.Currency
	c := &sums{rates: map[taxKey]*Rate{}, quarters: map[string]*Quarter{}}
	issued := s.settings.Current().Taxes.Counts == settings.TaxCountsIssued
	// Each use of a selection is a statement of its own, as a chained one
	// would carry what is added to it into the others.
	invoices := func(statuses ...string) *gorm.DB {
		return s.db.WithContext(ctx).Model(&models.Invoice{}).Where("status IN ? AND currency = ?", statuses, cur)
	}
	billed := func() *gorm.DB { return invoices(models.InvoiceDue, models.InvoicePaid) }
	counted := func() *gorm.DB {
		if issued {
			return billed().Where("issued_on >= ? AND issued_on <= ?", p.From, p.To)
		}
		return invoices(models.InvoicePaid).Where("paid_on >= ? AND paid_on <= ?", p.From, p.To)
	}
	owed := func() *gorm.DB { return invoices(models.InvoiceDue) }
	credited := func() *gorm.DB {
		return s.db.WithContext(ctx).Model(&models.CreditNote{}).
			Where("status <> ? AND currency = ? AND issued_on >= ? AND issued_on <= ?", models.CreditNoteVoid, cur,
				p.From, p.To)
	}
	on := func(ids *gorm.DB) *gorm.DB { return s.db.WithContext(ctx).Where("invoice_id IN (?)", ids) }

	var found []struct {
		ID       uint64
		IssuedOn string
		PaidOn   string
		Subtotal int64
		Deposit  int64
	}
	if err := counted().Select("id, issued_on, paid_on, subtotal, deposit").Order("id").Scan(&found).Error; err != nil {
		return nil, fmt.Errorf("find the invoices that count: %w", err)
	}
	lines, err := s.taxLines(ctx, &models.InvoiceTax{}, "invoice_id", counted().Select("id"))
	if err != nil {
		return nil, err
	}
	// A late fee counts with its invoice once that is paid; by the day it was
	// issued, it is billed later than its invoice, maybe in another period.
	standing := on(counted().Select("id"))
	if issued {
		standing = on(billed().Select("id")).Where("added_on >= ? AND added_on <= ?", p.From, p.To)
	}
	fees, err := lateFees(standing)
	if err != nil {
		return nil, err
	}
	for _, i := range found {
		day, with := i.PaidOn, fees[i.ID]
		if issued {
			day, with = i.IssuedOn, nil
		}
		// What a deposit billed before is taken off, as it was billed with
		// no tax, and the tax on all of the work comes with the rest.
		if err := c.count(day, i.ID, 1, i.Subtotal-i.Deposit, lines[i.ID], with); err != nil {
			return nil, err
		}
	}
	if issued {
		for id, added := range fees {
			for _, f := range added {
				if err := c.count(f.AddedOn, id, 0, 0, nil, []models.LateFee{f}); err != nil {
					return nil, err
				}
			}
		}
	}

	var notes []struct {
		ID         uint64
		CustomerID uint64
		IssuedOn   string
		Amount     int64
	}
	if err := credited().Select("id, customer_id, issued_on, amount").Order("id").Scan(&notes).Error; err != nil {
		return nil, fmt.Errorf("find the credit notes issued: %w", err)
	}
	noteLines, err := s.taxLines(ctx, &models.CreditNoteTax{}, "credit_note_id", credited().Select("id"))
	if err != nil {
		return nil, err
	}
	for _, n := range notes {
		var taxable, tax int64
		for _, l := range noteLines[n.ID] {
			if l.Kind == taxes.KindReverse {
				c.left = append(c.left, leftTo{customer: n.CustomerID, region: l.Region, tax: l.Name, base: -l.Base})
				continue
			}
			r := c.rate(l.key())
			r.Taxable -= l.Base
			r.Collected -= l.Amount
			taxable = max(taxable, l.Base)
			tax += l.Amount
		}
		q, err := c.quarter(n.IssuedOn, "a credit note is dated")
		if err != nil {
			return nil, err
		}
		q.Sales, q.Taxable, q.Tax = q.Sales-n.Amount, q.Taxable-taxable, q.Tax-tax
		c.Sales, c.Taxable, c.Collected = c.Sales-n.Amount, c.Taxable-taxable, c.Collected-tax
	}

	owing, err := s.taxLines(ctx, &models.InvoiceTax{}, "invoice_id", owed().Select("id"))
	if err != nil {
		return nil, err
	}
	owingFees, err := lateFees(on(owed().Select("id")))
	if err != nil {
		return nil, err
	}
	toCollect := func(k taxKey, amount int64) {
		if amount != 0 {
			c.rate(k).ToCollect += amount
			c.ToCollect += amount
		}
	}
	for _, ls := range owing {
		for _, l := range ls {
			toCollect(l.key(), l.Amount)
		}
	}
	for _, fs := range owingFees {
		for _, f := range fs {
			for _, t := range f.Taxes {
				toCollect(taxKey{t.Kind, t.Region, t.Town, t.Name, t.Rate}, t.Amount)
			}
		}
	}
	return c, nil
}

// taxLines are the tax lines, of model, of the invoices or credit notes whose
// IDs ids selects, by the ID column names.
func (s *Service) taxLines(ctx context.Context, model any, column string, ids *gorm.DB) (map[uint64][]taxLine, error) {
	var lines []taxLine
	if err := s.db.WithContext(ctx).Model(model).Where(column+" IN (?)", ids).
		Select(column + " AS doc, kind, region, town, name, rate, base, amount").Order("id").Scan(&lines).
		Error; err != nil {
		return nil, fmt.Errorf("find the tax lines: %w", err)
	}
	out := map[uint64][]taxLine{}
	for _, l := range lines {
		out[l.Doc] = append(out[l.Doc], l)
	}
	return out, nil
}

// lateFees are the late fees standing, of those of selects, by invoice.
func lateFees(of *gorm.DB) (map[uint64][]models.LateFee, error) {
	var fees []models.LateFee
	if err := of.Where("removed_at IS NULL").Select("id", "invoice_id", "added_on", "tax", "taxes", "total").
		Order("id").Find(&fees).Error; err != nil {
		return nil, fmt.Errorf("find the late fees: %w", err)
	}
	out := map[uint64][]models.LateFee{}
	for _, f := range fees {
		out[f.InvoiceID] = append(out[f.InvoiceID], f)
	}
	return out, nil
}

// exempt are the customers billed in of's currency who are marked exempt,
// archived ones aside, by name, with what they were billed over its period,
// as Revenue counts what was billed.
func (s *Service) exempt(ctx context.Context, of Of) ([]Exempt, error) {
	out := []Exempt{}
	if err := s.db.WithContext(ctx).Model(&models.Customer{}).
		Where("tax_exempt = ? AND archived_at IS NULL AND currency = ?", true, of.Currency).
		Select("slug, name, exemption_certificate AS certificate").Order("name_key").Scan(&out).Error; err != nil {
		return nil, fmt.Errorf("find the exempt customers: %w", err)
	}
	if len(out) == 0 {
		return out, nil
	}
	billed, err := s.invoices.Billed(ctx, of.Period.From, of.Period.To)
	if err != nil {
		return nil, err
	}
	for _, b := range billed {
		if i := slices.IndexFunc(out, func(e Exempt) bool { return e.Slug == b.Slug }); i >= 0 && b.Currency == of.Currency {
			out[i].Invoices++
			out[i].Billed += b.Total
		}
	}
	return out, nil
}

// Year is this year's sales tax as the Tax collected tab adds it up, in
// every currency, for Settings › Taxes to say beside its rates and its
// exemptions.
type Year struct {
	// Counts is when an invoice's tax counted for these figures, one of
	// settings.TaxCounts.
	Counts string
	// Collected is what was collected in each currency there is anything
	// to report in, the business's own first though it is nothing.
	Collected []Collected
	// Rates is how many of the invoices that count this year were taxed at
	// each named rate, by its name.
	Rates map[string]int
	// Exempt is how many invoices the customers marked exempt were sent
	// this year.
	Exempt int
}

// Collected is the tax collected in one currency, in its minor units.
type Collected struct {
	Currency string
	Amount   int64
}

// TaxYear adds up this year's sales tax for Settings › Taxes, each figure
// as the Tax collected tab says it of this year in each currency, so that
// the two pages agree. A count of invoices is the same in any currency, so
// the counts are of all of them; the tax is never added across currencies.
func (s *Service) TaxYear(ctx context.Context) (Year, error) {
	of, err := s.of(ctx, ThisYear, "")
	if err != nil {
		return Year{}, err
	}
	out := Year{
		Counts: s.settings.Current().Taxes.Counts, Collected: make([]Collected, 0, len(of.Currencies)),
		Rates: map[string]int{},
	}
	for _, currency := range of.Currencies {
		of.Currency = currency
		c, err := s.collect(ctx, of)
		if err != nil {
			return Year{}, err
		}
		out.Collected = append(out.Collected, Collected{Currency: currency, Amount: c.Collected})
		for k, r := range c.rates {
			if k.Kind == taxes.KindRate {
				out.Rates[k.Name] += r.Invoices
			}
		}
		exempt, err := s.exempt(ctx, of)
		if err != nil {
			return Year{}, err
		}
		for _, e := range exempt {
			out.Exempt += e.Invoices
		}
	}
	return out, nil
}
