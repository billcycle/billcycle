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

// Once an invoice bills a milestone, its status follows the invoice's: on a
// draft, invoiced once sent and paid once paid; with none, or a void one,
// which bills nothing, it keeps its own.
func TestMilestoneStatusOn(t *testing.T) {
	dated := ProjectMilestone{Name: "Design", DueOn: "2026-12-15"}
	waiting := ProjectMilestone{Name: "Launch", WaitsFor: "When it launches"}
	tests := []struct {
		name    string
		m       ProjectMilestone
		invoice string
		want    string
	}{
		{"on no invoice, dated", dated, "", MilestoneScheduled},
		{"on no invoice, waiting", waiting, "", MilestonePending},
		{"on a draft", dated, InvoiceDraft, MilestoneDrafted},
		{"sent", waiting, InvoiceDue, MilestoneInvoiced},
		{"paid", dated, InvoicePaid, MilestonePaid},
		{"voided, which frees it", dated, InvoiceVoid, MilestoneScheduled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.m.StatusOn(tt.invoice); got != tt.want {
				t.Errorf("StatusOn(%q) = %q, want %q", tt.invoice, got, tt.want)
			}
		})
	}
}

// The line billing a milestone names it by its reference, which nothing
// else's reads as: time's references are hexadecimal.
func TestMilestoneRefs(t *testing.T) {
	m := ProjectMilestone{ID: 42}
	if got := m.Ref(); got != "milestone-42" {
		t.Fatalf("Ref() = %q, want milestone-42", got)
	}
	tests := []struct {
		ref  string
		id   uint64
		some bool
	}{
		{m.Ref(), 42, true},
		{"milestone-18446744073709551615", 18446744073709551615, true},
		{"0f3c9a7d5e1b42c68d9e0a1b2c3d4e5f", 0, false},
		{"", 0, false},
		{"milestone-", 0, false},
		{"milestone-0", 0, false},
		{"milestone-x1", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.ref, func(t *testing.T) {
			id, ok := MilestoneOf(tt.ref)
			if id != tt.id || ok != tt.some {
				t.Errorf("MilestoneOf(%q) = %d, %v; want %d, %v", tt.ref, id, ok, tt.id, tt.some)
			}
		})
	}
	largest := ProjectMilestone{ID: 18446744073709551615}
	if len(largest.Ref()) > 32 {
		t.Error("the largest milestone's reference does not fit a line's 32 characters")
	}
}
