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

import (
	"slices"
	"testing"
)

// One of a list and several of a list offer choices; no other type does.
func TestListed(t *testing.T) {
	tests := []struct {
		kind string
		want bool
	}{
		{FieldText, false},
		{FieldNumber, false},
		{FieldDate, false},
		{FieldYesNo, false},
		{FieldOneOf, true},
		{FieldSeveralOf, true},
	}
	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			f := CustomField{Kind: tt.kind}
			if got := f.Listed(); got != tt.want {
				t.Errorf("Listed() = %v, want %v", got, tt.want)
			}
		})
	}
}

// A field shows to a customer on a PDF or in the portal; one that only an
// email names, or nothing, is staff's alone. A field kept on a sent document
// says the same of itself, as it was when the document was sent.
func TestShown(t *testing.T) {
	tests := []struct {
		name                      string
		pdf, portal, emails, want bool
	}{
		{"staff only", false, false, false, false},
		{"in emails only", false, false, true, false},
		{"on the PDF", true, false, false, true},
		{"in the portal", false, true, false, true},
		{"everywhere", true, true, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := CustomField{Name: "PO number", Kind: FieldText, OnPDF: tt.pdf, InPortal: tt.portal, InEmails: tt.emails}
			if got := f.Shown(); got != tt.want {
				t.Errorf("Shown() = %v, want %v", got, tt.want)
			}
			sent := f.Sent("PO-4471")
			if sent != (SentField{Name: "PO number", Kind: FieldText, Value: "PO-4471", OnPDF: tt.pdf, InPortal: tt.portal}) {
				t.Errorf("Sent() = %+v", sent)
			}
			if got := sent.Shown(); got != tt.want {
				t.Errorf("sent Shown() = %v, want %v", got, tt.want)
			}
		})
	}
}

// Several of a list holds its choices as a JSON list; every other type holds
// one value, and nothing holds none.
func TestFieldChoices(t *testing.T) {
	tests := []struct {
		name, kind, value string
		want              []string
	}{
		{"nothing", FieldSeveralOf, "", nil},
		{"several", FieldSeveralOf, `["Email","Phone"]`, []string{"Email", "Phone"}},
		{"an empty list", FieldSeveralOf, `[]`, []string{}},
		{"not a list, as it was kept", FieldSeveralOf, "Email", []string{"Email"}},
		{"one of a list", FieldOneOf, "Priya Nair", []string{"Priya Nair"}},
		{"text", FieldText, "PO-4471", []string{"PO-4471"}},
		{"nothing of one", FieldText, "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FieldChoices(tt.kind, tt.value); !slices.Equal(got, tt.want) {
				t.Errorf("FieldChoices(%q, %q) = %q, want %q", tt.kind, tt.value, got, tt.want)
			}
		})
	}
}
