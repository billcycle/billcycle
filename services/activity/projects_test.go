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
	"fmt"
	"slices"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/activity"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/projects"
)

// An entry about a project leads to it by its ID, with its name as it is
// now, and to nothing for a project there is not; an internal project's
// entry concerns no customer. Each is in the projects' area.
func TestListLeadsToTheProject(t *testing.T) {
	tr := newTrail(t)
	p := models.Project{
		CustomerID: &tr.harbor.ID, Name: "Patient portal integration", Billing: models.ProjectHourly,
		Currency: "USD", Rate: 13500, DueOn: "2027-01-29", StartedOn: "2026-12-01", Status: models.ProjectActive,
		CreatedByID: tr.sam.ID, CreatedBy: "Sam Ortiz", CreatedAt: day, UpdatedAt: day,
	}
	own := models.Project{
		Name: "Moving billing to BillCycle", Billing: models.ProjectInternal, Currency: "USD", StartedOn: "2026-12-01",
		Status: models.ProjectActive, CreatedByID: tr.sam.ID, CreatedBy: "Sam Ortiz", CreatedAt: day, UpdatedAt: day,
	}
	for _, row := range []*models.Project{&p, &own} {
		if err := tr.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	sam := audit.Staff(tr.sam.ID, tr.sam.Name)
	for i, about := range []audit.Subject{
		audit.Project(p.ID, p.CustomerID), audit.Project(own.ID, nil), audit.Project(9999, nil),
	} {
		if err := audit.Record(t.Context(), tr.db, day.AddDate(0, 0, 10+i), audit.Event{
			Actor: sam, Action: projects.ActionAdded, Details: map[string]any{"name": "Patient portal"}, About: about,
		}); err != nil {
			t.Fatal(err)
		}
	}
	entries, _, err := tr.svc.List(t.Context(), activity.ListOptions{Area: activity.AreaProjects, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, fmt.Sprintf("%d %q %q", e.ProjectID, e.ProjectName, e.CustomerSlug))
	}
	want := []string{
		`0 "" ""`, fmt.Sprintf(`%d "Moving billing to BillCycle" ""`, own.ID),
		fmt.Sprintf(`%d "Patient portal integration" "harbor-pine-dental"`, p.ID),
	}
	if !slices.Equal(got, want) {
		t.Errorf("listed %q, want %q", got, want)
	}
	for _, action := range []string{projects.ActionChanged, projects.ActionDone, projects.ActionReopened} {
		if got := activity.AreaOf(action); got != activity.AreaProjects {
			t.Errorf("AreaOf(%q) = %q, want the projects'", action, got)
		}
	}
}
