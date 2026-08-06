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

package timekeeping_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/timekeeping"
	"github.com/billcycle/billcycle/testsupport"
)

// now is the tests' clock: Sunday, December 6, 2026, at ten in the morning
// in Vermont, where the business is, the last day of a week that starts on
// Monday, November 30.
var now = time.Date(2026, 12, 6, 15, 0, 0, 0, time.UTC)

// site is where admin is reached.
const site = "https://billing.fjordworks.example"

// rules are the business's settings as the service reads them.
type rules struct{ v settings.Values }

func (r *rules) Current() settings.Values { return r.v }

// business bills in US dollars, in Vermont, its weeks starting on Monday.
func business() *rules {
	return &rules{v: settings.Values{
		General: settings.General{
			BusinessName: "Fjord Works", Currency: "USD", Language: "en", TimeZone: "America/New_York",
			WeekStart: "monday",
		},
	}}
}

// world is a service over a database of its own, with a team: Alex, an
// Admin; Sam, in Billing; Priya, on Staff; Lee, a Viewer, who logs no time;
// and Ana, an Admin turned off. Its projects are Kestrel's office move, by
// the hour, Copperline's dashboard, at a fixed price, the business's own
// move to BillCycle, and Harbor & Pine's portal, which is done.
type world struct {
	db    *gorm.DB
	svc   *timekeeping.Service
	rules *rules
	team  map[string]models.Staff
	// clock is what the service's clock says; a test moves it on.
	clock time.Time

	hourly, fixed, internal, done *models.Project
	// tasks are the projects' tasks, and milestones the fixed price's, by
	// name.
	tasks      map[string]models.ProjectTask
	milestones map[string]models.ProjectMilestone
}

func newWorld(t *testing.T) *world {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	w := &world{
		db: gdb, rules: business(), team: map[string]models.Staff{}, clock: now,
		tasks: map[string]models.ProjectTask{}, milestones: map[string]models.ProjectMilestone{},
	}
	clock := func() time.Time { return w.clock }
	keys, err := secrets.New(bytes.Repeat([]byte("k"), secrets.MinKeySize))
	if err != nil {
		t.Fatal(err)
	}
	renderer, err := mail.NewRenderer(site, w.rules.Current, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.svc = timekeeping.New(gdb, w.rules, mail.NewOutbox(keys, renderer, clock),
		timekeeping.Options{Now: clock, AdminPage: site + "/admin"}, testsupport.Logger())
	for _, m := range []models.Staff{
		{Username: "alex", Name: "Alex Rivera", Role: models.RoleAdmin},
		{Username: "sam", Name: "Sam Ortiz", Role: models.RoleBilling},
		{Username: "priya", Name: "Priya Nair", Role: models.RoleStaff},
		{Username: "lee", Name: "Lee Chen", Role: models.RoleViewer},
		{Username: "ana", Name: "Ana Ruiz", Role: models.RoleAdmin, Disabled: true},
	} {
		m.Email, m.CreatedAt, m.UpdatedAt = m.Username+"@fjordworks.example", now, now
		if err := gdb.Create(&m).Error; err != nil {
			t.Fatal(err)
		}
		w.team[m.Username] = m
	}
	kestrel := w.customer(t, "Kestrel Law")
	copperline := w.customer(t, "Copperline Logistics")
	harbor := w.customer(t, "Harbor & Pine Dental")
	w.hourly = w.project(t, &models.Project{
		CustomerID: &kestrel.ID, Name: "Office move, network and phones", Billing: models.ProjectHourly,
		Rate: 12500, BudgetMinutes: ptr(24 * 60), DueOn: "2026-12-18", LeadID: w.id("sam"),
	}, "Survey new office", "Cabling plan and order", "Move day: network and phones")
	w.fixed = w.project(t, &models.Project{
		CustomerID: &copperline.ID, Name: "Fleet dashboard, version 2", Billing: models.ProjectFixed,
		BudgetMinutes: ptr(90 * 60), DueOn: "2027-02-12", LeadID: w.id("alex"),
	})
	for i, m := range []models.ProjectMilestone{
		{Name: "Design", Amount: 300000, DueOn: "2026-12-15"},
		{Name: "Build", Amount: 600000, DueOn: "2027-01-15"},
		{Name: "Launch", Amount: 300000, WaitsFor: "When it launches"},
	} {
		m.ProjectID, m.SortNo, m.CreatedAt = w.fixed.ID, i+1, now
		if err := gdb.Create(&m).Error; err != nil {
			t.Fatal(err)
		}
		w.milestones[m.Name] = m
	}
	w.internal = w.project(t, &models.Project{
		Name: "Moving billing to BillCycle", Billing: models.ProjectInternal, DueOn: "2027-01-01",
		LeadID: w.id("alex"),
	}, "Data import", "Templates and branding")
	doneAt := now.Add(-48 * time.Hour)
	w.done = w.project(t, &models.Project{
		CustomerID: &harbor.ID, Name: "Patient portal integration", Billing: models.ProjectHourly, Rate: 15000,
		LeadID: w.id("priya"), Status: models.ProjectDone, DoneAt: &doneAt,
	}, "Patient sign-in and forms")
	return w
}

// who is the member of staff with username as their session says, Admins
// and Billing changing others' time.
func (w *world) who(username string) timekeeping.Who {
	m := w.team[username]
	return timekeeping.Who{ID: m.ID, Name: m.Name, Others: m.Role == models.RoleAdmin || m.Role == models.RoleBilling}
}

// id is the ID of the member of staff with username, as the window sends it.
func (w *world) id(username string) *uint64 {
	id := w.team[username].ID
	return &id
}

// task is the ID of the task named, as the window sends it.
func (w *world) task(name string) *uint64 {
	id := w.tasks[name].ID
	return &id
}

// milestone is the ID of the fixed price's milestone named, as the window
// sends it.
func (w *world) milestone(name string) *uint64 {
	id := w.milestones[name].ID
	return &id
}

// customer adds a customer, as the customers service would have kept them.
// Their name tells them apart.
func (w *world) customer(t *testing.T, name string) *models.Customer {
	t.Helper()
	key := strings.ToLower(strings.NewReplacer(" & ", "-", " ", "-", ",", "").Replace(name))
	c := &models.Customer{
		Slug: key, Name: name, NameKey: strings.ToLower(name), Email: key + "@example.com", EmailKey: key + "@example.com",
		SendTo: []string{}, City: "Burlington", Region: "VT", Country: "US", TermsDays: 30, Currency: "USD",
		Language: "en", Since: "2026-01-05", AddedBy: "Sam Ortiz", CreatedAt: now, UpdatedAt: now,
	}
	if err := w.db.Create(c).Error; err != nil {
		t.Fatalf("add customer %s: %v", name, err)
	}
	return c
}

// project keeps p as the projects service would have started it, under
// way unless it says otherwise, with tasks of the names given.
func (w *world) project(t *testing.T, p *models.Project, tasks ...string) *models.Project {
	t.Helper()
	if p.Status == "" {
		p.Status = models.ProjectActive
	}
	p.Currency, p.StartedOn, p.CreatedBy, p.CreatedAt, p.UpdatedAt = "USD", "2026-11-23", "Sam Ortiz", now, now
	if err := w.db.Create(p).Error; err != nil {
		t.Fatalf("add project %s: %v", p.Name, err)
	}
	for i, name := range tasks {
		task := models.ProjectTask{ProjectID: p.ID, Name: name, SortNo: i + 1, CreatedAt: now}
		if err := w.db.Create(&task).Error; err != nil {
			t.Fatal(err)
		}
		w.tasks[name] = task
	}
	return p
}

// on is time on the project with the ID, as the window sends it: the
// minutes given, today.
func (w *world) on(p *models.Project, minutes int) timekeeping.Input {
	return timekeeping.Input{Project: &p.ID, WorkedOn: "2026-12-06", Minutes: minutes, Billable: true}
}

// log logs in as the member of staff with username, failing the test if it
// cannot.
func (w *world) log(t *testing.T, username string, in timekeeping.Input) *models.TimeEntry {
	t.Helper()
	e, err := w.svc.Log(t.Context(), w.who(username), in)
	if err != nil {
		t.Fatalf("log %+v as %s: %v", in, username, err)
	}
	return e
}

// entries are the time logged, the first first.
func (w *world) entries(t *testing.T) []models.TimeEntry {
	t.Helper()
	var rows []models.TimeEntry
	if err := w.db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

// trail is the activity entries, the first first.
func (w *world) trail(t *testing.T) []models.Activity {
	t.Helper()
	var rows []models.Activity
	if err := w.db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

// details are an activity entry's details, as JSON reads them.
func details(t *testing.T, a models.Activity) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(a.Details), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// snapshot is everything the service writes, as text, to tell whether a
// failure changed any of it.
func (w *world) snapshot(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	for _, rows := range []any{
		&[]models.TimeEntry{}, &[]models.Timer{}, &[]models.Project{}, &[]models.Email{}, &[]models.Activity{},
	} {
		if err := w.db.Order("id").Find(rows).Error; err != nil {
			t.Fatal(err)
		}
		text, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(text)
		b.WriteByte('\n')
	}
	return b.String()
}

// refused checks that err is a refusal with the code, of the field named
// when there is one, and with the message when one is given.
func refused(t *testing.T, err error, code apierr.Code, field, message string) {
	t.Helper()
	e, ok := apierr.As(err)
	if !ok {
		t.Fatalf("err = %v, want a refusal (%s)", err, code)
	}
	if e.Code != code {
		t.Errorf("code = %s (%s), want %s", e.Code, e.Message, code)
	}
	if field != "" {
		if got, _ := e.Details["field"].(string); got != field {
			t.Errorf("field = %q (%s), want %q", got, e.Message, field)
		}
	}
	if message != "" && e.Message != message {
		t.Errorf("message = %q, want %q", e.Message, message)
	}
}

// ptr is a pointer to v.
func ptr[T any](v T) *T { return &v }
