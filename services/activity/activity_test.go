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

package activity_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/activity"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/creditnotes"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/services/products"
	"github.com/billcycle/billcycle/services/projects"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/staff"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/testsupport"
)

// day is the tests' first day; each entry of the trail is a day after the one
// before it.
var day = time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)

// trail is a database with two members of staff, two customers, and one
// entry of each kind the filters tell apart, a day apart:
//
//	1  BillCycle locked Sam's account            sign-ins
//	2  Sam signed in                             sign-ins
//	3  Alex changed the time zone                settings
//	4  Sam added Harbor & Pine Dental            customers, Harbor
//	5  Sam wrote a note about Juniper            customers, Juniper
//	6  Juniper changed their own details         customers, Juniper, by a customer
type trail struct {
	db  *gorm.DB
	svc *activity.Service
	// ids are the entries' IDs, the first first.
	ids []uint64
	// sam and alex are the members of staff; harbor and juniper the
	// customers.
	sam, alex       models.Staff
	harbor, juniper models.Customer
}

func newTrail(t *testing.T) *trail {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	tr := &trail{db: gdb, svc: activity.New(gdb)}
	tr.sam = models.Staff{Username: "sam", Name: "Sam Ortiz", Email: "sam@fjord.example", Role: models.RoleBilling,
		CreatedAt: day, UpdatedAt: day}
	tr.alex = models.Staff{Username: "alex", Name: "Alex Rivera", Email: "alex@fjord.example", Role: models.RoleAdmin,
		CreatedAt: day, UpdatedAt: day}
	tr.harbor = customer("harbor-pine-dental", "Harbor & Pine Dental")
	tr.juniper = customer("juniper-ridge-veterinary", "Juniper Ridge Veterinary")
	for _, row := range []any{&tr.sam, &tr.alex, &tr.harbor, &tr.juniper} {
		if err := gdb.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	sam, alex := audit.Staff(tr.sam.ID, tr.sam.Name), audit.Staff(tr.alex.ID, tr.alex.Name)
	juniper := audit.Actor{Kind: models.ActorCustomer, Name: tr.juniper.Name}
	for i, e := range []audit.Event{
		{Actor: audit.System, Action: staff.ActionLocked, Details: map[string]any{"staff_id": tr.sam.ID, "name": tr.sam.Name}},
		{Actor: sam, Action: staff.ActionSignedIn},
		{Actor: alex, Action: settings.ActionChanged, Details: map[string]any{
			"section": "general", "changes": []map[string]any{{"setting": "time_zone", "before": "UTC", "after": "America/New_York"}},
		}},
		{Actor: sam, Action: customers.ActionAdded, Details: map[string]any{"name": tr.harbor.Name},
			About: audit.Customer(tr.harbor.ID)},
		{Actor: sam, Action: customers.ActionNoteAdded, Details: map[string]any{"name": tr.juniper.Name, "note": "Calls first"},
			About: audit.Customer(tr.juniper.ID)},
		{Actor: juniper, Action: customers.ActionChanged, Details: map[string]any{"name": tr.juniper.Name, "fields": []string{"phone"}},
			About: audit.Customer(tr.juniper.ID)},
	} {
		if err := audit.Record(t.Context(), gdb, day.AddDate(0, 0, i), e); err != nil {
			t.Fatal(err)
		}
	}
	var rows []models.Activity
	if err := gdb.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		tr.ids = append(tr.ids, r.ID)
	}
	return tr
}

// customer is a customer with what the table needs and nothing more.
func customer(slug, name string) models.Customer {
	return models.Customer{
		Slug: slug, Name: name, NameKey: strings.ToLower(name), Email: slug + "@example.com",
		EmailKey: slug + "@example.com", SendTo: []string{}, TermsDays: 30, Currency: "USD", Language: "en",
		Since: "2026-12-01", AddedBy: "Sam Ortiz", CreatedAt: day, UpdatedAt: day,
	}
}

// listed is the entries o chooses, by their place in the trail, 1 being the
// first, newest first; and how many there are in all.
func (tr *trail) listed(t *testing.T, o activity.ListOptions) ([]int, int64) {
	t.Helper()
	if o.Limit == 0 {
		o.Limit = 50
	}
	entries, total, err := tr.svc.List(t.Context(), o)
	if err != nil {
		t.Fatalf("List(%+v) = %v", o, err)
	}
	places := make([]int, 0, len(entries))
	for _, e := range entries {
		places = append(places, slices.Index(tr.ids, e.ID)+1)
	}
	return places, total
}

// Each filter chooses the entries it says, alone and together, and the
// newest come first.
func TestListChoosesWhatTheFiltersSay(t *testing.T) {
	tr := newTrail(t)
	tests := []struct {
		name string
		o    activity.ListOptions
		want []int
	}{
		{"everything", activity.ListOptions{}, []int{6, 5, 4, 3, 2, 1}},
		{"by a member of staff", activity.ListOptions{Who: "sam"}, []int{5, 4, 2}},
		{"by another", activity.ListOptions{Who: "alex"}, []int{3}},
		{"by BillCycle", activity.ListOptions{Who: activity.WhoBillCycle}, []int{1}},
		{"by customers", activity.ListOptions{Who: activity.WhoCustomers}, []int{6}},
		{"by somebody who has never acted", activity.ListOptions{Who: "priya"}, []int{}},
		{"in sign-ins", activity.ListOptions{Area: activity.AreaSignIns}, []int{2, 1}},
		{"in settings", activity.ListOptions{Area: activity.AreaSettings}, []int{3}},
		{"about customers", activity.ListOptions{Area: activity.AreaCustomers}, []int{6, 5, 4}},
		{"about one customer", activity.ListOptions{Customer: "juniper-ridge-veterinary"}, []int{6, 5}},
		{"about a customer there is not", activity.ListOptions{Customer: "nobody"}, []int{}},
		{"with words in what an entry says", activity.ListOptions{Query: "pine dental"}, []int{4}},
		{"with words in who acted, or whom it was about", activity.ListOptions{Query: "ortiz"}, []int{5, 4, 2, 1}},
		{"with words typed as they are", activity.ListOptions{Query: "100%"}, []int{}},
		{"since a day", activity.ListOptions{Since: day.AddDate(0, 0, 3)}, []int{6, 5, 4}},
		{"by a member of staff, about customers, since a day",
			activity.ListOptions{Who: "sam", Area: activity.AreaCustomers, Since: day.AddDate(0, 0, 4)}, []int{5}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, total := tr.listed(t, tt.o)
			if !slices.Equal(got, tt.want) || total != int64(len(tt.want)) {
				t.Fatalf("listed %v of %d, want %v", got, total, tt.want)
			}
		})
	}
}

// The trail is read a page at a time, with how many there are in all.
func TestListPages(t *testing.T) {
	tr := newTrail(t)
	tests := []struct {
		limit, offset int
		want          []int
	}{
		{2, 0, []int{6, 5}},
		{2, 2, []int{4, 3}},
		{4, 4, []int{2, 1}},
		{2, 6, []int{}},
	}
	for _, tt := range tests {
		got, total := tr.listed(t, activity.ListOptions{Limit: tt.limit, Offset: tt.offset})
		if !slices.Equal(got, tt.want) || total != 6 {
			t.Errorf("limit %d offset %d: listed %v of %d, want %v of 6", tt.limit, tt.offset, got, total, tt.want)
		}
	}
}

// Beside each entry is who acted and what it is about as they are now: a
// member of staff's username and role, a customer's slug and name, and a
// product's, the names changed since included. An entry by somebody no
// longer on the team, or by BillCycle, has none; and one about a product
// meets that product alone, never the customer whose ID it shares.
func TestListSaysWhoAndWhatAsTheyAreNow(t *testing.T) {
	tr := newTrail(t)
	if err := tr.db.Model(&tr.harbor).Update("name", "Harbor & Pine Family Dental").Error; err != nil {
		t.Fatal(err)
	}
	gone := audit.Staff(999, "Riley Chen")
	if err := audit.Record(t.Context(), tr.db, day.AddDate(0, 0, 9), audit.Event{Actor: gone, Action: staff.ActionSignedIn}); err != nil {
		t.Fatal(err)
	}
	care := models.Product{Slug: "web-care", Name: "Website care", NameKey: "website care", Kind: models.ProductRecurring,
		Currency: "USD", CreatedAt: day, UpdatedAt: day}
	if err := tr.db.Create(&care).Error; err != nil {
		t.Fatal(err)
	}
	if err := audit.Record(t.Context(), tr.db, day.AddDate(0, 0, 10), audit.Event{
		Actor: audit.Staff(tr.alex.ID, tr.alex.Name), Action: products.ActionAdded,
		Details: map[string]any{"name": care.Name, "slug": care.Slug}, About: audit.Product(care.ID),
	}); err != nil {
		t.Fatal(err)
	}
	if err := tr.db.Model(&care).Update("name", "Website care plus").Error; err != nil {
		t.Fatal(err)
	}
	entries, _, err := tr.svc.List(t.Context(), activity.ListOptions{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	type said struct{ name, username, role, slug, customer, productSlug, product string }
	got := map[string]said{}
	for _, e := range entries {
		got[e.Action+" by "+e.ActorName] = said{e.ActorName, e.ActorUsername, e.ActorRole, e.CustomerSlug,
			e.CustomerName, e.ProductSlug, e.ProductName}
	}
	want := map[string]said{
		"staff.locked by BillCycle":       {"BillCycle", "", "", "", "", "", ""},
		"staff.signed_in by Sam Ortiz":    {"Sam Ortiz", "sam", models.RoleBilling, "", "", "", ""},
		"staff.signed_in by Riley Chen":   {"Riley Chen", "", "", "", "", "", ""},
		"settings.changed by Alex Rivera": {"Alex Rivera", "alex", models.RoleAdmin, "", "", "", ""},
		"customers.added by Sam Ortiz": {"Sam Ortiz", "sam", models.RoleBilling, "harbor-pine-dental",
			"Harbor & Pine Family Dental", "", ""},
		"customers.note_added by Sam Ortiz": {"Sam Ortiz", "sam", models.RoleBilling, "juniper-ridge-veterinary",
			"Juniper Ridge Veterinary", "", ""},
		"customers.changed by Juniper Ridge Veterinary": {"Juniper Ridge Veterinary", "", "",
			"juniper-ridge-veterinary", "Juniper Ridge Veterinary", "", ""},
		"products.added by Alex Rivera": {"Alex Rivera", "alex", models.RoleAdmin, "", "", "web-care",
			"Website care plus"},
	}
	if len(got) != len(want) {
		t.Fatalf("listed %d kinds of entry, want %d: %v", len(got), len(want), got)
	}
	for key, w := range want {
		if got[key] != w {
			t.Errorf("%s: said %+v, want %+v", key, got[key], w)
		}
	}
}

// An entry about an invoice leads to it as it is now, a draft or sent, and
// to nothing once it is gone; it concerns the invoice's customer, whose
// filter finds it.
func TestListLeadsToTheInvoice(t *testing.T) {
	tr := newTrail(t)
	number := "INV-2026-0042"
	draft := models.Invoice{CustomerID: tr.harbor.ID, Status: models.InvoiceDraft, IssuedOn: "2026-12-08", DueOn: "2026-12-23",
		Currency: "USD", SendTo: []string{}, CreatedBy: "Sam Ortiz", CreatedAt: day, UpdatedAt: day}
	sent := draft
	sent.Status, sent.Number = "sent", &number
	for _, inv := range []*models.Invoice{&draft, &sent} {
		if err := tr.db.Create(inv).Error; err != nil {
			t.Fatal(err)
		}
	}
	sam := audit.Staff(tr.sam.ID, tr.sam.Name)
	for i, about := range []audit.Subject{
		audit.Invoice(draft.ID, tr.harbor.ID), audit.Invoice(sent.ID, tr.harbor.ID), audit.Invoice(9999, tr.harbor.ID),
	} {
		if err := audit.Record(t.Context(), tr.db, day.AddDate(0, 0, 10+i), audit.Event{
			Actor: sam, Action: invoices.ActionDraftChanged, Details: map[string]any{"title": "Cleanings"}, About: about,
		}); err != nil {
			t.Fatal(err)
		}
	}
	entries, _, err := tr.svc.List(t.Context(), activity.ListOptions{Area: activity.AreaInvoices, Customer: tr.harbor.Slug, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, fmt.Sprintf("%d %q %q %s", e.InvoiceID, e.InvoiceNumber, e.InvoiceStatus, e.CustomerSlug))
	}
	want := []string{
		`0 "" "" harbor-pine-dental`,
		fmt.Sprintf(`%d "INV-2026-0042" "sent" harbor-pine-dental`, sent.ID),
		fmt.Sprintf(`%d "" "draft" harbor-pine-dental`, draft.ID),
	}
	if !slices.Equal(got, want) {
		t.Errorf("listed %q, want %q", got, want)
	}
}

// An entry about a subscription leads to it as it is named now, and to
// nothing once it is gone.
func TestListLeadsToTheSubscription(t *testing.T) {
	tr := newTrail(t)
	sub := models.Subscription{CustomerID: tr.harbor.ID, Name: "Website care", Status: models.SubscriptionActive,
		Currency: "USD", EveryCount: 1, EveryUnit: models.EveryMonths, OnDay: 1, StartsOn: "2026-12-01",
		CreatedBy: "Sam Ortiz", CreatedAt: day, UpdatedAt: day}
	if err := tr.db.Create(&sub).Error; err != nil {
		t.Fatal(err)
	}
	sam := audit.Staff(tr.sam.ID, tr.sam.Name)
	for i, about := range []audit.Subject{audit.Subscription(sub.ID, tr.harbor.ID), audit.Subscription(9999, tr.harbor.ID)} {
		if err := audit.Record(t.Context(), tr.db, day.AddDate(0, 0, 10+i), audit.Event{
			Actor: sam, Action: subscriptions.ActionMade, Details: map[string]any{"name": "Care"}, About: about,
		}); err != nil {
			t.Fatal(err)
		}
	}
	entries, _, err := tr.svc.List(t.Context(), activity.ListOptions{Area: activity.AreaSubscriptions, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, fmt.Sprintf("%d %q %s", e.SubscriptionID, e.SubscriptionName, e.CustomerSlug))
	}
	want := []string{`0 "" harbor-pine-dental`, fmt.Sprintf(`%d "Website care" harbor-pine-dental`, sub.ID)}
	if !slices.Equal(got, want) {
		t.Errorf("listed %q, want %q", got, want)
	}
}

// One entry is read as the list reads it, with who acted and whom it
// concerns as they are now; an entry there is not is not found.
func TestGetOpensOneEntry(t *testing.T) {
	tr := newTrail(t)
	got, err := tr.svc.Get(t.Context(), tr.ids[3])
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != tr.ids[3] || got.Action != customers.ActionAdded || got.ActorUsername != "sam" ||
		got.ActorRole != models.RoleBilling || got.CustomerSlug != "harbor-pine-dental" ||
		got.CustomerName != "Harbor & Pine Dental" || !strings.Contains(got.Details, "Harbor & Pine Dental") {
		t.Fatalf("Get = %+v", got)
	}
	system, err := tr.svc.Get(t.Context(), tr.ids[0])
	if err != nil || system.Action != staff.ActionLocked || system.ActorUsername != "" || system.CustomerSlug != "" {
		t.Fatalf("Get = %+v, %v", system, err)
	}

	_, err = tr.svc.Get(t.Context(), tr.ids[5]+100)
	var e *apierr.Error
	if !errors.As(err, &e) || e.Status != 404 {
		t.Fatalf("Get of an entry there is not = %v, want it not found", err)
	}
}

// An area there is not is refused, naming the filter and those there are,
// rather than taken for every area or none.
func TestListRefusesAnAreaThereIsNot(t *testing.T) {
	tr := newTrail(t)
	_, _, err := tr.svc.List(t.Context(), activity.ListOptions{Area: "billing", Limit: 50})
	var e *apierr.Error
	if !errors.As(err, &e) || e.Status != 422 || e.Details["field"] != "area" ||
		!strings.Contains(e.Message, "sign_ins, settings, quotes, invoices, late_fees, payments, subscriptions, "+
			"autopay, credit_notes, customers, portal, projects, products") {
		t.Fatalf("List = %v, want it refused, naming the area filter and the areas", err)
	}
}

// The filters offer only who has acted and the areas with entries, people by
// their names now, and the areas in the page's order; a trail with nothing in
// it offers nothing.
func TestChoicesOfferOnlyWhatFindsSomething(t *testing.T) {
	t.Run("a trail with entries", func(t *testing.T) {
		tr := newTrail(t)
		if err := tr.db.Model(&tr.sam).Update("name", "Sam Ortiz-Lee").Error; err != nil {
			t.Fatal(err)
		}
		// The price list's area, the quotes', the invoices', the late fees',
		// the payments', the subscriptions', autopay's, the credit notes',
		// the portal's and the projects', which the trail every other test
		// reads has no entry in.
		for _, e := range []audit.Event{
			{Actor: audit.Staff(tr.alex.ID, tr.alex.Name), Action: portal.ActionViewed,
				Details: map[string]any{"name": "Harbor & Pine Dental"}, About: audit.Customer(tr.harbor.ID)},
			{Actor: audit.Staff(tr.alex.ID, tr.alex.Name), Action: products.ActionAdded,
				Details: map[string]any{"name": "Website care", "slug": "web-care"}, About: audit.Product(1)},
			{Actor: audit.Staff(tr.sam.ID, tr.sam.Name), Action: quotes.ActionDraftMade,
				Details: map[string]any{"number": "QUO-2026-0001", "total": 42000, "currency": "USD"},
				About:   audit.Quote(1, tr.harbor.ID)},
			{Actor: audit.Staff(tr.sam.ID, tr.sam.Name), Action: invoices.ActionDraftMade,
				Details: map[string]any{"title": "Cleanings", "total": 42000, "currency": "USD"}, About: audit.Invoice(1, tr.harbor.ID)},
			{Actor: audit.System, Action: invoices.ActionLateFeeAdded,
				Details: map[string]any{"number": "INV-2026-0001", "amount": 2500, "currency": "USD"},
				About:   audit.Invoice(1, tr.harbor.ID)},
			{Actor: audit.Staff(tr.sam.ID, tr.sam.Name), Action: payments.ActionRecorded,
				Details: map[string]any{"number": "PAY-2026-0001", "amount": 42000, "currency": "USD"},
				About:   audit.Payment(1, tr.harbor.ID)},
			{Actor: audit.Staff(tr.sam.ID, tr.sam.Name), Action: subscriptions.ActionMade,
				Details: map[string]any{"name": "Website care", "amount": 90000, "currency": "USD"},
				About:   audit.Subscription(1, tr.harbor.ID)},
			{Actor: audit.Staff(tr.sam.ID, tr.sam.Name), Action: payments.ActionAutopayOn,
				Details: map[string]any{"customer": "Harbor & Pine Dental"}, About: audit.Customer(tr.harbor.ID)},
			{Actor: audit.Staff(tr.sam.ID, tr.sam.Name), Action: creditnotes.ActionIssued,
				Details: map[string]any{"number": "CN-2026-0001", "amount": 15000, "currency": "USD"},
				About:   audit.CreditNote(1, tr.harbor.ID)},
			{Actor: audit.Staff(tr.alex.ID, tr.alex.Name), Action: projects.ActionAdded,
				Details: map[string]any{"name": "Patient portal integration", "billing": "hourly"},
				About:   audit.Project(1, &tr.harbor.ID)},
		} {
			if err := audit.Record(t.Context(), tr.db, day, e); err != nil {
				t.Fatal(err)
			}
		}
		got, err := tr.svc.Choices(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		want := []activity.Person{{Username: "alex", Name: "Alex Rivera"}, {Username: "sam", Name: "Sam Ortiz-Lee"}}
		if !slices.Equal(got.People, want) || !got.BillCycle || !got.Customers ||
			!slices.Equal(got.Areas, activity.Areas()) {
			t.Fatalf("Choices = %+v, want both people, BillCycle, customers and every area", got)
		}
	})

	t.Run("a trail with only sign-ins by staff", func(t *testing.T) {
		tr := newTrail(t)
		if err := tr.db.Where("action <> ?", staff.ActionSignedIn).Delete(&models.Activity{}).Error; err != nil {
			t.Fatal(err)
		}
		got, err := tr.svc.Choices(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got.People, []activity.Person{{Username: "sam", Name: "Sam Ortiz"}}) || got.BillCycle ||
			got.Customers || !slices.Equal(got.Areas, []string{activity.AreaSignIns}) {
			t.Fatalf("Choices = %+v, want Sam and sign-ins alone", got)
		}
	})

	t.Run("an empty trail", func(t *testing.T) {
		gdb := testsupport.OpenDB(t)
		if err := migrations.Run(gdb); err != nil {
			t.Fatal(err)
		}
		got, err := activity.New(gdb).Choices(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if got.People == nil || len(got.People) != 0 || got.BillCycle || got.Customers || got.Areas == nil ||
			len(got.Areas) != 0 {
			t.Fatalf("Choices = %+v, want empty lists and nobody", got)
		}
	})
}

// A database that fails is an error saying what was being read, from the
// count, the page, and each of what the filters offer.
func TestFailuresSayWhatWasBeingRead(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		call  func(*testing.T, *activity.Service) error
		says  string
	}{
		{"the count", testsupport.Fault{Op: testsupport.Query, Table: "activity"}, list, "count the activity"},
		{"the page", testsupport.Fault{Op: testsupport.Row, Table: "activity"}, list, "list the activity"},
		{"who has acted", testsupport.Fault{Op: testsupport.Row, Table: "activity"}, choices, "read who has acted"},
		{"what has been done", testsupport.Fault{Op: testsupport.Query, Table: "activity"}, choices,
			"read what has been done"},
		{"one entry", testsupport.Fault{Op: testsupport.Row, Table: "activity"}, get, "read the entry"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := newTrail(t)
			testsupport.Fail(t, tr.db, tt.fault)
			if err := tt.call(t, tr.svc); !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("err = %v, want the failure, saying %q", err, tt.says)
			}
		})
	}
}

// list, choices and get read the trail as the page does, for a test that
// only wants their error.
func list(t *testing.T, svc *activity.Service) error {
	_, _, err := svc.List(t.Context(), activity.ListOptions{Limit: 50})
	return err
}

func choices(t *testing.T, svc *activity.Service) error {
	_, err := svc.Choices(t.Context())
	return err
}

func get(t *testing.T, svc *activity.Service) error {
	_, err := svc.Get(t.Context(), 1)
	return err
}

// Each action is in the area the page files it under, and one no area names
// is Other.
func TestAreaOf(t *testing.T) {
	tests := []struct{ action, want string }{
		{staff.ActionSignedIn, activity.AreaSignIns},
		{staff.ActionProfileChanged, activity.AreaSignIns},
		{staff.ActionRoleChanged, activity.AreaSettings},
		{staff.ActionTwoStepSetUp, activity.AreaSignIns},
		{staff.ActionTwoStepReset, activity.AreaSettings},
		{settings.ActionChanged, activity.AreaSettings},
		{customers.ActionNotePinned, activity.AreaCustomers},
		{invoices.ActionDraftDeleted, activity.AreaInvoices},
		{invoices.ActionViewed, activity.AreaInvoices},
		{payments.ActionAutopayOn, activity.AreaAutopay},
		{payments.ActionAutopayDeclined, activity.AreaAutopay},
		{payments.ActionCodeSent, activity.AreaAutopay},
		{payments.ActionExpiryReminded, activity.AreaPayments},
		{portal.ActionAutopayLinkSent, activity.AreaSignIns},
		{"unheard.of", activity.AreaOther},
	}
	for _, tt := range tests {
		if got := activity.AreaOf(tt.action); got != tt.want {
			t.Errorf("AreaOf(%q) = %q, want %q", tt.action, got, tt.want)
		}
	}
	areas := activity.Areas()
	areas[0] = "changed"
	if activity.Areas()[0] != activity.AreaSignIns {
		t.Error("Areas hands out its own list, which a caller changed")
	}
}
