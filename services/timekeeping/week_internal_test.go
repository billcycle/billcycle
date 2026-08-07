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
	"testing"

	"github.com/billcycle/billcycle/models"
)

// A person's rows are the billable first, then by project, with no project
// last, then by task, milestone or note, whichever is the row's second
// line; either way round.
func TestRowOrder(t *testing.T) {
	office := &models.Project{ID: 1, Name: "Office move, network and phones"}
	fleet := &models.Project{ID: 2, Name: "Fleet dashboard, version 2"}
	build := &models.ProjectMilestone{Name: "Build"}
	design := &models.ProjectMilestone{Name: "Design"}
	survey := &models.ProjectTask{Name: "Survey new office"}
	tests := []struct {
		name  string
		first Row
		then  Row
	}{
		{"billable first", Row{On: On{Project: office}, Billable: true}, Row{On: On{Project: fleet}}},
		{"no project last", Row{On: On{Project: office}}, Row{Note: "Customer calls"}},
		{"by project", Row{On: On{Project: fleet}}, Row{On: On{Project: office}}},
		{"by milestone", Row{On: On{Project: fleet, Milestone: build}}, Row{On: On{Project: fleet, Milestone: design}}},
		{"by task or note", Row{On: On{Project: office, Task: survey}}, Row{On: On{Project: office}, Note: "Walk"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := rowOrder(tt.first, tt.then); got >= 0 {
				t.Errorf("rowOrder(first, then) = %d, want it first", got)
			}
			if got := rowOrder(tt.then, tt.first); got <= 0 {
				t.Errorf("rowOrder(then, first) = %d, want it after", got)
			}
		})
	}
}
