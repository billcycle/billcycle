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
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/counters"
)

// ActionUndone is the trail's word for an import taken back out: its file,
// the day it was imported, and the counts that stayed where they were, as
// they moved since.
const ActionUndone = "data.import_undone"

// What an undo that ended without undoing anything says: one the server
// stopped during, and one that went wrong for a reason of BillCycle's own,
// which is logged.
const (
	undoStopped apierr.Phrase = "BillCycle stopped while it undid the import. Nothing was undone."
	undoFailed  apierr.Phrase = "Something went wrong on the server, and nothing was undone. Try again."
)

// since says, of each table an import writes, what a row added since that
// the import did not write means, and what one of its rows changed since
// does: the reasons undo gives for being refused.
var since = map[string]struct{ added, changed apierr.Phrase }{
	"custom_values": {"a record's custom fields have been filled in since",
		"what a record holds in a custom field has changed since"},
	"earlier_links": {"an earlier link has been added since", "an earlier link has changed since"},
	"document_links": {"a link to an invoice or a quote has been made since",
		"a link to an invoice or a quote has changed since"},
	"refund_allocations":      {"a refund has been given since", "a refund has changed since"},
	"refunds":                 {"a refund has been given since", "a refund has changed since"},
	"credit_note_allocations": {"a credit note has been applied since", "a credit note has changed since"},
	"credit_note_taxes":       {"a credit note has been issued since", "a credit note has changed since"},
	"credit_notes":            {"a credit note has been issued since", "a credit note has changed since"},
	"payment_allocations":     {"an invoice has been paid since", "a payment has changed since"},
	"payments":                {"a payment has been recorded since", "a payment has changed since"},
	"time_entries":            {"time has been logged since", "logged time has changed since"},
	"late_fees":               {"a late fee has been added to an invoice since", "a late fee has changed since"},
	"invoice_taxes":           {"an invoice has been added or changed since", "an invoice has changed since"},
	"invoice_lines":           {"an invoice has been added or changed since", "an invoice has changed since"},
	"invoices":                {"an invoice has been added since", "an invoice has changed since"},
	"project_milestones":      {"a milestone has been added to a project since", "a milestone has changed since"},
	"project_tasks":           {"a task has been added to a project since", "a task has changed since"},
	"projects":                {"a project has been added since", "a project has changed since"},
	"subscription_changes":    {"a subscription has changed since", "a subscription has changed since"},
	"subscription_lines":      {"a subscription has been added or changed since", "a subscription has changed since"},
	"subscriptions":           {"a subscription has been added since", "a subscription has changed since"},
	"quote_decisions":         {"a quote has been answered since", "a quote's answer has changed since"},
	"quote_taxes":             {"a quote has been added or changed since", "a quote has changed since"},
	"quote_lines":             {"a quote has been added or changed since", "a quote has changed since"},
	"quotes":                  {"a quote has been added since", "a quote has changed since"},
	"customer_notes":          {"a note has been added to a customer since", "a customer has changed since"},
	"customer_people":         {"someone has been added to a customer since", "a customer has changed since"},
	"people":                  {"someone has been added to a customer since", "a customer has changed since"},
	"customers":               {"a customer has been added since", "a customer has changed since"},
	"products":                {"a product has been added since", "a product has changed since"},
	"custom_fields":           {"a custom field has been added since", "a custom field has changed since"},
}

// namer is a column of a table BillCycle writes as it works that names a
// record of one of the tables an import writes: a row there that names an
// imported record means a customer or staff has used it, and the import is
// no longer only the import's.
type namer struct {
	table, column string
	// of is the table of the records it names, and kind, when set, the
	// value the row's kind column has when it names one of them, as a
	// document link's does.
	of, kind string
	// also, when set, is what else the row must be to be one of those it
	// stands for, as a staff's view of the portal's session is.
	also string
	// says is why undo is refused, as the end of a sentence.
	says apierr.Phrase
}

// namers are the columns that name imported records, in the order undo
// gives its reasons in.
var namers = []namer{
	{"portal_sessions", "customer_id", "customers", "", "viewer_id IS NULL", "a customer has signed in to the portal"},
	{"portal_sessions", "person_id", "people", "", "viewer_id IS NULL", "a customer has signed in to the portal"},
	{"portal_sessions", "customer_id", "customers", "", "viewer_id IS NOT NULL",
		"the portal has been viewed as a customer"},
	{"sign_in_links", "customer_id", "customers", "", "", "a customer has been sent a way into the portal"},
	{"sign_in_links", "person_id", "people", "", "", "a customer has been sent a way into the portal"},
	{"emails", "customer_id", "customers", "", "", "an email has been sent to a customer"},
	{"emails", "document_id", "invoices", "", "document_kind = '" + models.LinkInvoice + "'",
		"an invoice has been emailed"},
	{"emails", "document_id", "payments", "", "document_kind = '" + models.LinkReceipt + "'",
		"a receipt has been emailed"},
	{"statements", "customer_id", "customers", "", "", "a customer has been sent a statement"},
	{"document_links", "document_id", "invoices", models.LinkInvoice, "", "a link to an invoice has been made"},
	{"document_links", "document_id", "quotes", models.LinkQuote, "", "a link to a quote has been made"},
	{"scheduled_sends", "invoice_id", "invoices", "", "", "an invoice has been set to send"},
	{"payment_tries", "customer_id", "customers", "", "", "a customer has tried to pay"},
	{"payment_try_invoices", "invoice_id", "invoices", "", "", "a customer has tried to pay an invoice"},
	{"payment_methods", "customer_id", "customers", "", "", "a customer has saved a way to pay"},
	{"method_setups", "customer_id", "customers", "", "", "a customer has begun saving a way to pay"},
	{"autopay_agreements", "customer_id", "customers", "", "", "a customer has turned autopay on"},
	{"support_codes", "customer_id", "customers", "", "", "a support code has been sent to a customer"},
	{"late_fees", "invoice_id", "invoices", "", "", "a late fee has been added to an invoice"},
	{"timers", "project_id", "projects", "", "", "a timer has been started on a project"},
	{"custom_fields", "required_when_id", "custom_fields", "", "",
		"a custom field has been made required by one the import brought"},
}

// openedEarlier is why undo is refused once a link an import made for its
// earlier links has opened its document: a customer has used BillCycle.
const openedEarlier apierr.Phrase = "an invoice or a quote has been opened by its earlier link"

// templated is why undo is refused when an email template writes the
// variable of a custom field the import brought: taking the field away
// would leave the template one that no longer compiles.
const templated apierr.Phrase = "an email template writes a custom field the import brought"

// worked is why undo is refused when Activity holds an entry about an
// imported record that is not a sign-in or a setting.
const worked apierr.Phrase = "a customer's records have been worked on, as Activity shows"

// Undo starts taking the import with id back out, by by, in the
// background: every row it added, the last written first, in one
// transaction, with every row a CSV file's import changed put back as it
// was, and the counts it moved put back, each that still stands where it
// left it. It is refused, with the reason (Refusal), once anything done
// since names what it brought, or changed what it changed, as BillCycle
// then holds more than the import did and it would take that away too.
func (s *Service) Undo(ctx context.Context, by audit.Actor, id uint64) (*models.Import, error) {
	imp, err := s.current(ctx, id)
	if err != nil {
		return nil, err
	}
	if imp.Status == models.ImportUndoing {
		return nil, errRunning()
	}
	if imp.Status != models.ImportImported {
		return nil, apierr.Conflict("Only an import that was imported can be undone.")
	}
	reason, err := s.refusal(ctx, s.db, imp)
	if err != nil {
		return nil, err
	}
	if reason != "" {
		return nil, errNoUndo(reason)
	}
	if err := s.claimUndo(ctx, id); err != nil {
		return nil, err
	}
	s.enqueue(job{kind: runUndo, id: id, by: by})
	s.log.Info("import undo asked for", "import", id, "by", by.Name)
	return s.current(ctx, id)
}

// claimUndo claims the right to run for the undo of the import with id as
// it is asked for, rather than waiting its turn, as nothing else may begin
// while an import that holds records is taken out: one that is imported,
// unless it was moved on meanwhile.
func (s *Service) claimUndo(ctx context.Context, id uint64) error {
	now := s.now()
	res := s.db.WithContext(db.ExpectDuplicate(ctx)).Model(&models.Import{}).
		Where("id = ? AND status = ?", id, models.ImportImported).
		Updates(map[string]any{
			"status": models.ImportUndoing, "running_key": models.ImportRunning, "heartbeat_at": now, "problem": "",
			"updated_at": now,
		})
	switch {
	case db.IsDuplicateKey(res.Error):
		return errRunning()
	case res.Error != nil:
		return fmt.Errorf("start the undo: %w", res.Error)
	case res.RowsAffected == 0:
		return errChanged()
	}
	return nil
}

// errNoUndo refuses an undo for reason.
func errNoUndo(reason apierr.Phrase) *apierr.Error {
	return apierr.Conflict("Undo is no longer possible: %s.", reason)
}

// Refusal is why imp can no longer be undone, in words, or "" while it
// can, which the page says in place of Undo.
func (s *Service) Refusal(ctx context.Context, imp *models.Import) (apierr.Phrase, error) {
	return s.refusal(ctx, s.db, imp)
}

// refusal is why imp can no longer be undone, read through q, or "" while
// it can: the people who had a login invited as it ended, said before all
// else, as their invitations name what it brought in every way; a row
// added since to a table it wrote, which an ID above the highest the table
// held before it tells, unless it was a CSV file's, which goes beside what
// is added since as beside what was there before; a row elsewhere that
// names a record it added, as a customer's sign-in to the portal does, a
// link it made for an earlier link that has opened its document, an email
// template that writes a custom field it brought, or an entry in Activity
// about one that is not a sign-in or a setting; a row it wrote, or a CSV
// file's import changed, that has changed since, or gone, which its sum
// tells; or a custom field a CSV file's import emptied on a record that
// holds something on it again.
func (s *Service) refusal(ctx context.Context, q *gorm.DB, imp *models.Import) (apierr.Phrase, error) {
	var res Result
	if err := json.Unmarshal([]byte(imp.Result), &res); err != nil {
		return "", fmt.Errorf("read what the import came to: %w", err)
	}
	if res.Invited > 0 {
		return invitedReason, nil
	}
	var before map[string]uint64
	if err := json.Unmarshal([]byte(imp.IDsBefore), &before); err != nil {
		return "", fmt.Errorf("read where the tables stood before the import: %w", err)
	}
	// What the import added, apart from the rows of a CSV file's that it
	// changed.
	mine := func(table string) *gorm.DB {
		return q.Model(&models.ImportRow{}).Select("row_id").
			Where("import_id = ? AND table_name = ? AND earlier_values IS NULL", imp.ID, table)
	}
	// A CSV file goes beside the records BillCycle holds, those added
	// since as much as those before it.
	for _, t := range slices.Backward(carried) {
		if shared[t.name] || imp.Source == models.ImportSourceCSV {
			continue
		}
		var ids []uint64
		if err := q.WithContext(ctx).Table(t.name).Where("id > ? AND id NOT IN (?)", before[t.name], mine(t.name)).
			Limit(1).Pluck("id", &ids).Error; err != nil {
			return "", fmt.Errorf("look for %s added since: %w", t.name, err)
		}
		if len(ids) > 0 {
			return since[t.name].added, nil
		}
	}
	for _, n := range namers {
		x := q.WithContext(ctx).Table(n.table).Where(n.column+" IN (?)", mine(n.of))
		if n.kind != "" {
			x = x.Where("kind = ?", n.kind)
		}
		if n.also != "" {
			x = x.Where(n.also)
		}
		// A row the import wrote itself names nothing it did not bring.
		if isCarried(n.table) {
			x = x.Where("id NOT IN (?)", mine(n.table))
		}
		var ids []uint64
		if err := x.Limit(1).Pluck("id", &ids).Error; err != nil {
			return "", fmt.Errorf("look for %s naming what was imported: %w", n.table, err)
		}
		if len(ids) > 0 {
			return n.says, nil
		}
	}
	var opened []uint64
	if err := q.WithContext(ctx).Model(&models.DocumentLink{}).Where("id IN (?) AND views > 0", mine("document_links")).
		Limit(1).Pluck("id", &opened).Error; err != nil {
		return "", fmt.Errorf("look for an earlier link opened: %w", err)
	}
	if len(opened) > 0 {
		return openedEarlier, nil
	}
	if s.uses.Templates != nil {
		var fields []models.CustomField
		if err := q.WithContext(ctx).Where("id IN (?)", mine("custom_fields")).Order("id").Find(&fields).
			Error; err != nil {
			return "", fmt.Errorf("read the custom fields the import brought: %w", err)
		}
		for _, f := range fields {
			kind, _, err := s.uses.Templates.Writing(ctx, q, f.RecordKind+"."+f.VarName)
			if err != nil {
				return "", err
			}
			if kind != "" {
				return templated, nil
			}
		}
	}
	var actions []string
	if err := q.WithContext(ctx).Model(&models.Activity{}).Distinct("action").
		Where("customer_id IN (?) OR (subject_kind = ? AND subject_id IN (?)) OR (subject_kind = ? AND "+
			"subject_id IN (?))", mine("customers"), models.SubjectProduct, mine("products"), models.SubjectProject,
			mine("projects")).Pluck("action", &actions).Error; err != nil {
		return "", fmt.Errorf("look for activity about what was imported: %w", err)
	}
	if slices.ContainsFunc(actions, s.uses.AboutRecords) {
		return worked, nil
	}
	for _, t := range slices.Backward(carried) {
		var rows []models.ImportRow
		if err := q.WithContext(ctx).Where("import_id = ? AND table_name = ?", imp.ID, t.name).Order("row_id").
			Find(&rows).Error; err != nil {
			return "", fmt.Errorf("read the %s the import wrote: %w", t.name, err)
		}
		ids := make([]uint64, len(rows))
		for i, r := range rows {
			ids[i] = r.RowID
		}
		sums, err := sumsOf(ctx, q, t, ids)
		if err != nil {
			return "", err
		}
		for _, r := range rows {
			if sums[r.RowID] != r.RowSum {
				return since[t.name].changed, nil
			}
		}
	}
	if imp.Source != models.ImportSourceCSV {
		return "", nil
	}
	refilled, err := refilled(ctx, q, imp.ID)
	if err != nil || refilled {
		return since["custom_values"].changed, err
	}
	return "", nil
}

// refilled reports whether a custom field an import of a CSV file emptied,
// imp, on a record, holds something on it again, read through q: what it
// held before could not be put back beside it.
func refilled(ctx context.Context, q *gorm.DB, imp uint64) (bool, error) {
	var gone []models.ImportRow
	if err := q.WithContext(ctx).Where("import_id = ? AND table_name = ? AND earlier_values IS NOT NULL AND row_sum = ?",
		imp, "custom_values", "").Order("id").Find(&gone).Error; err != nil {
		return false, fmt.Errorf("read the custom fields the import emptied: %w", err)
	}
	for _, r := range gone {
		var v models.CustomValue
		if _, err := heldBefore(reflect.ValueOf(&v).Elem(), r); err != nil {
			return false, err
		}
		var n int64
		if err := q.WithContext(ctx).Model(&models.CustomValue{}).Where("field_id = ? AND record_id = ?", v.FieldID,
			v.RecordID).Count(&n).Error; err != nil {
			return false, fmt.Errorf("look for a custom field filled in since: %w", err)
		}
		if n > 0 {
			return true, nil
		}
	}
	return false, nil
}

// undo takes the import of the run j back out, in one transaction, unless
// it can no longer be undone, which it says why: each row it added, the
// last written first, as rows name those written before them; each row a
// CSV file's import changed, put back as it was; the counts it moved, each
// put back while it stands where the import left it; and what it noted of
// the rows. The trail says it was undone, and which
// counts stayed. The transaction reads at READ COMMITTED, as the import's
// does (execute): the run's heartbeat changes the import's row while it
// runs, and it changes that row as it ends (undone).
func (s *Service) undo(ctx context.Context, j job) (apierr.Phrase, error) {
	var imp models.Import
	if err := s.db.WithContext(ctx).Take(&imp, j.id).Error; err != nil {
		return "", fmt.Errorf("read the import: %w", err)
	}
	var moved []counters.Moved
	if err := json.Unmarshal([]byte(imp.CountersBefore), &moved); err != nil {
		return "", fmt.Errorf("read the counts the import moved: %w", err)
	}
	var reason apierr.Phrase
	err := db.WithTxReadCommitted(ctx, s.db, 0, func(tx *gorm.DB) error {
		var err error
		if reason, err = s.refusal(ctx, tx, &imp); err != nil {
			return err
		}
		if reason != "" {
			return errRolledBack
		}
		var rows []models.ImportRow
		if err := tx.WithContext(ctx).Where("import_id = ?", imp.ID).Order("id").Find(&rows).Error; err != nil {
			return fmt.Errorf("read what the import wrote: %w", err)
		}
		ids := map[string][]uint64{}
		var changed []models.ImportRow
		for _, r := range rows {
			if r.EarlierValues != nil {
				changed = append(changed, r)
				continue
			}
			ids[r.Table] = append(ids[r.Table], r.RowID)
		}
		done := int64(0)
		for _, t := range slices.Backward(carried) {
			for part := range slices.Chunk(ids[t.name], chunk) {
				row := reflect.New(reflect.TypeOf(t.model)).Interface()
				if err := tx.WithContext(ctx).Where("id IN ?", part).Delete(row).Error; err != nil {
					return fmt.Errorf("delete the %s the import wrote: %w", t.name, err)
				}
				done += int64(len(part))
				s.mark(j.id, Progress{Phase: PhaseUndoing, Done: done, Total: int64(len(rows))})
			}
		}
		if err := putBack(ctx, tx, changed); err != nil {
			return err
		}
		kept := []string{}
		for _, m := range moved {
			back, err := s.uses.Counters.PutBack(ctx, tx, m)
			if err != nil {
				return err
			}
			if !back {
				kept = append(kept, m.Kind)
			}
		}
		if err := tx.WithContext(ctx).Where("import_id = ?", imp.ID).Delete(&models.ImportRow{}).Error; err != nil {
			return fmt.Errorf("forget what the import wrote: %w", err)
		}
		return s.undone(ctx, tx, &imp, j.by, kept)
	})
	if errors.Is(err, errRolledBack) {
		return reason, nil
	}
	return "", err
}

// putBack puts back each row of changed, through tx, as it was before an
// import of a CSV file changed it: the columns it changed, as they were,
// of a row it changed, and a row it deleted added again, every column as
// it was.
func putBack(ctx context.Context, tx *gorm.DB, changed []models.ImportRow) error {
	for _, r := range changed {
		row := reflect.New(reflect.TypeOf(tableNamed(r.Table).model))
		if r.RowSum == "" {
			if _, err := heldBefore(row.Elem(), r); err != nil {
				return err
			}
			if err := tx.WithContext(ctx).Create(row.Interface()).Error; err != nil {
				return fmt.Errorf("put back %s %d: %w", r.Table, r.RowID, err)
			}
			continue
		}
		if err := db.LockForUpdate(tx.WithContext(ctx)).Where("id = ?", r.RowID).Take(row.Interface()).
			Error; err != nil {
			return fmt.Errorf("read %s %d to put it back: %w", r.Table, r.RowID, err)
		}
		cols, err := heldBefore(row.Elem(), r)
		if err != nil {
			return err
		}
		if err := tx.WithContext(ctx).Model(row.Interface()).Select(cols).Updates(row.Interface()).Error; err != nil {
			return fmt.Errorf("put back %s %d: %w", r.Table, r.RowID, err)
		}
	}
	return nil
}

// heldBefore sets the fields of v, a model's value, to what the row r an
// import of a CSV file changed held before, column by column, and is the
// columns it set: each field is found by the column its tag names, as
// every model's is.
func heldBefore(v reflect.Value, r models.ImportRow) ([]string, error) {
	var cols map[string]json.RawMessage
	if err := json.Unmarshal([]byte(*r.EarlierValues), &cols); err != nil {
		return nil, fmt.Errorf("read what %s %d held before the import: %w", r.Table, r.RowID, err)
	}
	var set []string
	for i := range v.NumField() {
		for part := range strings.SplitSeq(v.Type().Field(i).Tag.Get("gorm"), ";") {
			name, ok := strings.CutPrefix(part, "column:")
			raw, held := cols[name]
			if !ok || !held {
				continue
			}
			if err := json.Unmarshal(raw, v.Field(i).Addr().Interface()); err != nil {
				return nil, fmt.Errorf("read what %s %d held in %s before the import: %w", r.Table, r.RowID, name, err)
			}
			set = append(set, name)
		}
	}
	return set, nil
}

// undone keeps imp as undone, by by, through tx, the undo's transaction:
// the trail's entry, with the day it was imported and the counts kept as
// they moved since, then its own row, last.
func (s *Service) undone(ctx context.Context, tx *gorm.DB, imp *models.Import, by audit.Actor, kept []string) error {
	now := s.now()
	on := ""
	if imp.ImportedAt != nil {
		on = imp.ImportedAt.In(zoneOf(s.settings.Current())).Format(time.DateOnly)
	}
	if err := audit.Record(ctx, tx, now, audit.Event{Actor: by, Action: ActionUndone, Details: map[string]any{
		"file": imp.FileName, "on": on, "kept": kept,
	}}); err != nil {
		return err
	}
	if err := tx.WithContext(ctx).Model(&models.Import{}).Where("id = ?", imp.ID).Updates(map[string]any{
		"status": models.ImportUndone, "undone_at": now, "undone_by": by.Name, "running_key": nil, "phase": "",
		"done": 0, "total": 0, "updated_at": now,
	}).Error; err != nil {
		return fmt.Errorf("keep the import as undone: %w", err)
	}
	return nil
}

// settleUndo keeps what the undo of the run j came to, unless it was kept
// as undone in its own transaction, and lets go of the right to run: the
// import is imported again, saying why it was not undone.
func (s *Service) settleUndo(ctx context.Context, j job, reason apierr.Phrase, failure error) {
	if failure == nil && reason == "" {
		s.log.Info("import undone", "import", j.id, "by", j.by.Name)
		return
	}
	halted := ctx.Err() != nil
	ctx = context.WithoutCancel(ctx)
	problem := errNoUndo(reason).Message
	switch {
	case failure != nil && halted:
		problem = string(undoStopped)
	case failure != nil:
		problem = string(undoFailed)
	}
	if err := s.db.WithContext(ctx).Model(&models.Import{}).
		Where("id = ? AND running_key = ?", j.id, models.ImportRunning).Updates(map[string]any{
		"status": models.ImportImported, "problem": problem, "running_key": nil, "phase": "", "done": 0, "total": 0,
		"updated_at": s.now(),
	}).Error; err != nil {
		s.log.Error("could not keep what an import's undo came to", "import", j.id, "error", err)
		return
	}
	s.log.Info("import not undone", "import", j.id, "problem", problem)
}
