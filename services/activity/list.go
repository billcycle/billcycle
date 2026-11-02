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

package activity

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
)

// ListOptions are the Activity page's filters, each left zero for none.
type ListOptions struct {
	// Who is a member of staff by their username, WhoBillCycle or
	// WhoCustomers.
	Who string
	// Area is one of the areas.
	Area string
	// Customer is the slug of the customer the entries concern.
	Customer string
	// Query is found in the name of whoever acted, or in what the entry
	// says beyond its action: a customer's name, a setting, an address.
	Query string
	// Since is the earliest an entry happened.
	Since time.Time

	Limit, Offset int
}

// Entry is one entry as the page lists it: the row, and what the page says
// beside it as things are now — the username and role of the member of staff
// who acted, the slug and name of the customer it concerns, those of the
// product it is about, the ID, number and status of the invoice it is about,
// the ID and name of the subscription it is about, the number of the credit
// note it is about, the number and status of the quote it is about, and the
// ID and name of the project it is about, for the page to lead to. Each is
// empty when there is none, or no longer one: the row keeps the names as
// they were when it was written.
type Entry struct {
	models.Activity
	ActorUsername    string
	ActorRole        string
	CustomerSlug     string
	CustomerName     string
	ProductSlug      string
	ProductName      string
	InvoiceID        uint64
	InvoiceNumber    string
	InvoiceStatus    string
	SubscriptionID   uint64
	SubscriptionName string
	CreditNoteNumber string
	QuoteNumber      string
	QuoteStatus      string
	ProjectID        uint64
	ProjectName      string
}

// List is the entries the options choose, the newest first, a page of them,
// and how many there are in all.
func (s *Service) List(ctx context.Context, o ListOptions) ([]Entry, int64, error) {
	q := s.db.WithContext(ctx).Table("activity")
	switch o.Who {
	case "":
	case WhoBillCycle:
		q = q.Where("activity.actor_kind = ?", models.ActorSystem)
	case WhoCustomers:
		q = q.Where("activity.actor_kind = ?", models.ActorCustomer)
	default:
		q = q.Where("activity.actor_kind = ? AND activity.actor_id = (?)", models.ActorStaff,
			s.db.Model(&models.Staff{}).Select("id").Where("username = ?", o.Who))
	}
	if o.Area != "" {
		in := actionsIn(o.Area)
		if in == nil {
			return nil, 0, apierr.Validation("There is no area %q: it is %s.", o.Area, strings.Join(areas, ", ")).
				WithDetails(map[string]any{"field": "area"})
		}
		q = q.Where("activity.action IN ?", in)
	}
	if o.Customer != "" {
		q = q.Where("activity.customer_id = (?)",
			s.db.Model(&models.Customer{}).Select("id").Where("slug = ?", o.Customer))
	}
	if text := strings.TrimSpace(o.Query); text != "" {
		q = db.Search(q, text, "activity.actor_name", "activity.details")
	}
	if !o.Since.IsZero() {
		q = q.Where("activity.occurred_at >= ?", o.Since.UTC())
	}
	// A session from here, so the count and the page each start from the
	// conditions rather than one from what the other left. The conditions are
	// all on the trail itself, so that counting joins nothing: not every
	// engine leaves out a join that changes no count, and with years of
	// entries that would be most of the page's time.
	q = q.Session(&gorm.Session{})
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count the activity: %w", err)
	}
	var out []Entry
	if err := joined(q).Select(entryColumns).
		Order("activity.occurred_at DESC").Order("activity.id DESC").
		Limit(o.Limit).Offset(o.Offset).Scan(&out).Error; err != nil {
		return nil, 0, fmt.Errorf("list the activity: %w", err)
	}
	return out, total, nil
}

// Get is one entry, as the page opens it beside the list.
func (s *Service) Get(ctx context.Context, id uint64) (Entry, error) {
	var out []Entry
	if err := joined(s.db.WithContext(ctx).Table("activity")).Where("activity.id = ?", id).
		Select(entryColumns).Limit(1).Scan(&out).Error; err != nil {
		return Entry{}, fmt.Errorf("read the entry: %w", err)
	}
	if len(out) == 0 {
		return Entry{}, apierr.NotFound("There is no such entry.")
	}
	return out[0], nil
}

// joined is q, which reads the trail, with the staff, customers, products,
// invoices, subscriptions, credit notes, quotes and projects it names joined,
// for what the page says of them now. No join can add a row: each meets at
// most one of each, by their primary keys.
func joined(q *gorm.DB) *gorm.DB {
	return q.
		Joins("LEFT JOIN staff ON staff.id = activity.actor_id AND activity.actor_kind = ?", models.ActorStaff).
		Joins("LEFT JOIN customers ON customers.id = activity.customer_id").
		Joins("LEFT JOIN products ON products.id = activity.subject_id AND activity.subject_kind = ?",
			models.SubjectProduct).
		Joins("LEFT JOIN invoices ON invoices.id = activity.subject_id AND activity.subject_kind = ?",
			models.SubjectInvoice).
		Joins("LEFT JOIN subscriptions ON subscriptions.id = activity.subject_id AND activity.subject_kind = ?",
			models.SubjectSubscription).
		Joins("LEFT JOIN credit_notes ON credit_notes.id = activity.subject_id AND activity.subject_kind = ?",
			models.SubjectCreditNote).
		Joins("LEFT JOIN quotes ON quotes.id = activity.subject_id AND activity.subject_kind = ?", models.SubjectQuote).
		Joins("LEFT JOIN projects ON projects.id = activity.subject_id AND activity.subject_kind = ?",
			models.SubjectProject)
}

// entryColumns are an Entry's, from the joined trail. What a join does not
// meet is NULL, and is read as nothing.
const entryColumns = "activity.*, COALESCE(staff.username, '') AS actor_username, " +
	"COALESCE(staff.role, '') AS actor_role, COALESCE(customers.slug, '') AS customer_slug, " +
	"COALESCE(customers.name, '') AS customer_name, COALESCE(products.slug, '') AS product_slug, " +
	"COALESCE(products.name, '') AS product_name, COALESCE(invoices.id, 0) AS invoice_id, " +
	"COALESCE(invoices.number, '') AS invoice_number, COALESCE(invoices.status, '') AS invoice_status, " +
	"COALESCE(subscriptions.id, 0) AS subscription_id, COALESCE(subscriptions.name, '') AS subscription_name, " +
	"COALESCE(credit_notes.number, '') AS credit_note_number, COALESCE(quotes.number, '') AS quote_number, " +
	"COALESCE(quotes.status, '') AS quote_status, COALESCE(projects.id, 0) AS project_id, " +
	"COALESCE(projects.name, '') AS project_name"

// Choices are what the page's filters offer: only those who have acted, and
// only the areas that have entries, so that no choice finds nothing.
type Choices struct {
	// People are the members of staff who have acted, by their names now.
	People []Person
	// BillCycle and Customers are whether BillCycle itself, and any
	// customer, have.
	BillCycle bool
	Customers bool
	// Areas are the areas with entries, in the page's order.
	Areas []string
}

// Person is a member of staff as the Who filter offers them.
type Person struct {
	Username string
	Name     string
}

// Choices are what the filters offer, read from the trail as it stands.
func (s *Service) Choices(ctx context.Context) (Choices, error) {
	var out Choices
	if err := s.db.WithContext(ctx).Table("activity").
		Joins("JOIN staff ON staff.id = activity.actor_id").
		Where("activity.actor_kind = ?", models.ActorStaff).
		Distinct("staff.username", "staff.name").
		Order("staff.name").Order("staff.username").
		Scan(&out.People).Error; err != nil {
		return Choices{}, fmt.Errorf("read who has acted: %w", err)
	}
	// Each kind of actor with each action they have done: a short list
	// however long the trail, and both of the other filters come from it.
	var done []struct {
		ActorKind string
		Action    string
	}
	if err := s.db.WithContext(ctx).Table("activity").Distinct("actor_kind", "action").Find(&done).Error; err != nil {
		return Choices{}, fmt.Errorf("read what has been done: %w", err)
	}
	out.Areas = []string{}
	for _, area := range areas {
		for _, d := range done {
			if AreaOf(d.Action) == area {
				out.Areas = append(out.Areas, area)
				break
			}
		}
	}
	for _, d := range done {
		out.BillCycle = out.BillCycle || d.ActorKind == models.ActorSystem
		out.Customers = out.Customers || d.ActorKind == models.ActorCustomer
	}
	if out.People == nil {
		out.People = []Person{}
	}
	return out, nil
}
