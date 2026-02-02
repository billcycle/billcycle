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
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// Input is a customer as staff fill in the form: every field, each time it is
// sent.
type Input struct {
	Name    string
	Contact string
	Email   string
	// SendTo are the addresses the customer's invoices and reminders go to;
	// none means the contact's email alone.
	SendTo  []string
	Phone   string
	TaxID   string
	Address Address
	// TermsDays is how long they have to pay. Nil leaves a customer's as it
	// is, and gives a new one DefaultTermsDays.
	TermsDays *int
	// Currency is what they are billed in, and Language what they are written
	// to in. Empty leaves a customer's as it is, and gives a new one the
	// business's (Settings › General).
	Currency string
	Language string
	// Exempt is a customer who pays no tax, with the certificate that says
	// so: its number, and the last day it holds as 2006-01-02, or empty
	// when it does not run out. The number is needed when Settings › Taxes
	// asks for it; a customer who is not exempt keeps neither.
	Exempt      bool
	Certificate string
	Expires     string
}

// Address is where a customer is, as invoices print it.
type Address struct {
	Line1    string
	Line2    string
	City     string
	Region   string
	Postcode string
	Country  string
}

// The longest each field may be, in bytes, which is never more characters
// than its column holds on any engine.
const (
	maxText     = 255
	maxCity     = 128
	maxRegion   = 64
	maxPostcode = 32
	maxShort    = 64
	// maxSendTo is plenty for a customer's billing contacts, and few enough
	// that an invoice is not a mailing list.
	maxSendTo = 20
	// maxTermsDays is a year, the longest terms anybody gives.
	maxTermsDays = 365
)

// invalid is a refusal of the field named, which the form shows under it.
func invalid(field, format string, args ...any) error {
	return apierr.Validation(format, args...).WithDetails(map[string]any{"field": field})
}

// fill sets c's fields from in, as they will be kept, or says which field is
// wrong. A customer being added (isNew) takes the business's currency,
// language and terms for any in leaves out; one being changed keeps its own.
func (s *Service) fill(c *models.Customer, in Input, isNew bool) error {
	g := s.settings.Current().General
	name, err := text("name", in.Name, maxText, "A customer needs a name.")
	if err != nil {
		return err
	}
	contact, err := text("contact", in.Contact, maxText, "")
	if err != nil {
		return err
	}
	email, err := address("email", in.Email)
	if err != nil {
		return err
	}
	if email == "" {
		return invalid("email", "A customer needs an email address: sign-in links and notices go to it.")
	}
	sendTo, err := recipients(in.SendTo, email)
	if err != nil {
		return err
	}
	phone, err := text("phone", in.Phone, maxShort, "")
	if err != nil {
		return err
	}
	taxID, err := text("tax_id", in.TaxID, maxShort, "")
	if err != nil {
		return err
	}
	where, err := place(in.Address)
	if err != nil {
		return err
	}
	terms, err := termsOf(in.TermsDays, c.TermsDays, isNew)
	if err != nil {
		return err
	}
	currency, err := currencyOf(g, in.Currency, c.Currency, isNew)
	if err != nil {
		return err
	}
	language, err := languageOf(g, in.Language, c.Language, isNew)
	if err != nil {
		return err
	}
	certificate, expires, err := exemptionOf(in, s.settings.Current().Taxes.AskCertificate)
	if err != nil {
		return err
	}

	c.Name, c.NameKey, c.Contact = name, nameKey(name), contact
	c.Email, c.EmailKey, c.SendTo = email, emailKey(email), sendTo
	c.Phone, c.TaxID = phone, taxID
	c.AddressLine1, c.AddressLine2, c.City = where.Line1, where.Line2, where.City
	c.Region, c.Postcode, c.Country = where.Region, where.Postcode, where.Country
	c.TermsDays, c.Currency, c.Language = terms, currency, language
	c.TaxExempt, c.ExemptionCertificate, c.ExemptionExpires = in.Exempt, certificate, expires
	return nil
}

// exemptionOf is an exempt customer's certificate as it is kept: its number,
// needed when ask says so, and the day it runs out, if it does. A customer
// who is not exempt has neither, whatever was sent.
func exemptionOf(in Input, ask bool) (string, string, error) {
	if !in.Exempt {
		return "", "", nil
	}
	number, err := text("exemption_certificate", in.Certificate, maxShort, "")
	if err != nil {
		return "", "", err
	}
	if number == "" && ask {
		return "", "", invalid("exemption_certificate", "An exempt customer needs their certificate's number.")
	}
	expires := strings.TrimSpace(in.Expires)
	if expires == "" {
		return number, "", nil
	}
	day, err := time.Parse(time.DateOnly, expires)
	if err != nil {
		return "", "", invalid("exemption_expires", "Give the last day the certificate holds, or leave it empty.")
	}
	return number, day.Format(time.DateOnly), nil
}

// text is a line of text as it is kept: trimmed, with its runs of spaces made
// one. Empty is refused with needed when needed is not empty.
func text(field, typed string, limit int, needed string) (string, error) {
	t := strings.Join(strings.Fields(typed), " ")
	switch {
	case t == "" && needed != "":
		return "", invalid(field, "%s", needed)
	case !utf8.ValidString(t):
		return "", invalid(field, "That is not text.")
	case len(t) > limit:
		return "", invalid(field, "That is too long: %d characters at most.", limit)
	}
	return t, nil
}

// address is an email address as it is kept, or "" when none was typed. Only
// the address on its own is taken, with a dot in its domain: mail.ParseAddress
// takes "Dana <dana@…>" too, and an address with no dot in its domain reaches
// nobody outside a test.
func address(field, typed string) (string, error) {
	e := strings.TrimSpace(typed)
	if e == "" {
		return "", nil
	}
	a, err := mail.ParseAddress(e)
	if err != nil || a.Address != e || !strings.Contains(e[strings.LastIndexByte(e, '@')+1:], ".") {
		return "", invalid(field, "%q is not an email address.", e)
	}
	if len(e) > models.MaxToAddress {
		return "", invalid(field, "That address is too long to be delivered to.")
	}
	return e, nil
}

// recipients are the addresses invoices go to, each once, in the order typed,
// or the contact's email alone when none was.
func recipients(typed []string, email string) ([]string, error) {
	var out []string
	for _, t := range typed {
		e, err := address("send_to", t)
		if err != nil {
			return nil, err
		}
		if e != "" && !slices.ContainsFunc(out, func(o string) bool { return strings.EqualFold(o, e) }) {
			out = append(out, e)
		}
	}
	if len(out) > maxSendTo {
		return nil, invalid("send_to", "Invoices can go to %d addresses at most.", maxSendTo)
	}
	if len(out) == 0 {
		out = []string{email}
	}
	return out, nil
}

// place is an address as it is kept: each part trimmed, the country by its
// code, and a US state by its postal code.
func place(a Address) (Address, error) {
	var out Address
	var err error
	for _, f := range []struct {
		field string
		typed string
		limit int
		into  *string
	}{
		{"address_line1", a.Line1, maxText, &out.Line1},
		{"address_line2", a.Line2, maxText, &out.Line2},
		{"city", a.City, maxCity, &out.City},
		{"region", a.Region, maxRegion, &out.Region},
		{"postcode", a.Postcode, maxPostcode, &out.Postcode},
	} {
		if *f.into, err = text(f.field, f.typed, f.limit, ""); err != nil {
			return Address{}, err
		}
	}
	out.Country = strings.ToUpper(strings.TrimSpace(a.Country))
	if out.Country != "" && !utils.IsCountry(out.Country) {
		return Address{}, invalid("country", "There is no country %q.", a.Country)
	}
	out.Region = utils.Region(out.Country, out.Region)
	return out, nil
}

// termsOf is how many days a customer has to pay.
func termsOf(typed *int, current int, isNew bool) (int, error) {
	switch {
	case typed == nil && isNew:
		return DefaultTermsDays, nil
	case typed == nil:
		return current, nil
	case *typed < 0 || *typed > maxTermsDays:
		return 0, invalid("terms_days", "Terms are from 0 days (due on receipt) to %d.", maxTermsDays)
	}
	return *typed, nil
}

// currencyOf is what a customer is billed in. With one currency for everyone
// a new customer is billed in it, and staff choose none other; when customers
// choose, staff can choose for them from the currencies offered.
func currencyOf(g settings.General, typed, current string, isNew bool) (string, error) {
	cur := utils.NormalizeCurrency(typed)
	switch {
	case cur == "" && isNew:
		return g.Currency, nil
	case cur == "" || cur == current:
		return current, nil
	case !g.CustomersChoose:
		return "", invalid("currency", "Every customer is billed in %s, as Settings › General has it.", g.Currency)
	case !slices.Contains(g.Offered(), cur):
		return "", invalid("currency", "%s is not one of the currencies offered (Settings › General).", cur)
	}
	return cur, nil
}

// languageOf is what a customer is written to in: one BillCycle writes in.
func languageOf(g settings.General, typed, current string, isNew bool) (string, error) {
	lang := strings.TrimSpace(typed)
	switch {
	case lang == "" && isNew:
		return g.Language, nil
	case lang == "":
		return current, nil
	case !slices.Contains(settings.Languages, lang):
		return "", invalid("language", "BillCycle does not write in %q.", lang)
	}
	return lang, nil
}

// nameKey is a name folded for comparing: in lower case, each accented
// letter written one way (é typed as one character or as e and an accent is
// one é), and its words one space apart.
func nameKey(name string) string {
	return strings.ToLower(norm.NFC.String(strings.Join(strings.Fields(name), " ")))
}

// emailKey is an address folded for comparing. An address's mailbox may in
// principle tell case apart, but none that bills does.
func emailKey(email string) string { return strings.ToLower(email) }

// maxSlug keeps an address short enough to read, and well within its column
// with a number after it.
const maxSlug = 80

// slugOf makes the name a customer called name goes by in addresses: its
// letters and digits in lower case and without accents, with each run of
// anything else between them one hyphen. "Harbor & Pine Dental" is
// harbor-pine-dental, and "Café Ortíz" cafe-ortiz. A name with no such letter
// or digit is "customer", to which the next free number is added.
func slugOf(name string) string {
	// The accents come off the letters (é is e, ñ is n). A chain is made
	// for each name, as one keeps its place and is not for two at once; its
	// parts never fail on text, which a name has been checked to be.
	unaccent := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	folded, _, _ := transform.String(unaccent, name)
	var b strings.Builder
	gap := false
	for _, r := range strings.ToLower(folded) {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			gap = true
			continue
		}
		if gap && b.Len() > 0 {
			b.WriteByte('-')
		}
		gap = false
		b.WriteRune(r)
	}
	slug := b.String()
	if len(slug) > maxSlug {
		slug = strings.TrimRight(slug[:maxSlug], "-")
	}
	if slug == "" {
		return "customer"
	}
	return slug
}

// reservedSlugs are addresses admin's pages and the API use beside a
// customer's own: /customers/new is the form, /customers/checks the question
// it asks, and /customers/choices what it offers.
var reservedSlugs = []string{"new", "checks", "choices"}

// numbered is slug with n after it, for the nth customer whose name makes it.
func numbered(slug string, n int) string {
	if n < 2 {
		return slug
	}
	return fmt.Sprintf("%s-%d", slug, n)
}

// today is the date it is now where the business is, as 2006-01-02.
func (s *Service) today(now time.Time) string {
	loc, err := time.LoadLocation(s.settings.Current().General.TimeZone)
	if err != nil {
		loc = time.UTC
	}
	return now.In(loc).Format(time.DateOnly)
}
