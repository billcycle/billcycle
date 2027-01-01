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

package customfields

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// maxText is the most characters a text field holds: plenty for a PO number
// or a cost centre, and a line on a document rather than a page.
const maxText = 500

// number is a number as a number field keeps it: digits, with a minus before
// them and a fraction after them when there are any. Thousands separators
// are not taken, as a comma is the decimal point in much of the world.
var number = regexp.MustCompile(`^-?[0-9]{1,18}(\.[0-9]{1,8})?$`)

// Entered are values as a form sends them, by the variable of the field each
// is for: a JSON string for every type but several of a list, whose value is
// a JSON list of its choices. null, "" and [] empty a field. A field not
// named keeps what it holds, and a variable no field of the record has is
// passed over, as a form opened before its field was removed sends one.
type Entered map[string]json.RawMessage

// Held is a field and what one record holds in it, "" for nothing.
type Held struct {
	models.CustomField
	Value string
}

// Fields are the fields on records of kind on, in their order.
func Fields(ctx context.Context, tx *gorm.DB, on string) ([]models.CustomField, error) {
	var out []models.CustomField
	if err := tx.WithContext(ctx).Where("record_kind = ?", on).Order("sort_no, id").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("read the custom fields on %ss: %w", on, err)
	}
	return out, nil
}

// Holding is the fields on records of kind on, each with what the record
// with id holds in it, in their order.
func Holding(ctx context.Context, tx *gorm.DB, on string, id uint64) ([]Held, error) {
	fields, err := Fields(ctx, tx, on)
	if err != nil {
		return nil, err
	}
	rows, err := kept(ctx, tx, fields, id)
	if err != nil {
		return nil, err
	}
	out := make([]Held, 0, len(fields))
	for _, f := range fields {
		out = append(out, Held{CustomField: f, Value: rows[f.ID].Value})
	}
	return out, nil
}

// InEmails is what an email about the records in ids can say of them: each
// field with In emails ticked on each record, by its kind (models.FieldOn…),
// with what that record holds in it, the records in Records' order and each
// one's fields in theirs. A field holding nothing is left out.
func InEmails(ctx context.Context, tx *gorm.DB, ids map[string]uint64) ([]Held, error) {
	on := make([]string, 0, len(ids))
	for _, kind := range Records() {
		if _, ok := ids[kind]; ok {
			on = append(on, kind)
		}
	}
	if len(on) == 0 {
		return nil, nil
	}
	var fields []models.CustomField
	if err := tx.WithContext(ctx).Where("in_emails = ? AND record_kind IN ?", true, on).Order("sort_no, id").
		Find(&fields).Error; err != nil {
		return nil, fmt.Errorf("read the custom fields in emails: %w", err)
	}
	var out []Held
	for _, kind := range on {
		var these []models.CustomField
		for _, f := range fields {
			if f.RecordKind == kind {
				these = append(these, f)
			}
		}
		rows, err := kept(ctx, tx, these, ids[kind])
		if err != nil {
			return nil, err
		}
		for _, f := range these {
			if v := rows[f.ID].Value; v != "" {
				out = append(out, Held{CustomField: f, Value: v})
			}
		}
	}
	return out, nil
}

// ForEmails are the fields with In emails ticked, on every record, the
// records in Records' order and each one's fields in theirs: the variables
// an email template can write beyond BillCycle's own (services/mail).
func ForEmails(ctx context.Context, tx *gorm.DB) ([]models.CustomField, error) {
	var fields []models.CustomField
	if err := tx.WithContext(ctx).Where("in_emails = ?", true).Order("sort_no, id").Find(&fields).Error; err != nil {
		return nil, fmt.Errorf("read the custom fields in emails: %w", err)
	}
	out := make([]models.CustomField, 0, len(fields))
	for _, on := range Records() {
		for _, f := range fields {
			if f.RecordKind == on {
				out = append(out, f)
			}
		}
	}
	return out, nil
}

// Form is what held holds as a form shows it, by variable: a string, or for
// several of a list the list of its choices. A field holding nothing is left
// out, which a form shows empty, and a yes-or-no field as no.
func Form(held []Held) map[string]any {
	out := make(map[string]any, len(held))
	for _, h := range held {
		switch {
		case h.Value == "":
			continue
		case h.Kind == models.FieldSeveralOf:
			out[h.VarName] = models.FieldChoices(h.Kind, h.Value)
		default:
			out[h.VarName] = h.Value
		}
	}
	return out
}

// Set checks what entered holds for the fields of the record with id, of
// kind on, and keeps it through tx, at now. It says the names of the fields
// whose value changed, in their order, for the trail; none when nothing did.
// A value a field does not take is refused, naming the field (fields.<var>),
// for the form to say so under it, and nothing is kept.
func Set(ctx context.Context, tx *gorm.DB, on string, id uint64, entered Entered, now time.Time) ([]string, error) {
	return set(ctx, tx, on, id, entered, now, everyField)
}

// SetByCustomer is Set for a customer, with id, changing their own fields in
// the portal: only those the portal shows and lets them change are changed,
// and any other entered names is passed over.
func SetByCustomer(ctx context.Context, tx *gorm.DB, id uint64, entered Entered, now time.Time) ([]string, error) {
	return set(ctx, tx, models.FieldOnCustomer, id, entered, now, theirs)
}

// theirs reports whether a customer may change f in the portal: a field on
// customers that the portal shows them and lets them change.
func theirs(f *models.CustomField) bool { return f.InPortal && f.CustomerEdits }

// everyField is every field, as staff may change and are asked for each.
func everyField(*models.CustomField) bool { return true }

func set(ctx context.Context, tx *gorm.DB, on string, id uint64, entered Entered, now time.Time,
	may func(*models.CustomField) bool,
) ([]string, error) {
	if len(entered) == 0 {
		return nil, nil
	}
	fields, err := Fields(ctx, tx, on)
	if err != nil {
		return nil, err
	}
	rows, err := kept(ctx, tx, fields, id)
	if err != nil {
		return nil, err
	}
	var names []string
	for i := range fields {
		f := &fields[i]
		typed, ok := entered[f.VarName]
		if !ok || !may(f) {
			continue
		}
		row, had := rows[f.ID]
		value, err := check(f, typed, row.Value)
		if err != nil {
			return nil, err
		}
		if same(f, value, row.Value) {
			continue
		}
		switch {
		case value == "":
			err = tx.WithContext(ctx).Delete(&row).Error
		case had:
			err = tx.WithContext(ctx).Model(&row).Updates(map[string]any{"value": value, "updated_at": now}).Error
		default:
			err = tx.WithContext(ctx).Create(&models.CustomValue{FieldID: f.ID, RecordID: id, Value: value, UpdatedAt: now}).Error
		}
		if err != nil {
			return nil, fmt.Errorf("keep what %s holds: %w", f.Name, err)
		}
		names = append(names, f.Name)
	}
	return names, nil
}

// Missing refuses the record with id, of kind on, whose customer is c, while
// a field required of it holds nothing: one required always, or one required
// while c holds yes in a field of theirs, which c does. A customer is their
// own record. The refusal names the first such field, under it on the form
// (fields.<var>), and why it is required; nil when nothing is missing. A
// yes-or-no field always holds an answer, no until it is yes.
func Missing(ctx context.Context, tx *gorm.DB, on string, id uint64, c models.Customer) error {
	return missing(ctx, tx, on, id, c, false)
}

// MissingByCustomer is Missing for customer c changing their own fields in
// the portal (SetByCustomer): only a field they may change there is asked of
// them, as one they cannot change is staff's to fill in. Why one is required
// is said only by a field the portal shows them: one required while a field
// kept from them is yes is said to be required, and no more.
func MissingByCustomer(ctx context.Context, tx *gorm.DB, c models.Customer) error {
	return missing(ctx, tx, models.FieldOnCustomer, c.ID, c, true)
}

func missing(ctx context.Context, tx *gorm.DB, on string, id uint64, c models.Customer, byCustomer bool) error {
	held, err := Holding(ctx, tx, on, id)
	if err != nil {
		return err
	}
	var whose []Held
	for _, h := range held {
		if !h.Required || h.Kind == models.FieldYesNo || h.Value != "" || (byCustomer && !theirs(&h.CustomField)) {
			continue
		}
		refused := apierr.Validation("%s is required.", h.Name)
		if h.RequiredWhenID != nil {
			if whose == nil {
				if whose, err = customers(ctx, tx, on, held, c.ID); err != nil {
					return err
				}
			}
			at := slices.IndexFunc(whose, func(t Held) bool { return t.ID == *h.RequiredWhenID })
			if at < 0 || whose[at].Value != models.FieldYes {
				continue
			}
			if why := whose[at]; !byCustomer || why.InPortal {
				refused = apierr.Validation("%s is required: %s's %s is yes.", h.Name, c.Name, why.Name)
			}
		}
		return refused.WithDetails(map[string]any{"field": "fields." + h.VarName})
	}
	return nil
}

// Asked are the fields on records of kind on that one of customer c's must
// hold, in their order, as Missing refuses one without them: each required
// always, and each required while c holds yes in a field of theirs, which c
// does. A yes-or-no field is never asked, as it always holds an answer. A
// form that asks for no other field asks for these, so that what it records
// is not refused for a field it never showed: a payment recorded in the
// window over one invoice.
func Asked(ctx context.Context, tx *gorm.DB, on string, c models.Customer) ([]models.CustomField, error) {
	fields, err := Fields(ctx, tx, on)
	if err != nil {
		return nil, err
	}
	out := []models.CustomField{}
	var theirs []Held
	for _, f := range fields {
		if !f.Required || f.Kind == models.FieldYesNo {
			continue
		}
		if f.RequiredWhenID != nil {
			if theirs == nil {
				if theirs, err = Holding(ctx, tx, models.FieldOnCustomer, c.ID); err != nil {
					return nil, err
				}
			}
			at := slices.IndexFunc(theirs, func(t Held) bool { return t.ID == *f.RequiredWhenID })
			if at < 0 || theirs[at].Value != models.FieldYes {
				continue
			}
		}
		out = append(out, f)
	}
	return out, nil
}

// Frozen is what a document of kind on, with id, sent now to c keeps of its
// custom fields (models.SentAs): its own that hold something (Own), and c's
// that a customer is shown and hold something, each in its order.
func Frozen(ctx context.Context, tx *gorm.DB, on string, id uint64, c models.Customer) (own, theirs []models.SentField,
	err error,
) {
	if own, err = Own(ctx, tx, on, id); err != nil {
		return nil, nil, err
	}
	customer, err := Holding(ctx, tx, models.FieldOnCustomer, c.ID)
	if err != nil {
		return nil, nil, err
	}
	for _, h := range customer {
		if v := answer(h); v != "" && h.Shown() {
			theirs = append(theirs, h.Sent(v))
		}
	}
	return own, theirs, nil
}

// Own is what the record with id, of kind on, holds in its own fields as a
// document of it keeps them: each field that holds something, in the list's
// order, staff's alone among them, which a document keeps for staff's pages
// but does not print. A yes-or-no field always holds an answer, no until it
// is yes. A receipt, drawn afresh each time it is asked for, prints its
// payment's as they are then.
func Own(ctx context.Context, tx *gorm.DB, on string, id uint64) ([]models.SentField, error) {
	held, err := Holding(ctx, tx, on, id)
	if err != nil {
		return nil, err
	}
	var out []models.SentField
	for _, h := range held {
		if v := answer(h); v != "" {
			out = append(out, h.Sent(v))
		}
	}
	return out, nil
}

// PortalField is a field on customers as the portal shows it to the customer
// whose it is, on Company details: the field, what they hold in it, and
// RequiredWhen, the variable of the yes-or-no field of theirs it is required
// while, "" for one required always or not at all.
type PortalField struct {
	Held
	RequiredWhen string
}

// Portal are the fields on customers that the portal shows customer c, each
// In the portal, with what c holds in it, in the list's order: Company
// details shows them, and lets c change those that say so (CustomerEdits).
// One required while a yes-or-no field kept from c is yes is said to be
// required, or not, as that field holds now, so that the page marks it as
// saving will ask for it (MissingByCustomer) without showing why.
func Portal(ctx context.Context, tx *gorm.DB, c models.Customer) ([]PortalField, error) {
	held, err := Holding(ctx, tx, models.FieldOnCustomer, c.ID)
	if err != nil {
		return nil, err
	}
	out := []PortalField{}
	for _, h := range held {
		if !h.InPortal {
			continue
		}
		f := PortalField{Held: h}
		if id := h.RequiredWhenID; id != nil {
			at := slices.IndexFunc(held, func(w Held) bool { return w.ID == *id })
			if at >= 0 && held[at].InPortal {
				f.RequiredWhen = held[at].VarName
			} else {
				f.Required = f.Required && at >= 0 && held[at].Value == models.FieldYes
			}
			f.RequiredWhenID = nil
		}
		out = append(out, f)
	}
	return out, nil
}

// Forget takes away what the record with id, of kind on, holds in its
// fields, as the record itself goes: a draft deleted.
func Forget(ctx context.Context, tx *gorm.DB, on string, id uint64) error {
	ids := tx.Model(&models.CustomField{}).Select("id").Where("record_kind = ?", on)
	if err := tx.WithContext(ctx).Where("record_id = ? AND field_id IN (?)", id, ids).
		Delete(&models.CustomValue{}).Error; err != nil {
		return fmt.Errorf("take away what the %s's custom fields hold: %w", on, err)
	}
	return nil
}

// answer is what h holds as a document says it: what it holds, or for a
// yes-or-no field never set, no.
func answer(h Held) string {
	if h.Value == "" && h.Kind == models.FieldYesNo {
		return models.FieldNo
	}
	return h.Value
}

// customers are the fields of the customer with id, each with what they
// hold: held itself when the record is that customer.
func customers(ctx context.Context, tx *gorm.DB, on string, held []Held, id uint64) ([]Held, error) {
	if on == models.FieldOnCustomer {
		return held, nil
	}
	return Holding(ctx, tx, models.FieldOnCustomer, id)
}

// kept are the rows of what the record with id holds in fields, by field.
func kept(ctx context.Context, tx *gorm.DB, fields []models.CustomField, id uint64) (map[uint64]models.CustomValue,
	error,
) {
	out := map[uint64]models.CustomValue{}
	if len(fields) == 0 {
		return out, nil
	}
	ids := make([]uint64, 0, len(fields))
	for _, f := range fields {
		ids = append(ids, f.ID)
	}
	var rows []models.CustomValue
	if err := tx.WithContext(ctx).Where("record_id = ? AND field_id IN ?", id, ids).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read what the custom fields hold: %w", err)
	}
	for _, r := range rows {
		out[r.FieldID] = r
	}
	return out, nil
}

// same reports whether value, as it would be kept, is what was kept: for a
// yes-or-no field, no and never set are one.
func same(f *models.CustomField, value, was string) bool {
	if f.Kind == models.FieldYesNo {
		return (value == models.FieldYes) == (was == models.FieldYes)
	}
	return value == was
}

// Value is what typed holds for f as a record keeps it, "" for nothing, as
// Set takes it from a form: a JSON string for every type but several of a
// list, whose value is a JSON list of its choices. A value f does not take
// is refused as Set refuses it, naming f. An import checks what the records
// of its file hold with it (services/imports), so that they are kept as
// what a form saves is.
func Value(f *models.CustomField, typed json.RawMessage) (string, error) {
	return check(f, typed, "")
}

// check is what typed holds for f as it is kept: "" for nothing. was is what
// the record holds already, which stays acceptable when f's choices no
// longer offer it.
func check(f *models.CustomField, typed json.RawMessage, was string) (string, error) {
	if f.Kind == models.FieldSeveralOf {
		return several(f, typed, was)
	}
	var s *string
	if err := json.Unmarshal(typed, &s); err != nil {
		return "", refuse(f, "%s takes text, as a form types it.", f.Name)
	}
	if s == nil {
		return "", nil
	}
	t := strings.Join(strings.Fields(*s), " ")
	if t == "" {
		return "", nil
	}
	switch f.Kind {
	case models.FieldNumber:
		if !number.MatchString(t) {
			return "", refuse(f, "%s takes a number, such as 12 or 3.5.", f.Name)
		}
	case models.FieldDate:
		if _, err := time.Parse(time.DateOnly, t); err != nil {
			return "", refuse(f, "%s takes a date, as YYYY-MM-DD.", f.Name)
		}
	case models.FieldYesNo:
		switch strings.ToLower(t) {
		case models.FieldYes:
			return models.FieldYes, nil
		case models.FieldNo:
			return "", nil
		}
		return "", refuse(f, "%s is yes or no.", f.Name)
	case models.FieldOneOf:
		return choice(f, t, []string{was})
	default:
		if utf8.RuneCountInString(t) > maxText {
			return "", refuse(f, "%s is %d characters at most.", f.Name, maxText)
		}
	}
	return t, nil
}

// several is what typed holds for f, several of a list, as it is kept: the
// choices it names in the list's order, then those no longer listed that
// the record held already, as a JSON list; "" for none.
func several(f *models.CustomField, typed json.RawMessage, was string) (string, error) {
	var picked []string
	if err := json.Unmarshal(typed, &picked); err != nil {
		return "", refuse(f, "%s takes a list of its choices.", f.Name)
	}
	held := models.FieldChoices(f.Kind, was)
	chosen := map[string]bool{}
	for _, p := range picked {
		p = strings.Join(strings.Fields(p), " ")
		if p == "" {
			continue
		}
		c, err := choice(f, p, held)
		if err != nil {
			return "", err
		}
		chosen[c] = true
	}
	var out []string
	for _, c := range append(slices.Clone(f.Choices), held...) {
		if chosen[c] && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return "", nil
	}
	b, _ := json.Marshal(out) // a list of strings always encodes
	return string(b), nil
}

// choice is t as f lists it, whatever its case, or as the record held it
// already among held, which a choice taken off the list leaves it holding.
func choice(f *models.CustomField, t string, held []string) (string, error) {
	key := utils.FoldName(t)
	for _, c := range append(slices.Clone(f.Choices), held...) {
		if c != "" && utils.FoldName(c) == key {
			return c, nil
		}
	}
	return "", refuse(f, "%s has no choice “%s”.", f.Name, t)
}

// refuse is a refusal of what f was given, said under it on the form.
func refuse(f *models.CustomField, format string, args ...any) error {
	return apierr.Validation(format, args...).WithDetails(map[string]any{"field": "fields." + f.VarName})
}
