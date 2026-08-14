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

package v1_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/testsupport"
)

type projectBody struct {
	ID            uint64     `json:"id"`
	Name          string     `json:"name"`
	Billing       string     `json:"billing"`
	Currency      string     `json:"currency"`
	Rate          int64      `json:"rate"`
	BudgetMinutes *int       `json:"budget_minutes"`
	DueOn         string     `json:"due_on"`
	StartedOn     string     `json:"started_on"`
	Status        string     `json:"status"`
	DoneAt        *string    `json:"done_at"`
	Customer      *namedBody `json:"customer"`
	Lead          *struct {
		ID   uint64 `json:"id"`
		Name string `json:"name"`
	} `json:"lead"`
	Price          int64  `json:"price"`
	ToInvoice      int64  `json:"to_invoice"`
	MilestonesLeft int64  `json:"milestones_left"`
	LoggedMinutes  int    `json:"logged_minutes"`
	CreatedBy      string `json:"created_by"`
	Product        *struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
	} `json:"product"`
	Quote *struct {
		Number string `json:"number"`
		Title  string `json:"title"`
	} `json:"quote"`
	Tasks      []taskBody     `json:"tasks"`
	Today      string         `json:"today"`
	Fields     map[string]any `json:"fields"`
	Milestones []struct {
		ID       uint64 `json:"id"`
		Name     string `json:"name"`
		Amount   int64  `json:"amount"`
		DueOn    string `json:"due_on"`
		WaitsFor string `json:"waits_for"`
		Status   string `json:"status"`
	} `json:"milestones"`
	WeekStart string `json:"week_start"`
	WeekEnd   string `json:"week_end"`
	Entries   []struct {
		ID        uint64   `json:"id"`
		WorkedOn  string   `json:"worked_on"`
		Minutes   int      `json:"minutes"`
		Note      string   `json:"note"`
		Billable  bool     `json:"billable"`
		Person    refBody  `json:"person"`
		Task      *refBody `json:"task"`
		Milestone *refBody `json:"milestone"`
	} `json:"entries"`
}

type taskBody struct {
	ID     uint64  `json:"id"`
	Name   string  `json:"name"`
	Done   bool    `json:"done"`
	DoneAt *string `json:"done_at"`
}

type projectsBody struct {
	Items  []projectBody `json:"items"`
	Total  int64         `json:"total"`
	Counts struct {
		All    int64 `json:"all"`
		Active int64 `json:"active"`
		Done   int64 `json:"done"`
	} `json:"counts"`
	Figures struct {
		Currency  string `json:"currency"`
		All       int64  `json:"all"`
		Active    int64  `json:"active"`
		Internal  int64  `json:"internal"`
		ToInvoice []struct {
			Currency string `json:"currency"`
			Amount   int64  `json:"amount"`
		} `json:"to_invoice"`
		Next *struct {
			On        string `json:"on"`
			ProjectID uint64 `json:"project_id"`
		} `json:"next"`
		WeekMinutes  int `json:"week_minutes"`
		WeekBillable int `json:"week_billable"`
	} `json:"figures"`
	Filters struct {
		Customers []namedBody `json:"customers"`
		Leads     []struct {
			ID   uint64 `json:"id"`
			Name string `json:"name"`
		} `json:"leads"`
	} `json:"filters"`
}

// names are the projects' names, in the order listed.
func (b projectsBody) names() []string {
	out := []string{}
	for _, p := range b.Items {
		out = append(out, p.Name)
	}
	return out
}

func (a *api) projects(cookie *http.Cookie, query string) projectsBody {
	a.t.Helper()
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/projects" + query, cookie: cookie})
	expect(a.t, rec, http.StatusOK, "")
	return decode[projectsBody](a.t, rec)
}

// projectWorld is Kestrel Law, on the list, with a quote waiting on them for
// 24 hours of web development at $135.00 and a brand guide, which a project
// by the hour may start from; and Sam, an Admin, signed in.
func projectWorld(t *testing.T) (*api, *http.Cookie, *models.Staff) {
	t.Helper()
	a := newAPI(t, "http://localhost:8080")
	m := a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: map[string]any{
		"name": "Kestrel Law", "contact": "Maya Brooks", "email": "billing@kestrel.example",
		"address_line1": "12 Church Street", "city": "Burlington", "region": "VT", "postcode": "05401", "country": "us",
		"terms_days": 15,
	}}), http.StatusCreated, "")
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/products", cookie: sam, body: map[string]any{
		"name": "Web development", "sku": "DEV-HR", "kind": "time", "unit": "hour", "price": 13500,
	}})
	expect(t, rec, http.StatusCreated, "")
	var kestrel models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").Take(&kestrel).Error; err != nil {
		t.Fatal(err)
	}
	var dev models.Product
	if err := a.db.Where("slug = ?", "dev-hr").Take(&dev).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	q := models.Quote{
		CustomerID: kestrel.ID, Number: "QUO-2026-0089", Status: models.QuotePending, Title: "Office move",
		IssuedOn: now.AddDate(0, 0, -3).Format(time.DateOnly), ValidUntil: now.AddDate(0, 0, 30).Format(time.DateOnly),
		Currency: "USD", PreparedByID: m.ID, OneTimeAs: models.QuoteOnceInvoice, MonthlyAs: models.QuoteMonthlyOwn,
		CreatedBy: "Sam Ortiz", CreatedAt: now, UpdatedAt: now, Version: 1,
	}
	if err := a.db.Create(&q).Error; err != nil {
		t.Fatal(err)
	}
	for i, l := range []models.QuoteLine{
		{Kind: models.LineItem, ProductID: &dev.ID, Description: "Survey new office", Quantity: 24000, UnitPrice: 13500},
		{Kind: models.LineItem, Description: "Move day: network and phones", Quantity: 1000, UnitPrice: 40000},
	} {
		l.QuoteID, l.LineNo, l.Amount = q.ID, i+1, l.Quantity*l.UnitPrice/1000
		if err := a.db.Create(&l).Error; err != nil {
			t.Fatal(err)
		}
	}
	return a, sam, m
}

// A project by the hour starts from the quote the window offers, its lines
// its first tasks; a fixed price is its milestones; an internal project is
// nobody's. The list finds them, counts them and adds up what the milestones
// have to invoice; a project is changed, marked done and has its tasks kept;
// the customer's tab lists theirs; and Activity leads to each.
func TestProjectsThroughTheAPI(t *testing.T) {
	a, sam, m := projectWorld(t)

	if got := a.projects(sam, ""); len(got.Items) != 0 || got.Total != 0 || got.Figures.All != 0 ||
		got.Figures.Currency != "USD" ||
		got.Figures.ToInvoice == nil || len(got.Figures.ToInvoice) != 0 || got.Figures.Next != nil ||
		got.Filters.Customers == nil || got.Filters.Leads == nil {
		t.Fatalf("before any project: %+v", got)
	}

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/projects/choices?customer=kestrel-law", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	choices := decode[struct {
		Today     string `json:"today"`
		Currency  string `json:"currency"`
		Customers []struct {
			Slug     string `json:"slug"`
			Name     string `json:"name"`
			Currency string `json:"currency"`
		} `json:"customers"`
		Leads []struct {
			ID   uint64 `json:"id"`
			Name string `json:"name"`
		} `json:"leads"`
		Quotes []struct {
			Number   string   `json:"number"`
			Title    string   `json:"title"`
			Standing string   `json:"standing"`
			Tasks    []string `json:"tasks"`
			Rate     int64    `json:"rate"`
			Product  *struct {
				Slug string `json:"slug"`
				Name string `json:"name"`
			} `json:"product"`
			BudgetMinutes *int `json:"budget_minutes"`
		} `json:"quotes"`
	}](t, rec)
	if got := fmt.Sprintf("%s %v %v", choices.Currency, choices.Customers, choices.Leads); got != fmt.Sprintf(
		"USD [{kestrel-law Kestrel Law USD}] [{%d Sam Ortiz}]", m.ID) || len(choices.Quotes) != 1 {
		t.Fatalf("choices %s", rec.Body)
	}
	if q := choices.Quotes[0]; q.Number != "QUO-2026-0089" || q.Title != "Office move" || q.Standing != "pending" ||
		!slices.Equal(q.Tasks, []string{"Survey new office", "Move day: network and phones"}) || q.Rate != 13500 ||
		q.Product == nil || q.Product.Slug != "dev-hr" || q.BudgetMinutes == nil || *q.BudgetMinutes != 24*60 {
		t.Fatalf("the quote offered %+v", q)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/projects/choices", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"quotes":[]`) {
		t.Errorf("choices for nobody %s, want no quotes", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/projects/choices?customer=nobody", cookie: sam}),
		http.StatusNotFound, "not_found")

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/projects", cookie: sam, body: map[string]any{
		"customer": "kestrel-law", "name": "Office move, network and phones", "billing": "hourly", "rate": 13500,
		"budget_minutes": 24 * 60, "due_on": "2027-02-26", "lead": m.ID, "quote": "QUO-2026-0089",
	}})
	expect(t, rec, http.StatusCreated, "")
	move := decode[projectBody](t, rec)
	if move.Customer == nil || move.Customer.Slug != "kestrel-law" || move.Lead == nil || move.Lead.Name != "Sam Ortiz" ||
		move.Product == nil || move.Product.Name != "Web development" || move.Quote == nil ||
		move.Quote.Number != "QUO-2026-0089" || move.Status != "active" || move.StartedOn != choices.Today ||
		move.Today != choices.Today ||
		move.Currency != "USD" || len(move.Tasks) != 2 || move.Tasks[0].Name != "Survey new office" ||
		len(move.Milestones) != 0 || move.Price != 0 || move.CreatedBy != "Sam Ortiz" {
		t.Fatalf("started from the quote %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/projects", cookie: sam, body: map[string]any{
		"customer": "kestrel-law", "name": "Client portal", "billing": "fixed", "due_on": "2027-03-31",
		"milestones": []map[string]any{
			{"name": "Design", "amount": 300000, "due_on": "2027-01-15"},
			{"name": "Launch", "amount": 600000, "waits_for": "When it launches"},
		},
	}})
	expect(t, rec, http.StatusCreated, "")
	portal := decode[projectBody](t, rec)
	if portal.Price != 900000 || portal.ToInvoice != 900000 || portal.MilestonesLeft != 2 || portal.Lead != nil ||
		len(portal.Milestones) != 2 || portal.Milestones[0].Status != "scheduled" ||
		portal.Milestones[1].Status != "pending" || portal.Milestones[1].WaitsFor != "When it launches" {
		t.Fatalf("the fixed price %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/projects", cookie: sam, body: map[string]any{
		"name": "Moving billing to BillCycle", "billing": "internal",
	}})
	expect(t, rec, http.StatusCreated, "")
	if own := decode[projectBody](t, rec); own.Customer != nil || own.Billing != "internal" || own.DueOn != "" {
		t.Fatalf("the internal project %s", rec.Body)
	}

	// The list: those with a day due first, the soonest first; the figures
	// and the filters with it.
	got := a.projects(sam, "")
	if !slices.Equal(got.names(), []string{"Office move, network and phones", "Client portal", "Moving billing to BillCycle"}) ||
		got.Total != 3 || got.Counts.All != 3 || got.Counts.Active != 3 || got.Figures.Active != 3 ||
		got.Figures.Internal != 1 || len(got.Figures.ToInvoice) != 1 || got.Figures.ToInvoice[0].Amount != 900000 ||
		got.Figures.Next == nil || got.Figures.Next.On != "2027-01-15" || got.Figures.Next.ProjectID != portal.ID ||
		len(got.Filters.Customers) != 1 || len(got.Filters.Leads) != 1 || got.Items[1].MilestonesLeft != 2 {
		t.Fatalf("the list %+v", got)
	}
	for query, want := range map[string][]string{
		"?q=portal":                         {"Client portal"},
		"?customer=kestrel-law&limit=1":     {"Office move, network and phones"},
		fmt.Sprintf("?lead=%d", m.ID):       {"Office move, network and phones"},
		"?lead=somebody&status=active":      {"Office move, network and phones", "Client portal", "Moving billing to BillCycle"},
		"?status=done":                      {},
		"?customer=kestrel-law&offset=1&q=": {"Client portal"},
	} {
		if got := a.projects(sam, query).names(); !slices.Equal(got, want) {
			t.Errorf("%s listed %q, want %q", query, got, want)
		}
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/projects?status=lost", cookie: sam})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if refused := decode[errorBody](t, rec); refused.Details["field"] != "status" {
		t.Errorf("an unknown status %s", rec.Body)
	}

	// Changed and marked done: the window sends every field each time.
	path := fmt.Sprintf("/api/v1/admin/projects/%d", move.ID)
	rec = a.do(request{method: http.MethodPut, path: path, cookie: sam, body: map[string]any{
		"customer": "kestrel-law", "name": "Office move", "billing": "hourly", "rate": 14000,
		"budget_minutes": 30 * 60, "due_on": "2027-02-26", "lead": m.ID, "done": true,
	}})
	expect(t, rec, http.StatusOK, "")
	if done := decode[projectBody](t, rec); done.Name != "Office move" || done.Rate != 14000 || done.Status != "done" ||
		done.DoneAt == nil || done.Quote == nil || len(done.Tasks) != 2 {
		t.Fatalf("changed %s", rec.Body)
	}
	if got := a.projects(sam, "?status=done"); !slices.Equal(got.names(), []string{"Office move"}) ||
		got.Counts.Done != 1 || got.Counts.Active != 2 {
		t.Fatalf("the done tab %+v", got)
	}
	rec = a.do(request{method: http.MethodPut, path: path, cookie: sam, body: map[string]any{
		"customer": "kestrel-law", "name": "Office move", "billing": "fixed",
	}})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")

	// Its tasks: one added after the others, ticked off, renamed and taken
	// off again.
	rec = a.do(request{method: http.MethodPost, path: path + "/tasks", cookie: sam, body: map[string]any{"name": "Label the cables"}})
	expect(t, rec, http.StatusCreated, "")
	task := decode[taskBody](t, rec)
	if task.Name != "Label the cables" || task.Done || task.ID == 0 {
		t.Fatalf("added %s", rec.Body)
	}
	taskPath := fmt.Sprintf("%s/tasks/%d", path, task.ID)
	rec = a.do(request{method: http.MethodPut, path: taskPath, cookie: sam, body: map[string]any{"done": true}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[taskBody](t, rec); !got.Done || got.DoneAt == nil || got.Name != "Label the cables" {
		t.Fatalf("ticked off %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPut, path: taskPath, cookie: sam, body: map[string]any{"name": "Label every cable"}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[taskBody](t, rec); !got.Done || got.Name != "Label every cable" {
		t.Fatalf("renamed %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: path, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[projectBody](t, rec); len(got.Tasks) != 3 || got.Tasks[2].Name != "Label every cable" {
		t.Fatalf("the page %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPost, path: path + "/tasks", cookie: sam, body: map[string]any{}}),
		http.StatusUnprocessableEntity, "validation_failed")
	expect(t, a.do(request{method: http.MethodPut, path: fmt.Sprintf("/api/v1/admin/projects/%d/tasks/%d", portal.ID, task.ID),
		cookie: sam, body: map[string]any{"done": false}}), http.StatusNotFound, "not_found")
	expect(t, a.do(request{method: http.MethodDelete, path: taskPath, cookie: sam}), http.StatusNoContent, "")
	expect(t, a.do(request{method: http.MethodDelete, path: taskPath, cookie: sam}), http.StatusNotFound, "not_found")

	// The customer's Projects tab.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/kestrel-law/projects", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	theirs := decode[struct {
		Items []projectBody `json:"items"`
	}](t, rec)
	if len(theirs.Items) != 2 || theirs.Items[0].Name != "Client portal" || theirs.Items[1].Name != "Office move" {
		t.Fatalf("Kestrel's projects %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/nobody/projects", cookie: sam}),
		http.StatusNotFound, "not_found")

	// Activity names each project as it is now, and leads to it.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/activity?area=projects", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	trail := decode[struct {
		Items []struct {
			Action  string `json:"action"`
			Project *struct {
				ID   uint64 `json:"id"`
				Name string `json:"name"`
			} `json:"project"`
			Customer *namedBody `json:"customer"`
		} `json:"items"`
	}](t, rec)
	var said []string
	for _, e := range trail.Items {
		if e.Project == nil {
			t.Fatalf("an entry leads nowhere %s", rec.Body)
		}
		said = append(said, fmt.Sprintf("%s %d %s %v", e.Action, e.Project.ID, e.Project.Name, e.Customer != nil))
	}
	want := []string{
		fmt.Sprintf("projects.done %d Office move true", move.ID),
		fmt.Sprintf("projects.changed %d Office move true", move.ID),
		fmt.Sprintf("projects.added %d Moving billing to BillCycle false", move.ID+2),
		fmt.Sprintf("projects.added %d Client portal true", portal.ID),
		fmt.Sprintf("projects.added %d Office move true", move.ID),
	}
	if !slices.Equal(said, want) {
		t.Errorf("the trail %q, want %q", said, want)
	}
}

// The time logged on each project is on the lists and the page: all of it
// on each in the list and the customer's tab, the team's this week in the
// list's figures, and each entry on the page, the latest first, with whose
// it is and what it is on, and this week's first and last days.
func TestTheTimeOnProjectsThroughTheAPI(t *testing.T) {
	w := newTimeWorld(t)
	a := w.a
	today := w.week(t, "").Today
	yesterday := time.Now().AddDate(0, 0, -1).Format(time.DateOnly)
	w.log(t, w.lee, map[string]any{
		"worked_on": yesterday, "project": w.move, "task": w.survey, "minutes": 30, "billable": true,
	})
	w.log(t, w.sam, map[string]any{"worked_on": today, "project": w.move, "minutes": 15, "note": "Called Maya"})
	w.log(t, w.sam, map[string]any{"worked_on": today, "project": w.portal, "milestone": w.design, "minutes": 45})
	w.log(t, w.pat, map[string]any{"worked_on": today, "minutes": 20, "note": "Month-end close"})

	got := a.projects(w.sam, "")
	logged := map[string]int{}
	for _, p := range got.Items {
		logged[p.Name] = p.LoggedMinutes
	}
	if logged["Office move"] != 45 || logged["Client portal"] != 45 || len(logged) != 2 {
		t.Errorf("the list's hours %v", logged)
	}
	// Yesterday is in this week unless today is its first day.
	week := w.week(t, "")
	minutes, billable := 110, 75
	if yesterday < week.Start {
		minutes, billable = 80, 45
	}
	if got.Figures.WeekMinutes != minutes || got.Figures.WeekBillable != billable {
		t.Errorf("this week %d, %d billable, want %d, %d", got.Figures.WeekMinutes, got.Figures.WeekBillable,
			minutes, billable)
	}

	rec := a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/projects/%d", w.move), cookie: w.kim})
	expect(t, rec, http.StatusOK, "")
	move := decode[projectBody](t, rec)
	if move.LoggedMinutes != 45 || move.WeekStart != week.Start || move.WeekEnd != week.End || len(move.Entries) != 2 ||
		move.Entries[0].WorkedOn != today || move.Entries[0].Person.Name != "Sam Ortiz" ||
		move.Entries[0].Note != "Called Maya" || move.Entries[0].Task != nil || move.Entries[0].Billable ||
		move.Entries[1].Task == nil || move.Entries[1].Task.Name != "Survey new office" || !move.Entries[1].Billable ||
		move.Entries[1].Person.ID != w.leeID {
		t.Fatalf("the office move's time %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/projects/%d", w.portal), cookie: w.sam})
	expect(t, rec, http.StatusOK, "")
	if portal := decode[projectBody](t, rec); len(portal.Entries) != 1 || portal.Entries[0].Milestone == nil ||
		portal.Entries[0].Milestone.Name != "Design" || portal.LoggedMinutes != 45 {
		t.Fatalf("the portal's time %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/kestrel-law/projects", cookie: w.sam})
	expect(t, rec, http.StatusOK, "")
	theirs := decode[struct {
		Items []projectBody `json:"items"`
	}](t, rec)
	if len(theirs.Items) != 2 || theirs.Items[0].LoggedMinutes != 45 || theirs.Items[1].LoggedMinutes != 45 {
		t.Fatalf("Kestrel's projects %s", rec.Body)
	}
}

// A project holds the business's own fields on projects, which show
// nowhere beyond admin: what the window sends is kept and answered, by
// variable; one left out keeps what it holds; and one required while the
// customer's PO required is yes is refused under it until it is filled in.
// The window is told what the customer holds, to say so before it is sent.
func TestAProjectsOwnFieldsThroughTheAPI(t *testing.T) {
	a, sam, _ := projectWorld(t)
	listed := a.addFields(sam,
		map[string]any{"on": "customer", "kind": "yes_no", "name": "PO required"},
		map[string]any{"on": "project", "kind": "text", "name": "Cost centre", "on_pdf": true},
		map[string]any{
			"on": "project", "kind": "several_of", "name": "Teams", "choices": []string{"Network", "Phones"},
		},
		map[string]any{
			"on": "project", "kind": "text", "name": "Purchase order", "required": true, "required_when": "po_required",
		},
	)
	if f := listed.field(t, "cost_centre"); f.On != "project" || f.OnPDF {
		t.Errorf("the cost centre %+v, want it on projects, staff's alone", f)
	}
	var kestrel models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").Take(&kestrel).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := customfields.Set(t.Context(), a.db, models.FieldOnCustomer, kestrel.ID,
		customfields.Entered{"po_required": []byte(`"yes"`)}, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/projects/choices?customer=kestrel-law", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"theirs":{"po_required":"yes"}`) {
		t.Errorf("choices %s, want what Kestrel holds", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/projects/choices", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"theirs":{}`) {
		t.Errorf("choices for nobody %s, want nothing of theirs", rec.Body)
	}

	body := map[string]any{
		"customer": "kestrel-law", "name": "Office move", "billing": "hourly", "rate": 13500,
		"fields": map[string]any{"cost_centre": "CC-104", "teams": []string{"Phones"}},
	}
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/projects", cookie: sam, body: body})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if refused := decode[errorBody](t, rec); refused.Details["field"] != "fields.purchase_order" ||
		refused.Error != "Purchase order is required: Kestrel Law's PO required is yes." {
		t.Errorf("without its purchase order %s", rec.Body)
	}

	body["fields"].(map[string]any)["purchase_order"] = "PO-7781"
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/projects", cookie: sam, body: body})
	expect(t, rec, http.StatusCreated, "")
	move := decode[projectBody](t, rec)
	if got := fmt.Sprint(move.Fields); got != "map[cost_centre:CC-104 purchase_order:PO-7781 teams:[Phones]]" {
		t.Errorf("started holding %s", got)
	}

	path := fmt.Sprintf("/api/v1/admin/projects/%d", move.ID)
	body["fields"] = map[string]any{"cost_centre": ""}
	rec = a.do(request{method: http.MethodPut, path: path, cookie: sam, body: body})
	expect(t, rec, http.StatusOK, "")
	rec = a.do(request{method: http.MethodGet, path: path, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := fmt.Sprint(decode[projectBody](t, rec).Fields); got != "map[purchase_order:PO-7781 teams:[Phones]]" {
		t.Errorf("changed to hold %s", got)
	}

	body["fields"] = "PO-7781"
	expect(t, a.do(request{method: http.MethodPut, path: path, cookie: sam, body: body}),
		http.StatusUnprocessableEntity, "validation_failed")
}

// Everybody signed in who sees the customers reads the projects; those
// whose role manages them (Admin, Billing and Staff) open the window, start
// and change them and keep their tasks; a Viewer does none of that; nobody
// signed out reaches any of it.
func TestWhoReachesTheProjects(t *testing.T) {
	a, sam, _ := projectWorld(t)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	a.member("pnguyen", "Pat Nguyen", models.RoleBilling, patPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	pat := a.signIn("pnguyen", patPassword, computerUA)
	own := map[string]any{"name": "Moving billing to BillCycle", "billing": "internal"}
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/projects", cookie: sam, body: own})
	expect(t, rec, http.StatusCreated, "")
	path := fmt.Sprintf("/api/v1/admin/projects/%d", decode[projectBody](t, rec).ID)
	rec = a.do(request{method: http.MethodPost, path: path + "/tasks", cookie: sam, body: map[string]any{"name": "Import"}})
	expect(t, rec, http.StatusCreated, "")
	task := fmt.Sprintf("%s/tasks/%d", path, decode[taskBody](t, rec).ID)

	tests := []struct {
		name   string
		cookie *http.Cookie
		req    request
		status int
	}{
		{"a Viewer lists them", kim, request{method: http.MethodGet, path: "/api/v1/admin/projects"}, http.StatusOK},
		{"a Viewer opens one", kim, request{method: http.MethodGet, path: path}, http.StatusOK},
		{"a Viewer reads a customer's", kim, request{method: http.MethodGet, path: "/api/v1/admin/customers/kestrel-law/projects"},
			http.StatusOK},
		{"a Viewer opens the window", kim, request{method: http.MethodGet, path: "/api/v1/admin/projects/choices"},
			http.StatusForbidden},
		{"a Viewer starts one", kim, request{method: http.MethodPost, path: "/api/v1/admin/projects", body: own},
			http.StatusForbidden},
		{"a Viewer changes one", kim, request{method: http.MethodPut, path: path, body: own}, http.StatusForbidden},
		{"a Viewer adds a task", kim, request{method: http.MethodPost, path: path + "/tasks", body: map[string]any{"name": "x"}},
			http.StatusForbidden},
		{"a Viewer ticks one off", kim, request{method: http.MethodPut, path: task, body: map[string]any{"done": true}},
			http.StatusForbidden},
		{"a Viewer takes one off", kim, request{method: http.MethodDelete, path: task}, http.StatusForbidden},
		{"Staff open the window", lee, request{method: http.MethodGet, path: "/api/v1/admin/projects/choices"}, http.StatusOK},
		{"Staff start one", lee, request{method: http.MethodPost, path: "/api/v1/admin/projects", body: own},
			http.StatusCreated},
		{"Staff tick a task off", lee, request{method: http.MethodPut, path: task, body: map[string]any{"done": true}},
			http.StatusOK},
		{"Billing change one", pat, request{method: http.MethodPut, path: path, body: own}, http.StatusOK},
		{"Billing take a task off", pat, request{method: http.MethodDelete, path: task}, http.StatusNoContent},
		{"nobody lists them", nil, request{method: http.MethodGet, path: "/api/v1/admin/projects"}, http.StatusUnauthorized},
		{"nobody starts one", nil, request{method: http.MethodPost, path: "/api/v1/admin/projects", body: own},
			http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = tt.cookie
			expect(t, a.do(tt.req), tt.status, "")
		})
	}
}

// What cannot be read is refused before anything is done: an ID that is not
// one, a body that is not the window or a task, a window the service
// refuses, and a project nobody started.
func TestTheProjectsRefuseWhatTheyCannotRead(t *testing.T) {
	a, sam, _ := projectWorld(t)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/projects", cookie: sam, body: map[string]any{
		"name": "Moving billing to BillCycle", "billing": "internal",
	}})
	expect(t, rec, http.StatusCreated, "")
	path := fmt.Sprintf("/api/v1/admin/projects/%d", decode[projectBody](t, rec).ID)
	entries := a.rows(&models.Activity{})

	tests := []struct {
		name   string
		req    request
		status int
		code   string
	}{
		{"a project that is not a number", request{method: http.MethodGet, path: "/api/v1/admin/projects/one"},
			http.StatusBadRequest, "bad_request"},
		{"a project nobody started", request{method: http.MethodGet, path: "/api/v1/admin/projects/999"},
			http.StatusNotFound, "not_found"},
		{"a window that is not one", request{method: http.MethodPost, path: "/api/v1/admin/projects",
			body: map[string]any{"name": 12}}, http.StatusUnprocessableEntity, "validation_failed"},
		{"a window refused", request{method: http.MethodPost, path: "/api/v1/admin/projects",
			body: map[string]any{"billing": "internal"}}, http.StatusUnprocessableEntity, "validation_failed"},
		{"changing a project that is not a number", request{method: http.MethodPut, path: "/api/v1/admin/projects/one",
			body: map[string]any{}}, http.StatusBadRequest, "bad_request"},
		{"changing with a window that is not one", request{method: http.MethodPut, path: path,
			body: map[string]any{"rate": "a lot"}}, http.StatusUnprocessableEntity, "validation_failed"},
		{"changing a project nobody started", request{method: http.MethodPut, path: "/api/v1/admin/projects/999",
			body: map[string]any{"name": "Nothing", "billing": "internal"}}, http.StatusNotFound, "not_found"},
		{"a task for a project that is not a number", request{method: http.MethodPost,
			path: "/api/v1/admin/projects/one/tasks", body: map[string]any{"name": "x"}}, http.StatusBadRequest, "bad_request"},
		{"a task that is not one", request{method: http.MethodPost, path: path + "/tasks",
			body: map[string]any{"name": 12}}, http.StatusUnprocessableEntity, "validation_failed"},
		{"a task for a project nobody started", request{method: http.MethodPost, path: "/api/v1/admin/projects/999/tasks",
			body: map[string]any{"name": "x"}}, http.StatusNotFound, "not_found"},
		{"changing a task of a project that is not a number", request{method: http.MethodPut,
			path: "/api/v1/admin/projects/one/tasks/1", body: map[string]any{}}, http.StatusBadRequest, "bad_request"},
		{"changing a task that is not a number", request{method: http.MethodPut, path: path + "/tasks/one",
			body: map[string]any{}}, http.StatusBadRequest, "bad_request"},
		{"changing a task with what is not one", request{method: http.MethodPut, path: path + "/tasks/1",
			body: map[string]any{"done": "yes"}}, http.StatusUnprocessableEntity, "validation_failed"},
		{"taking off a task of a project that is not a number", request{method: http.MethodDelete,
			path: "/api/v1/admin/projects/one/tasks/1"}, http.StatusBadRequest, "bad_request"},
		{"taking off a task that is not a number", request{method: http.MethodDelete, path: path + "/tasks/one"},
			http.StatusBadRequest, "bad_request"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = sam
			expect(t, a.do(tt.req), tt.status, tt.code)
		})
	}
	if got := a.rows(&models.Activity{}); got != entries {
		t.Errorf("the trail has %d entries, want %d: nothing refused is recorded", got, entries)
	}
}

// A database that fails while the projects are read is a 500 that says
// nothing of why: the list's counts, figures and filters, a project read
// back once it is saved, and the time on them.
func TestProjectsWhenTheDatabaseFails(t *testing.T) {
	a, sam, _ := projectWorld(t)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/projects", cookie: sam, body: map[string]any{
		"customer": "kestrel-law", "name": "Office move", "billing": "hourly", "rate": 13500,
	}}), http.StatusCreated, "")
	own := map[string]any{"name": "Moving billing to BillCycle", "billing": "internal"}
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/projects", cookie: sam, body: own})
	expect(t, rec, http.StatusCreated, "")
	path := fmt.Sprintf("/api/v1/admin/projects/%d", decode[projectBody](t, rec).ID)
	tests := []struct {
		name  string
		req   request
		fault testsupport.Fault
	}{
		{"counting the tabs", request{method: http.MethodGet, path: "/api/v1/admin/projects"},
			testsupport.Fault{Op: testsupport.Row, Table: "projects"}},
		{"working out the figures", request{method: http.MethodGet, path: "/api/v1/admin/projects"},
			testsupport.Fault{Op: testsupport.Row, Table: "projects", After: 1}},
		{"reading the filters", request{method: http.MethodGet, path: "/api/v1/admin/projects?status=done"},
			testsupport.Fault{Op: testsupport.Query, Table: "customers"}},
		{"reading a new project back", request{method: http.MethodPost, path: "/api/v1/admin/projects", body: own},
			testsupport.Fault{Op: testsupport.Query, Table: "projects"}},
		{"reading a changed project back", request{method: http.MethodPut, path: path, body: own},
			testsupport.Fault{Op: testsupport.Query, Table: "projects", After: 1}},
		{"adding up their time", request{method: http.MethodGet, path: "/api/v1/admin/projects"},
			testsupport.Fault{Op: testsupport.Row, Table: "time_entries", After: 2}},
		{"adding up this week's", request{method: http.MethodGet, path: "/api/v1/admin/projects"},
			testsupport.Fault{Op: testsupport.Query, Table: "time_entries"}},
		{"reading a project's time", request{method: http.MethodGet, path: path},
			testsupport.Fault{Op: testsupport.Query, Table: "time_entries"}},
		{"adding up a customer's", request{method: http.MethodGet, path: "/api/v1/admin/customers/kestrel-law/projects"},
			testsupport.Fault{Op: testsupport.Row, Table: "time_entries", After: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			tt.req.cookie = sam
			failed(t, a.do(tt.req))
		})
	}
}
