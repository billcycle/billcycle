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
	"maps"
	"slices"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/utils"
)

// english are the ways a CSV file writes the one language BillCycle writes
// to customers in.
var english = []string{"en", "english", "en-us", "en-gb", "en_us", "en_gb"}

// readCustomers reads a CSV file of customers, a customer to a row, each
// matched to one BillCycle holds by its email, case and the spaces round it
// aside. A row whose customer BillCycle holds leaves the customer as it is,
// and is skipped, or updates the customer from its values, where its empty
// cells change nothing (Choices.Existing); every other row is a customer to
// add, as its form adds one, whose name no customer BillCycle holds may
// have. What a row says that BillCycle cannot keep stops the import.
func (w *work) readCustomers(ctx context.Context) error {
	rows := w.rowsOf()
	fields, err := w.csvFieldsOn(ctx, models.FieldOnCustomer)
	if err != nil {
		return err
	}
	var keys []string
	for _, r := range rows {
		if r.cells.given("email") {
			keys = append(keys, utils.FoldEmail(r.cells["email"].value))
		}
	}
	var had []models.Customer
	if err := inKeys(ctx, w.s.db, "email_key", keys, &had); err != nil {
		return fmt.Errorf("read the customers the file names: %w", err)
	}
	byEmail := map[string]*models.Customer{}
	for i := range had {
		byEmail[had[i].EmailKey] = &had[i]
	}
	seen, added := map[string]int{}, 0
	// named are the names the rows give, by their keys (once).
	named := map[string]namedAt{}
	var updates []*customerUpdate
	for _, r := range rows {
		c := r.cells["email"]
		if c.value == "" {
			r.bad("%s is empty, and each customer is matched by their email.", c.column)
			continue
		}
		email, key, ok := r.email("email")
		if !ok {
			continue
		}
		if line, ok := seen[key]; ok {
			r.bad("%s is %s, as on line %d: a customer is on one row.", c.column, email, line)
			continue
		}
		seen[key] = r.line
		existing := byEmail[key]
		switch {
		case existing != nil && w.batch.CSV.Existing != ExistingUpdate:
			w.beside.skipped++
		case existing != nil:
			u := w.updateCustomer(r, existing, fields)
			updates = append(updates, u)
			if name, ok := u.set["name_key"].(string); ok {
				r.once(named, "name", name, existing.ID, "each customer's name is its own")
			}
		default:
			added++
			f := w.newCustomer(r, email, fields)
			if f != nil && f.Name != "" &&
				r.once(named, "name", utils.FoldName(f.Name), 0, "each customer's name is its own") {
				w.file.Customers = append(w.file.Customers, *f)
			}
		}
	}
	if !w.batch.CSV.goesTo("name") && added > 0 {
		w.problem("customers", 0, "", "the file adds %s, and a new customer needs a name: match a column to Name.",
			counted(added, "customer"))
	}
	if err := w.taken(ctx, "customers", "name_key", named,
		"%s is %s, and a customer BillCycle holds already is called that: each customer's name is its own."); err != nil {
		return err
	}
	return w.settleUpdates(ctx, updates, fields)
}

// csvFieldsOn are the custom fields on records of the kind on that the
// columns of a CSV file go to, by the key they go to them by, each as a
// field the import holds values of without writing it.
func (w *work) csvFieldsOn(ctx context.Context, on string) (map[string]*field, error) {
	var ids []uint64
	for _, to := range w.batch.CSV.Columns {
		// The columns' fields were checked as they were chosen (csvChoices).
		if id, ok := strings.CutPrefix(to, "field:"); ok {
			n, _ := strconv.ParseUint(id, 10, 64)
			ids = append(ids, n)
		}
	}
	out := map[string]*field{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []models.CustomField
	if err := w.s.db.WithContext(ctx).Where("id IN ? AND record_kind = ?", ids, on).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the custom fields: %w", err)
	}
	for _, f := range rows {
		cf := &field{row: f}
		out[fieldKey(f.ID)] = cf
		w.fieldByID[fieldKey(f.ID)] = cf
	}
	return out, nil
}

// fieldValue is what the row holds for the custom field with key, as the
// file gives a field's value to the import (typedAs), and as the field
// keeps it; and whether it was read. A field gone since the columns were
// matched is no field, and refused.
func (r *row) fieldValue(fields map[string]*field, key string) (any, string, bool) {
	c := r.cells[key]
	f := fields[key]
	if f == nil {
		r.bad("%s goes to a custom field that is no longer under Settings › Custom fields.", c.column)
		return nil, "", false
	}
	var given any = c.value
	switch f.row.Kind {
	case models.FieldDate:
		if c.value != "" {
			day, ok := r.day(key)
			if !ok {
				return nil, "", false
			}
			given = day
		}
	case models.FieldYesNo:
		yes, ok := r.yes(key)
		if !ok {
			return nil, "", false
		}
		given = yes
	case models.FieldSeveralOf:
		var chosen []string
		for _, part := range strings.FieldsFunc(c.value, func(r rune) bool { return r == ';' || r == ',' }) {
			if part = strings.TrimSpace(part); part != "" {
				chosen = append(chosen, part)
			}
		}
		given = chosen
	}
	typed, _ := typedAs(f.row.Kind, given)
	kept, err := customfields.Value(&f.row, typed)
	if err != nil {
		e, _ := apierr.As(err)
		r.bad("%s is %q: %s", c.column, c.value, e.Message)
		return nil, "", false
	}
	return given, kept, true
}

// newCustomer is the customer r adds, with email, as an import file gives
// one: what the row does not say is what the customer's form gives a new
// customer, with the business's terms, currency and language. It is nil
// when the row says what BillCycle cannot keep, which it notes.
func (w *work) newCustomer(r *row, email string, fields map[string]*field) *importfile.Customer {
	g := w.v.General
	f := &importfile.Customer{
		At: r.line, ID: r.id(), Contact: importfile.Contact{Email: email}, TermsDays: w.v.Invoicing.PaymentTerms,
		Currency: g.Currency, Language: "en", Fields: importfile.Fields{},
	}
	ok := true
	read := func(good bool) { ok = ok && good }
	// A file with no column of names says so once (readCustomers).
	if _, matched := r.cells["name"]; matched {
		name, good := r.text("name", 255)
		if good && name == "" {
			r.bad("%s is empty, and a new customer needs a name.", r.cells["name"].column)
			good = false
		}
		f.Name = name
		read(good)
	}
	var good bool
	f.Contact.Name, good = r.text("contact", 255)
	read(good)
	f.Phone, good = r.text("phone", 64)
	read(good)
	f.TaxID, good = r.text("tax_id", 64)
	read(good)
	more, good := r.moreEmails(email)
	read(good)
	f.SendTo = more
	where, good := r.address(customers.Address{})
	read(good)
	if where != (customers.Address{}) {
		f.Address = &importfile.Address{
			Line1: where.Line1, Line2: where.Line2, City: where.City, Region: where.Region, Postcode: where.Postcode,
			Country: where.Country,
		}
	}
	if r.cells.given("terms") {
		f.TermsDays, good = r.terms("terms")
		read(good)
	}
	if r.cells.given("currency") {
		f.Currency = utils.NormalizeCurrency(r.cells["currency"].value)
		read(w.allowsCurrency(r, f.Currency))
	}
	if r.cells.given("language") {
		f.Language = languageOf(r.cells["language"].value)
	}
	if r.cells.given("since") {
		f.Since, good = r.day("since")
		read(good)
	}
	if r.cells.given("tax_exempt") {
		f.TaxExempt, good = r.yes("tax_exempt")
		read(good)
	}
	for _, key := range slices.Sorted(maps.Keys(r.cells)) {
		if strings.HasPrefix(key, "field:") && r.cells.given(key) {
			given, kept, good := r.fieldValue(fields, key)
			read(good)
			if good && kept != "" {
				f.Fields[key] = given
			}
		}
	}
	if !ok {
		return nil
	}
	return f
}

// languageOf is the language a CSV file's cell writes, as a customer keeps
// it: English as en, which BillCycle writes in, and any other as written,
// for the dry run to say it comes across in English.
func languageOf(typed string) string {
	if slices.Contains(english, strings.ToLower(strings.TrimSpace(typed))) {
		return "en"
	}
	return strings.TrimSpace(typed)
}

// moreEmails are the addresses the customer with email's invoices go to,
// the row's more emails for invoices after it, each once, separated by
// semicolons, commas or spaces; and whether each is an address.
func (r *row) moreEmails(email string) ([]string, bool) {
	c := r.cells["send_to"]
	all := []string{email}
	for _, a := range strings.FieldsFunc(c.value, func(r rune) bool { return r == ';' || r == ',' || r == ' ' }) {
		if !utils.IsEmailAddress(a) {
			r.bad("%s holds %q, which is not an email address.", c.column, a)
			return nil, false
		}
		all = append(all, a)
	}
	out := sendTo(all, email)
	if len(out) > models.MaxSendTo {
		r.bad("%s holds %d addresses, and invoices go to %d at most.", c.column, len(out)-1, models.MaxSendTo)
		return nil, false
	}
	return out, true
}

// address is the address the row gives, over was, the address its
// customer has: the parts the row gives in place of those it had, its
// country by its code or its name, and a US state by its postal code, as
// the customer's form keeps one; and whether it can be kept.
func (r *row) address(was customers.Address) (customers.Address, bool) {
	a := was
	for _, p := range []struct {
		key  string
		into *string
	}{
		{"street", &a.Line1}, {"street2", &a.Line2}, {"city", &a.City}, {"region", &a.Region},
		{"postcode", &a.Postcode},
	} {
		if r.cells.given(p.key) {
			*p.into = r.cells[p.key].value
		}
	}
	if r.cells.given("country") {
		code, err := readCountry(r.cells["country"].value)
		if err != nil {
			c := r.cells["country"]
			r.bad("%s is %q, %s.", c.column, c.value, err)
			return customers.Address{}, false
		}
		a.Country = code
	}
	out, err := customers.Place(a)
	if err != nil {
		r.bad("the address: %s", refusal(err))
		return customers.Address{}, false
	}
	return out, true
}

// customerUpdate is what a row of a CSV file changes of a customer
// BillCycle holds: its columns (set), as its model's fields hold them, the
// name of its contact among its people, and what it holds in custom fields.
type customerUpdate struct {
	row      *row
	customer *models.Customer
	set      map[string]any
	// contact is the contact's new name, or nil when it stays.
	contact *string
	// values are the custom fields the row gives, by their IDs, as the
	// fields keep them: "" for nothing.
	values map[uint64]string
}

// setIf sets col to now among set, the changes to a row, unless it holds
// now already (was).
func setIf[T comparable](set map[string]any, col string, now, was T) {
	if now != was {
		set[col] = now
	}
}

// updateCustomer is what r changes of c, a customer BillCycle holds, as its
// form would change them: only what r gives a value for, the rest as it
// is. Its email is how r matched it, and stays.
func (w *work) updateCustomer(r *row, c *models.Customer, fields map[string]*field) *customerUpdate {
	u := &customerUpdate{row: r, customer: c, set: map[string]any{}, values: map[uint64]string{}}
	if r.cells.given("name") {
		if name, ok := r.text("name", 255); ok && name != c.Name {
			u.set["name"], u.set["name_key"] = name, utils.FoldName(name)
		}
	}
	if r.cells.given("contact") {
		if contact, ok := r.text("contact", 255); ok && contact != c.Contact {
			u.set["contact"], u.contact = contact, &contact
		}
	}
	for _, p := range []struct {
		key string
		was string
	}{{"phone", c.Phone}, {"tax_id", c.TaxID}} {
		if r.cells.given(p.key) {
			if t, ok := r.text(p.key, 64); ok {
				setIf(u.set, p.key, t, p.was)
			}
		}
	}
	if r.cells.given("send_to") {
		if more, ok := r.moreEmails(c.Email); ok && !slices.Equal(more, c.SendTo) {
			u.set["send_to"] = more
		}
	}
	if slices.ContainsFunc([]string{"street", "street2", "city", "region", "postcode", "country"}, r.cells.given) {
		if a, ok := r.address(customers.Address{
			Line1: c.AddressLine1, Line2: c.AddressLine2, City: c.City, Region: c.Region, Postcode: c.Postcode,
			Country: c.Country,
		}); ok {
			setIf(u.set, "address_line1", a.Line1, c.AddressLine1)
			setIf(u.set, "address_line2", a.Line2, c.AddressLine2)
			setIf(u.set, "city", a.City, c.City)
			setIf(u.set, "region", a.Region, c.Region)
			setIf(u.set, "postcode", a.Postcode, c.Postcode)
			setIf(u.set, "country", a.Country, c.Country)
		}
	}
	if r.cells.given("terms") {
		if days, ok := r.terms("terms"); ok {
			setIf(u.set, "terms_days", days, c.TermsDays)
		}
	}
	if r.cells.given("currency") {
		setIf(u.set, "currency", utils.NormalizeCurrency(r.cells["currency"].value), c.Currency)
	}
	if r.cells.given("language") {
		if lang := languageOf(r.cells["language"].value); lang != "en" {
			w.warn(WarnNotEnglish).example(map[string]string{"name": c.Name, "language": lang})
		}
	}
	if r.cells.given("since") {
		if day, ok := r.day("since"); ok {
			setIf(u.set, "since", day, c.Since)
		}
	}
	if r.cells.given("tax_exempt") {
		if yes, ok := r.yes("tax_exempt"); ok {
			w.exempt(u, yes)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(r.cells)) {
		if !strings.HasPrefix(key, "field:") || !r.cells.given(key) {
			continue
		}
		// A yes-or-no field's no holds nothing, and is no empty cell.
		if _, kept, ok := r.fieldValue(fields, key); ok {
			u.values[fields[key].row.ID] = kept
		}
	}
	return u
}

// exempt makes u's customer exempt from tax, or not, as their form does:
// a customer no longer exempt keeps no certificate, and one newly exempt
// has none until one is added, which the dry run says.
func (w *work) exempt(u *customerUpdate, yes bool) {
	c := u.customer
	setIf(u.set, "tax_exempt", yes, c.TaxExempt)
	switch {
	case yes && !c.TaxExempt:
		w.warn(WarnTaxExempt).Count++
	case !yes:
		setIf(u.set, "exemption_certificate", "", c.ExemptionCertificate)
		setIf(u.set, "exemption_expires", "", c.ExemptionExpires)
		if c.ExemptionCopyID != nil {
			u.set["exemption_copy_id"] = (*uint64)(nil)
		}
	}
}

// settleUpdates checks what each of updates changes against what BillCycle
// holds, and keeps the changes to write: a currency only where the
// business offers it and nothing billed the customer in theirs, as
// nothing is ever converted; a contact renamed among their people too, as
// the customer's form renames one; and what they hold in the custom fields
// the file gives, set, added or, set to nothing, taken away. An update that
// changes nothing is counted as one.
func (w *work) settleUpdates(ctx context.Context, updates []*customerUpdate, fields map[string]*field) error {
	var keys []string
	for _, u := range updates {
		if u.contact != nil {
			keys = append(keys, u.customer.EmailKey)
		}
	}
	var persons []models.Person
	if err := inKeys(ctx, w.s.db, "email_key", keys, &persons); err != nil {
		return fmt.Errorf("read the customers' contacts: %w", err)
	}
	byKey := map[string]models.Person{}
	for _, p := range persons {
		byKey[p.EmailKey] = p
	}
	held, err := w.heldValues(ctx, updates, fields)
	if err != nil {
		return err
	}
	for _, u := range updates {
		c, r := u.customer, u.row
		if cur, ok := u.set["currency"].(string); ok && w.allowsCurrency(r, cur) {
			by, err := customers.FixedIn(ctx, w.s.db, c.ID)
			if err != nil {
				return err
			}
			if by != "" {
				r.bad("%s is %s, and %s has invoices or payments in %s, so it stays: nothing is ever converted.",
					r.cells["currency"].column, cur, c.Name, c.Currency)
			}
		}
		changed := len(u.set) > 0
		if changed {
			w.beside.changes = append(w.beside.changes, &change{table: "customers", id: c.ID, set: u.set})
		}
		if p, ok := byKey[c.EmailKey]; ok && u.contact != nil {
			if name := nameOr(*u.contact, c.Email); name != p.Name {
				w.beside.changes = append(w.beside.changes,
					&change{table: "people", id: p.ID, set: map[string]any{"name": name}})
			}
		}
		for _, id := range slices.Sorted(maps.Keys(u.values)) {
			kept, had := u.values[id], held[[2]uint64{id, c.ID}]
			switch {
			case kept == had.Value:
				continue
			case had.ID == 0:
				w.beside.values = append(w.beside.values,
					models.CustomValue{FieldID: id, RecordID: c.ID, Value: kept, UpdatedAt: w.now})
			case kept == "":
				w.beside.changes = append(w.beside.changes, &change{table: "custom_values", id: had.ID, gone: true})
			default:
				w.beside.changes = append(w.beside.changes,
					&change{table: "custom_values", id: had.ID, set: map[string]any{"value": kept}})
			}
			changed = true
		}
		if changed {
			w.beside.updated++
		} else {
			w.beside.unchanged++
		}
	}
	return nil
}

// heldValues are what the customers updates change hold in the custom
// fields among fields, by field and customer.
func (w *work) heldValues(ctx context.Context, updates []*customerUpdate,
	fields map[string]*field) (map[[2]uint64]models.CustomValue, error) {
	held := map[[2]uint64]models.CustomValue{}
	if len(fields) == 0 {
		return held, nil
	}
	var on []uint64
	for _, f := range fields {
		on = append(on, f.row.ID)
	}
	ids := make([]uint64, len(updates))
	for i, u := range updates {
		ids[i] = u.customer.ID
	}
	for part := range slices.Chunk(ids, chunk) {
		var got []models.CustomValue
		if err := w.s.db.WithContext(ctx).Where("field_id IN ? AND record_id IN ?", on, part).Find(&got).
			Error; err != nil {
			return nil, fmt.Errorf("read what the customers hold in custom fields: %w", err)
		}
		for _, v := range got {
			held[[2]uint64{v.FieldID, v.RecordID}] = v
		}
	}
	return held, nil
}

// nameOr is name, or email when it is empty: a person is called by their
// address until they are given a name, as their customer's form does.
func nameOr(name, email string) string {
	if name = strings.TrimSpace(name); name != "" {
		return name
	}
	return email
}

// allowsCurrency reports whether a customer may be billed in currency, as
// Settings › General offers currencies, which r is refused when not.
func (w *work) allowsCurrency(r *row, currency string) bool {
	g := w.v.General
	if currency == g.Currency || (g.CustomersChoose && slices.Contains(g.Offered(), currency)) {
		return true
	}
	c := r.cells["currency"]
	if g.CustomersChoose {
		r.bad("%s is %s, which is not among those Settings › General offers: %s.", c.column, currency,
			strings.Join(g.Offered(), ", "))
	} else {
		r.bad("%s is %s, and Settings › General bills every customer in %s.", c.column, currency, g.Currency)
	}
	return false
}

// writeBeside writes what a CSV file's import does to the records
// BillCycle holds, through tx: each change (writeChanges), and the values
// it gives them in custom fields they held nothing in, noted as rows the
// import added.
func (w *work) writeBeside(ctx context.Context, tx *gorm.DB) error {
	if err := w.writeChanges(ctx, tx); err != nil {
		return err
	}
	for _, v := range w.beside.values {
		if err := tx.WithContext(ctx).Create(&v).Error; err != nil {
			return fmt.Errorf("write what a customer holds in a custom field: %w", err)
		}
		w.noteRow("custom_values", v.ID, "")
	}
	return nil
}
