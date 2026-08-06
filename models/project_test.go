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

package models

import "testing"

// A project is internal when it is billed to nobody, and done once it was
// marked so; neither depends on the other.
func TestProjectKinds(t *testing.T) {
	tests := []struct {
		name           string
		billing        string
		status         string
		internal, done bool
	}{
		{"by the hour, under way", ProjectHourly, ProjectActive, false, false},
		{"at a fixed price, done", ProjectFixed, ProjectDone, false, true},
		{"internal, under way", ProjectInternal, ProjectActive, true, false},
		{"internal, done", ProjectInternal, ProjectDone, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := Project{Billing: tt.billing, Status: tt.status}
			if got := p.Internal(); got != tt.internal {
				t.Errorf("Internal() = %v, want %v", got, tt.internal)
			}
			if got := p.Done(); got != tt.done {
				t.Errorf("Done() = %v, want %v", got, tt.done)
			}
		})
	}
}

// A milestone with a day is scheduled for it; one that waits for something
// to happen is pending.
func TestMilestoneStatus(t *testing.T) {
	tests := []struct {
		name string
		m    ProjectMilestone
		want string
	}{
		{"dated", ProjectMilestone{Name: "Design", DueOn: "2026-12-15"}, MilestoneScheduled},
		{"waiting", ProjectMilestone{Name: "Launch", WaitsFor: "When it launches"}, MilestonePending},
		{"neither, as nothing would invoice it on a day", ProjectMilestone{Name: "Build"}, MilestonePending},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.m.Status(); got != tt.want {
				t.Errorf("Status() = %q, want %q", got, tt.want)
			}
		})
	}
}

// Each table is named as the queries name it.
func TestProjectTableNames(t *testing.T) {
	tests := []struct {
		got, want string
	}{
		{Project{}.TableName(), "projects"},
		{ProjectTask{}.TableName(), "project_tasks"},
		{ProjectMilestone{}.TableName(), "project_milestones"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("TableName() = %q, want %q", tt.got, tt.want)
			}
		})
	}
}
