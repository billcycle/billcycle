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
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/utils"
)

// The longest a field's name, its variable and each of its choices may be,
// and the most choices a list may offer: as long as a name is ever wanted,
// and as many as a select can usefully show.
const (
	maxName    = 100
	maxVar     = 64
	maxChoice  = 100
	maxChoices = 100
)

// errRace is two fields saved at once on one record with a name or a
// variable in common: the index refused the second.
var errRace = errors.New("another field was saved with the same name at the same moment")

// Input is the Add a field window. On and Kind are the record and the type a
// new field is added with; a field changed keeps its own, and its variable,
// whatever they say.
type Input struct {
	On   string
	Kind string
	Name string
	// Choices are what one of a list and several of a list offer, in their
	// order; every other type has none, whatever is typed.
	Choices []string
	// Where it shows beyond admin.
	OnPDF    bool
	InPortal bool
	InEmails bool
	// CustomerEdits lets the customer change a field of theirs that the
	// portal shows; it means nothing on another record, or one the portal
	// does not show, and is kept off there.
	CustomerEdits bool
	Required      bool
	// RequiredWhen is the variable of the yes-or-no field on customers whose
	// yes makes it required; "" is always. It means nothing while Required
	// is off.
	RequiredWhen string
}

// Listed is a field as Settings › Custom fields lists it: the field; the
// variable of the field its Required depends on ("" for none); and how many
// records hold something in it, which removing it would take away.
type Listed struct {
	models.CustomField
	When   string
	Values int64
}

// List is every field, in the list's order: by record, as Records has them,
// then the first added first.
func (s *Service) List(ctx context.Context) ([]Listed, error) {
	var fields []models.CustomField
	if err := s.db.WithContext(ctx).Order("sort_no, id").Find(&fields).Error; err != nil {
		return nil, fmt.Errorf("list the custom fields: %w", err)
	}
	var counts []struct {
		FieldID uint64
		N       int64
	}
	if err := s.db.WithContext(ctx).Model(&models.CustomValue{}).Select("field_id, COUNT(*) AS n").
		Group("field_id").Find(&counts).Error; err != nil {
		return nil, fmt.Errorf("count what the custom fields hold: %w", err)
	}
	held := make(map[uint64]int64, len(counts))
	for _, c := range counts {
		held[c.FieldID] = c.N
	}
	vars := make(map[uint64]string, len(fields))
	for _, f := range fields {
		vars[f.ID] = f.VarName
	}
	order := Records()
	slices.SortStableFunc(fields, func(a, b models.CustomField) int {
		return cmp.Compare(slices.Index(order, a.RecordKind), slices.Index(order, b.RecordKind))
	})
	out := make([]Listed, 0, len(fields))
	for _, f := range fields {
		l := Listed{CustomField: f, Values: held[f.ID]}
		if f.RequiredWhenID != nil {
			l.When = vars[*f.RequiredWhenID]
		}
		out = append(out, l)
	}
	return out, nil
}

// Add adds a field, at the end of its record's, with the variable its name
// makes.
func (s *Service) Add(ctx context.Context, by audit.Actor, in Input) (*models.CustomField, error) {
	f, err := Make(in)
	if err != nil {
		return nil, err
	}
	now := s.now()
	f.AddedBy, f.CreatedAt, f.UpdatedAt = by.Name, now, now
	if by.ID != nil {
		f.AddedByID = *by.ID
	}
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		if err := when(ctx, tx, f, in); err != nil {
			return err
		}
		if err := clash(ctx, tx, f, true); err != nil {
			return err
		}
		var last []int
		if err := tx.WithContext(ctx).Model(&models.CustomField{}).Where("record_kind = ?", f.RecordKind).
			Order("sort_no DESC").Limit(1).Pluck("sort_no", &last).Error; err != nil {
			return fmt.Errorf("find the last field on %ss: %w", f.RecordKind, err)
		}
		f.SortNo = 1
		if len(last) > 0 {
			f.SortNo = last[0] + 1
		}
		if err := tx.WithContext(db.ExpectDuplicate(ctx)).Create(f).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) || db.IsDuplicateKey(err) {
				return errRace
			}
			return fmt.Errorf("add the field: %w", err)
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionAdded,
			Details: map[string]any{"name": f.Name, "on": f.RecordKind, "kind": f.Kind, "var": f.VarName},
		})
	})
	if err != nil {
		return nil, s.raced(ctx, err, f, true)
	}
	s.log.Info("custom field added", "on", f.RecordKind, "var", f.VarName, "by", by.Name)
	return f, nil
}

// Make is the field in describes as Add keeps one, or what Add refuses it
// for, under the window's field (details "field"): on its record, of its
// type, named, with its choices, where it shows, whether it is required,
// and the variable its name makes. Who added it and when, where it goes
// in its record's list, the field its Required depends on, and whether
// another is called the same are the caller's to see to. An import makes
// the fields its file brings with it (services/imports), so that they are
// kept as one added by hand is.
func Make(in Input) (*models.CustomField, error) {
	f := &models.CustomField{RecordKind: strings.TrimSpace(in.On), Kind: strings.TrimSpace(in.Kind)}
	if !slices.Contains(Records(), f.RecordKind) {
		return nil, invalid("on", "There is no record %q for a field to be on.", in.On)
	}
	if !slices.Contains(Kinds(), f.Kind) {
		return nil, invalid("kind", "There is no type of field %q.", in.Kind)
	}
	if err := fill(f, in); err != nil {
		return nil, err
	}
	if f.VarName = VarName(f.Name); f.VarName == "" {
		return nil, invalid("name", "A field's name needs a letter or a digit, to make its variable from.")
	}
	return f, nil
}

// Change saves the window over the field with id: its name, its choices,
// where it shows and whether it is required. Its record, its type and its
// variable stay, so that what records hold in it stays of its type and a
// template naming it goes on working. A choice taken off the list stays on
// the records that hold it. The trail names what changed, and nothing is
// written when nothing did.
func (s *Service) Change(ctx context.Context, by audit.Actor, id uint64, in Input) (*models.CustomField, error) {
	var f *models.CustomField
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var err error
		if f, err = find(ctx, tx, id); err != nil {
			return err
		}
		before := *f
		before.Choices = slices.Clone(f.Choices)
		if err := fill(f, in); err != nil {
			return err
		}
		if err := when(ctx, tx, f, in); err != nil {
			return err
		}
		if before.InEmails && !f.InEmails {
			if err := s.written(ctx, tx, f, "in_emails", "out of emails"); err != nil {
				return err
			}
		}
		fields := changed(&before, f)
		if len(fields) == 0 {
			return nil
		}
		if f.NameKey != before.NameKey {
			if err := clash(ctx, tx, f, false); err != nil {
				return err
			}
		}
		now := s.now()
		f.UpdatedAt = now
		if err := tx.WithContext(db.ExpectDuplicate(ctx)).Save(f).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) || db.IsDuplicateKey(err) {
				return errRace
			}
			return fmt.Errorf("change the field: %w", err)
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionChanged,
			Details: map[string]any{"name": f.Name, "on": f.RecordKind, "var": f.VarName, "fields": fields},
		})
	})
	if err != nil {
		return nil, s.raced(ctx, err, f, false)
	}
	return f, nil
}

// Remove takes the field with id away, with what every record holds in it.
// A yes-or-no field another field's Required depends on stays until that
// one no longer does: taken away, it would leave the other required on a
// condition nobody can see.
func (s *Service) Remove(ctx context.Context, by audit.Actor, id uint64) error {
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		f, err := find(ctx, tx, id)
		if err != nil {
			return err
		}
		var needs []models.CustomField
		if err := tx.WithContext(ctx).Where("required_when_id = ?", f.ID).Order("sort_no, id").Limit(1).
			Find(&needs).Error; err != nil {
			return fmt.Errorf("look for a field required by it: %w", err)
		}
		if len(needs) > 0 {
			return apierr.Conflict("%s is required while %s is yes. Change that first.", needs[0].Name, f.Name).
				WithDetails(map[string]any{"field": "required_when", "id": needs[0].ID})
		}
		if err := s.written(ctx, tx, f, "", "away"); err != nil {
			return err
		}
		gone := tx.WithContext(ctx).Where("field_id = ?", f.ID).Delete(&models.CustomValue{})
		if gone.Error != nil {
			return fmt.Errorf("remove what the field holds: %w", gone.Error)
		}
		if err := tx.WithContext(ctx).Delete(f).Error; err != nil {
			return fmt.Errorf("remove the field: %w", err)
		}
		return audit.Record(ctx, tx, s.now(), audit.Event{
			Actor: by, Action: ActionRemoved,
			Details: map[string]any{"name": f.Name, "on": f.RecordKind, "var": f.VarName, "values": gone.RowsAffected},
		})
	})
}

// written refuses, through tx, to take f's variable out from under an email
// template that writes it, naming the template by its kind and language
// for the page to say which, and field, the setting that would take it
// ("" for the field itself), where Settings › Custom fields says so. how is
// where the field would go, for the words.
func (s *Service) written(ctx context.Context, tx *gorm.DB, f *models.CustomField, field, how string) error {
	if s.templates == nil {
		return nil
	}
	variable := f.RecordKind + "." + f.VarName
	kind, lang, err := s.templates.Writing(ctx, tx, variable)
	if err != nil || kind == "" {
		return err
	}
	details := map[string]any{"template": kind, "language": lang, "var": variable}
	if field != "" {
		details["field"] = field
	}
	return apierr.InUse("An email template writes {{%s}}: take it out of the template, under Settings › Email "+
		"templates, before taking %s %s.", variable, f.Name, how).WithDetails(details)
}

// VarName is the second half of a field's variable, made from its name as
// the window shows it while it is typed: lower-cased, with each run of
// anything but a letter or a digit from a to z one underscore, none at
// either end, and no longer than the column. "PO required" is po_required;
// a name of no such letter or digit makes none.
func VarName(name string) string {
	var b strings.Builder
	gap := false
	for _, r := range strings.ToLower(name) {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			gap = true
			continue
		}
		if gap && b.Len() > 0 {
			b.WriteByte('_')
		}
		gap = false
		b.WriteRune(r)
	}
	v := b.String()
	if len(v) > maxVar {
		v = strings.TrimRight(v[:maxVar], "_")
	}
	return v
}

// fill sets f's name, choices, where it shows and whether it is required
// from in, as they will be kept, or says which is wrong. Its record and type
// are already set. The field Required depends on is when's to find.
func fill(f *models.CustomField, in Input) error {
	name := strings.Join(strings.Fields(in.Name), " ")
	switch {
	case name == "":
		return invalid("name", "A field needs a name.")
	case !utf8.ValidString(name):
		return invalid("name", "That is not text.")
	case utf8.RuneCountInString(name) > maxName:
		return invalid("name", "That is too long: %d characters at most.", maxName)
	}
	choices := []string{}
	if f.Listed() {
		var err error
		if choices, err = choicesOf(in.Choices); err != nil {
			return err
		}
	}
	f.Name, f.NameKey, f.Choices = name, utils.FoldName(name), choices
	f.OnPDF, f.InPortal, f.InEmails = in.OnPDF, in.InPortal, in.InEmails
	// A project has no PDF, no page in the portal and no email to show a
	// field in, so one on projects is staff's alone, whatever was ticked:
	// the list says so, rather than where it could never be.
	if f.RecordKind == models.FieldOnProject {
		f.OnPDF, f.InPortal, f.InEmails = false, false, false
	}
	f.CustomerEdits = in.CustomerEdits && in.InPortal && f.RecordKind == models.FieldOnCustomer
	f.Required = in.Required
	return nil
}

// choicesOf are the choices typed, one a line, as they are kept: each
// trimmed, the empty lines left out, and none twice.
func choicesOf(typed []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, c := range typed {
		c = strings.Join(strings.Fields(c), " ")
		switch {
		case c == "":
			continue
		case !utf8.ValidString(c):
			return nil, invalid("choices", "That is not text.")
		case utf8.RuneCountInString(c) > maxChoice:
			return nil, invalid("choices", "“%s” is too long: a choice is %d characters at most.", c, maxChoice)
		case seen[utils.FoldName(c)]:
			return nil, invalid("choices", "“%s” is listed twice.", c)
		}
		seen[utils.FoldName(c)] = true
		out = append(out, c)
	}
	switch {
	case len(out) == 0:
		return nil, invalid("choices", "A list needs its choices, one a line.")
	case len(out) > maxChoices:
		return nil, invalid("choices", "That is too many choices: %d at most.", maxChoices)
	}
	return out, nil
}

// when sets the field f's Required depends on from in: the yes-or-no field
// on customers in names, which must be another field than f, or none, for a
// field required always or not at all.
func when(ctx context.Context, tx *gorm.DB, f *models.CustomField, in Input) error {
	f.RequiredWhenID = nil
	name := strings.TrimSpace(in.RequiredWhen)
	if !in.Required || name == "" {
		return nil
	}
	var found []models.CustomField
	if err := tx.WithContext(ctx).Where("record_kind = ? AND var_name = ?", models.FieldOnCustomer, name).
		Limit(1).Find(&found).Error; err != nil {
		return fmt.Errorf("read the field it is required by: %w", err)
	}
	if len(found) == 0 || found[0].Kind != models.FieldYesNo || found[0].ID == f.ID {
		return invalid("required_when", "A field can be required only by a yes-or-no field on customers, other than itself.")
	}
	f.RequiredWhenID = &found[0].ID
	return nil
}

// changed names what differs between before and after, as the trail lists
// it.
func changed(before, after *models.CustomField) []string {
	var fields []string
	sameWhen := (before.RequiredWhenID == nil) == (after.RequiredWhenID == nil) &&
		(before.RequiredWhenID == nil || *before.RequiredWhenID == *after.RequiredWhenID)
	for _, f := range []struct {
		name string
		same bool
	}{
		{"name", before.Name == after.Name},
		{"choices", slices.Equal(before.Choices, after.Choices)},
		{"shows", before.OnPDF == after.OnPDF && before.InPortal == after.InPortal && before.InEmails == after.InEmails},
		{"customer_edits", before.CustomerEdits == after.CustomerEdits},
		{"required", before.Required == after.Required && sameWhen},
	} {
		if !f.same {
			fields = append(fields, f.name)
		}
	}
	return fields
}

// find is the field with id, locked for the transaction.
func find(ctx context.Context, tx *gorm.DB, id uint64) (*models.CustomField, error) {
	var f models.CustomField
	if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&f, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apierr.NotFound("There is no custom field %d.", id)
		}
		return nil, fmt.Errorf("read the field: %w", err)
	}
	return &f, nil
}

// clash refuses f when another field on its record has its name, or, for a
// field being added (adding), its variable, saying so under the name, which
// the variable is made from.
func clash(ctx context.Context, tx *gorm.DB, f *models.CustomField, adding bool) error {
	var others []models.CustomField
	q := tx.WithContext(ctx).Where("record_kind = ? AND id <> ?", f.RecordKind, f.ID)
	if adding {
		q = q.Where("name_key = ? OR var_name = ?", f.NameKey, f.VarName)
	} else {
		q = q.Where("name_key = ?", f.NameKey)
	}
	if err := q.Order("id").Find(&others).Error; err != nil {
		return fmt.Errorf("look for a field with that name: %w", err)
	}
	for _, o := range others {
		if o.NameKey == f.NameKey {
			return apierr.Conflict("Another field on %s is called that.", plural(f.RecordKind)).
				WithDetails(map[string]any{"field": "name", "id": o.ID})
		}
	}
	if len(others) > 0 {
		return apierr.Conflict("%s on %s has the variable {{%s.%s}} already.", others[0].Name,
			plural(f.RecordKind), f.RecordKind, f.VarName).
			WithDetails(map[string]any{"field": "name", "id": others[0].ID})
	}
	return nil
}

// raced turns the index's refusal of a field saved at the same moment as
// another into what the window would have said a moment later: the clash, or
// a request to save again.
func (s *Service) raced(ctx context.Context, err error, f *models.CustomField, adding bool) error {
	if !errors.Is(err, errRace) {
		return err
	}
	if checkErr := clash(ctx, s.db, f, adding); checkErr != nil {
		return checkErr
	}
	return apierr.Conflict("Another field was saved at the same moment. Save again.")
}

// plural is a record's word, as a refusal names the fields on it.
func plural(on string) string { return on + "s" }

// invalid is a refusal of the window's field named, which it shows under
// it.
func invalid(field, format string, args ...any) error {
	return apierr.Validation(format, args...).WithDetails(map[string]any{"field": field})
}
