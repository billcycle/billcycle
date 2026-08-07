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

package timekeeping

import (
	"context"
	"fmt"
	"math"
	"net/mail"
	"strconv"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	mailer "github.com/billcycle/billcycle/services/mail"
)

// tell tells p's lead when the time logged on it reaches 80% of its budget,
// once: the email goes again only after the budget is raised, which clears
// when it went (services/projects). p was locked for the transaction as the
// time was written, so that two entries logged at once tell them once. A
// lead turned off, or with no address, is told nothing, and is told when
// the next time is logged once that changes.
func (s *Service) tell(ctx context.Context, tx *gorm.DB, p *models.Project) error {
	if p == nil || p.BudgetMinutes == nil || p.BudgetToldAt != nil || p.LeadID == nil {
		return nil
	}
	var logged int64
	if err := tx.WithContext(ctx).Model(&models.TimeEntry{}).Select("COALESCE(SUM(minutes), 0)").
		Where("project_id = ?", p.ID).Scan(&logged).Error; err != nil {
		return fmt.Errorf("add up the project's time: %w", err)
	}
	budget := int64(*p.BudgetMinutes)
	if logged*100 < budget*80 {
		return nil
	}
	var lead models.Staff
	if err := tx.WithContext(ctx).Select("id", "name", "email", "disabled").Where("id = ?", *p.LeadID).
		Take(&lead).Error; err != nil {
		return fmt.Errorf("read who leads the project: %w", err)
	}
	if lead.Disabled || lead.Email == "" {
		return nil
	}
	customer := ""
	if p.CustomerID != nil {
		var c models.Customer
		if err := tx.WithContext(ctx).Select("id", "name").Where("id = ?", *p.CustomerID).Take(&c).
			Error; err != nil {
			return fmt.Errorf("read the project's customer: %w", err)
		}
		customer = c.Name
	}
	left, over := "", ""
	switch {
	case logged < budget:
		left = hours(int(budget - logged))
	case logged > budget:
		over = hours(int(logged - budget))
	}
	now := s.now()
	if err := s.outbox.Queue(ctx, tx, mailer.Message{
		Template: mailer.TemplateProjectBudget, To: mail.Address{Name: lead.Name, Address: lead.Email},
		StaffID: &lead.ID,
		Params: map[string]any{
			"name": p.Name, "customer": customer, "logged": hours(int(logged)), "budget": hours(int(budget)),
			"percent": strconv.FormatInt(logged*100/budget, 10) + "%", "left": left, "over": over,
			"link": fmt.Sprintf("%s/projects/%d", s.admin, p.ID),
		},
		DedupeKey: fmt.Sprintf("project_budget:%d:%d", p.ID, now.UnixMilli()),
	}); err != nil {
		return err
	}
	if err := tx.WithContext(ctx).Model(&models.Project{}).Where("id = ?", p.ID).Update("budget_told_at", now).
		Error; err != nil {
		return fmt.Errorf("note that the project's lead was told: %w", err)
	}
	p.BudgetToldAt = &now
	return nil
}

// hours are minutes as an email says them: in hours, to the hundredth at
// most, "19.5 hours", and "1 hour".
func hours(minutes int) string {
	h := strconv.FormatFloat(math.Round(float64(minutes)/60*100)/100, 'f', -1, 64)
	if h == "1" {
		return "1 hour"
	}
	return h + " hours"
}
