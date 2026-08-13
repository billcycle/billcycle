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
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// unbilledBody is a project's time not invoiced yet, as Invoice unbilled
// time reads it.
type unbilledBody struct {
	Project struct {
		ID       uint64    `json:"id"`
		Name     string    `json:"name"`
		Customer namedBody `json:"customer"`
		Currency string    `json:"currency"`
		Rate     int64     `json:"rate"`
	} `json:"project"`
	Line    string    `json:"line"`
	Tasks   []refBody `json:"tasks"`
	Entries []struct {
		ID       uint64   `json:"id"`
		WorkedOn string   `json:"worked_on"`
		Minutes  int      `json:"minutes"`
		Note     string   `json:"note"`
		Person   refBody  `json:"person"`
		Task     *refBody `json:"task"`
		Amount   int64    `json:"amount"`
	} `json:"entries"`
	Overdue *struct {
		Amount int64  `json:"amount"`
		Count  int    `json:"count"`
		Number string `json:"number"`
		Days   int    `json:"days"`
	} `json:"overdue"`
}

// timeDraftBody is a draft billing a project's time, as the editor opens it.
type timeDraftBody struct {
	ID        uint64    `json:"id"`
	Customer  namedBody `json:"customer"`
	Title     string    `json:"title"`
	IssuedOn  string    `json:"issued_on"`
	TermsDays int       `json:"terms_days"`
	Lines     []struct {
		Description string `json:"description"`
		Details     string `json:"details"`
		Quantity    int64  `json:"quantity"`
		UnitPrice   int64  `json:"unit_price"`
		TimeRef     string `json:"time_ref"`
		Minutes     int    `json:"minutes"`
	} `json:"lines"`
	Total   int64 `json:"total"`
	Project *struct {
		ID       uint64   `json:"id"`
		Name     string   `json:"name"`
		Billing  string   `json:"billing"`
		Rate     int64    `json:"rate"`
		Minutes  int      `json:"minutes"`
		LoggedBy []string `json:"logged_by"`
	} `json:"project"`
}

// workStandsBody is a project as its page and the list say where its work
// stands.
type workStandsBody struct {
	ToInvoice       int64 `json:"to_invoice"`
	UnbilledMinutes int   `json:"unbilled_minutes"`
	DraftedMinutes  int   `json:"drafted_minutes"`
	InvoicedMinutes int   `json:"invoiced_minutes"`
	Invoices        []struct {
		ID      uint64  `json:"id"`
		Number  *string `json:"number"`
		Status  string  `json:"status"`
		Total   int64   `json:"total"`
		Billed  int64   `json:"billed"`
		Minutes int     `json:"minutes"`
	} `json:"invoices"`
	Overdue *struct {
		Number string `json:"number"`
	} `json:"overdue"`
	Time *struct {
		FreeMinutes    int   `json:"free_minutes"`
		DraftedMinutes int   `json:"drafted_minutes"`
		DraftedAmount  int64 `json:"drafted_amount"`
	} `json:"time"`
	Entries []struct {
		Billed string `json:"billed"`
	} `json:"entries"`
}

// body is the draft as the editor sends it back, its lines as they are,
// each with the reference it was opened with.
func (d timeDraftBody) body() map[string]any {
	var lines []map[string]any
	for _, l := range d.Lines {
		lines = append(lines, map[string]any{
			"description": l.Description, "details": l.Details, "quantity": l.Quantity, "unit_price": l.UnitPrice,
			"time_ref": l.TimeRef,
		})
	}
	return map[string]any{
		"customer": d.Customer.Slug, "title": d.Title, "issued_on": d.IssuedOn, "terms_days": d.TermsDays,
		"lines": lines,
	}
}

// unbilled is the office move's time not invoiced yet, as Billing read it.
func (w *timeWorld) unbilled(t *testing.T) unbilledBody {
	t.Helper()
	rec := w.a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/projects/%d/unbilled", w.move),
		cookie: w.pat})
	expect(t, rec, http.StatusOK, "")
	return decode[unbilledBody](t, rec)
}

// draft is the draft with the ID as the editor opens it.
func (w *timeWorld) draft(t *testing.T, id uint64) timeDraftBody {
	t.Helper()
	rec := w.a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", id),
		cookie: w.pat})
	expect(t, rec, http.StatusOK, "")
	return decode[timeDraftBody](t, rec)
}

// Billing read a project's time not invoiced yet and make a draft of it;
// the editor opens the draft with the project and the time on each line,
// keeps each line's time through a save, frees what is taken off, takes
// more of the project's time under its lines, and frees all of it when
// the draft is deleted.
func TestInvoicingTimeThroughTheAPI(t *testing.T) {
	w := newTimeWorld(t)
	a := w.a
	today := w.week(t, "").Today
	yesterday := time.Now().AddDate(0, 0, -1).Format(time.DateOnly)
	survey := w.log(t, w.lee, map[string]any{
		"worked_on": yesterday, "project": w.move, "task": w.survey, "minutes": 90, "billable": true,
	})
	call := w.log(t, w.sam, map[string]any{
		"worked_on": today, "project": w.move, "minutes": 45, "note": "Called Maya", "billable": true,
	})
	w.log(t, w.sam, map[string]any{"worked_on": today, "project": w.move, "minutes": 15, "note": "Lunch"})

	u := w.unbilled(t)
	if u.Project.ID != w.move || u.Project.Name != "Office move" || u.Project.Customer.Name != "Kestrel Law" ||
		u.Project.Rate != 13500 || u.Project.Currency != "USD" || u.Line != "Office move" || u.Overdue != nil ||
		len(u.Entries) != 2 || u.Entries[0].ID != call.ID || u.Entries[0].Amount != 10125 ||
		u.Entries[0].Person.Name != "Sam Ortiz" || u.Entries[0].Note != "Called Maya" || u.Entries[0].Task != nil ||
		u.Entries[1].ID != survey.ID || u.Entries[1].Task == nil || u.Entries[1].Task.Name != "Survey new office" ||
		u.Entries[1].Amount != 20250 || u.Entries[1].WorkedOn != yesterday || u.Entries[1].Minutes != 90 {
		t.Fatalf("unbilled %+v", u)
	}

	rec := a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/projects/%d/invoices", w.move),
		cookie: w.pat, body: map[string]any{"entries": []uint64{call.ID, survey.ID}, "lines": "entry"}})
	expect(t, rec, http.StatusCreated, "")
	id := decode[struct {
		ID uint64 `json:"id"`
	}](t, rec).ID
	d := w.draft(t, id)
	if len(d.Lines) != 2 || d.Lines[0].Description != "Survey new office" || d.Lines[0].Minutes != 90 ||
		d.Lines[0].Quantity != 1500 || d.Lines[1].Description != "Called Maya" || d.Lines[1].Minutes != 45 ||
		len(d.Lines[0].TimeRef) != 32 || d.Lines[0].TimeRef == d.Lines[1].TimeRef || d.Total != 30375 ||
		d.Title != "Office move" || d.Project == nil || d.Project.ID != w.move || d.Project.Billing != "hourly" ||
		d.Project.Rate != 13500 || d.Project.Minutes != 135 ||
		!slices.Equal(d.Project.LoggedBy, []string{"Lee Chen", "Sam Ortiz"}) {
		t.Fatalf("the draft %+v", d)
	}
	if u := w.unbilled(t); len(u.Entries) != 0 {
		t.Fatalf("still unbilled %+v", u.Entries)
	}
	// Time's Ready to invoice opens the draft, at what it comes to.
	if r := w.week(t, "").Ready; len(r) == 0 || r[0].Project.Name != "Office move" || r[0].Draft == nil ||
		*r[0].Draft != id || r[0].Minutes != 135 || r[0].Amount != 30375 {
		t.Fatalf("ready to invoice %+v", r)
	}
	// The project's page, the list and its figures say the time is on the
	// draft, and still to invoice.
	rec = a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/projects/%d", w.move), cookie: w.kim})
	expect(t, rec, http.StatusOK, "")
	page := decode[workStandsBody](t, rec)
	if len(page.Invoices) != 1 || page.Invoices[0].ID != id || page.Invoices[0].Status != "draft" ||
		page.Invoices[0].Number != nil || page.Invoices[0].Minutes != 135 || page.Invoices[0].Billed != 30375 ||
		page.Invoices[0].Total != 30375 || page.Time == nil || page.Time.DraftedMinutes != 135 ||
		page.Time.DraftedAmount != 30375 || page.Time.FreeMinutes != 0 || page.Overdue != nil ||
		page.Entries[0].Billed != "" || page.Entries[1].Billed != "draft" || page.UnbilledMinutes != 135 ||
		page.DraftedMinutes != 135 || page.ToInvoice != 30375 {
		t.Errorf("the project's page %s", rec.Body)
	}
	listed := decode[struct {
		Items   []workStandsBody `json:"items"`
		Figures struct {
			Time struct {
				Minutes int `json:"minutes"`
				Amounts []struct {
					Currency string `json:"currency"`
					Amount   int64  `json:"amount"`
				} `json:"amounts"`
				Drafted []struct {
					Amount int64 `json:"amount"`
				} `json:"drafted"`
			} `json:"time"`
		} `json:"figures"`
	}](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/projects?q=office", cookie: w.kim}))
	if len(listed.Items) != 1 || listed.Items[0].UnbilledMinutes != 135 || listed.Items[0].DraftedMinutes != 135 ||
		listed.Items[0].ToInvoice != 30375 || listed.Figures.Time.Minutes != 135 ||
		len(listed.Figures.Time.Amounts) != 1 || listed.Figures.Time.Amounts[0].Amount != 30375 ||
		listed.Figures.Time.Drafted[0].Amount != 30375 {
		t.Errorf("the list %+v", listed)
	}

	// A save keeps each line's time, and a line taken off frees its own.
	kept := d.body()
	kept["lines"] = kept["lines"].([]map[string]any)[:1]
	rec = a.do(request{method: http.MethodPut, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", id),
		cookie: w.pat, body: kept})
	expect(t, rec, http.StatusOK, "")
	if d := decode[timeDraftBody](t, rec); len(d.Lines) != 1 || d.Lines[0].TimeRef != w.draft(t, id).Lines[0].TimeRef ||
		d.Project == nil || d.Project.Minutes != 90 {
		t.Fatalf("saved %s", rec.Body)
	}
	if u := w.unbilled(t); len(u.Entries) != 1 || u.Entries[0].ID != call.ID {
		t.Fatalf("unbilled once a line is off %+v", u.Entries)
	}
	foreign := d.body()
	foreign["lines"].([]map[string]any)[0]["time_ref"] = d.Lines[1].TimeRef
	expect(t, a.do(request{method: http.MethodPut, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", id),
		cookie: w.pat, body: foreign}), http.StatusUnprocessableEntity, "validation_failed")

	// The editor's Time from a project puts more under the lines.
	rec = a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d/time", id),
		cookie: w.pat, body: map[string]any{"project": w.move, "entries": []uint64{call.ID}}})
	expect(t, rec, http.StatusOK, "")
	if d := decode[timeDraftBody](t, rec); len(d.Lines) != 2 || d.Lines[1].Description != "Office move" ||
		d.Lines[1].Minutes != 45 || d.Project == nil || d.Project.Minutes != 135 || d.Total != 30375 {
		t.Fatalf("with more time %s", rec.Body)
	}

	expect(t, a.do(request{method: http.MethodDelete, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", id),
		cookie: w.pat}), http.StatusNoContent, "")
	if u := w.unbilled(t); len(u.Entries) != 2 {
		t.Fatalf("unbilled once the draft is deleted %+v", u.Entries)
	}

	// What Kestrel owes past due is said with their time.
	var kestrel models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").Take(&kestrel).Error; err != nil {
		t.Fatal(err)
	}
	on, _ := time.Parse(time.DateOnly, today)
	number, at := "INV-2026-0358", time.Now().UTC()
	if err := a.db.Create(&models.Invoice{
		CustomerID: kestrel.ID, Status: models.InvoiceDue, Number: &number, Title: "Network care",
		IssuedOn: on.AddDate(0, 0, -25).Format(time.DateOnly), TermsDays: 15,
		DueOn: on.AddDate(0, 0, -10).Format(time.DateOnly), Currency: "USD", SendTo: []string{}, Subtotal: 147500,
		Total: 147500, AmountPaid: 50000, CreatedBy: "Sam Ortiz", CreatedAt: at, UpdatedAt: at,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if u := w.unbilled(t); u.Overdue == nil || u.Overdue.Amount != 97500 || u.Overdue.Count != 1 ||
		u.Overdue.Number != number || u.Overdue.Days != 10 {
		t.Errorf("overdue %+v", u.Overdue)
	}
}

// Invoicing time is for Admins and Billing: Staff log it and Viewers read
// the projects, and neither invoices it.
// The window's tasks are those of the time not invoiced, each once, in the
// order a line for each task takes, which is the tasks' own, whatever the
// order of the time on them.
func TestUnbilledTasksInTheirOrder(t *testing.T) {
	w := newTimeWorld(t)
	rec := w.a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/projects/%d/tasks", w.move),
		cookie: w.sam, body: map[string]any{"name": "Cabling plan"}})
	expect(t, rec, http.StatusCreated, "")
	cabling := decode[taskBody](t, rec).ID
	today := w.week(t, "").Today
	for i, task := range []uint64{w.survey, w.survey, cabling} {
		w.log(t, w.sam, map[string]any{
			"worked_on": today, "project": w.move, "task": task, "minutes": 30 + i, "billable": true,
		})
	}
	w.log(t, w.sam, map[string]any{"worked_on": today, "project": w.move, "minutes": 15, "billable": true})
	u := w.unbilled(t)
	if len(u.Tasks) != 2 || u.Tasks[0].ID != w.survey || u.Tasks[0].Name != "Survey new office" ||
		u.Tasks[1].ID != cabling || u.Tasks[1].Name != "Cabling plan" || len(u.Entries) != 4 {
		t.Fatalf("unbilled %+v", u)
	}
}

func TestWhoInvoicesTime(t *testing.T) {
	w := newTimeWorld(t)
	entry := w.log(t, w.lee, map[string]any{
		"worked_on": w.week(t, "").Today, "project": w.move, "minutes": 30, "billable": true,
	})
	unbilled := fmt.Sprintf("/api/v1/admin/projects/%d/unbilled", w.move)
	invoice := request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/projects/%d/invoices", w.move),
		body: map[string]any{"entries": []uint64{entry.ID}}}
	more := request{method: http.MethodPost, path: "/api/v1/admin/invoices/drafts/1/time",
		body: map[string]any{"project": w.move, "entries": []uint64{entry.ID}}}
	tests := []struct {
		name   string
		cookie *http.Cookie
		req    request
		status int
	}{
		{"a Viewer reads the time", w.kim, request{method: http.MethodGet, path: unbilled}, http.StatusForbidden},
		{"Staff read the time", w.lee, request{method: http.MethodGet, path: unbilled}, http.StatusForbidden},
		{"Staff invoice it", w.lee, invoice, http.StatusForbidden},
		{"Staff put it on a draft", w.lee, more, http.StatusForbidden},
		{"nobody reads the time", nil, request{method: http.MethodGet, path: unbilled}, http.StatusUnauthorized},
		{"Billing read the time", w.pat, request{method: http.MethodGet, path: unbilled}, http.StatusOK},
		{"an Admin invoices it", w.sam, invoice, http.StatusCreated},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = tt.cookie
			expect(t, w.a.do(tt.req), tt.status, "")
		})
	}
}

// What cannot be read is refused before anything is done: an ID that is not
// one, a body that is not the window, a project nobody started, a fixed
// price, and a draft that is not there.
func TestInvoicingTimeRefusesWhatItCannotRead(t *testing.T) {
	w := newTimeWorld(t)
	entry := w.log(t, w.lee, map[string]any{
		"worked_on": w.week(t, "").Today, "project": w.move, "minutes": 30, "billable": true,
	})
	entries := w.a.rows(&models.Activity{})
	chosen := map[string]any{"project": w.move, "entries": []uint64{entry.ID}}
	tests := []struct {
		name   string
		req    request
		status int
		code   string
	}{
		{"the time of a project that is not a number", request{method: http.MethodGet,
			path: "/api/v1/admin/projects/one/unbilled"}, http.StatusBadRequest, "bad_request"},
		{"the time of a project nobody started", request{method: http.MethodGet,
			path: "/api/v1/admin/projects/999/unbilled"}, http.StatusNotFound, "not_found"},
		{"the time of a fixed price", request{method: http.MethodGet,
			path: fmt.Sprintf("/api/v1/admin/projects/%d/unbilled", w.portal)}, http.StatusUnprocessableEntity,
			"validation_failed"},
		{"invoicing a project that is not a number", request{method: http.MethodPost,
			path: "/api/v1/admin/projects/one/invoices", body: chosen}, http.StatusBadRequest, "bad_request"},
		{"invoicing with what is not the window", request{method: http.MethodPost,
			path: fmt.Sprintf("/api/v1/admin/projects/%d/invoices", w.move), body: map[string]any{"entries": "all"}},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"invoicing a project nobody started", request{method: http.MethodPost,
			path: "/api/v1/admin/projects/999/invoices", body: chosen}, http.StatusNotFound, "not_found"},
		{"time for a draft that is not a number", request{method: http.MethodPost,
			path: "/api/v1/admin/invoices/drafts/one/time", body: chosen}, http.StatusBadRequest, "bad_request"},
		{"time for a draft with what is not the window", request{method: http.MethodPost,
			path: "/api/v1/admin/invoices/drafts/1/time", body: map[string]any{"project": "move"}},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"time for a draft that is not there", request{method: http.MethodPost,
			path: "/api/v1/admin/invoices/drafts/999/time", body: chosen}, http.StatusNotFound, "not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = w.sam
			expect(t, w.a.do(tt.req), tt.status, tt.code)
		})
	}
	if got := w.a.rows(&models.Activity{}); got != entries {
		t.Errorf("the trail has %d entries, want %d: nothing refused is recorded", got, entries)
	}
}

// A database that fails as the draft is read back, the time put on it, is a
// 500 that says nothing of why.
func TestInvoicingTimeWhenTheDatabaseFails(t *testing.T) {
	w := newTimeWorld(t)
	entry := w.log(t, w.lee, map[string]any{
		"worked_on": w.week(t, "").Today, "project": w.move, "minutes": 30, "billable": true,
	})
	rec := w.a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: w.sam,
		body: map[string]any{
			"customer": "kestrel-law", "title": "Office move", "issued_on": w.week(t, "").Today, "terms_days": 15,
			"lines": []map[string]any{{"description": "Cabling", "quantity": 1000, "unit_price": 30000}},
		}})
	expect(t, rec, http.StatusCreated, "")
	id := decode[timeDraftBody](t, rec).ID
	testsupport.Fail(t, w.a.db, testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1})
	failed(t, w.a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d/time", id),
		cookie: w.sam, body: map[string]any{"project": w.move, "entries": []uint64{entry.ID}}}))
	// The time went on the draft before it was read back.
	if n := w.a.rows(&models.TimeEntry{}, "id = ? AND invoice_id = ?", entry.ID, id); n != 1 {
		t.Errorf("the time is on the draft %d times", n)
	}
}

// Billing invoice a fixed price's milestone ahead of its day: the draft
// bills the milestone, which the project's page says is on a draft and
// still to invoice, and it is not invoiced twice.
func TestInvoicingMilestonesThroughTheAPI(t *testing.T) {
	w := newTimeWorld(t)
	path := fmt.Sprintf("/api/v1/admin/projects/%d/milestones/%d/invoices", w.portal, w.design)
	rec := w.a.do(request{method: http.MethodPost, path: path, cookie: w.pat})
	expect(t, rec, http.StatusCreated, "")
	d := w.draft(t, decode[struct {
		ID uint64 `json:"id"`
	}](t, rec).ID)
	if len(d.Lines) != 1 || d.Lines[0].Description != "Design" || d.Lines[0].Details != "Client portal (milestone 1 of 1)" ||
		d.Lines[0].TimeRef != fmt.Sprintf("milestone-%d", w.design) || d.Lines[0].Minutes != 0 || d.Total != 300000 ||
		d.Project == nil || d.Project.Billing != "fixed" || d.Project.Minutes != 0 || len(d.Project.LoggedBy) != 0 {
		t.Fatalf("the draft %+v", d)
	}
	rec = w.a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/projects/%d", w.portal), cookie: w.kim})
	expect(t, rec, http.StatusOK, "")
	if p := decode[projectBody](t, rec); p.Milestones[0].Status != "drafted" || p.ToInvoice != 300000 ||
		p.MilestonesLeft != 1 {
		t.Errorf("the project %s", rec.Body)
	}
	expect(t, w.a.do(request{method: http.MethodPost, path: path, cookie: w.pat}), http.StatusConflict, "conflict")

	tests := []struct {
		name   string
		cookie *http.Cookie
		path   string
		status int
		code   string
	}{
		{"Staff invoice one", w.lee, path, http.StatusForbidden, ""},
		{"a project that is not a number", w.sam, "/api/v1/admin/projects/one/milestones/1/invoices",
			http.StatusBadRequest, "bad_request"},
		{"a milestone that is not a number", w.sam,
			fmt.Sprintf("/api/v1/admin/projects/%d/milestones/one/invoices", w.portal), http.StatusBadRequest,
			"bad_request"},
		{"a milestone of a project by the hour", w.sam,
			fmt.Sprintf("/api/v1/admin/projects/%d/milestones/%d/invoices", w.move, w.design), http.StatusUnprocessableEntity,
			"validation_failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, w.a.do(request{method: http.MethodPost, path: tt.path, cookie: tt.cookie}), tt.status, tt.code)
		})
	}
}

// The development server drafts the milestones dated today when asked,
// whatever the hour, each once, for those who invoice a project's work; a
// database that fails is a 500 that says nothing of why.
func TestTheMilestonesRunWhenAsked(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	lee := a.signIn("lchen", leePassword, computerUA)
	today := decode[subscriptionsBody](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/subscriptions",
		cookie: sam})).Today
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/projects", cookie: sam, body: map[string]any{
		"customer": "kestrel-law", "name": "Client portal", "billing": "fixed",
		"milestones": []map[string]any{{"name": "Design", "amount": 300000, "due_on": today}},
	}})
	expect(t, rec, http.StatusCreated, "")
	path := fmt.Sprintf("/api/v1/admin/projects/%d", decode[projectBody](t, rec).ID)
	const runs = "/api/v1/admin/dev/milestones/runs"

	expect(t, a.do(request{method: http.MethodPost, path: runs, cookie: lee}), http.StatusForbidden, "")
	expect(t, a.do(request{method: http.MethodPost, path: runs}), http.StatusUnauthorized, "")
	for _, want := range []int{1, 0} {
		rec := a.do(request{method: http.MethodPost, path: runs, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		if got := decode[runsBody](t, rec); got.Made != want || got.Sent != 0 {
			t.Errorf("the run made %+v, want %d", got, want)
		}
	}
	rec = a.do(request{method: http.MethodGet, path: path, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if p := decode[projectBody](t, rec); p.Milestones[0].Status != "drafted" {
		t.Errorf("the milestone %+v", p.Milestones[0])
	}

	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "project_milestones"})
	failed(t, a.do(request{method: http.MethodPost, path: runs, cookie: sam}))
}
