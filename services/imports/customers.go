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

package imports

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/utils"
)

// maxTermsDays is the most days a customer, or an invoice, may give to pay,
// as their forms allow.
const maxTermsDays = 365

// customer is a customer of the file, checked, as it will be written: the
// row, its people, the contact first, and its notes.
type customer struct {
	file   *importfile.Customer
	row    models.Customer
	people []person
	notes  []models.CustomerNote
	values []value
}

// person is one of a customer's people as the file has them: their name and
// address, and their place at the customer; and, once written, who they
// are and their place as written, which an invitation goes to.
type person struct {
	name, email, key string
	place            models.Membership
	written          models.Member
}

// checkCustomers works out each customer as it will be written, as the
// customer's form would keep it, and notes what stops the import: a name,
// or a contact's email, another customer has; a person given twice; terms,
// a currency or an address the form would refuse.
func (w *work) checkCustomers() {
	names, emails := map[string]*importfile.Customer{}, map[string]*importfile.Customer{}
	// named is the name each person was first given, by their address, and
	// spoken how many customers' languages come across.
	named, spoken := map[string]string{}, 0
	for i := range w.file.Customers {
		f := &w.file.Customers[i]
		bad := func(format string, args ...any) { w.problem("customers", f.At, f.ID, format, args...) }
		added, created := w.user(f.AddedBy), instant(f.CreatedAt, w.now)
		c := &customer{file: f, row: models.Customer{
			Name: oneLine(f.Name), Contact: oneLine(f.Contact.Name), Email: strings.TrimSpace(f.Contact.Email),
			Phone: oneLine(f.Phone), TaxID: oneLine(f.TaxID), TermsDays: f.TermsDays, Currency: f.Currency,
			Language: w.v.General.Language, Since: f.Since, AddedBy: added.name, ArchivedAt: instantOrNil(f.ArchivedAt),
			CreatedAt: created, UpdatedAt: w.now, RemindersOff: f.RemindersOff, LateFeesOff: f.LateFeesOff,
			FeesOff: f.FeesOff, Autopay: models.AutopayOff, AutopayChargeOn: models.ChargeOnIssued,
		}}
		r := &c.row
		r.NameKey, r.EmailKey = utils.FoldName(r.Name), utils.FoldEmail(r.Email)
		if r.Since == "" {
			r.Since = w.today
		}
		// The reader has refused a blank name.
		if first, ok := names[r.NameKey]; ok {
			bad("its name is that of %s, on line %d: each customer's name is its own.", first.ID, first.At)
		} else {
			names[r.NameKey] = f
		}
		if first, ok := emails[r.EmailKey]; ok {
			bad("its contact's email is that of %s's, on line %d: an address is the contact of one customer at most.",
				first.ID, first.At)
		} else {
			emails[r.EmailKey] = f
		}
		r.SendTo = sendTo(f.SendTo, r.Email)
		if len(r.SendTo) > models.MaxSendTo {
			bad("send_to has %d addresses, and invoices go to %d at most.", len(r.SendTo), models.MaxSendTo)
		}
		if f.Address != nil {
			a := f.Address
			where, err := customers.Place(customers.Address{
				Line1: a.Line1, Line2: a.Line2, City: a.City, Region: a.Region, Postcode: a.Postcode, Country: a.Country,
			})
			if err != nil {
				bad("address: %s", refusal(err))
			}
			r.AddressLine1, r.AddressLine2, r.City = where.Line1, where.Line2, where.City
			r.Region, r.Postcode, r.Country = where.Region, where.Postcode, where.Country
		}
		if f.TermsDays < 0 || f.TermsDays > maxTermsDays {
			bad("terms_days is %d, and terms are from 0 days to %d.", f.TermsDays, maxTermsDays)
		}
		w.allows("customers", f.At, f.ID, f.Currency)
		if f.Language != "" {
			if lang := w.language(r.Name, f.Language); lang != "" {
				r.Language = lang
				spoken++
			}
		}
		if f.TaxExempt {
			r.TaxExempt, r.ExemptionCertificate, r.ExemptionExpires = true, oneLine(f.ExemptionNumber), f.ExemptionExpires
			w.warn(WarnTaxExempt).Count++
		}
		if f.RemindersOff {
			w.warn(WarnOptOuts).Count++
		}
		c.people = append(c.people, w.person(f.Contact, models.MemberOwner, true, added, created, named))
		for j, p := range f.People {
			them := w.person(p.Contact, p.Role, false, added, created, named)
			for _, had := range c.people {
				if had.key == them.key {
					bad("people[%d] is %s, who is one of its people already: a person is one of a customer's people "+
						"once.", j+1, them.email)
					break
				}
			}
			c.people = append(c.people, them)
		}
		for _, n := range f.Notes {
			author := w.user(n.Author)
			c.notes = append(c.notes, models.CustomerNote{
				AuthorID: author.id, AuthorName: author.name, Body: strings.TrimSpace(n.Body), Pinned: n.Pinned,
				CreatedAt: instant(n.WrittenAt, w.now),
			})
		}
		c.values = w.values("customers", f.At, f.ID, models.FieldOnCustomer, f.Fields)
		w.customerByID[f.ID] = c
		w.customers = append(w.customers, c)
	}
	if spoken > 0 {
		w.warn(WarnLanguages).Count = spoken
	}
	if len(w.customers) > 0 {
		w.warn(WarnAutopayOff).Count = len(w.customers)
	}
}

// language is the language BillCycle writes in that the customer called name
// is written to in as given, by its tag or its name; or "" for one BillCycle
// has no words in, which is worth knowing.
func (w *work) language(name, given string) string {
	lang := utils.LanguageNamed(given)
	if lang == "" {
		w.warn(WarnOtherLanguage).example(map[string]string{"name": name, "language": strings.TrimSpace(given)})
	}
	return lang
}

// person is one of a customer's people as the file gives them, in role,
// its contact or not, added by added at created. A person is one however
// many customers name them, by their address, and keeps the name they were
// first given, in named; another name is worth knowing.
func (w *work) person(c importfile.Contact, role string, contact bool, added member,
	created time.Time, named map[string]string) person {
	email := strings.TrimSpace(c.Email)
	p := person{name: nameOr(oneLine(c.Name), email), email: email, place: models.Membership{
		Role: role, Contact: contact, Title: oneLine(c.Title), ReceiptsOff: c.ReceiptsOff, QuotesOff: c.QuotesOff,
		RemindersOff: c.RemindersOff, AddedBy: added.name, CreatedAt: created, UpdatedAt: w.now,
	}}
	p.key = utils.FoldEmail(p.email)
	if first, ok := named[p.key]; !ok {
		named[p.key] = p.name
	} else if first != p.name {
		w.warn(WarnPersonNames).example(map[string]string{"email": p.email, "name": first, "other": p.name})
	}
	if c.RemindersOff {
		w.warn(WarnOptOuts).Count++
	}
	return p
}

// has reports whether a warning with code has been given.
func (w *work) has(code string) bool {
	for _, x := range w.warnings {
		if x.Code == code {
			return true
		}
	}
	return false
}

// sendTo are the addresses a customer's invoices go to, as their form keeps
// them: each once, in the order given, or the contact's email alone when
// none is.
func sendTo(given []string, email string) []string {
	var out []string
	seen := map[string]bool{}
	for _, a := range given {
		a = strings.TrimSpace(a)
		if key := utils.FoldEmail(a); !seen[key] {
			seen[key] = true
			out = append(out, a)
		}
	}
	if len(out) == 0 {
		out = []string{email}
	}
	return out
}

// refusal is what a service's refusal says, as the end of a sentence.
func refusal(err error) string {
	msg := err.Error()
	if e, ok := apierr.As(err); ok {
		msg = e.Message
	}
	r, size := utf8.DecodeRuneInString(msg)
	return string(unicode.ToLower(r)) + msg[size:]
}

// writeCustomers writes the customers through tx, each with its people,
// notes and what it holds in custom fields: a customer one at a time, so
// that each is certain of its ID on every engine, each addressed as its
// form addresses one, its people found by their address or made there, and
// its notes and its fields' values together, before any document is frozen
// with what a customer is shown of them.
func (w *work) writeCustomers(ctx context.Context, tx *gorm.DB) error {
	made := map[string]*models.Person{}
	var notes []models.CustomerNote
	var values []models.CustomValue
	for _, c := range w.customers {
		var err error
		if c.row.Slug, err = customers.FreeSlug(ctx, tx, utils.Slug(c.row.Name, "customer")); err != nil {
			return err
		}
		if err := tx.WithContext(ctx).Create(&c.row).Error; err != nil {
			return fmt.Errorf("write customer %s: %w", c.file.ID, err)
		}
		w.setID("customers", c.file.ID, c.row.ID)
		w.noteRow("customers", c.row.ID, c.file.ID)
		for i, p := range c.people {
			someone, ok := made[p.key]
			if !ok {
				found, err := people.Find(ctx, tx, p.key)
				if err != nil {
					return err
				}
				if someone = found; someone == nil {
					someone = &models.Person{
						Name: p.name, Email: p.email, EmailKey: p.key, CreatedAt: c.row.CreatedAt, UpdatedAt: w.now,
					}
					if err := tx.WithContext(ctx).Create(someone).Error; err != nil {
						return fmt.Errorf("write a person of customer %s: %w", c.file.ID, err)
					}
					w.noteRow("people", someone.ID, "")
				}
				made[p.key] = someone
			}
			place := p.place
			place.CustomerID, place.PersonID = c.row.ID, someone.ID
			if err := tx.WithContext(ctx).Create(&place).Error; err != nil {
				return fmt.Errorf("write a person of customer %s: %w", c.file.ID, err)
			}
			w.noteRow("customer_people", place.ID, "")
			c.people[i].written = models.Member{Person: *someone, Membership: place}
		}
		for _, n := range c.notes {
			n.CustomerID = c.row.ID
			notes = append(notes, n)
		}
		values = append(values, w.valueRows(c.row.ID, c.values)...)
	}
	if err := writeChildren(ctx, tx, "the customers' notes", notes); err != nil {
		return err
	}
	if err := writeChildren(ctx, tx, "what the customers hold in custom fields", values); err != nil {
		return err
	}
	return w.readBack(ctx, tx, "customer_notes", "customer_id", w.idsOf("customers"))
}
