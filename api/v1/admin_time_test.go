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

// refBody is a project, a task or a milestone as time names it.
type refBody struct {
	ID       uint64     `json:"id"`
	Name     string     `json:"name"`
	Billing  string     `json:"billing"`
	Rate     int64      `json:"rate"`
	Currency string     `json:"currency"`
	Status   string     `json:"status"`
	Customer *namedBody `json:"customer"`
}

// onBody is what time is on.
type onBody struct {
	Project   *refBody `json:"project"`
	Task      *refBody `json:"task"`
	Milestone *refBody `json:"milestone"`
}

type timeBody struct {
	ID          uint64  `json:"id"`
	StaffID     uint64  `json:"staff_id"`
	WorkedOn    string  `json:"worked_on"`
	ProjectID   *uint64 `json:"project_id"`
	TaskID      *uint64 `json:"task_id"`
	MilestoneID *uint64 `json:"milestone_id"`
	Minutes     int     `json:"minutes"`
	Note        string  `json:"note"`
	Billable    bool    `json:"billable"`
	CreatedByID uint64  `json:"created_by_id"`
	onBody
	Person refBody `json:"person"`
}

type timerBody struct {
	ID        uint64    `json:"id"`
	StaffID   uint64    `json:"staff_id"`
	ProjectID *uint64   `json:"project_id"`
	TaskID    *uint64   `json:"task_id"`
	Note      string    `json:"note"`
	Billable  bool      `json:"billable"`
	StartedAt time.Time `json:"started_at"`
	onBody
	Person refBody `json:"person"`
}

type weekBody struct {
	Start  string   `json:"start"`
	End    string   `json:"end"`
	Days   []string `json:"days"`
	Today  string   `json:"today"`
	This   string   `json:"this"`
	First  string   `json:"first"`
	People []struct {
		Person   refBody `json:"person"`
		Minutes  int     `json:"minutes"`
		Billable int     `json:"billable"`
		Rows     []struct {
			onBody
			Note     string  `json:"note"`
			Billable bool    `json:"billable"`
			Days     []int   `json:"days"`
			Minutes  int     `json:"minutes"`
			Running  *uint64 `json:"running"`
		} `json:"rows"`
	} `json:"people"`
	ByDay    []int `json:"by_day"`
	Minutes  int   `json:"minutes"`
	Billable int   `json:"billable"`
	Projects []struct {
		Project  *refBody `json:"project"`
		Minutes  int      `json:"minutes"`
		Billable bool     `json:"billable"`
	} `json:"projects"`
	Running []timerBody `json:"running"`
	Ready   []struct {
		Project   refBody `json:"project"`
		Minutes   int     `json:"minutes"`
		Draft     *uint64 `json:"draft"`
		Milestone *struct {
			ID     uint64 `json:"id"`
			Name   string `json:"name"`
			DueOn  string `json:"due_on"`
			Amount int64  `json:"amount"`
		} `json:"milestone"`
		Amount int64 `json:"amount"`
	} `json:"ready"`
}

type dayBody struct {
	Day      string     `json:"day"`
	Today    string     `json:"today"`
	Start    string     `json:"start"`
	End      string     `json:"end"`
	Days     []string   `json:"days"`
	Entries  []timeBody `json:"entries"`
	Minutes  int        `json:"minutes"`
	Billable int        `json:"billable"`
}

type timeChoicesBody struct {
	Today  string `json:"today"`
	People []struct {
		ID   uint64 `json:"id"`
		Name string `json:"name"`
		Role string `json:"role"`
	} `json:"people"`
	Projects []struct {
		refBody
		Tasks      []taskBody `json:"tasks"`
		Milestones []refBody  `json:"milestones"`
	} `json:"projects"`
}

// timeWorld is Kestrel Law, on the list, with their office move by the hour
// at $135.00 an hour, which Sam leads on a budget of an hour, and its survey
// a task; and a portal at a fixed price, its design due in a fortnight. Sam,
// an Admin, Lee on the staff and Pat in Billing are signed in; Kim, a
// Viewer, logs no time.
type timeWorld struct {
	a                    *api
	sam, lee, pat, kim   *http.Cookie
	samID, leeID, patID  uint64
	move, portal, survey uint64
	design               uint64
}

func newTimeWorld(t *testing.T) *timeWorld {
	t.Helper()
	a := newAPI(t, "http://localhost:8080")
	w := &timeWorld{a: a}
	w.samID = a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword).ID
	w.leeID = a.member("lchen", "Lee Chen", models.RoleStaff, leePassword).ID
	w.patID = a.member("pnguyen", "Pat Nguyen", models.RoleBilling, patPassword).ID
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	w.sam = a.signIn("sortiz", samPassword, computerUA)
	w.lee = a.signIn("lchen", leePassword, computerUA)
	w.pat = a.signIn("pnguyen", patPassword, computerUA)
	w.kim = a.signIn("kpark", kimPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: w.sam, body: map[string]any{
		"name": "Kestrel Law", "contact": "Maya Brooks", "email": "billing@kestrel.example",
		"address_line1": "12 Church Street", "city": "Burlington", "region": "VT", "postcode": "05401", "country": "us",
		"terms_days": 15,
	}}), http.StatusCreated, "")
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/projects", cookie: w.sam, body: map[string]any{
		"customer": "kestrel-law", "name": "Office move", "billing": "hourly", "rate": 13500, "budget_minutes": 60,
		"lead": w.samID,
	}})
	expect(t, rec, http.StatusCreated, "")
	w.move = decode[projectBody](t, rec).ID
	rec = a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/projects/%d/tasks", w.move),
		cookie: w.sam, body: map[string]any{"name": "Survey new office"}})
	expect(t, rec, http.StatusCreated, "")
	w.survey = decode[taskBody](t, rec).ID
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/projects", cookie: w.sam, body: map[string]any{
		"customer": "kestrel-law", "name": "Client portal", "billing": "fixed",
		"milestones": []map[string]any{
			{"name": "Design", "amount": 300000, "due_on": time.Now().AddDate(0, 0, 14).Format(time.DateOnly)},
		},
	}})
	expect(t, rec, http.StatusCreated, "")
	portal := decode[projectBody](t, rec)
	w.portal, w.design = portal.ID, portal.Milestones[0].ID
	return w
}

// log logs time as whoever cookie signs in, and answers with it.
func (w *timeWorld) log(t *testing.T, cookie *http.Cookie, body map[string]any) timeBody {
	t.Helper()
	rec := w.a.do(request{method: http.MethodPost, path: "/api/v1/admin/time", cookie: cookie, body: body})
	expect(t, rec, http.StatusCreated, "")
	return decode[timeBody](t, rec)
}

func (w *timeWorld) week(t *testing.T, query string) weekBody {
	t.Helper()
	rec := w.a.do(request{method: http.MethodGet, path: "/api/v1/admin/time" + query, cookie: w.sam})
	expect(t, rec, http.StatusOK, "")
	return decode[weekBody](t, rec)
}

// Time through the API: the window's choices; time logged, your own or, in
// Billing, somebody else's, and what is refused, under the field it is
// refused for; the team's week, a day of it and what is ready to invoice;
// time changed and removed, by whose it is or by an Admin; and a timer, one
// a person, started, listed and stopped into time logged. The office move's
// lead is told once its hours pass 80% of its budget.
func TestTimeThroughTheAPI(t *testing.T) {
	w := newTimeWorld(t)
	a := w.a

	empty := w.week(t, "")
	if empty.Start > empty.Today || empty.End < empty.Today || empty.This != empty.Start || empty.First != empty.This ||
		len(empty.Days) != 7 || !slices.Equal(empty.ByDay, make([]int, 7)) || empty.People == nil ||
		len(empty.People) != 0 || empty.Projects == nil || empty.Running == nil || len(empty.Ready) != 1 ||
		empty.Ready[0].Milestone == nil || empty.Ready[0].Milestone.Name != "Design" ||
		empty.Ready[0].Amount != 300000 || empty.Ready[0].Project.Customer == nil {
		t.Fatalf("before any time %+v", empty)
	}
	today := empty.Today

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/time/choices", cookie: w.lee})
	expect(t, rec, http.StatusOK, "")
	choices := decode[timeChoicesBody](t, rec)
	var people []string
	for _, p := range choices.People {
		people = append(people, p.Name)
	}
	if choices.Today != today || !slices.Equal(people, []string{"Lee Chen", "Pat Nguyen", "Sam Ortiz"}) ||
		len(choices.Projects) != 2 || choices.Projects[0].Name != "Client portal" ||
		len(choices.Projects[0].Milestones) != 1 || choices.Projects[1].Name != "Office move" ||
		choices.Projects[1].Rate != 13500 || choices.Projects[1].Customer == nil ||
		len(choices.Projects[1].Tasks) != 1 || choices.Projects[1].Milestones == nil {
		t.Fatalf("the choices %s", rec.Body)
	}

	survey := w.log(t, w.lee, map[string]any{
		"worked_on": today, "project": w.move, "task": w.survey, "minutes": 30, "billable": true,
	})
	if survey.StaffID != w.leeID || survey.CreatedByID != w.leeID || !survey.Billable || survey.Minutes != 30 ||
		survey.TaskID == nil || *survey.TaskID != w.survey || survey.WorkedOn != today {
		t.Fatalf("Lee's own time %+v", survey)
	}
	meeting := w.log(t, w.pat, map[string]any{
		"staff": w.leeID, "worked_on": today, "minutes": 15, "note": " Team meeting ", "billable": true,
	})
	if meeting.StaffID != w.leeID || meeting.CreatedByID != w.patID || meeting.Billable || meeting.Note != "Team meeting" ||
		meeting.ProjectID != nil {
		t.Fatalf("Pat's time for Lee %+v", meeting)
	}
	design := w.log(t, w.sam, map[string]any{
		"worked_on": today, "project": w.portal, "milestone": w.design, "minutes": 45,
	})
	if !design.Billable || design.MilestoneID == nil {
		t.Fatalf("time in a fixed price %+v", design)
	}

	refusals := []struct {
		name   string
		cookie *http.Cookie
		body   map[string]any
		status int
		field  string
	}{
		{"Lee logs for Sam", w.lee, map[string]any{"staff": w.samID, "worked_on": today, "minutes": 10},
			http.StatusForbidden, ""},
		{"no time at all", w.lee, map[string]any{"worked_on": today, "minutes": 0},
			http.StatusUnprocessableEntity, "minutes"},
		{"a day not yet worked", w.lee, map[string]any{
			"worked_on": time.Now().AddDate(0, 0, 2).Format(time.DateOnly), "minutes": 10,
		}, http.StatusUnprocessableEntity, "worked_on"},
		{"a project nobody started", w.lee, map[string]any{"worked_on": today, "minutes": 10, "project": 999},
			http.StatusUnprocessableEntity, "project"},
		{"a task on no project", w.lee, map[string]any{"worked_on": today, "minutes": 10, "task": w.survey},
			http.StatusUnprocessableEntity, "task"},
		{"a milestone by the hour", w.lee, map[string]any{
			"worked_on": today, "minutes": 10, "project": w.move, "milestone": w.design,
		}, http.StatusUnprocessableEntity, "milestone"},
		{"Pat logs for Kim", w.pat, map[string]any{"staff": 999, "worked_on": today, "minutes": 10},
			http.StatusUnprocessableEntity, "staff"},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/time", cookie: tt.cookie, body: tt.body})
			if tt.field == "" {
				expect(t, rec, tt.status, "forbidden")
				return
			}
			expect(t, rec, tt.status, "validation_failed")
			if got := decode[errorBody](t, rec).Details["field"]; got != tt.field {
				t.Errorf("refused for %v, want %s: %s", got, tt.field, rec.Body)
			}
		})
	}

	week := w.week(t, "?week="+today)
	if len(week.People) != 2 || week.People[0].Person.Name != "Lee Chen" || week.People[0].Minutes != 45 ||
		week.People[0].Billable != 30 || len(week.People[0].Rows) != 2 ||
		week.People[0].Rows[0].Project == nil || week.People[0].Rows[0].Task == nil ||
		week.People[0].Rows[0].Task.Name != "Survey new office" || week.People[0].Rows[0].Minutes != 30 ||
		week.People[0].Rows[1].Project != nil || week.People[0].Rows[1].Note != "Team meeting" ||
		week.People[1].Person.Name != "Sam Ortiz" || week.People[1].Rows[0].Milestone == nil ||
		week.Minutes != 90 || week.Billable != 75 || len(week.Projects) != 3 ||
		week.Projects[0].Project == nil || week.Projects[0].Project.Name != "Client portal" {
		t.Fatalf("the week %+v", week)
	}
	if i := slices.Index(week.Days, today); week.ByDay[i] != 90 || week.People[0].Rows[0].Days[i] != 30 {
		t.Fatalf("today's minutes %+v", week)
	}
	if len(week.Ready) != 2 || week.Ready[0].Project.Name != "Office move" || week.Ready[0].Minutes != 30 ||
		week.Ready[0].Amount != 6750 || week.Ready[0].Draft != nil || week.Ready[0].Milestone != nil ||
		week.Ready[1].Milestone == nil {
		t.Fatalf("ready to invoice %+v", week.Ready)
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/time/days/" + today, cookie: w.pat})
	expect(t, rec, http.StatusOK, "")
	day := decode[dayBody](t, rec)
	if day.Day != today || day.Today != today || len(day.Days) != 7 || len(day.Entries) != 3 ||
		day.Entries[0].Person.Name != "Lee Chen" || day.Entries[2].Person.Name != "Sam Ortiz" ||
		day.Entries[2].Milestone == nil || day.Entries[2].Milestone.Name != "Design" || day.Minutes != 90 ||
		day.Billable != 75 {
		t.Fatalf("the day %s", rec.Body)
	}

	// Lee's survey, an hour now, is all of the office move's budget, so
	// Sam, who leads it, is told; once.
	entry := fmt.Sprintf("/api/v1/admin/time/%d", survey.ID)
	changes := []struct {
		name   string
		cookie *http.Cookie
		path   string
		body   map[string]any
		status int
	}{
		{"Lee changes his own", w.lee, entry, map[string]any{
			"worked_on": today, "project": w.move, "task": w.survey, "minutes": 60, "billable": true,
		}, http.StatusOK},
		{"Lee changes Sam's", w.lee, fmt.Sprintf("/api/v1/admin/time/%d", design.ID), map[string]any{
			"worked_on": today, "minutes": 5,
		}, http.StatusForbidden},
		{"Sam changes Lee's", w.sam, entry, map[string]any{
			"worked_on": today, "project": w.move, "task": w.survey, "minutes": 55, "note": "Walked it twice",
			"billable": true,
		}, http.StatusOK},
		{"Lee changes his own to a day not yet worked", w.lee, entry, map[string]any{
			"worked_on": time.Now().AddDate(0, 0, 2).Format(time.DateOnly), "minutes": 5,
		}, http.StatusUnprocessableEntity},
		{"Lee changes time nobody logged", w.lee, "/api/v1/admin/time/999", map[string]any{
			"worked_on": today, "minutes": 5,
		}, http.StatusNotFound},
	}
	for _, tt := range changes {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodPut, path: tt.path, cookie: tt.cookie, body: tt.body}), tt.status, "")
		})
	}
	var changed models.TimeEntry
	if err := a.db.Take(&changed, survey.ID).Error; err != nil {
		t.Fatal(err)
	}
	if changed.Minutes != 55 || changed.Note != "Walked it twice" || changed.StaffID != w.leeID {
		t.Fatalf("Lee's survey after the changes %+v", changed)
	}
	if n := a.rows(&models.Email{}, "template = ? AND staff_id = ?", "project_budget", w.samID); n != 1 {
		t.Errorf("%d budget emails to Sam, want 1", n)
	}

	removals := []struct {
		name   string
		cookie *http.Cookie
		id     uint64
		status int
	}{
		{"Lee removes Sam's", w.lee, design.ID, http.StatusForbidden},
		{"Pat removes Sam's", w.pat, design.ID, http.StatusNoContent},
		{"Pat removes it again", w.pat, design.ID, http.StatusNotFound},
		{"Lee removes his own", w.lee, meeting.ID, http.StatusNoContent},
	}
	for _, tt := range removals {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodDelete, path: fmt.Sprintf("/api/v1/admin/time/%d", tt.id),
				cookie: tt.cookie}), tt.status, "")
		})
	}
	if n := a.rows(&models.TimeEntry{}); n != 1 {
		t.Errorf("%d time logged after the removals, want Lee's survey alone", n)
	}

	// Lee's timer, on the survey, runs in today's cell of its row; a second
	// is refused while it runs; Sam, an Admin, stops it into time logged.
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/timers", cookie: w.lee, body: map[string]any{
		"project": w.move, "task": w.survey, "billable": true,
	}})
	expect(t, rec, http.StatusCreated, "")
	timer := decode[timerBody](t, rec)
	if timer.StaffID != w.leeID || timer.ProjectID == nil || !timer.Billable || timer.StartedAt.IsZero() {
		t.Fatalf("Lee's timer %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/timers", cookie: w.lee, body: map[string]any{}}),
		http.StatusConflict, "conflict")
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/timers", cookie: w.pat, body: map[string]any{
		"note": "Month-end close",
	}})
	expect(t, rec, http.StatusCreated, "")
	pats := decode[timerBody](t, rec)

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/timers", cookie: w.lee})
	expect(t, rec, http.StatusOK, "")
	running := decode[struct {
		Items []timerBody `json:"items"`
	}](t, rec).Items
	if len(running) != 2 || running[0].Person.Name != "Lee Chen" || running[0].Project == nil ||
		running[0].Project.Name != "Office move" || running[0].Task == nil || running[1].Note != "Month-end close" {
		t.Fatalf("the timers running %s", rec.Body)
	}
	week = w.week(t, "")
	if len(week.Running) != 2 || len(week.People) != 2 || week.People[0].Rows[0].Running == nil ||
		*week.People[0].Rows[0].Running != timer.ID || week.People[1].Person.Name != "Pat Nguyen" ||
		week.People[1].Rows[0].Running == nil || week.People[1].Rows[0].Note != "Month-end close" {
		t.Fatalf("the week with the timers %+v", week)
	}

	stops := []struct {
		name   string
		cookie *http.Cookie
		id     uint64
		status int
	}{
		{"Lee stops Pat's", w.lee, pats.ID, http.StatusForbidden},
		{"Sam stops Lee's", w.sam, timer.ID, http.StatusOK},
		{"Sam stops it again", w.sam, timer.ID, http.StatusNotFound},
		{"Pat stops her own", w.pat, pats.ID, http.StatusOK},
	}
	for _, tt := range stops {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodDelete, path: fmt.Sprintf("/api/v1/admin/timers/%d", tt.id),
				cookie: tt.cookie})
			expect(t, rec, tt.status, "")
			if tt.status != http.StatusOK {
				return
			}
			got := decode[timeBody](t, rec)
			if got.Minutes != 1 || got.WorkedOn != today || got.CreatedByID == 0 || got.ID == 0 {
				t.Errorf("the time the timer logged %s", rec.Body)
			}
		})
	}
	if n := a.rows(&models.Timer{}); n != 0 {
		t.Errorf("%d timers still running, want none", n)
	}
	if n := a.rows(&models.TimeEntry{}, "staff_id = ? AND task_id = ?", w.leeID, w.survey); n != 2 {
		t.Errorf("Lee has %d entries on the survey, want his own and his timer's", n)
	}
}

// Everybody whose role logs time (Admin, Billing and Staff) reads the
// team's week, a day of it and the timers, logs time and starts a timer; a
// Viewer reaches none of it, and nobody signed out reaches any of it.
func TestWhoReachesTheTime(t *testing.T) {
	w := newTimeWorld(t)
	today := w.week(t, "").Today
	own := map[string]any{"worked_on": today, "minutes": 10}

	tests := []struct {
		name   string
		cookie *http.Cookie
		req    request
		status int
	}{
		{"a Viewer reads the week", w.kim, request{method: http.MethodGet, path: "/api/v1/admin/time"},
			http.StatusForbidden},
		{"a Viewer reads a day", w.kim, request{method: http.MethodGet, path: "/api/v1/admin/time/days/" + today},
			http.StatusForbidden},
		{"a Viewer opens the window", w.kim, request{method: http.MethodGet, path: "/api/v1/admin/time/choices"},
			http.StatusForbidden},
		{"a Viewer logs time", w.kim, request{method: http.MethodPost, path: "/api/v1/admin/time", body: own},
			http.StatusForbidden},
		{"a Viewer reads the timers", w.kim, request{method: http.MethodGet, path: "/api/v1/admin/timers"},
			http.StatusForbidden},
		{"a Viewer starts a timer", w.kim, request{method: http.MethodPost, path: "/api/v1/admin/timers",
			body: map[string]any{}}, http.StatusForbidden},
		{"Staff read the week", w.lee, request{method: http.MethodGet, path: "/api/v1/admin/time"}, http.StatusOK},
		{"Staff log time", w.lee, request{method: http.MethodPost, path: "/api/v1/admin/time", body: own},
			http.StatusCreated},
		{"Billing read the timers", w.pat, request{method: http.MethodGet, path: "/api/v1/admin/timers"},
			http.StatusOK},
		{"Billing start a timer", w.pat, request{method: http.MethodPost, path: "/api/v1/admin/timers",
			body: map[string]any{}}, http.StatusCreated},
		{"nobody reads the week", nil, request{method: http.MethodGet, path: "/api/v1/admin/time"},
			http.StatusUnauthorized},
		{"nobody logs time", nil, request{method: http.MethodPost, path: "/api/v1/admin/time", body: own},
			http.StatusUnauthorized},
		{"nobody stops a timer", nil, request{method: http.MethodDelete, path: "/api/v1/admin/timers/1"},
			http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = tt.cookie
			expect(t, w.a.do(tt.req), tt.status, "")
		})
	}
}

// What cannot be read is refused before anything is done: a week or a day
// that is not one, an ID that is not one, and a body that is not time or a
// timer.
func TestTheTimeRefusesWhatItCannotRead(t *testing.T) {
	w := newTimeWorld(t)
	entries := w.a.rows(&models.Activity{})
	tests := []struct {
		name   string
		req    request
		status int
		code   string
	}{
		{"a week that is not a day", request{method: http.MethodGet, path: "/api/v1/admin/time?week=last"},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"a day that is not one", request{method: http.MethodGet, path: "/api/v1/admin/time/days/2026-02-30"},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"time that is not time", request{method: http.MethodPost, path: "/api/v1/admin/time",
			body: map[string]any{"minutes": "an hour"}}, http.StatusUnprocessableEntity, "validation_failed"},
		{"changing time that is not a number", request{method: http.MethodPut, path: "/api/v1/admin/time/one",
			body: map[string]any{}}, http.StatusBadRequest, "bad_request"},
		{"changing time to what is not time", request{method: http.MethodPut, path: "/api/v1/admin/time/1",
			body: map[string]any{"billable": "yes"}}, http.StatusUnprocessableEntity, "validation_failed"},
		{"removing time that is not a number", request{method: http.MethodDelete, path: "/api/v1/admin/time/one"},
			http.StatusBadRequest, "bad_request"},
		{"a timer that is not one", request{method: http.MethodPost, path: "/api/v1/admin/timers",
			body: map[string]any{"project": "the move"}}, http.StatusUnprocessableEntity, "validation_failed"},
		{"stopping a timer that is not a number", request{method: http.MethodDelete,
			path: "/api/v1/admin/timers/one"}, http.StatusBadRequest, "bad_request"},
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

// A database that fails while the time is read or written is a 500 that
// says nothing of why: the week, what is ready to invoice, the window's
// choices, a day, the timers, time logged and a timer stopped.
func TestTimeWhenTheDatabaseFails(t *testing.T) {
	w := newTimeWorld(t)
	today := w.week(t, "").Today
	rec := w.a.do(request{method: http.MethodPost, path: "/api/v1/admin/timers", cookie: w.sam, body: map[string]any{}})
	expect(t, rec, http.StatusCreated, "")
	timer := fmt.Sprintf("/api/v1/admin/timers/%d", decode[timerBody](t, rec).ID)
	tests := []struct {
		name  string
		req   request
		fault testsupport.Fault
	}{
		{"reading the week", request{method: http.MethodGet, path: "/api/v1/admin/time"},
			testsupport.Fault{Op: testsupport.Query, Table: "time_entries"}},
		{"adding up what is ready", request{method: http.MethodGet, path: "/api/v1/admin/time"},
			testsupport.Fault{Op: testsupport.Row, Table: "time_entries"}},
		{"listing the choices", request{method: http.MethodGet, path: "/api/v1/admin/time/choices"},
			testsupport.Fault{Op: testsupport.Query, Table: "projects"}},
		{"reading a day", request{method: http.MethodGet, path: "/api/v1/admin/time/days/" + today},
			testsupport.Fault{Op: testsupport.Query, Table: "time_entries"}},
		{"listing the timers", request{method: http.MethodGet, path: "/api/v1/admin/timers"},
			testsupport.Fault{Op: testsupport.Query, Table: "timers"}},
		{"logging time", request{method: http.MethodPost, path: "/api/v1/admin/time",
			body: map[string]any{"worked_on": today, "minutes": 10}}, trail},
		{"stopping a timer", request{method: http.MethodDelete, path: timer},
			testsupport.Fault{Op: testsupport.Create, Table: "time_entries"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, w.a.db, tt.fault)
			tt.req.cookie = w.sam
			failed(t, w.a.do(tt.req))
		})
	}
}
