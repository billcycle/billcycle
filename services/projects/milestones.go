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

package projects

import (
	"context"
	"fmt"
	"slices"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/invoices"
)

// InvoiceMilestone drafts a new invoice to its customer for the milestone
// with the ID of the fixed price with the ID, as a project's Invoice now
// and Invoice a milestone do, and marks the milestone as on it. It says the
// draft made.
func (s *Service) InvoiceMilestone(ctx context.Context, by audit.Actor, id, milestone uint64,
) (*models.Invoice, error) {
	var out *models.Invoice
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var err error
		out, err = s.draftMilestone(ctx, tx, by, id, milestone)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("milestone invoiced", "project", id, "milestone", milestone, "invoice", out.ID, "by", by.Name)
	return out, nil
}

// draftMilestone drafts, through tx, the invoice of the milestone with the
// ID of the project with the ID, by by, and marks the milestone as on it.
// The project and its milestones are locked, so that a milestone invoiced
// twice at once, by hand and by the day's run, is drafted once.
//
// The milestone's line is its name, at its amount, worded for the customer
// to tell which part of the price it is; taxed as the product the project
// was priced from is, and not without one, as a line of time is.
func (s *Service) draftMilestone(ctx context.Context, tx *gorm.DB, by audit.Actor, id, milestone uint64,
) (*models.Invoice, error) {
	p, err := find(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if p.Billing != models.ProjectFixed {
		return nil, invalid("project", "%s is not a fixed price: only a fixed price is invoiced by its milestones.",
			p.Name)
	}
	var c models.Customer
	if err := tx.WithContext(ctx).Where("id = ?", *p.CustomerID).Take(&c).Error; err != nil {
		return nil, fmt.Errorf("read the project's customer: %w", err)
	}
	if c.Archived() {
		return nil, invalid("project", "%s is archived: bring them back to bill them.", c.Name)
	}
	var all []models.ProjectMilestone
	if err := db.LockForUpdate(tx.WithContext(ctx)).Where("project_id = ?", p.ID).Order("sort_no").Order("id").
		Find(&all).Error; err != nil {
		return nil, fmt.Errorf("read the project's milestones: %w", err)
	}
	i := slices.IndexFunc(all, func(m models.ProjectMilestone) bool { return m.ID == milestone })
	if i < 0 {
		return nil, apierr.NotFound("%s has no milestone %d.", p.Name, milestone)
	}
	m := all[i]
	if m.InvoiceID != nil {
		return nil, apierr.Conflict("%s is on an invoice already: open the project again to see it.", m.Name)
	}
	product, err := optional[models.Product](ctx, tx, p.ProductID, "read the project's product")
	if err != nil {
		return nil, err
	}
	line := models.InvoiceLine{
		LineNo: 1, Kind: models.LineItem, Description: m.Name,
		Details:  within(fmt.Sprintf("%s (milestone %d of %d)", p.Name, i+1, len(all)), maxDetails),
		Quantity: 1000, UnitPrice: m.Amount, TimeRef: m.Ref(),
	}
	if product != nil {
		line.ProductID, line.Taxable = &product.ID, product.Taxable
	}
	inv, err := s.invoices.DraftWork(ctx, tx, by, c, invoices.Work{
		Project: p.ID, Name: p.Name, Currency: p.Currency, Lines: []models.InvoiceLine{line},
		Details: map[string]any{"project": p.Name, "milestone": m.Name},
	})
	if err != nil {
		return nil, err
	}
	if err := tx.WithContext(ctx).Model(&models.ProjectMilestone{}).Where("id = ?", m.ID).
		Update("invoice_id", inv.ID).Error; err != nil {
		return nil, fmt.Errorf("mark the milestone invoiced: %w", err)
	}
	return inv, nil
}
