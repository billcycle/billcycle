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

package invoices

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
)

// Work is what a project bills on a draft invoice, as the projects service
// puts it there: the project, by its ID, which the invoice is kept with
// (models.Invoice.ProjectID), and its name, which titles a new draft; the
// currency its rate or its price is in; the lines, each carrying the
// reference of the time or the milestone it bills (models.InvoiceLine.
// TimeRef); and what the trail says of it beside the invoice's own details:
// the project's name and the minutes of time, or the milestone's name.
type Work struct {
	Project  uint64
	Name     string
	Currency string
	Lines    []models.InvoiceLine
	Details  map[string]any
}

// DraftWork drafts, through tx, by by, a new invoice to c of work's lines:
// issued today, where the business is, and due by c's terms from then; to
// every address c's invoices go to; taxed by c's rates today; and kept with
// work's project. by is BillCycle itself for the daily run of a project's
// milestones. It is left a draft, which nothing sends but staff.
func (s *Service) DraftWork(ctx context.Context, tx *gorm.DB, by audit.Actor, c models.Customer, work Work,
) (*models.Invoice, error) {
	if c.Currency != work.Currency {
		return nil, otherCurrency(c.Name, c.Currency, work.Currency)
	}
	if len(work.Lines) > maxLines {
		return nil, invalid("lines", "An invoice can have %d lines at most.", maxLines)
	}
	now := s.now()
	inv, d, worked, err := s.runDraft(ctx, c, Run{Name: work.Name, TermsDays: c.TermsDays, Lines: work.Lines},
		now.In(s.zone()), now)
	if err != nil {
		return nil, err
	}
	inv.CreatedBy, inv.ProjectID = by.Name, &work.Project
	if err := tx.WithContext(ctx).Create(&inv).Error; err != nil {
		return nil, fmt.Errorf("draft the project's invoice: %w", err)
	}
	if _, err := writeParts(ctx, tx, inv, d, worked, &c); err != nil {
		return nil, err
	}
	ds := details(inv)
	maps.Copy(ds, work.Details)
	if err := audit.Record(ctx, tx, now, audit.Event{
		Actor: by, Action: ActionDraftMade, Details: ds, About: audit.Invoice(inv.ID, c.ID),
	}); err != nil {
		return nil, err
	}
	return &inv, nil
}

// AddWork adds work's lines, through tx, by by, under the lines of the draft
// with id, which is then kept with work's project and worked out again, as
// saving it would. The draft must be to c, the project's customer, in the
// currency of its rate, and bill no other project's work; a draft holding a
// quote's deposit, or with a send waiting, is refused as saving it is.
func (s *Service) AddWork(ctx context.Context, tx *gorm.DB, by audit.Actor, id uint64, c models.Customer,
	work Work,
) (*models.Invoice, error) {
	inv, err := lockedDraft(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if err := unscheduled(ctx, tx, id); err != nil {
		return nil, err
	}
	switch {
	case inv.CustomerID != c.ID:
		return nil, invalid("project", "That project is not %s's: a draft bills its own customer's work.",
			c.Name)
	case inv.Currency != work.Currency:
		return nil, otherCurrency(c.Name, inv.Currency, work.Currency)
	case inv.ProjectID != nil && *inv.ProjectID != work.Project:
		return nil, apierr.Conflict("This draft bills another project's work: invoice this project's time on a " +
			"draft of its own.")
	}
	rows, err := linesOf(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if len(rows)+len(work.Lines) > maxLines {
		return nil, invalid("lines", "An invoice can have %d lines at most.", maxLines)
	}
	ls := make([]line, 0, len(rows)+len(work.Lines))
	for _, r := range rows {
		r.ID = 0
		ls = append(ls, line{InvoiceLine: r})
	}
	for _, l := range work.Lines {
		l.ID, l.InvoiceID, l.LineNo = 0, 0, len(ls)+1
		ls = append(ls, line{InvoiceLine: l})
	}
	worked, err := s.work(ctx, &c, inv.IssuedOn, ls)
	if err != nil {
		return nil, err
	}
	before := inv.Total
	after := *inv
	totals(&after, worked)
	if err := covered(after); err != nil {
		return nil, err
	}
	now := s.now()
	after.ProjectID, after.UpdatedAt = &work.Project, now
	if err := tx.WithContext(ctx).Save(&after).Error; err != nil {
		return nil, fmt.Errorf("save the draft: %w", err)
	}
	if err := clearParts(ctx, tx, id); err != nil {
		return nil, err
	}
	if _, err := writeParts(ctx, tx, after, draft{lines: ls}, worked, &c); err != nil {
		return nil, err
	}
	ds := details(after)
	maps.Copy(ds, work.Details)
	if after.Total != before {
		ds["total_before"] = before
	}
	if err := audit.Record(ctx, tx, now, audit.Event{
		Actor: by, Action: ActionDraftChanged, Details: ds, About: audit.Invoice(after.ID, c.ID),
	}); err != nil {
		return nil, err
	}
	return &after, nil
}

// otherCurrency is the refusal of a project's work in a currency its
// customer's invoices are not in, which no invoice converts.
func otherCurrency(name, billed, work string) error {
	return apierr.Conflict("%s is billed in %s, and the project is priced in %s: edit the project to price it in %s.",
		name, billed, work, billed)
}

// refsKept checks the references the lines of a draft carry as it is saved
// (lines) against those its lines carried before (was): each must be one of
// them, and on one line, as it names time or a milestone the draft bills
// already, which nothing but Time from a project and the project's page put
// on a draft. It returns those no line carries any more, whose time and
// milestones the save frees.
func refsKept(was []models.InvoiceLine, lines []line) ([]string, error) {
	held := map[string]bool{}
	for _, l := range was {
		if l.TimeRef != "" {
			held[l.TimeRef] = true
		}
	}
	seen := map[string]bool{}
	for i, l := range lines {
		ref := l.TimeRef
		if ref == "" {
			continue
		}
		if !held[ref] || seen[ref] {
			return nil, invalid(fmt.Sprintf("lines.%d.time_ref", l.typed), "Line %d bills time that is not on "+
				"this draft: add a project's time with Time from a project.", i+1)
		}
		seen[ref] = true
	}
	var gone []string
	for ref := range held {
		if !seen[ref] {
			gone = append(gone, ref)
		}
	}
	slices.Sort(gone)
	return gone, nil
}

// freeWork frees, through tx, everything the invoice with id billed of
// projects: its time and its milestones, which may be invoiced again, as
// when a draft is deleted or an invoice voided.
func freeWork(ctx context.Context, tx *gorm.DB, id uint64) error {
	if err := tx.WithContext(ctx).Model(&models.TimeEntry{}).Where("invoice_id = ?", id).
		Updates(map[string]any{"invoice_id": nil, "time_ref": ""}).Error; err != nil {
		return fmt.Errorf("free the invoice's time: %w", err)
	}
	if err := tx.WithContext(ctx).Model(&models.ProjectMilestone{}).Where("invoice_id = ?", id).
		Update("invoice_id", nil).Error; err != nil {
		return fmt.Errorf("free the invoice's milestones: %w", err)
	}
	return nil
}

// freeRefs frees, through tx, what the lines of the draft with id that
// carried refs billed, those lines having been taken off it: their time,
// and their milestones.
func freeRefs(ctx context.Context, tx *gorm.DB, id uint64, refs []string) error {
	if len(refs) == 0 {
		return nil
	}
	if err := tx.WithContext(ctx).Model(&models.TimeEntry{}).Where("invoice_id = ? AND time_ref IN ?", id, refs).
		Updates(map[string]any{"invoice_id": nil, "time_ref": ""}).Error; err != nil {
		return fmt.Errorf("free the time taken off the draft: %w", err)
	}
	var ids []uint64
	for _, ref := range refs {
		if m, ok := models.MilestoneOf(ref); ok {
			ids = append(ids, m)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	if err := tx.WithContext(ctx).Model(&models.ProjectMilestone{}).Where("invoice_id = ? AND id IN ?", id, ids).
		Update("invoice_id", nil).Error; err != nil {
		return fmt.Errorf("free the milestones taken off the draft: %w", err)
	}
	return nil
}

// projectWork fills in d's project, the minutes of its time each of d's
// lines bills, and who logged that time, through tx, for a draft that bills
// a project's work.
func projectWork(ctx context.Context, tx *gorm.DB, d *Draft) error {
	d.Time, d.LoggedBy = map[string]int{}, []string{}
	if d.Invoice.ProjectID == nil {
		return nil
	}
	var p models.Project
	if err := tx.WithContext(ctx).Where("id = ?", *d.Invoice.ProjectID).Take(&p).Error; err != nil {
		return fmt.Errorf("read the draft's project: %w", err)
	}
	d.Project = &p
	var entries []models.TimeEntry
	if err := tx.WithContext(ctx).Select("time_ref", "minutes", "staff_id").Where("invoice_id = ?", d.Invoice.ID).
		Find(&entries).Error; err != nil {
		return fmt.Errorf("read the draft's time: %w", err)
	}
	var staff []uint64
	for _, e := range entries {
		d.Time[e.TimeRef] += e.Minutes
		if !slices.Contains(staff, e.StaffID) {
			staff = append(staff, e.StaffID)
		}
	}
	if len(staff) == 0 {
		return nil
	}
	if err := tx.WithContext(ctx).Model(&models.Staff{}).Where("id IN ?", staff).Order("name").
		Pluck("name", &d.LoggedBy).Error; err != nil {
		return fmt.Errorf("read who logged the draft's time: %w", err)
	}
	return nil
}
